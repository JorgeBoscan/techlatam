package sitestats

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const fixtureDir = "testdata"

var (
	fixtureDay = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	// fixtureNow is a run's clock at 03:00 the next day: the fixture day is D-1 and open.
	fixtureNow = time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	testCfg    = Config{SiteHost: "techlatam.example"}
	stdFields  = "date time c-ip cs-method cs-uri-stem sc-status cs(Referer) cs(User-Agent) c-country sc-content-type"
)

var hex64 = regexp.MustCompile(`[0-9a-fA-F]{64}`)

// identifiers are what the fixture holds that must never be stored (scenario 4 and falsifiers 1, 5).
var identifiers = []string{
	"203.0.113.7", "198.51.100.9", "192.0.2.44", "Firefox/130.0", "Safari/17.0", "Googlebot", "Mozilla",
	"/search", "q=secret", "secret", "/path/page", "x=1", "https://",
}

// failingList is a log store whose listing fails, so every day's summary fails.
type failingList struct{ blobstore.BlobStore }

// drawRecorder is a random source that records every draw and returns different bytes each time.
type drawRecorder struct{ draws [][]byte }

func fixtureStore(t *testing.T) blobstore.BlobStore {
	t.Helper()
	bs, err := blobstore.NewLocalBlobStore(fixtureDir)
	if err != nil {
		t.Fatal(err)
	}

	return bs
}

// putLog writes one gzip W3C log file with the given header and lines under key.
func putLog(t *testing.T, bs blobstore.BlobStore, key, fields string, lines ...string) {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = io.WriteString(zw, "#Version: 1.0\n#Fields: "+fields+"\n"+strings.Join(lines, "\n")+"\n")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := bs.Put(context.Background(), key, &buf); err != nil {
		t.Fatal(err)
	}
}

func tempStore(t *testing.T) blobstore.BlobStore {
	t.Helper()
	bs, err := blobstore.NewLocalBlobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return bs
}

// visit is a standard-field log line for a page request.
func visit(date, ip, ua, path, referer string) string {
	return strings.Join([]string{date, "10:00:00", ip, "GET", path, "200", referer, ua, "CO", "text/html"}, "\t")
}

func TestFixtureDayTotals(t *testing.T) {
	got, err := Summarise(context.Background(), fixtureStore(t), testCfg, fixtureDay)
	if err != nil {
		t.Fatal(err)
	}
	// Scenario 1: one visitor on 3 pages, another on 1: 4 visits, 2 uniques. Scenario 6: the script, the bot, the
	// 404, the POST, the favicon and robots.txt, and the line of the day before are not counted. Scenario 3: the
	// referrers are hosts only; the site's own host is direct.
	want := map[string]int64{
		"site:visits": 4, "site:uniques": 2,
		"site:page:landing": 1, "site:page:country": 1, "site:page:sources": 1, "site:page:faq": 1,
		"site:country:CO": 3, "site:country:BR": 1,
		"site:ref:google.com": 1, "site:ref:news.example.org": 1,
	}
	if m := got.Metrics(); !maps.Equal(m, want) {
		t.Errorf("metrics = %v\nwant     %v", m, want)
	}
	if got.Files != 1 || got.Skipped != 1 || got.BadFiles != 0 {
		t.Errorf("files/skipped/bad = %d/%d/%d, want 1/1/0", got.Files, got.Skipped, got.BadFiles)
	}
}

func (d *drawRecorder) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte((len(d.draws)*37 + i + 1) % 256)
	}
	d.draws = append(d.draws, bytes.Clone(p))

	return len(p), nil
}

// Scenario 2: the same address and browser on two days is one unique each day, and each summarised day draws its own
// 32-byte salt (so the two days' hashes are not comparable).
func TestEachDayDrawsItsOwnSalt(t *testing.T) {
	rec := &drawRecorder{}
	old := randSource
	randSource = rec
	t.Cleanup(func() { randSource = old })

	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/14/a.gz", stdFields, visit("2026-12-14", "203.0.113.7", "Firefox", "/en/", "-"))
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields, visit("2026-12-15", "203.0.113.7", "Firefox", "/en/", "-"))
	for _, day := range []time.Time{fixtureDay.AddDate(0, 0, -1), fixtureDay} {
		got, err := Summarise(context.Background(), bs, testCfg, day)
		if err != nil || got.Uniques != 1 || got.Visits != 1 {
			t.Fatalf(
				"%s: uniques/visits = %d/%d, err %v; want 1/1",
				day.Format(time.DateOnly),
				got.Uniques,
				got.Visits,
				err,
			)
		}
	}
	if len(rec.draws) != 2 || len(rec.draws[0]) != saltBytes || bytes.Equal(rec.draws[0], rec.draws[1]) {
		t.Fatalf("salt draws = %d (want 2 distinct draws of %d bytes)", len(rec.draws), saltBytes)
	}
}

// Parsing follows the #Fields header, never a fixed column order (falsifier 6).
func TestParsingFollowsTheHeaderOrder(t *testing.T) {
	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/15/a.gz", "sc-status cs(User-Agent) cs-uri-stem date c-ip cs-method",
		"200\tFirefox\t/en/faq\t2026-12-15\t203.0.113.7\tGET",
		"200\tFirefox\t/_next/a.js\t2026-12-15\t203.0.113.7\tGET",
		"404\tFirefox\t/en/faq\t2026-12-15\t203.0.113.8\tGET")
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil {
		t.Fatal(err)
	}
	if got.Visits != 1 || got.Uniques != 1 || got.Pages["faq"] != 1 || got.Countries["unknown"] != 1 ||
		len(got.Referrers) != 0 {
		t.Errorf("totals = %+v; want 1 faq visit, country unknown, no referrer (optional fields absent)", got)
	}
}

// A line belongs to the day in its own date field, wherever the delivery put it.
func TestLateLinesInTheNextPartitionCountForTheirOwnDay(t *testing.T) {
	bs := tempStore(t)
	putLog(t, bs, "p/E1/2026/12/15/a.gz", stdFields, visit("2026-12-15", "203.0.113.7", "Firefox", "/en/", "-"))
	putLog(
		t,
		bs,
		"p/E1/2026/12/16/a.gz",
		stdFields,
		visit(
			"2026-12-15",
			"198.51.100.1",
			"Safari",
			"/en/",
			"-",
		),
		visit("2026-12-16", "198.51.100.2", "Safari", "/en/", "-"),
	)
	putLog(t, bs, "p/E1/2026/12/17/a.gz", stdFields, visit("2026-12-15", "198.51.100.3", "Safari", "/en/", "-"))
	got, err := Summarise(context.Background(), bs, Config{Prefix: "p/", SiteHost: "x"}, fixtureDay)
	if err != nil || got.Visits != 2 || got.Uniques != 2 {
		t.Fatalf("visits/uniques = %d/%d, err %v; want 2/2 (own partition and the next, not the one after)",
			got.Visits, got.Uniques, err)
	}
}

func TestOverlongAndMalformedLinesAreSkippedAndCounted(t *testing.T) {
	bs := tempStore(t)
	long := visit("2026-12-15", "203.0.113.7", strings.Repeat("A", maxLineBytes), "/en/", "-")
	putLog(
		t,
		bs,
		"E1/2026/12/15/a.gz",
		stdFields,
		long,
		"a\tb",
		visit("2026-12-15", "203.0.113.8", "Safari", "/en/", "-"),
	)
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil || got.Visits != 1 || got.Skipped != 2 {
		t.Fatalf("visits/skipped = %d/%d, err %v; want 1/2", got.Visits, got.Skipped, err)
	}
}

func TestBadGzipFileIsSkippedAndCounted(t *testing.T) {
	bs := tempStore(t)
	if err := bs.Put(context.Background(), "E1/2026/12/15/a.gz", strings.NewReader("not gzip")); err != nil {
		t.Fatal(err)
	}
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil || got.BadFiles != 1 || got.Visits != 0 {
		t.Fatalf("bad files/visits = %d/%d, err %v; want 1/0", got.BadFiles, got.Visits, err)
	}
}

func TestTopReferrersKeepTwentyAndSumTheRest(t *testing.T) {
	all := map[string]int{}
	for i := range 23 {
		all[fmt.Sprintf("h%02d.example", i)] = 1
	}
	all["big.example"] = 9
	all["h22.example"] = 2
	got := topHosts(all)
	if len(got) != topReferrers+1 || got["big.example"] != 9 || got["h22.example"] != 2 {
		t.Fatalf("top = %v", got)
	}
	// 24 hosts: big, h22 and 18 of the 22 with one visit (ties by name: h00..h17); the other 4 are summed.
	if got["_other"] != 4 || got["h17.example"] != 1 || got["h18.example"] != 0 {
		t.Errorf("_other = %d, h17 = %d, h18 = %d; want 4, 1, 0", got["_other"], got["h17.example"], got["h18.example"])
	}
}

// The overflow key cannot be a real host: a host literally named "other" keeps its own row beside it.
func TestOverflowKeyDoesNotCollideWithARealHostNamedOther(t *testing.T) {
	bs := tempStore(t)
	lines := make([]string, 0, topReferrers+2)
	lines = append(lines, visit("2026-12-15", "10.0.0.1", "Firefox", "/en/", "https://other/page"))
	for i := range topReferrers + 1 { // 21 hosts with one visit each, so the top 20 cut falls inside them
		ref := fmt.Sprintf("https://z%02d.example/", i)
		lines = append(lines, visit("2026-12-15", "10.0.0.1", "Firefox", "/en/", ref))
	}
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields, lines...)
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil {
		t.Fatal(err)
	}
	m := got.Metrics()
	// "other" sorts before every "z" host, so it is kept by name; the last z host is summed into the overflow.
	if m["site:ref:other"] != 1 || m["site:ref:_other"] != 2 {
		t.Errorf("site:ref:other = %d, site:ref:_other = %d; want 1, 2", m["site:ref:other"], m["site:ref:_other"])
	}
	if ReferrerHost("https://_other/", "x") != "" {
		t.Error("a host with an underscore became a referrer")
	}
}

// A file bigger than the decompressed cap counts as a bad file and is read no further.
func TestFileOverTheCapIsBadAndStopsBeingRead(t *testing.T) {
	old := maxFileBytes
	maxFileBytes = 400
	t.Cleanup(func() { maxFileBytes = old })
	bs := tempStore(t)
	small := visit("2026-12-15", "10.0.0.1", "Firefox", "/en/", "-")
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = small
	}
	putLog(t, bs, "E1/2026/12/15/big.gz", stdFields, lines...)
	putLog(t, bs, "E1/2026/12/15/ok.gz", "date c-ip cs-method cs-uri-stem sc-status",
		"2026-12-15\t10.0.0.2\tGET\t/en/\t200")
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil {
		t.Fatal(err)
	}
	if got.BadFiles != 1 || got.Files != 2 || got.Lines >= len(lines) {
		t.Errorf("bad/files/lines = %d/%d/%d; want 1 bad of 2 files and the big file read only in part",
			got.BadFiles, got.Files, got.Lines)
	}
	if got.Visits < 1 {
		t.Error("the file under the cap was not read")
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), "TRUNCATE metrics_daily"); err != nil {
		t.Fatal(err)
	}

	return pool
}

func storedMetrics(t *testing.T, pool *pgxpool.Pool, day time.Time) map[string]int64 {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT metric, value::bigint FROM metrics_daily WHERE date = $1", day)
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

// Scenario 5: summarising a day again replaces its rows; other metrics are not touched.
func TestRerunReplacesNeverDoubles(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if _, err := pool.Exec(
		ctx,
		"INSERT INTO metrics_daily VALUES ($1, 'mcp_calls', 7), ($1, 'site:ref:old.example', 5)",
		fixtureDay,
	); err != nil {
		t.Fatal(err)
	}
	bs := fixtureStore(t)
	var first map[string]int64
	for i := range 2 {
		if _, err := SummariseAndWrite(ctx, bs, testCfg, pool, fixtureDay, fixtureNow); err != nil {
			t.Fatal(err)
		}
		got := storedMetrics(t, pool, fixtureDay)
		if i == 0 {
			first = got
			continue
		}
		if !maps.Equal(got, first) {
			t.Errorf("second run stored %v, first stored %v", got, first)
		}
	}
	if first["site:visits"] != 4 || first["site:uniques"] != 2 || first["mcp_calls"] != 7 {
		t.Errorf("stored = %v; want visits 4, uniques 2, mcp_calls untouched", first)
	}
	if _, stale := first["site:ref:old.example"]; stale {
		t.Error("a site:* row of an earlier run survived the re-run")
	}
}

// putOneVisitDay stores a log with a single visit for the fixture day, a smaller day than the fixture's four visits.
func putOneVisitDay(t *testing.T) blobstore.BlobStore {
	t.Helper()
	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields, visit("2026-12-15", "203.0.113.7", "Firefox", "/en/", "-"))

	return bs
}

// A closed day (its raw logs may be partly expired) never has its stored totals replaced by a smaller re-run. The
// positive control: the same re-run while the day is still D-1 replaces.
func TestClosedDayWithTotalsIsNeverReplaced(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	if _, err := SummariseAndWrite(ctx, fixtureStore(t), testCfg, pool, fixtureDay, fixtureNow); err != nil {
		t.Fatal(err)
	}
	full := storedMetrics(t, pool, fixtureDay)
	if full["site:visits"] != 4 {
		t.Fatalf("setup: stored %v; want 4 visits", full)
	}
	// Expiry 3 days: the day ends 12-16 00:00, so it is closed from 12-19 00:00.
	closedAt := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	for _, now := range []time.Time{closedAt, closedAt.AddDate(0, 0, 30)} {
		_, err := SummariseAndWrite(ctx, putOneVisitDay(t), testCfg, pool, fixtureDay, now)
		if !errors.Is(err, ErrDayClosed) || !strings.Contains(err.Error(), "2026-12-15") {
			t.Fatalf("now %s: err = %v; want ErrDayClosed naming 2026-12-15", now, err)
		}
		if got := storedMetrics(t, pool, fixtureDay); !maps.Equal(got, full) {
			t.Fatalf("now %s: stored %v after the refusal; want %v untouched", now, got, full)
		}
	}
	// Positive control: one second before it closes, the smaller re-run replaces.
	open := closedAt.Add(-time.Second)
	if _, err := SummariseAndWrite(ctx, putOneVisitDay(t), testCfg, pool, fixtureDay, open); err != nil {
		t.Fatal(err)
	}
	if got := storedMetrics(t, pool, fixtureDay); got["site:visits"] != 1 {
		t.Errorf("an open day's re-run stored %v; want 1 visit", got)
	}
}

// The expiry is the configured one, and a closed day with no totals yet may still be written.
func TestClosedDayWithoutTotalsIsWritten(t *testing.T) {
	pool := testPool(t)
	cfg := testCfg
	cfg.ExpiryDays = 7
	ctx := context.Background()
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC) // 9 days after the day's end: closed under 7
	if _, err := SummariseAndWrite(ctx, fixtureStore(t), cfg, pool, fixtureDay, now); err != nil {
		t.Fatalf("a closed day without totals was refused: %v", err)
	}
	if got := storedMetrics(t, pool, fixtureDay); got["site:visits"] != 4 {
		t.Errorf("stored %v; want 4 visits", got)
	}
	// Under the configured 7 days, the day is still open at 12-22 (6 days after its end): a re-run replaces.
	stillOpen := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	if _, err := SummariseAndWrite(ctx, putOneVisitDay(t), cfg, pool, fixtureDay, stillOpen); err != nil {
		t.Fatalf("the configured expiry was not used: %v", err)
	}
}

func TestDayWithoutFilesWritesNothing(t *testing.T) {
	pool := testPool(t)
	got, err := Run(context.Background(), tempStore(t), testCfg, pool, fixtureDay.AddDate(0, 0, 1))
	if err != nil {
		t.Fatalf("an empty day is not an error: %v", err)
	}
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM metrics_daily").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d, err %v; want none", n, err)
	}
	for _, d := range got {
		if d.Files != 0 {
			t.Errorf("totals %+v for a day with no files", d)
		}
	}
}

func TestRunSummarisesYesterdayAndTheDayBefore(t *testing.T) {
	pool := testPool(t)
	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/14/a.gz", stdFields, visit("2026-12-14", "203.0.113.7", "Firefox", "/en/", "-"))
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields, visit("2026-12-15", "203.0.113.7", "Firefox", "/en/", "-"))
	putLog(t, bs, "E1/2026/12/16/a.gz", stdFields, visit("2026-12-16", "203.0.113.7", "Firefox", "/en/", "-"))
	if _, err := Run(
		context.Background(),
		bs,
		testCfg,
		pool,
		time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC),
	); err != nil {
		t.Fatal(err)
	}
	for _, d := range []int{14, 15} {
		day := time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC)
		if m := storedMetrics(t, pool, day); m["site:visits"] != 1 {
			t.Errorf("12-%d stored %v; want one visit", d, m)
		}
	}
	if m := storedMetrics(t, pool, time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)); len(m) != 0 {
		t.Errorf("today was summarised: %v", m)
	}
}

func (failingList) List(context.Context, string) ([]string, error) {
	return nil, errors.New("listing refused")
}

// The snapshot is taken once per run for the previous UTC day (D-1, the day that just ended), never for today.
func TestRunSnapshotsThePreviousUTCDay(t *testing.T) {
	var days []time.Time
	cfg := testCfg
	cfg.Snapshot = func(_ context.Context, day time.Time) error {
		days = append(days, day)

		return nil
	}

	if _, err := Run(
		context.Background(),
		tempStore(t),
		cfg,
		testPool(t),
		time.Date(2026, 12, 16, 3, 30, 0, 0, time.UTC),
	); err != nil {
		t.Fatal(err)
	}

	if len(days) != 1 || !days[0].Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("snapshot days = %v, want one call for 2026-12-15 (not today, 2026-12-16)", days)
	}
}

// A failed snapshot is logged with its day and never changes the run's result; a failed summary does not stop it.
func TestRunSnapshotFailureIsLoggedAndHarmless(t *testing.T) {
	pool := testPool(t)
	now := time.Date(2026, 12, 16, 3, 30, 0, 0, time.UTC)

	var logged bytes.Buffer
	cfg := testCfg
	cfg.Log = slog.New(slog.NewTextHandler(&logged, nil))
	cfg.Snapshot = func(context.Context, time.Time) error { return errors.New("snapshot store down") }

	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields, visit("2026-12-15", "203.0.113.7", "Firefox", "/en/", "-"))

	got, err := Run(context.Background(), bs, cfg, pool, now)
	if err != nil {
		t.Fatalf("Run = %v; a failed snapshot must not fail the site summary", err)
	}

	if len(got) != 2 || got[0].Visits != 1 || storedMetrics(t, pool, fixtureDay)["site:visits"] != 1 {
		t.Errorf("site totals = %+v, stored %v; want the day written despite the snapshot error", got,
			storedMetrics(t, pool, fixtureDay))
	}

	if out := logged.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "snapshot store down") ||
		!strings.Contains(out, "2026-12-15") {
		t.Errorf("log = %q, want an error naming the day and the cause", out)
	}

	// The snapshot is independent of the log reads: it still runs when the summaries themselves fail.
	ran := false
	cfg.Snapshot = func(context.Context, time.Time) error { ran = true; return nil }

	if _, err = Run(context.Background(), failingList{tempStore(t)}, cfg, pool, now); err == nil || !ran {
		t.Errorf(
			"Run with failing summaries = %v, snapshot ran %v; want the summary error and the snapshot taken",
			err,
			ran,
		)
	}
}

// The site summary replaces only its own site:* rows of a day: a snapshot row of the same day survives a re-run.
func TestSummaryLeavesSnapshotKeysAlone(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(
		ctx,
		"INSERT INTO metrics_daily VALUES ($1, 'ops:waitlist', 7), ($1, 'ops:unknown_term_pct', 12.5)",
		fixtureDay,
	); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if _, err := SummariseAndWrite(ctx, fixtureStore(t), testCfg, pool, fixtureDay, fixtureNow); err != nil {
			t.Fatal(err)
		}
	}

	got := storedMetrics(t, pool, fixtureDay)
	if got["ops:waitlist"] != 7 || got["site:visits"] != 4 {
		t.Errorf("stored = %v, want ops:waitlist untouched and the site totals written", got)
	}

	var pct float64
	if err := pool.QueryRow(ctx, "SELECT value::float8 FROM metrics_daily WHERE metric = 'ops:unknown_term_pct'").
		Scan(&pct); err != nil ||
		pct != 12.5 {
		t.Errorf("ops:unknown_term_pct = %v (%v), want 12.5 untouched", pct, err)
	}
}

// scanEverything returns the text of every column of every table of the database, each cast to text: what a search
// for a stored identifier would see.
func scanEverything(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	cols, err := pool.Query(ctx, `SELECT c.table_name, c.column_name
		FROM information_schema.columns c JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	type col struct{ table, column string }
	var all []col
	for cols.Next() {
		var c col
		if err := cols.Scan(&c.table, &c.column); err != nil {
			t.Fatal(err)
		}
		all = append(all, c)
	}
	cols.Close()
	if len(all) < 20 {
		t.Fatalf("the scan found %d columns; the schema is not migrated", len(all))
	}
	var sb strings.Builder
	for _, c := range all {
		q := fmt.Sprintf(`SELECT %q::text FROM %q WHERE %q IS NOT NULL`, c.column, c.table, c.column)
		rows, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("scan %s.%s: %v", c.table, c.column, err)
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			sb.WriteString(v)
			sb.WriteByte('\n')
		}
		rows.Close()
	}

	return sb.String()
}

// T014: after summarising the fixture day, no stored table holds an address, a user agent, a referrer path or query,
// a 64-hex hash or the salt. The positive control proves the scan can see them.
func TestNothingIdentifyingIsStored(t *testing.T) {
	pool := testPool(t)
	rec := &drawRecorder{}
	old := randSource
	randSource = rec
	t.Cleanup(func() { randSource = old })

	raw := rawFixture(t)
	for _, id := range identifiers {
		if !strings.Contains(raw, id) {
			t.Fatalf("positive control: the raw fixture does not contain %q", id)
		}
	}
	ctx := context.Background()
	if _, err := SummariseAndWrite(ctx, fixtureStore(t), testCfg, pool, fixtureDay, fixtureNow); err != nil {
		t.Fatal(err)
	}
	stored := scanEverything(t, pool)
	if !strings.Contains(stored, "site:visits") {
		t.Fatal("positive control: the scan does not see the stored summary")
	}
	for _, id := range identifiers {
		if strings.Contains(stored, id) {
			t.Errorf("the database holds %q", id)
		}
	}
	if m := hex64.FindString(stored); m != "" {
		t.Errorf("the database holds a 64-hex string: %q", m)
	}
	if len(rec.draws) != 1 {
		t.Fatalf("salt draws = %d, want 1", len(rec.draws))
	}
	salt := rec.draws[0]
	for _, enc := range []string{hex.EncodeToString(salt), base64.StdEncoding.EncodeToString(salt), string(salt)} {
		if strings.Contains(stored, enc) {
			t.Errorf("the database holds the salt (%d-char form)", len(enc))
		}
	}
}

func rawFixture(t *testing.T) string {
	t.Helper()
	rc, err := fixtureStore(t).Get(context.Background(), "E7EXAMPLE/2026/12/15/fixture.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	zr, err := gzip.NewReader(rc)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// A referrer or country that could carry an identifier is reduced before it becomes a metric key.
func TestMetricKeysAreBounded(t *testing.T) {
	bs := tempStore(t)
	putLog(t, bs, "E1/2026/12/15/a.gz", stdFields,
		strings.Join([]string{"2026-12-15", "10:00:00", "203.0.113.7", "GET", "/en/", "200",
			"https://203.0.113.7/x?ua=Firefox", "Firefox", "203.0.113.7", "text/html"}, "\t"))
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	if err != nil {
		t.Fatal(err)
	}
	for k := range got.Metrics() {
		if strings.Contains(k, "203") || strings.Contains(k, "Firefox") {
			t.Errorf("metric key %q carries request data", k)
		}
	}
}

// NFR-004: one million generated lines finish well under a minute. Run on demand:
// SITESTATS_BENCH=1 go test ./internal/sitestats -run TestMillionLines -v
func TestMillionLines(t *testing.T) {
	if os.Getenv("SITESTATS_BENCH") == "" {
		t.Skip("NFR-004 timing runs on demand (SITESTATS_BENCH=1); it takes about 17 s under -race")
	}
	const lines = 1_000_000
	var b strings.Builder
	for i := range lines {
		ip := fmt.Sprintf("10.%d.%d.%d", i%251, (i/251)%251, i%7)
		path := []string{"/en/", "/es/countries", "/_next/a.js", "/pt/faq", "/en/jobs"}[i%5]
		ref := []string{"-", "https://www.google.com/search?q=a", fmt.Sprintf("https://site%d.example/p", i%40)}[i%3]
		b.WriteString(visit("2026-12-15", ip, fmt.Sprintf("UA/%d", i%500), path, ref))
		b.WriteByte('\n')
	}
	bs := tempStore(t)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = io.WriteString(zw, "#Fields: "+stdFields+"\n"+b.String())
	_ = zw.Close()
	if err := bs.Put(context.Background(), "E1/2026/12/15/big.gz", &buf); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got, err := Summarise(context.Background(), bs, testCfg, fixtureDay)
	took := time.Since(start)
	t.Logf("NFR-004: %d lines, %d visits, %d uniques in %s", got.Lines, got.Visits, got.Uniques, took)
	if err != nil || got.Lines != lines || took > 60*time.Second {
		t.Fatalf("lines = %d, err %v, took %s; want %d lines under 60s", got.Lines, err, took, lines)
	}
}
