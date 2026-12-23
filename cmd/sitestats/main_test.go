package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
	"github.com/JorgeBoscan/techlatam/internal/platform/budgets"
	"github.com/JorgeBoscan/techlatam/internal/sitestats"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const fixtureDir = "../../internal/sitestats/testdata"

var fixtureDay = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

// noExcluded is an excluded list with nobody on it.
func noExcluded(context.Context) ([]string, error) { return []string{}, nil }

func noParameter(context.Context, string) (string, error) { return "", io.EOF }

func testPool(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	dsn := testdb.Migrated(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), "TRUNCATE metrics_daily"); err != nil {
		t.Fatal(err)
	}

	return pool, dsn
}

func metrics(t *testing.T, pool *pgxpool.Pool) map[string]int64 {
	t.Helper()
	rows, err := pool.Query(
		context.Background(),
		"SELECT metric, value::bigint FROM metrics_daily WHERE date = $1",
		fixtureDay,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			t.Fatal(err)
		}
		out[k] = v
	}

	return out
}

// The local mode runs the whole command (settings, database, directory store) over the fixture and stores the day.
func TestRunLocalOverTheFixture(t *testing.T) {
	pool, dsn := testPool(t)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("LOG_LEVEL", "info")
	getenv := func(k string) string {
		return map[string]string{"SITE_HOST": "techlatam.example"}[k]
	}
	opts, err := parseFlags([]string{"-dir", fixtureDir, "-day", "2026-12-15"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	setClock(t, fixtureDay.Add(27*time.Hour)) // D-1: open
	for range 2 {                             // a second run replaces
		if err := run(context.Background(), noParameter, opts, getenv); err != nil {
			t.Fatal(err)
		}
	}
	got := metrics(t, pool)
	if got["site:visits"] != 4 || got["site:uniques"] != 2 || got["site:page:faq"] != 1 ||
		got["site:ref:google.com"] != 1 {
		t.Errorf("stored = %v", got)
	}
}

func setClock(t *testing.T, now time.Time) {
	t.Helper()
	old := clock
	clock = func() time.Time { return now }
	t.Cleanup(func() { clock = old })
}

// A manual run over a closed day that already has totals fails (so the exit code is non-zero) and changes nothing.
func TestClosedDayRerunFailsAndKeepsTotals(t *testing.T) {
	pool, dsn := testPool(t)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("LOG_LEVEL", "info")
	getenv := func(k string) string { return map[string]string{"SITE_HOST": "techlatam.example"}[k] }
	opts, err := parseFlags([]string{"-dir", fixtureDir, "-day", "2026-12-15"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	setClock(t, fixtureDay.Add(27*time.Hour))
	if err = run(context.Background(), noParameter, opts, getenv); err != nil {
		t.Fatal(err)
	}
	setClock(t, fixtureDay.AddDate(0, 0, 10))
	err = run(context.Background(), noParameter, opts, getenv)
	if !errors.Is(err, sitestats.ErrDayClosed) {
		t.Fatalf("err = %v; want ErrDayClosed", err)
	}
	if got := metrics(t, pool); got["site:visits"] != 4 {
		t.Errorf("stored = %v; want the first run's 4 visits kept", got)
	}
}

// With the bucket the expiry must be set to a positive number; with -dir it defaults.
func TestExpiryDaysSetting(t *testing.T) {
	for _, bad := range []string{"", "0", "-3", "abc", "2.5"} {
		env := map[string]string{"SITE_HOST": "techlatam.example", "SITE_LOGS_BUCKET": "b"}
		env["SITE_LOGS_EXPIRY_DAYS"] = bad
		_, _, err := logStore(context.Background(), options{}, func(k string) string { return env[k] })
		if err == nil || !strings.Contains(err.Error(), "SITE_LOGS_EXPIRY_DAYS") {
			t.Errorf("bucket mode with expiry %q: err = %v; want a SITE_LOGS_EXPIRY_DAYS error", bad, err)
		}
	}
	local := options{dir: t.TempDir()}
	_, sc, err := logStore(context.Background(), local, func(string) string { return "" })
	if err != nil || sc.ExpiryDays != sitestats.DefaultExpiryDays {
		t.Errorf("local default: days = %d, err %v; want %d", sc.ExpiryDays, err, sitestats.DefaultExpiryDays)
	}
	_, sc, err = logStore(context.Background(), local, func(k string) string {
		return map[string]string{"SITE_LOGS_EXPIRY_DAYS": "7"}[k]
	})
	if err != nil || sc.ExpiryDays != 7 {
		t.Errorf("local with 7: days = %d, err %v", sc.ExpiryDays, err)
	}
	if _, _, err = logStore(context.Background(), local, func(k string) string {
		return map[string]string{"SITE_LOGS_EXPIRY_DAYS": "x"}[k]
	}); err == nil {
		t.Error("local mode accepted a malformed expiry")
	}
}

// The run log has counts only: none of the fixture's addresses, agents, referrers or paths.
func TestLogHasCountsOnly(t *testing.T) {
	pool, _ := testPool(t)
	bs, err := blobstore.NewLocalBlobStore(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	sc := sitestats.Config{SiteHost: "techlatam.example"}
	if err := summarise(context.Background(), log, pool, bs, sc, fixtureDay, noExcluded, nil); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, `"visits":4`) {
		t.Fatalf("the log has no counts: %s", text)
	}
	for _, id := range []string{"203.0.113", "198.51.100", "Firefox", "Safari", "google", "secret", "/en", "/faq"} {
		if strings.Contains(text, id) {
			t.Errorf("the log holds %q: %s", id, text)
		}
	}
}

// The daily run (no -day) stores the snapshots dated the previous UTC day; a run for one chosen day stores none, so a
// past day is never back-filled.
func TestDailyRunSnapshotsThePreviousDayOnly(t *testing.T) {
	pool, _ := testPool(t)
	bs, err := blobstore.NewLocalBlobStore(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sc := sitestats.Config{SiteHost: "techlatam.example"}
	ctx := context.Background()
	count := func() (n int, days []string) {
		rows, err := pool.Query(
			ctx,
			"SELECT date::text FROM metrics_daily WHERE metric LIKE 'ops:%' OR metric LIKE 'spend:%' ORDER BY date",
		)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err != nil {
				t.Fatal(err)
			}
			days = append(days, d)
		}

		return len(days), days
	}
	setClock(t, fixtureDay.Add(27*time.Hour)) // 2026-12-16 03:00
	if err := summarise(ctx, log, pool, bs, sc, fixtureDay, noExcluded, nil); err != nil {
		t.Fatal(err)
	}
	if n, days := count(); n != 0 {
		t.Fatalf("a run for one chosen day stored snapshots for %v, want none", days)
	}
	if err := summarise(ctx, log, pool, bs, sc, time.Time{}, noExcluded, nil); err != nil {
		t.Fatal(err)
	}
	if n, days := count(); n != 3 || days[0] != "2026-12-15" || days[2] != "2026-12-15" {
		t.Errorf("the daily run stored snapshots on %v, want all on 2026-12-15 (not today)", days)
	}
}

// The excluded list is read like the API reads it: the fixed dev admin alone in dev mode, the active settings (admin
// and test emails) otherwise, and with no active set nobody extra. A list that cannot be read is an error, never empty.
func TestExcludedAccounts(t *testing.T) {
	pool, _ := testPool(t)
	ctx := context.Background()

	if got, err := excludedAccounts(&config.Config{AuthMode: config.AuthModeDev}, pool)(ctx); err != nil ||
		len(got) != 1 || got[0] != auth.DevAdminEmail {
		t.Errorf("dev mode = %v, %v; want the dev admin alone", got, err)
	}

	if got, err := excludedAccounts(
		&config.Config{AuthMode: config.AuthModeAWS},
		pool,
	)(
		ctx,
	); err != nil ||
		len(got) != 0 {
		t.Errorf("no active set = %v, %v; want nobody", got, err)
	}

	closed, err := pgxpool.New(
		ctx,
		"postgres://u:p@127.0.0.1:1/db",
	) // opens no connection yet: reading the settings fails
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(closed.Close)

	if got, err := excludedAccounts(&config.Config{AuthMode: config.AuthModeAWS}, closed)(ctx); err == nil {
		t.Errorf("unreadable settings = %v, nil; want an error", got)
	}
}

func TestFlags(t *testing.T) {
	if _, err := parseFlags([]string{"-day", "15/12/2026"}, io.Discard); err == nil {
		t.Error("a malformed -day was accepted")
	}
	if o, err := parseFlags(nil, io.Discard); err != nil || !o.day.IsZero() || o.dir != "" {
		t.Errorf("defaults = %+v, %v", o, err)
	}
}

// Without -dir the bucket and the site host must be configured; nothing reaches AWS before that check.
func TestBucketAndHostAreRequired(t *testing.T) {
	_, _, err := logStore(context.Background(), options{}, func(string) string { return "" })
	if err == nil {
		t.Fatal("the S3 mode started without a bucket")
	}
}

// spendRows is the stored spend snapshots by metric and day.
func spendRows(t *testing.T, pool *pgxpool.Pool) map[string]float64 {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT metric || ' ' || date::text, value::float8 FROM metrics_daily WHERE metric LIKE 'spend:%'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var k string
		var v float64
		if err := rows.Scan(&k, &v); err != nil {
			t.Fatal(err)
		}
		out[k] = v
	}

	return out
}

// The daily run stores the previous day's AI month-to-date spend. With no budget configured (no reader) it writes no
// AWS row and does not fail; with a reader it writes the AWS row for the same day.
func TestDailyRunStoresSpendSnapshots(t *testing.T) {
	pool, _ := testPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "TRUNCATE users, ai_usage CASCADE"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO users (id, email) VALUES ('00000000-0000-4000-8000-0000000000a1', 'p@e.test')`,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, created_at) VALUES
		('00000000-0000-4000-8000-0000000000b1', '00000000-0000-4000-8000-0000000000a1', 'ai_rank', 'm', 0.5,
		 '2026-12-03T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	bs, err := blobstore.NewLocalBlobStore(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sc := sitestats.Config{SiteHost: "techlatam.example"}
	setClock(t, fixtureDay.Add(27*time.Hour))

	if err = summarise(ctx, log, pool, bs, sc, time.Time{}, noExcluded, nil); err != nil {
		t.Fatal(err)
	}
	if got := spendRows(t, pool); len(got) != 1 || got["spend:ai_mtd_usd 2026-12-15"] != 0.5 {
		t.Errorf("no budget: spend rows = %v, want only the AI row 0.5 on 2026-12-15", got)
	}

	reader := func(context.Context) (float64, error) { return 3.41, nil }
	if err = summarise(ctx, log, pool, bs, sc, time.Time{}, noExcluded, reader); err != nil {
		t.Fatal(err)
	}
	if got := spendRows(t, pool); len(got) != 2 || got["spend:aws_mtd_usd 2026-12-15"] != 3.41 {
		t.Errorf("with a budget: spend rows = %v, want the AWS row 3.41 on 2026-12-15 too", got)
	}
}

// No budget in the settings means no reader (the AWS row is skipped); a budget gives one without any network call.
func TestAWSSpendReader(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if r := awsSpendReader(ctx, log, &config.Config{}); r != nil {
		t.Error("no budget: got a reader, want nil")
	}
	cfg := &config.Config{AWSBudgetName: "tl-dev-budget-10-abc", AWSAccountID: "123456789012"}
	t.Setenv("AWS_REGION", "us-east-1")
	if r := awsSpendReader(ctx, log, cfg); r == nil {
		t.Error("a budget: got no reader, want one")
	}
}

// A budget reader that cannot be built does not stop the run: one error line, no reader, and neither the provider's
// text, the account id nor the budget name reaches the log.
func TestAWSSpendReaderBuildFailureLogsAndGoesOn(t *testing.T) {
	old := newBudgetSource
	newBudgetSource = func(context.Context, string, string, time.Duration) (*budgets.Source, error) {
		return nil, errors.New("provider says: account 123456789012 budget tl-dev-budget-10-abc")
	}
	t.Cleanup(func() { newBudgetSource = old })
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	cfg := &config.Config{AWSBudgetName: "tl-dev-budget-10-abc", AWSAccountID: "123456789012"}

	if r := awsSpendReader(context.Background(), log, cfg); r != nil {
		t.Error("got a reader, want nil")
	}
	got := out.String()
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, `"level":"ERROR"`) {
		t.Errorf("log = %q, want exactly one error line", got)
	}
	for _, leak := range []string{"provider says", "123456789012", "tl-dev-budget-10-abc"} {
		if strings.Contains(got, leak) {
			t.Errorf("log leaks %q: %s", leak, got)
		}
	}
}
