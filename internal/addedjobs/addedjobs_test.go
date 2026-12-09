package addedjobs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const testProfile = `{"schema":"profile.v1","role_families":["engineering"],` +
	`"target_titles":["Backend Engineer"],"seniority":"senior",` +
	`"skills":[{"name":"Go"},{"name":"Postgres"}],` +
	`"location":{"country":"CL"},"work_modes":["remote"]}`

var migrateOnce sync.Once

type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	svc      *Service
	jobs     *jobs.Service
	profiles *profile.Service
	user     uuid.UUID
}

// testPool resets TEST_DATABASE_URL to the migrated schema once per test binary, then empties the tables these tests
// use. Skips when the variable is unset. (Same pattern as the other packages' tests.)
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users CASCADE"); err != nil {
		t.Fatal(err)
	}

	return pool
}

// newEnv builds the service over the real database, the real parsing rules (the active settings set is the sample
// data, as in a deployment) and the given limits. The user has a profile.
func newEnv(t *testing.T, perDay, total int) *env {
	t.Helper()

	e := newEnvNoProfile(t, perDay, total)
	if _, err := e.profiles.SetProfile(context.Background(), e.user, json.RawMessage(testProfile)); err != nil {
		t.Fatalf("SetProfile: %v", err)
	}

	return e
}

func newEnvNoProfile(t *testing.T, perDay, total int) *env {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	pool := testPool(t)

	if _, err = settings.NewStore(pool, v).Activate(
		context.Background(), os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatalf("activating the sample settings: %v", err)
	}

	e := &env{t: t, pool: pool, user: uuid.New()}
	e.profiles = profile.NewService(pool, v, 30*24*time.Hour, 24*time.Hour)
	e.jobs = jobs.NewService(store.New(pool), e.profiles, jobs.FixedScoring(ranker))
	e.svc = New(pool, e.jobs, limits.NewPolicy(perDay, total), SettingsParsing(pool, v), v)

	e.exec("INSERT INTO users (id, email) VALUES ($1, $2)", e.user, "owner@example.test")

	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()

	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(user uuid.UUID) int {
	e.t.Helper()

	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM added_jobs WHERE user_id = $1", user).
		Scan(&n); err != nil {
		e.t.Fatal(err)
	}

	return n
}

func goodInput() Input {
	return Input{
		URL: "https://careers.example.com/jobs/42", Company: "Elsewhere Inc", Title: "Senior Backend Engineer",
		Location: "Remote - Chile", Salary: "USD 5000 - 6000 per month", Notes: "Go and Postgres. Fully remote.",
	}
}

func (e *env) add(admin bool) (jobs.Item, error) {
	return e.svc.Add(context.Background(), e.user, admin, goodInput())
}

// FR-003, FR-009: the job is stored, parsed from the user's fields, and comes back ranked with a complete user_added
// source. NFR-001: the p95 of 20 sequential adds is logged and held under 500 ms.
func TestAdd_StoresParsesAndRanks(t *testing.T) {
	e := newEnv(t, 1000, 1000)

	item, err := e.add(false)
	if err != nil {
		t.Fatalf("Add = %v", err)
	}

	var src map[string]string
	if json.Unmarshal(item.Source, &src) != nil || src["type"] != "user_added" ||
		src["name"] != "careers.example.com" || src["attribution"] != "Added by you" ||
		src["url"] != goodInput().URL || src["retrieved_at"] == "" {
		t.Errorf("source = %s, want a complete user_added source", item.Source)
	}

	if item.Title != "Senior Backend Engineer" || item.Company != "Elsewhere Inc" ||
		item.Location != "Remote - Chile" ||
		item.Features.WorkMode.Value != "remote" ||
		item.Analysis.Score == 0 {
		t.Errorf("item = %+v, want the typed fields, remote work mode read from them and a score", item)
	}

	if e.count(e.user) != 1 {
		t.Errorf("added_jobs has %d rows for the user, want 1", e.count(e.user))
	}

	// The stored row equals what the list returns for the owner: same item, same source.
	page, err := e.jobs.List(context.Background(), e.user, jobs.Query{})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != item.ID {
		t.Fatalf("List = %+v, %v; want the added job", page, err)
	}

	times := make([]time.Duration, 0, 20)

	for range 20 {
		start := time.Now()
		if _, err := e.add(false); err != nil {
			t.Fatalf("Add = %v", err)
		}

		times = append(times, time.Since(start))
	}

	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	p95 := times[18] // 19th of 20
	t.Logf("NFR-001: p95 of 20 sequential adds = %v (max %v)", p95, times[19])

	if p95 > 500*time.Millisecond {
		t.Errorf("p95 = %v, want at most 500ms", p95)
	}
}

// FR-004: every refusal is an InvalidError naming the field, and nothing is stored.
func TestAdd_RefusesInvalidInputAndStoresNothing(t *testing.T) {
	e := newEnv(t, 10, 200)

	for name, tc := range map[string]struct {
		mutate      func(*Input)
		field, code string
	}{
		"http link":  {func(in *Input) { in.URL = "http://careers.example.com/1" }, "url", CodeInvalidURL},
		"local link": {func(in *Input) { in.URL = "https://localhost/1" }, "url", CodeInvalidURL},
		"empty link": {func(in *Input) { in.URL = "" }, "url", CodeRequired},
		"long link": {
			func(in *Input) { in.URL = "https://example.com/" + strings.Repeat("a", 2000) }, "url", CodeTooLong,
		},
		"no company":    {func(in *Input) { in.Company = " " }, "company", CodeRequired},
		"no title":      {func(in *Input) { in.Title = "" }, "title", CodeRequired},
		"long title":    {func(in *Input) { in.Title = strings.Repeat("t", 201) }, "title", CodeTooLong},
		"long location": {func(in *Input) { in.Location = strings.Repeat("l", 201) }, "location", CodeTooLong},
		"long salary":   {func(in *Input) { in.Salary = strings.Repeat("s", 201) }, "salary", CodeTooLong},
		"long notes":    {func(in *Input) { in.Notes = strings.Repeat("n", 2001) }, "notes", CodeTooLong},
	} {
		t.Run(name, func(t *testing.T) {
			in := goodInput()
			tc.mutate(&in)

			_, err := e.svc.Add(context.Background(), e.user, false, in)

			var invalid *InvalidError
			if !errors.As(err, &invalid) || invalid.Field != tc.field || invalid.Code != tc.code {
				t.Fatalf("Add = %v, want InvalidError{%s, %s}", err, tc.field, tc.code)
			}
		})
	}

	if n := e.count(e.user); n != 0 {
		t.Errorf("%d rows stored after refusals, want 0", n)
	}

	if _, addErr := e.add(false); addErr != nil { // the paired acceptance on the same fixture
		t.Errorf("the valid input = %v, want it accepted", addErr)
	}
}

// SC-004: the 10th add of the day passes and the 11th is refused with the next UTC midnight; nothing is stored.
func TestAdd_DailyLimit(t *testing.T) {
	e := newEnv(t, 10, 200)
	e.svc.now = func() time.Time { return time.Date(2026, 12, 9, 23, 59, 0, 0, time.UTC) }

	for i := 1; i <= 10; i++ {
		if _, err := e.add(false); err != nil {
			t.Fatalf("add %d = %v, want it accepted", i, err)
		}
	}

	_, err := e.add(false)

	var limit *LimitError
	if !errors.As(err, &limit) || limit.Limit != LimitDaily || limit.ResetsAt == nil ||
		!limit.ResetsAt.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("add 11 = %v (%+v), want the daily limit resetting at the next UTC midnight", err, limit)
	}

	if n := e.count(e.user); n != 10 {
		t.Errorf("%d rows stored, want 10", n)
	}

	// A new UTC day starts the count again.
	e.svc.now = func() time.Time { return time.Date(2026, 12, 10, 0, 0, 1, 0, time.UTC) }

	if _, nextErr := e.add(false); nextErr != nil {
		t.Errorf("first add of the next UTC day = %v, want it accepted", nextErr)
	}

	u, err := e.svc.Usage(context.Background(), e.user, false)
	if err != nil || u.Today != 1 || u.Total != 11 || u.DailyLimit == nil || *u.DailyLimit != 10 ||
		u.TotalLimit == nil || *u.TotalLimit != 200 {
		t.Errorf("Usage = %+v, %v; want 1 today, 11 in total, limits 10 and 200", u, err)
	}
}

// SC-004: the 200th add passes and the 201st is refused with the total limit (no reset time).
func TestAdd_TotalLimit(t *testing.T) {
	e := newEnv(t, 10, 200)

	e.exec(`INSERT INTO added_jobs (id, user_id, url, created_at)
		SELECT gen_random_uuid(), $1, 'https://old.example.com/' || n, now() - interval '3 days'
		FROM generate_series(1, 199) AS n`, e.user)

	if _, err := e.add(false); err != nil {
		t.Fatalf("the 200th add = %v, want it accepted", err)
	}

	_, err := e.add(false)

	var limit *LimitError
	if !errors.As(err, &limit) || limit.Limit != LimitTotal || limit.ResetsAt != nil {
		t.Fatalf("the 201st add = %v (%+v), want the total limit with no reset time", err, limit)
	}

	if n := e.count(e.user); n != 200 {
		t.Errorf("%d rows stored, want 200", n)
	}
}

// FR-007: an admin is not limited, and Usage shows no limits for them; the same adds are refused for a user.
func TestAdd_AdminIsNotLimited(t *testing.T) {
	e := newEnv(t, 1, 2)

	times := make([]time.Duration, 0, 20)

	for i := range 20 {
		start := time.Now()
		if _, err := e.add(true); err != nil {
			t.Fatalf("admin add %d = %v, want no limit", i+1, err)
		}

		times = append(times, time.Since(start))
	}

	u, err := e.svc.Usage(context.Background(), e.user, true)
	if err != nil || u.Today != 20 || u.DailyLimit != nil || u.TotalLimit != nil {
		t.Errorf("admin Usage = %+v, %v; want 20 today and nil limits", u, err)
	}

	var limit *LimitError
	if _, err := e.add(false); !errors.As(err, &limit) {
		t.Errorf("the same user without admin = %v, want a limit error", err)
	}

	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	t.Logf("NFR-001: p95 of 20 sequential adds = %v", times[18])
}

// R5: adds at 9 of 10 racing for the last place: exactly one wins. The test holds the user's row lock itself, so
// every add is queued behind it (an add that does not take the same lock would finish at once and fail the test),
// then releases it and checks that the queued adds are decided one by one.
func TestAdd_ConcurrentAddsCannotPassTheLimit(t *testing.T) {
	e := newEnv(t, 10, 200)

	for i := 1; i <= 9; i++ {
		if _, err := e.add(false); err != nil {
			t.Fatal(err)
		}
	}

	ctx := context.Background()

	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = holder.Rollback(ctx) }()

	if _, err = holder.Exec(ctx, "SELECT 1 FROM users WHERE id = $1 FOR UPDATE", e.user); err != nil {
		t.Fatal(err)
	}

	const racers = 4

	errs := make(chan error, racers)

	for range racers {
		go func() {
			_, addErr := e.add(false)
			errs <- addErr
		}()
	}

	select {
	case first := <-errs:
		t.Fatalf("an add finished (%v) while another transaction held the user's row: adds must queue on it", first)
	case <-time.After(500 * time.Millisecond):
	}

	if err = holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	ok, refused := 0, 0

	for range racers {
		var limit *LimitError

		switch got := <-errs; {
		case got == nil:
			ok++
		case errors.As(got, &limit) && limit.Limit == LimitDaily:
			refused++
		default:
			t.Errorf("unexpected error: %v", got)
		}
	}

	if ok != 1 || refused != racers-1 || e.count(e.user) != 10 {
		t.Fatalf(
			"%d accepted, %d refused, %d stored; want exactly 1 accepted and 10 stored",
			ok,
			refused,
			e.count(e.user),
		)
	}
}

// A user with no profile can still add (spec edge case): the job is stored and comes back with its complete source
// and no score; it ranks once they have a profile.
func TestAdd_WithoutAProfile(t *testing.T) {
	e := newEnvNoProfile(t, 10, 200)

	item, err := e.add(false)
	if err != nil {
		t.Fatalf("Add without a profile = %v, want success", err)
	}

	var src map[string]string
	if json.Unmarshal(item.Source, &src) != nil || src["type"] != "user_added" || src["name"] == "" ||
		src["attribution"] != "Added by you" || src["url"] == "" || src["retrieved_at"] == "" {
		t.Errorf("source = %s, want a complete source", item.Source)
	}

	if item.Analysis.Score != 0 || item.Title == "" || item.Company == "" {
		t.Errorf("item = %+v, want the stored fields and no score", item)
	}

	if _, err := e.jobs.List(context.Background(), e.user, jobs.Query{}); !errors.Is(err, jobs.ErrProfileRequired) {
		t.Errorf("List without a profile = %v, want ErrProfileRequired (same as Today)", err)
	}

	if _, err := e.profiles.SetProfile(context.Background(), e.user, json.RawMessage(testProfile)); err != nil {
		t.Fatal(err)
	}

	if page, err := e.jobs.List(
		context.Background(),
		e.user,
		jobs.Query{},
	); err != nil || len(page.Items) != 1 ||
		page.Items[0].ID != item.ID {
		t.Errorf("List with a profile = %+v, %v; want the added job", page, err)
	}
}
