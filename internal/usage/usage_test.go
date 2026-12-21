package usage_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

const (
	adminEmail   = "boss-admin@example.test"
	testerEmail  = "qa-tester@example.test"
	adminEmail2  = "boss2-admin@example.test"
	testerEmail2 = "qa2-tester@example.test"
)

// now is a Wednesday: the 7-day range is Dec 10-16, the one before it Dec 3-9.
var now = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// The finish times of the overview fixture's sources. (Its waitlist is 99, a number nothing may use: the tab counts the
// waitlist itself, without the excluded accounts.)
var (
	sourceEarly = time.Date(2026, 12, 16, 3, 10, 0, 0, time.UTC)
	sourceLate  = time.Date(2026, 12, 16, 3, 40, 0, 0, time.UTC)
)

// rig is the usage service over the lane database with an empty schema state.
type rig struct {
	pool *pgxpool.Pool
	q    *store.Queries
	svc  *usage.Service
	log  *recordingStore
}

// recordingStore wraps the real store and remembers every method called, in order.
type recordingStore struct {
	*store.Queries
	calls    []string
	auditErr error
}

// overview is the admin overview's own figures, fixed.
type overview struct{ calls *[]string }

func (r *recordingStore) CreateAdminAuditEntry(
	ctx context.Context, arg store.CreateAdminAuditEntryParams,
) (store.CreateAdminAuditEntryRow, error) {
	r.calls = append(r.calls, "audit")
	if r.auditErr != nil {
		return store.CreateAdminAuditEntryRow{}, r.auditErr
	}

	return r.Queries.CreateAdminAuditEntry(ctx, arg)
}

func (r *recordingStore) UsageDailyCounts(
	ctx context.Context, arg store.UsageDailyCountsParams,
) ([]store.UsageDailyCountsRow, error) {
	r.calls = append(r.calls, "read")

	return r.Queries.UsageDailyCounts(ctx, arg)
}

func (r *recordingStore) UsageFunnel(
	ctx context.Context, arg store.UsageFunnelParams,
) ([]store.UsageFunnelRow, error) {
	r.calls = append(r.calls, "read")

	return r.Queries.UsageFunnel(ctx, arg)
}

func (o overview) Snapshot(context.Context) (metrics.Overview, error) {
	*o.calls = append(*o.calls, "read")
	cap50 := 50

	return metrics.Overview{
		Sources: []metrics.Source{
			{Name: "greenhouse", Status: "ok", Jobs: 120, FinishedAt: &sourceEarly},
			{Name: "lever", Status: "failed", Jobs: 7, FinishedAt: &sourceLate},
			{Name: "ashby", Status: "interrupted"},
		},
		AWSMonthUSD: nil, CeilingUSD: 10, AISpentUSD: 1.5, AIBudgetUSD: 3, ParseUnknownPct: 12.5,
		UsersActive: 4, UserCap: &cap50, UsersWaitlist: 99, SignupBurstThreshold: 25, ReportsOpen: 3,
	}, nil
}

// newRig builds the service with the small-group threshold k; configure may change the rest of its configuration.
func newRig(t *testing.T, minGroup int, configure ...func(*usage.Config)) *rig {
	t.Helper()

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(ctx, "TRUNCATE users, jobs, metrics_daily CASCADE"); err != nil {
		t.Fatal(err)
	}

	rec := &recordingStore{Queries: store.New(pool)}
	cfg := usage.Config{
		Store: rec, Overview: overview{calls: &rec.calls},
		Excluded: func(context.Context) ([]string, error) {
			return []string{adminEmail, testerEmail, adminEmail2, testerEmail2}, nil
		},
		MinGroup: func(context.Context) int { return minGroup },
		Now:      func() time.Time { return now },
	}

	for _, c := range configure {
		c(&cfg)
	}

	svc, err := usage.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return &rig{pool: pool, q: rec.Queries, svc: svc, log: rec}
}

func (r *rig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

// user inserts an account and returns its id.
func (r *rig) user(t *testing.T, email, created string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	r.exec(t, "INSERT INTO users (id, email, created_at) VALUES ($1, $2, $3::timestamptz)", id, email, created)

	return id
}

func (r *rig) activeDay(t *testing.T, u uuid.UUID, day string, channels ...string) {
	t.Helper()
	r.exec(t, "INSERT INTO user_active_days (user_id, day) VALUES ($1, $2::date) ON CONFLICT DO NOTHING", u, day)

	for _, ch := range channels {
		r.exec(t, "INSERT INTO user_channel_days (user_id, day, channel) VALUES ($1, $2::date, $3)", u, day, ch)
	}
}

func (r *rig) counter(t *testing.T, day, metric string, value float64) {
	t.Helper()
	r.exec(t, "INSERT INTO metrics_daily (date, metric, value) VALUES ($1::date, $2, $3)", day, metric, value)
}

func (r *rig) ranking(t *testing.T, u uuid.UUID, day string, vote *string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	r.exec(t, `INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, vote, created_at)
		VALUES ($1, $2, date_trunc('month', $3::date), '{}', '{}', 'm', $4, $3::timestamptz)`, id, u, day, vote)

	return id
}

func (r *rig) job(t *testing.T, source, seen string, closed *string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	status := "open"

	if closed != nil {
		status = "closed"
	}

	r.exec(t, `INSERT INTO jobs (id, source, url, status, first_seen_at, closed_at)
		VALUES ($1, $2, $3, $4, $5::timestamptz, $6::timestamptz)`, id, source, "https://example.test/"+id.String(),
		status, seen, closed)

	return id
}

func str(s string) *string { return &s }

func val(t *testing.T, s usage.Series, i int) float64 {
	t.Helper()

	if s.Points[i].Value == nil {
		t.Fatalf("point %d (%s) is null", i, s.Points[i].Date)
	}

	return *s.Points[i].Value
}

func want(t *testing.T, name string, got *float64, w float64) {
	t.Helper()

	if got == nil || *got != w {
		t.Errorf("%s = %v, want %v", name, deref(got), w)
	}
}

func wantNil(t *testing.T, name string, got *float64) {
	t.Helper()

	if got != nil {
		t.Errorf("%s = %v, want null", name, *got)
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}

	return *p
}

// seedOperations is the 14-day fixture of SC-001: the range is Dec 10-16 and the previous range Dec 3-9. Every kind of
// account-based activity is also done by the admin and the test account, which must change nothing.
func seedOperations(t *testing.T, r *rig) {
	t.Helper()

	a := r.user(t, "a@example.test", "2026-12-01T09:00:00Z")
	b := r.user(t, "b@example.test", "2026-12-02T09:00:00Z")
	adm := r.user(t, adminEmail, "2026-12-16T08:00:00Z")
	qa := r.user(t, testerEmail, "2026-12-16T08:30:00Z")
	r.user(t, "c@example.test", "2026-12-16T07:00:00Z") // signs up today

	for _, d := range []string{"2026-12-10", "2026-12-11", "2026-12-16"} {
		r.activeDay(t, a, d)
	}

	r.activeDay(t, b, "2026-12-11")
	r.activeDay(t, a, "2026-12-04")

	for _, u := range []uuid.UUID{adm, qa} {
		r.activeDay(t, u, "2026-12-10")
		r.activeDay(t, u, "2026-12-11")
	}

	first := r.ranking(t, a, "2026-12-11", str("ai"))
	r.ranking(t, a, "2026-12-11", str("same"))
	r.ranking(t, a, "2026-12-12", str("algo"))
	r.ranking(t, b, "2026-12-16", nil)
	r.ranking(t, a, "2026-12-05", str("ai"))

	for _, u := range []uuid.UUID{adm, qa} {
		own := r.ranking(t, u, "2026-12-11", str("ai"))
		r.ranking(t, u, "2026-12-11", str("algo"))
		r.exec(t, "INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, created_at) VALUES ($1, $2, $3, 1, "+
			"'2026-12-11T10:00:00Z')", uuid.New(), u, own)
	}

	r.exec(t, "INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, created_at) VALUES ($1, $2, $3, 5, "+
		"'2026-12-11T10:00:00Z')", uuid.New(), a, first)

	j1 := r.job(t, "greenhouse", "2026-12-01T00:00:00Z", nil)
	r.job(t, "lever", "2026-12-05T00:00:00Z", str("2026-12-12T10:00:00Z")) // open Dec 5-11
	r.job(t, "lever", "2026-12-11T00:00:00Z", nil)
	r.job(t, "greenhouse", "2026-12-02T00:00:00Z", str("2026-12-08T10:00:00Z")) // open Dec 2-7

	for _, u := range []uuid.UUID{b, adm} {
		r.exec(t, "INSERT INTO job_reports (id, user_id, job_id, problem, created_at) VALUES ($1, $2, $3, 'closed', "+
			"'2026-12-12T10:00:00Z')", uuid.New(), u, j1)
	}

	r.counter(t, "2026-12-03", "req:api", 10)
	r.counter(t, "2026-12-10", "req:api", 100)
	r.counter(t, "2026-12-11", "req:api", 50)
	r.counter(t, "2026-12-11", "req:api:5xx", 5)
	r.counter(t, "2026-12-16", "site:uniques", 42)
}

// SC-001: every figure of the Operations tab at 7 days equals the value computed by hand from the seed, and every
// change equals (this - previous) / previous, null when the previous total is 0 or nothing was collected.
func TestOperations_SeededFixture(t *testing.T) {
	r := newRig(t, 1)
	seedOperations(t, r)

	got, err := r.svc.Operations(context.Background(), uuid.New(), 7)
	if err == nil {
		t.Fatal("an unknown admin id must not pass the audit foreign key")
	}

	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	if got, err = r.svc.Operations(context.Background(), admin, 7); err != nil {
		t.Fatalf("Operations: %v", err)
	}

	if len(got.AIRuns.Points) != 7 || got.AIRuns.Points[0].Date != "2026-12-10" ||
		got.AIRuns.Points[6].Date != "2026-12-16" {
		t.Fatalf("points = %+v, want the seven days Dec 10-16", got.AIRuns.Points)
	}

	// Active days: Dec 10 {a}, Dec 11 {a, b}, Dec 16 {a}; previous range {a on Dec 4}. The admin's and the tester's
	// days are left out. (The viewer's own sign-up is on Nov 1: before both ranges.)
	if got.Today.ActiveUsers != (usage.Cell{N: 1}) || got.Today.Signups != (usage.Cell{N: 1}) {
		t.Errorf("today active_users %+v signups %+v, want 1 and 1 (k is 1)", got.Today.ActiveUsers, got.Today.Signups)
	}

	if got.Today.UniqueVisitors == nil || *got.Today.UniqueVisitors != 42 {
		t.Errorf("today.unique_visitors = %v, want 42", got.Today.UniqueVisitors)
	}

	// AI runs: Dec 11 x2, Dec 12 x1, Dec 16 x1 = 4; previous Dec 5 x1 = 1; change 3.
	want(t, "ai_runs.total", got.AIRuns.Total, 4)
	want(t, "ai_runs.previous_total", got.AIRuns.PreviousTotal, 1)
	want(t, "ai_runs.change", got.AIRuns.Change, 3)

	if val(t, got.AIRuns, 1) != 2 || val(t, got.AIRuns, 2) != 1 || val(t, got.AIRuns, 0) != 0 {
		t.Errorf("ai_runs points = %+v", got.AIRuns.Points)
	}

	// Votes: ai 1 now / 1 before (change 0), algo 1 / 0 and same 1 / 0 (change null).
	want(t, "votes.ai.change", got.AIVotes.AI.Change, 0)
	wantNil(t, "votes.algo.change", got.AIVotes.Algo.Change)
	want(t, "votes.same.total", got.AIVotes.Same.Total, 1)

	want(t, "reviews.total", got.Reviews.Total, 1)
	want(t, "job_reports.total", got.JobReports.Total, 1) // b's; the admin's report is left out

	// Jobs open (level): Dec 10 {1,2}, Dec 11 {1,2,3}, Dec 12-16 {1,3}; last day 2, and 2 on Dec 9 (closed Dec 8 gone).
	if val(t, got.JobsOpen, 0) != 2 || val(t, got.JobsOpen, 1) != 3 || val(t, got.JobsOpen, 6) != 2 {
		t.Errorf("jobs_open points = %+v", got.JobsOpen.Points)
	}

	want(t, "jobs_open.total", got.JobsOpen.Total, 2)
	want(t, "jobs_open.previous_total", got.JobsOpen.PreviousTotal, 2)
	want(t, "jobs_open.change", got.JobsOpen.Change, 0)
	want(t, "jobs_closed.total", got.JobsClosed.Total, 1)
	want(t, "jobs_closed.previous_total", got.JobsClosed.PreviousTotal, 1)

	// Requests: counted from Dec 3: previous 10 (and zeros), now 150; 5xx 5 against 0 is no change (null, not 0).
	want(t, "requests.api.total", got.Requests.API.Total, 150)
	want(t, "requests.api.previous_total", got.Requests.API.PreviousTotal, 10)
	want(t, "requests.api.change", got.Requests.API.Change, 14)
	want(t, "requests.api_5xx.total", got.Requests.API5xx.Total, 5)
	wantNil(t, "requests.api_5xx.change (zero previous period)", got.Requests.API5xx.Change)

	// MCP requests were never counted: null, not 0.
	wantNil(t, "requests.mcp.total", got.Requests.MCP.Total)

	if got.Requests.MCP.Points[0].Value != nil {
		t.Errorf("a day before the counter existed is %v, want null", *got.Requests.MCP.Points[0].Value)
	}

	// No snapshot has been written yet: the unknown-term share is today's live point only.
	want(t, "unknown_term_pct.total", got.UnknownTermPct.Total, 12.5)

	if got.UnknownTermPct.Points[6].Value == nil || got.UnknownTermPct.Points[5].Value != nil {
		t.Errorf("unknown_term_pct points = %+v, want only today", got.UnknownTermPct.Points)
	}

	if got.SourcesLastRun.OK != 1 || got.SourcesLastRun.Failed != 2 ||
		!slices.Equal(got.SourcesLastRun.NamesFailed, []string{"lever", "ashby"}) {
		t.Errorf("sources_last_run = %+v", got.SourcesLastRun)
	}

	if got.Spend.AIBudgetUSD != 3 || got.Spend.AWSCeilingUSD != 10 || got.Users.Active != 4 ||
		got.SignupBurstThreshold != 25 {
		t.Errorf("spend/users = %+v %+v", got.Spend, got.Users)
	}
}

// The range must be 7, 30 or 90: anything else is refused before an audit row is written.
func TestOperations_RefusesAnyOtherRange(t *testing.T) {
	r := newRig(t, 1)
	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	for _, days := range []int{0, 14, -7, 91} {
		if _, err := r.svc.Operations(context.Background(), admin, days); !errors.Is(err, usage.ErrInvalidRange) {
			t.Errorf("days=%d: err = %v, want ErrInvalidRange", days, err)
		}
	}

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM admin_audit").Scan(&n); err != nil || n != 0 {
		t.Errorf("a refused range wrote %d audit rows (%v), want 0", n, err)
	}
}

// Audit tier: the audit row is the first thing written, and a failed audit means no figure is read.
func TestViews_AuditBeforeAnyRead(t *testing.T) {
	r := newRig(t, 1)
	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	for name, call := range map[string]func() error{
		"operations": func() error { _, err := r.svc.Operations(context.Background(), admin, 7); return err },
		"traffic":    func() error { _, err := r.svc.Traffic(context.Background(), admin, 7); return err },
		"product":    func() error { _, err := r.svc.Product(context.Background(), admin, 7); return err },
	} {
		r.log.calls, r.log.auditErr = nil, nil

		if err := call(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if len(r.log.calls) < 1 || r.log.calls[0] != "audit" {
			t.Errorf("%s: calls = %v, want the audit insert first", name, r.log.calls)
		}

		r.log.calls, r.log.auditErr = nil, errors.New("audit down")

		if err := call(); err == nil {
			t.Errorf("%s: a failed audit still returned figures", name)
		}

		if !slices.Equal(r.log.calls, []string{"audit"}) {
			t.Errorf("%s: after a failed audit calls = %v, want only the audit attempt", name, r.log.calls)
		}
	}

	var n int
	if err := r.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_audit WHERE action = 'usage.view' AND details_json->>'tab' = 'product'
		   AND (details_json->>'days')::int = 7`).Scan(&n); err != nil || n != 1 {
		t.Errorf("product audit rows = %d (%v), want 1 with details {tab, days}", n, err)
	}
}

// The three bodies hold no account: no seeded email, no seeded id, and no key called user, email or id.
func TestViews_ReturnNoAccount(t *testing.T) {
	r := newRig(t, 1)
	seedOperations(t, r)
	r.seedProduct(t)

	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	var ids []string

	rows, err := r.pool.Query(context.Background(), "SELECT id::text FROM users")
	if err != nil {
		t.Fatal(err)
	}

	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}

		ids = append(ids, id)
	}

	rows.Close()

	ctx := context.Background()
	ops, err := r.svc.Operations(ctx, admin, 30)
	if err != nil {
		t.Fatalf("operations: %v", err)
	}

	traffic, err := r.svc.Traffic(ctx, admin, 30)
	if err != nil {
		t.Fatalf("traffic: %v", err)
	}

	product, err := r.svc.Product(ctx, admin, 30)
	if err != nil {
		t.Fatalf("product: %v", err)
	}

	for name, body := range map[string]any{"operations": ops, "traffic": traffic, "product": product} {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}

		text := strings.ToLower(string(raw))

		for _, needle := range append(ids, "example.test", adminEmail, testerEmail) {
			if strings.Contains(text, strings.ToLower(needle)) {
				t.Errorf("%s: the body contains %q", name, needle)
			}
		}

		if key := accountKey(raw); key != "" {
			t.Errorf("%s: the body has a key called %q", name, key)
		}
	}

	if len(ids) == 0 || len(product.Funnel) == 0 {
		t.Fatal("the seed produced no accounts or no funnel: the checks above would pass for nothing")
	}
}

// accountKey returns the first JSON object key named user, email or id (any depth), or "".
func accountKey(raw []byte) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "unparsable"
	}

	return findKey(v)
}

func findKey(v any) string {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			switch strings.ToLower(k) {
			case "user", "email", "id", "user_id":
				return k
			}

			if found := findKey(child); found != "" {
				return found
			}
		}
	case []any:
		for _, child := range x {
			if found := findKey(child); found != "" {
				return found
			}
		}
	}

	return ""
}
