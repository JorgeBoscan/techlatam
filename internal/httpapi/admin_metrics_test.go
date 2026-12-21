package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
)

const metricsPath = "/v1/admin/metrics"

type spendFunc func(context.Context) (float64, error)

// metricsRig is the real handler chain (the real auth middleware, AdminGuard) over the lane database.
type metricsRig struct {
	pool    *pgxpool.Pool
	session http.Handler // dev sign-in
	token   http.Handler // a personal-token identity claiming admin
}

func (f spendFunc) MonthSpendUSD(ctx context.Context) (float64, error) { return f(ctx) }

func newMetricsRig(t *testing.T, spend metrics.SpendSource) metricsRig {
	t.Helper()

	pool := testPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		"TRUNCATE jobs, source_runs, unknown_terms, metrics_daily, deleted_subjects CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	q := queries(pool)

	guard, err := aibudget.New(q.AiSpendThisMonth, 3)
	if err != nil {
		t.Fatal(err)
	}

	svc, err := metrics.New(metrics.Config{
		Store: q, AIBudget: guard, Spend: spend, CeilingUSD: 10, AlertUSD: 5,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), MinGroup: func(context.Context) int { return 1 },
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := func() *Server { return NewServer(q, WithAdminMetrics(svc)) }
	session, _ := NewHandler(srv(), MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)
	token, _ := NewHandler(srv(), MiddlewaresWithPause(identityAuth(tokenIdentity), nil, verifiedStates{})...)

	return metricsRig{pool: pool, session: session, token: token}
}

func (m metricsRig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := m.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (m metricsRig) auditRows(t *testing.T) int {
	t.Helper()

	var n int
	if err := m.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE action = 'metrics.view'").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func getMetrics(t *testing.T, h http.Handler) (AdminMetrics, string) {
	t.Helper()

	rec := call(h, http.MethodGet, metricsPath, "dev-admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", metricsPath, rec.Code, rec.Body)
	}

	var body AdminMetrics
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}

	return body, rec.Body.String()
}

// Admin tier (FULL): the route is reachable by an admin session only.
func TestAdminMetrics_RefusesEveryoneButAnAdminSession(t *testing.T) {
	m := newMetricsRig(t, nil)

	for _, tc := range []struct {
		name   string
		h      http.Handler
		bearer string
		want   int
	}{
		{"no header", m.session, "", http.StatusUnauthorized},
		{"invalid token", m.session, "nonsense", http.StatusUnauthorized},
		{"user session", m.session, "dev-user", http.StatusForbidden},
		{"personal token", m.token, "", http.StatusForbidden},
	} {
		if rec := call(tc.h, http.MethodGet, metricsPath, tc.bearer); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	// A refused caller leaves no audit row and sees no figures.
	if n := m.auditRows(t); n != 0 {
		t.Errorf("refused calls wrote %d audit rows, want 0", n)
	}

	if rec := call(m.session, http.MethodGet, metricsPath, "dev-admin"); rec.Code != http.StatusOK {
		t.Fatalf("admin session = %d, want 200 (the refusals above would pass for any broken route): %s",
			rec.Code, rec.Body)
	}
}

// Every view writes one audit row for the admin who looked: action metrics.view, no details.
func TestAdminMetrics_WritesOneAuditRowPerView(t *testing.T) {
	m := newMetricsRig(t, nil)

	getMetrics(t, m.session)
	getMetrics(t, m.session)

	var n int

	var details []byte

	var adminEmail string

	if err := m.pool.QueryRow(context.Background(), `
		SELECT count(*), max(a.details_json::text), max(u.email)
		FROM admin_audit a JOIN users u ON u.id = a.admin_user_id
		WHERE a.action = 'metrics.view'`).Scan(&n, &details, &adminEmail); err != nil {
		t.Fatal(err)
	}

	if n != 2 || details != nil || adminEmail != auth.DevAdminEmail {
		t.Fatalf(
			"audit rows = %d, details %q, admin %q; want 2 rows by the admin with no details",
			n,
			details,
			adminEmail,
		)
	}
}

// Nothing stored: zeros, nulls (written out, not left out), and thirty zero points in both charts.
func TestAdminMetrics_EmptyDatabase(t *testing.T) {
	m := newMetricsRig(t, nil)

	body, raw := getMetrics(t, m.session)

	if body.Status != AdminMetricsStatusRunning || body.Users.Active != 1 || body.Users.Waitlist != 0 ||
		body.Jobs.Open != 0 ||
		body.AiBudget.BudgetUsd != 3 || body.AiBudget.SpentUsd != 0 || body.ServiceRating.Reviews != 0 ||
		body.JobReports.Open != 0 || body.ParseUnknownPct != 0 || body.ReviewQueue != 0 ||
		len(body.Sources) != 0 {
		t.Fatalf("body = %+v", body)
	}

	for _, null := range []string{`"month_usd":null`, `"cap":null`, `"average":null`, `"oldest_days":null`} {
		if !strings.Contains(raw, null) {
			t.Errorf("body lacks %s: %s", null, raw)
		}
	}

	if len(body.CostByDay) != 30 || len(body.UsageByDay) != 30 {
		t.Fatalf("series lengths %d and %d, want 30 and 30", len(body.CostByDay), len(body.UsageByDay))
	}

	today := time.Now().UTC().Format(time.DateOnly)
	if last := body.UsageByDay[29]; last.Date.Format(time.DateOnly) != today || last.McpCalls != 0 {
		t.Fatalf("last usage point = %+v, want today with zeros", last)
	}

	if first := body.CostByDay[0].Date.Format(
		time.DateOnly,
	); first != time.Now().
		UTC().
		AddDate(0, 0, -29).
		Format(time.DateOnly) {
		t.Fatalf("first cost point is %s, want 29 days ago", first)
	}
}

// A spend source that fails gives month_usd null and a 200; one that answers is shown.
func TestAdminMetrics_AwsSpend(t *testing.T) {
	failing := newMetricsRig(t, spendFunc(func(context.Context) (float64, error) { return 0, errors.New("down") }))
	if body, raw := getMetrics(
		t,
		failing.session,
	); body.AwsSpend.MonthUsd != nil ||
		!strings.Contains(raw, `"month_usd":null`) {
		t.Fatalf("a failing source: %s", raw)
	}

	ok := newMetricsRig(t, spendFunc(func(context.Context) (float64, error) { return 4.2, nil }))

	body, _ := getMetrics(t, ok.session)
	if body.AwsSpend.MonthUsd == nil || *body.AwsSpend.MonthUsd != 4.2 || body.AwsSpend.CeilingUsd != 10 ||
		body.AwsSpend.AlertUsd != 5 {
		t.Fatalf("aws_spend = %+v", body.AwsSpend)
	}
}

// seedFigures stores one of everything. It returns the id of a user with a recent web visit.
func (m metricsRig) seedFigures(t *testing.T) {
	t.Helper()

	u1, u2, u3, u4 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, u := range []struct {
		id     uuid.UUID
		status string
		web    string
	}{
		{u1, "active", "now()"}, {u2, "active", "now() - interval '8 days'"}, {u3, "waitlist", "NULL"},
		{u4, "paused", "now()"},
	} {
		m.exec(t, "INSERT INTO users (id, email, status, last_web_active_at) VALUES ($1, $2, $3, "+u.web+")",
			u.id, u.id.String()+"@example.test", u.status)
	}

	// MCP weekly: u1 (two tokens), u2 (revoked token, still counts), not u3 (10 days).
	for _, tk := range []struct {
		user    uuid.UUID
		used    string
		revoked string
	}{
		{u1, "now() - interval '1 day'", "NULL"}, {u1, "now()", "NULL"},
		{u2, "now() - interval '2 days'", "now()"}, {u3, "now() - interval '10 days'", "NULL"},
	} {
		m.exec(t, "INSERT INTO api_tokens (id, user_id, name, hash, last_used_at, revoked_at) VALUES "+
			"(gen_random_uuid(), $1, 'n', gen_random_uuid()::text, "+tk.used+", "+tk.revoked+")", tk.user)
	}

	m.seedJobs(t, u1)
	m.seedReviews(t, u1, u2)
}

func (m metricsRig) seedJobs(t *testing.T, user uuid.UUID) {
	t.Helper()

	jobs := []struct {
		id       uuid.UUID
		status   string
		closedAt string
		skip     string
		features string
	}{
		// Two unknown: work mode and salary (no bounds).
		{uuid.New(), "open", "NULL", "NULL",
			`{"work_mode":{"value":"unknown"},"seniority":{"value":"senior"},"salary":{"min":null,"max":null}}`},
		// One unknown: seniority.
		{uuid.New(), "open", "NULL", "NULL",
			`{"work_mode":{"value":"remote"},"seniority":{"value":"unknown"},"salary":{"min":1000,"max":null}}`},
		// Skipped: counted nowhere, not in the parse share.
		{uuid.New(), "open", "NULL", `'{"setting":"x"}'`,
			`{"work_mode":{"value":"unknown"},"seniority":{"value":"unknown"},"salary":{"min":null,"max":null}}`},
		{uuid.New(), "closed", "now()", "NULL", `{}`},
		{uuid.New(), "closed", "now() - interval '2 days'", "NULL", `{}`},
	}

	for i, j := range jobs {
		m.exec(t, "INSERT INTO jobs (id, source, url, status, closed_at, skip_reason) VALUES ($1, 'getonbrd', $2, $3, "+
			j.closedAt+", "+j.skip+")", j.id, "https://example.test/"+j.id.String(), j.status)
		m.exec(
			t,
			"INSERT INTO job_features (job_id, features_json, sources_json) VALUES ($1, $2, '[]')",
			j.id,
			j.features,
		)

		// Two open reports (3 and 1 days old) and one resolved, on the first three jobs.
		if i < 3 {
			ages := []string{"3 days 2 hours", "1 day", "10 days"}
			resolved := []string{"NULL", "NULL", "now()"}
			m.exec(t, "INSERT INTO job_reports (id, user_id, job_id, problem, created_at, resolved_at) VALUES "+
				"(gen_random_uuid(), $1, $2, 'broken', now() - interval '"+ages[i]+"', "+resolved[i]+")", user, j.id)
		}
	}

	// An open job of a source that has no run row: shown nowhere.
	m.exec(t, `INSERT INTO jobs (id, source, url, status)
		VALUES (gen_random_uuid(), 'lever', 'https://example.test/lv', 'open')`)
	m.exec(t, `INSERT INTO unknown_terms (term, kind, count, last_seen_at) VALUES
		('a', 'skill', 1, now()), ('b', 'skill', 1, now()), ('c', 'title', 2, now()),
		('Atlantis', 'location', 3, now()), ('Narnia', 'location', 1, now())`)
	m.exec(t, `INSERT INTO source_runs (source, started_at, finished_at, outcome, error, last_skipped_at) VALUES
		('getonbrd', now() - interval '1 hour', now() - interval '59 minutes', 'ok', NULL,
		 now() - interval '5 minutes'),
		('ashby', now() - interval '2 hours', NULL, 'not_reached', 'not reached: 3 tasks', NULL)`)
}

func (m metricsRig) seedReviews(t *testing.T, u1, u2 uuid.UUID) {
	t.Helper()

	for i, u := range []uuid.UUID{u1, u2} {
		rank := uuid.New()
		m.exec(t, "INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model) "+
			"VALUES ($1, $2, '2026-12-01', '{}', '{}', 'm')", rank, u)
		m.exec(t, "INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, comment) "+
			"VALUES (gen_random_uuid(), $1, $2, $3, 'private words')", u, rank, 4+i)
	}

	// AI: 1.25 today, 100 just before this UTC month (ignored by the budget), two tailorings, five MCP calls.
	m.exec(
		t,
		"INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd) "+
			"VALUES (gen_random_uuid(), $1, 'ai_rank', 'm', 1.25)",
		u1,
	)
	m.exec(t, `INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, created_at) VALUES
		(gen_random_uuid(), $1, 'ai_rank', 'm', 100,
		 date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' - interval '1 second')`, u1)
	added := uuid.New() // a tailoring is for a job or an added job (00032)
	m.exec(t, "INSERT INTO added_jobs (id, user_id, url) VALUES ($1, $2, 'https://example.test/tailored')", added, u1)
	m.exec(t, `INSERT INTO tailorings (id, user_id, added_job_id, content_hash)
		VALUES (gen_random_uuid(), $1, $2, 'h'), (gen_random_uuid(), $1, $2, 'h')`, u1, added)

	for range 5 {
		m.exec(t, `INSERT INTO metrics_daily (date, metric, value)
			VALUES ((now() AT TIME ZONE 'UTC')::date, 'mcp_calls', 1)
			ON CONFLICT (date, metric) DO UPDATE SET value = metrics_daily.value + 1`)
	}

	m.exec(t, "INSERT INTO metrics_daily (date, metric, value) VALUES ((now() AT TIME ZONE 'UTC')::date, 'other', 99)")
}

// Every figure comes back exactly as seeded, and nothing private (an email, a review comment) comes with it.
func TestAdminMetrics_SeededFigures(t *testing.T) {
	m := newMetricsRig(t, nil)
	m.seedFigures(t)

	body, raw := getMetrics(t, m.session)

	// u1, u2 and the signed-in admin are active; u3 waits; u4 is paused.
	if body.Users.Active != 3 || body.Users.Waitlist != 1 {
		t.Errorf("users = %+v", body.Users)
	}

	// Web: u1 and u4 visited now; the admin has not been stamped (no activity seam in this rig). MCP: u1 and u2.
	// u1 used both channels, so the people are u1, u2 and u4: 3, not web + mcp = 4.
	if w := body.WeeklyActive; cellText(t, w.Web) != "2" || cellText(t, w.Mcp) != "2" || cellText(t, w.Total) != "3" {
		t.Errorf("weekly_active = %s %s %s", cellText(t, w.Web), cellText(t, w.Mcp), cellText(t, w.Total))
	}

	if body.Jobs.Open != 3 || body.Jobs.ClosedToday != 1 { // two getonbrd, one lever
		t.Errorf("jobs = %+v", body.Jobs)
	}

	if body.AiBudget.SpentUsd != 1.25 || body.AiBudget.BudgetUsd != 3 {
		t.Errorf("ai_budget = %+v (last month's 100 must not count)", body.AiBudget)
	}

	if r := body.ServiceRating; r.Reviews != 2 || r.Average == nil || *r.Average != 4.5 {
		t.Errorf("service_rating = %+v", r)
	}

	if r := body.JobReports; r.Open != 2 || r.OldestDays == nil || *r.OldestDays != 3 {
		t.Errorf("job_reports = %+v", r)
	}

	// 3 unknown fields over 2 parsed open jobs x 3 features.
	if body.ParseUnknownPct != 50 ||
		body.ReviewQueue != 2 { // the two location terms; skill and title terms are not counted
		t.Errorf("parse_unknown_pct %v, review_queue %d", body.ParseUnknownPct, body.ReviewQueue)
	}

	// getonbrd has two open jobs (a skipped one, a closed one and another source's job are not its open jobs);
	// ashby has a run and no jobs: 0.
	if len(body.Sources) != 2 || body.Sources[0].Source != "ashby" || body.Sources[0].Status != "not_reached" ||
		body.Sources[0].FinishedAt != nil || body.Sources[0].LastSkippedAt != nil ||
		body.Sources[0].Jobs != 0 || body.Sources[1].Status != "ok" || body.Sources[1].LastRunAt == nil ||
		body.Sources[1].FinishedAt == nil || body.Sources[1].LastSkippedAt == nil || body.Sources[1].Jobs != 2 {
		t.Errorf("sources = %+v", body.Sources)
	}

	today := body.UsageByDay[29]
	if today.McpCalls != 5 || today.AiRuns != 1 || today.Tailorings != 2 || body.CostByDay[29].AiUsd != 1.25 {
		t.Errorf("today = %+v cost %+v", today, body.CostByDay[29])
	}

	for _, private := range []string{"example.test", "private words", "https://"} {
		if strings.Contains(raw, private) {
			t.Errorf("the response holds %q: %s", private, raw)
		}
	}
}

// NFR-001: with 10,000 users the overview answers in under a second.
func TestAdminMetrics_TenThousandUsersUnderASecond(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	// make test times this alone after its parallel run (v0-32); see the Makefile's test target.
	if os.Getenv("SKIP_TIMING_TESTS") != "" {
		t.Skip("SKIP_TIMING_TESTS is set: make test times this test alone after the parallel run")
	}

	m := newMetricsRig(t, nil)
	m.exec(t, `INSERT INTO users (id, email, status, last_web_active_at)
		SELECT gen_random_uuid(), 'u' || n || '@example.test',
		       CASE WHEN n % 10 = 0 THEN 'waitlist' ELSE 'active' END, now()
		FROM generate_series(1, 10000) AS n`)

	start := time.Now()
	body, _ := getMetrics(t, m.session)
	elapsed := time.Since(start)

	if body.Users.Active != 9001 || body.Users.Waitlist != 1000 {
		t.Fatalf("users = %+v", body.Users)
	}

	if elapsed > time.Second {
		t.Fatalf("the overview took %v with 10,000 users, want under 1 s", elapsed)
	}
}

// cellText is a count-of-people cell as it goes over the wire: "7" or {"lt":5}.
func cellText(t *testing.T, c UsageCohortCell) string {
	t.Helper()

	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// metricsHandler is the overview over the rig's database with its own burst threshold; the small-group threshold is
// the default (5).
func (m metricsRig) metricsHandler(t *testing.T, threshold int) http.Handler {
	t.Helper()

	q := queries(m.pool)

	guard, err := aibudget.New(q.AiSpendThisMonth, 3)
	if err != nil {
		t.Fatal(err)
	}

	svc, err := metrics.New(metrics.Config{
		Store: q, AIBudget: guard, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		SignupBurst: func(context.Context) int { return threshold },
	})
	if err != nil {
		t.Fatal(err)
	}

	h, _ := NewHandler(
		NewServer(q, WithAdminMetrics(svc)),
		MiddlewaresWithPause(realAuth(m.pool, auth.Uncapped{}), nil, verifiedStates{})...)

	return h
}

// The overview carries today's sign-ups (UTC, deleted accounts left out) as an exact count even under the small-group
// threshold (Q6 b: the Users page lists every account with its sign-up time), and the burst flag reads that count.
func TestAdminMetrics_SignupsTodayAreExactAndTheBurstReadsTheCount(t *testing.T) {
	m := newMetricsRig(t, nil)

	const midnight = `date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`

	m.exec(t, `INSERT INTO users (id, email, created_at) VALUES
		(gen_random_uuid(), 'today@x.test', `+midnight+` + interval '1 second'),
		(gen_random_uuid(), 'yesterday@x.test', `+midnight+` - interval '1 second')`)
	m.exec(t, `INSERT INTO users (id, email, status, created_at) VALUES
		(gen_random_uuid(), 'gone@x.test', 'deleted', `+midnight+` + interval '1 second')`)

	// The dev admin is created by this first sign-in, today: it counts with the seeded account, so 2 sign-ups.
	body, raw := getMetrics(t, m.metricsHandler(t, 25))
	if cellText(t, body.SignupsToday) != "2" || body.SignupBurst || body.SignupBurstThreshold != 25 {
		t.Fatalf("signups_today %s, burst %v, threshold %d; want 2, false, 25 (%s)",
			cellText(t, body.SignupsToday), body.SignupBurst, body.SignupBurstThreshold, raw)
	}

	// 2 sign-ups are above a threshold of 1: the warning is on.
	body, raw = getMetrics(t, m.metricsHandler(t, 1))
	if cellText(t, body.SignupsToday) != "2" || !body.SignupBurst {
		t.Fatalf("signups_today %s, burst %v; want 2 and true (%s)", cellText(t, body.SignupsToday),
			body.SignupBurst, raw)
	}

	// Without the setting the threshold is 0, which means no warning.
	if body, _ = getMetrics(t, m.session); body.SignupBurstThreshold != 0 || body.SignupBurst {
		t.Errorf("threshold without the setting = %d, burst %v, want 0 and false", body.SignupBurstThreshold,
			body.SignupBurst)
	}
}
