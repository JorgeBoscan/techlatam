package metrics_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var (
	now   = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	admin = uuid.New()
)

type spendFunc func(context.Context) (float64, error)

// fakeStore answers zeros, with the fields a test sets.
type fakeStore struct {
	reports store.AdminJobReportsRow
	parse   store.AdminParseUnknownRow
	rating  store.AdminServiceRatingRow
	runs    []store.AdminSourceRunsRow
	days    []store.AdminDailySeriesRow
	signups int32
	weekly  *store.AdminWeeklyActiveRow // nil: web 4, MCP 2, 5 on either channel
	fail    error
	audit   *[]store.CreateAdminAuditEntryParams // every audit insert
	auditEr error
}

func (f fakeStore) CreateAdminAuditEntry(
	_ context.Context, a store.CreateAdminAuditEntryParams,
) (store.CreateAdminAuditEntryRow, error) {
	if f.audit != nil {
		*f.audit = append(*f.audit, a)
	}

	return store.CreateAdminAuditEntryRow{}, f.auditEr
}

func (f fakeStore) AdminJobCounts(context.Context) (store.AdminJobCountsRow, error) {
	return store.AdminJobCountsRow{OpenJobs: 7, ClosedToday: 2}, f.fail
}

func (f fakeStore) CountSignupsToday(context.Context) (int32, error) { return f.signups, nil }

func (f fakeStore) AdminUserCounts(context.Context) (store.AdminUserCountsRow, error) {
	return store.AdminUserCountsRow{ActiveUsers: 5, WaitlistUsers: 3}, nil
}

func (f fakeStore) AdminWeeklyActive(context.Context) (store.AdminWeeklyActiveRow, error) {
	if f.weekly != nil {
		return *f.weekly, nil
	}

	return store.AdminWeeklyActiveRow{WebUsers: 4, McpUsers: 2, TotalUsers: 5}, nil
}

func (f fakeStore) AdminDailySeries(context.Context) ([]store.AdminDailySeriesRow, error) {
	return f.days, nil
}

func (f fakeStore) AdminServiceRating(context.Context) (store.AdminServiceRatingRow, error) {
	return f.rating, nil
}

func (f fakeStore) AdminJobReports(context.Context) (store.AdminJobReportsRow, error) {
	return f.reports, nil
}

func (f fakeStore) AdminParseUnknown(context.Context) (store.AdminParseUnknownRow, error) {
	return f.parse, nil
}

func (f fakeStore) AdminReviewQueue(context.Context) (int64, error) { return 9, nil }

func (f fakeStore) AdminSourceRuns(context.Context) ([]store.AdminSourceRunsRow, error) {
	return f.runs, nil
}

func (f spendFunc) MonthSpendUSD(ctx context.Context) (float64, error) { return f(ctx) }

func guard(t *testing.T, spent float64) *aibudget.Guard {
	t.Helper()

	g, err := aibudget.New(func(context.Context) (float64, error) { return spent, nil }, 3)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func build(t *testing.T, st fakeStore, mut func(*metrics.Config)) (*metrics.Service, *bytes.Buffer) {
	t.Helper()

	logs := &bytes.Buffer{}
	cfg := metrics.Config{
		Store: st, AIBudget: guard(t, 1.5), CeilingUSD: 10, AlertUSD: 5,
		Log: slog.New(slog.NewJSONHandler(logs, nil)), Now: func() time.Time { return now },
	}

	if mut != nil {
		mut(&cfg)
	}

	svc, err := metrics.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return svc, logs
}

// v0-40 FR-013: a finished source shows its own finish; an unfinished one has no finish (the page says running) and
// its time is when it began; the skip record passes through.
func TestOverview_SourceTimesAreTheSourcesOwn(t *testing.T) {
	at := func(d time.Duration) pgtype.Timestamptz { return pgtype.Timestamptz{Time: now.Add(d), Valid: true} }
	svc, _ := build(t, fakeStore{runs: []store.AdminSourceRunsRow{
		{
			Source:        "a",
			Outcome:       "ok",
			StartedAt:     at(-time.Hour),
			FinishedAt:    at(-30 * time.Minute),
			LastSkippedAt: at(-time.Minute),
		},
		{Source: "b", Outcome: "ok", StartedAt: at(-time.Hour)},
	}}, nil)

	o, err := svc.Overview(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}

	a, b := o.Sources[0], o.Sources[1]
	if a.FinishedAt == nil || !a.FinishedAt.Equal(now.Add(-30*time.Minute)) || !a.LastRunAt.Equal(*a.FinishedAt) ||
		a.LastSkippedAt == nil || !a.LastSkippedAt.Equal(now.Add(-time.Minute)) {
		t.Errorf("finished source = %+v", a)
	}

	if b.FinishedAt != nil || b.LastSkippedAt != nil || b.LastRunAt == nil || !b.LastRunAt.Equal(now.Add(-time.Hour)) {
		t.Errorf("unfinished source = %+v, want no finish and its start as the time", b)
	}
}

// v0-40: an unfinished row older than the ingest run's own timeout can no longer be running (Lambda killed it), so the
// overview says "interrupted"; one inside the timeout, and a finished one, keep their outcome; with no timeout
// configured nothing is derived.
func TestOverview_AnUnfinishedRowPastTheRunTimeoutIsInterrupted(t *testing.T) {
	const timeout = 15 * time.Minute
	at := func(d time.Duration) pgtype.Timestamptz { return pgtype.Timestamptz{Time: now.Add(d), Valid: true} }
	runs := []store.AdminSourceRunsRow{
		{Source: "past", Outcome: "ok", StartedAt: at(-timeout - time.Second)},
		{Source: "inside", Outcome: "ok", StartedAt: at(-timeout + time.Second)},
		{Source: "done", Outcome: "partial", StartedAt: at(-3 * timeout), FinishedAt: at(-2 * timeout)},
	}
	statuses := func(timeout time.Duration) []string {
		svc, _ := build(t, fakeStore{runs: runs}, func(c *metrics.Config) { c.IngestTimeout = timeout })
		o, err := svc.Overview(context.Background(), admin)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(o.Sources))
		for i, src := range o.Sources {
			got[i] = src.Status
		}

		return got
	}

	if got := statuses(timeout); !slices.Equal(got, []string{"interrupted", "ok", "partial"}) {
		t.Errorf("statuses = %v, want [interrupted ok partial]", got)
	}

	if got := statuses(0); !slices.Equal(got, []string{"ok", "ok", "partial"}) {
		t.Errorf("with no timeout, statuses = %v, want the stored outcomes", got)
	}
}

func TestOverview_FillsTheTiles(t *testing.T) {
	oldest := pgtype.Timestamptz{Time: now.Add(-50 * time.Hour), Valid: true}
	svc, _ := build(t, fakeStore{
		reports: store.AdminJobReportsRow{OpenReports: 4, Oldest: oldest},
		parse:   store.AdminParseUnknownRow{ParsedJobs: 10, UnknownFields: 6},
		rating:  store.AdminServiceRatingRow{Average: 4.25, Reviews: 8},
		signups: 11,
		runs: []store.AdminSourceRunsRow{
			{Source: "getonbrd", Outcome: "ok", OpenJobs: 6, FinishedAt: pgtype.Timestamptz{Time: now, Valid: true}},
		},
	}, func(c *metrics.Config) {
		c.Paused = func(context.Context) bool { return true }
		c.Cap = func(context.Context) *int { n := 100; return &n }
		c.SignupBurst = func(context.Context) int { return 25 }
		c.MinGroup = func(context.Context) int { return 1 }
		c.Spend = spendFunc(func(context.Context) (float64, error) { return 4.2, nil })
	})

	o, err := svc.Overview(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}

	if !o.Paused || o.JobsOpen != 7 || o.JobsClosedToday != 2 || o.UsersActive != 5 || o.UsersWaitlist != 3 ||
		o.UserCap == nil || *o.UserCap != 100 || o.WeeklyWeb != (kcut.Cell{N: 4}) || o.WeeklyMCP != (kcut.Cell{N: 2}) ||
		o.WeeklyTotal != (kcut.Cell{N: 5}) ||
		o.AISpentUSD != 1.5 || o.AIBudgetUSD != 3 || o.AWSMonthUSD == nil || *o.AWSMonthUSD != 4.2 ||
		o.CeilingUSD != 10 || o.AlertUSD != 5 || o.RatingAverage == nil || *o.RatingAverage != 4.25 ||
		o.Reviews != 8 || o.ReportsOpen != 4 || o.ReportsOldestDays == nil || *o.ReportsOldestDays != 2 ||
		o.ReviewQueue != 9 || len(o.Sources) != 1 || o.Sources[0].Status != "ok" || o.Sources[0].Jobs != 6 ||
		!o.GeneratedAt.Equal(now) || o.SignupsToday != (kcut.Cell{N: 11}) || o.SignupBurstThreshold != 25 {
		t.Fatalf("overview = %+v", o)
	}

	// 6 unknown fields over 10 jobs x 3 features = 20 %.
	if o.ParseUnknownPct != 20 {
		t.Fatalf("parse unknown = %v, want 20", o.ParseUnknownPct)
	}
}

// Nothing set: no pause, no cap, no AWS source, nothing parsed, no reviews, no reports.
func TestOverview_EmptyIsZerosAndNulls(t *testing.T) {
	svc, _ := build(t, fakeStore{}, nil)

	o, err := svc.Overview(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}

	if o.Paused || o.UserCap != nil || o.AWSMonthUSD != nil || o.RatingAverage != nil || o.ReportsOldestDays != nil ||
		o.ParseUnknownPct != 0 || o.Reviews != 0 || o.ReportsOpen != 0 || len(o.Sources) != 0 {
		t.Fatalf("overview = %+v", o)
	}
}

// A spend source that fails gives month_usd null and a warning, never an error.
func TestOverview_ASpendSourceErrorIsNullAndAWarning(t *testing.T) {
	svc, logs := build(t, fakeStore{}, func(c *metrics.Config) {
		c.Spend = spendFunc(func(context.Context) (float64, error) { return 0, errors.New("aws down") })
	})

	o, err := svc.Overview(context.Background(), admin)
	if err != nil || o.AWSMonthUSD != nil {
		t.Fatalf("overview = %+v, err %v", o, err)
	}

	if !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Fatalf("no warning logged: %s", logs)
	}
}

// A database error is an error: no half-filled page.
func TestOverview_AStoreErrorIsAnError(t *testing.T) {
	svc, _ := build(t, fakeStore{fail: errors.New("db down")}, nil)

	if _, err := svc.Overview(context.Background(), admin); err == nil {
		t.Fatal("Overview = nil error, want the store error")
	}
}

func TestNew_RefusesMissingParts(t *testing.T) {
	if _, err := metrics.New(metrics.Config{AIBudget: guard(t, 0), Log: slog.Default()}); err == nil {
		t.Error("no store: nil error")
	}

	if _, err := metrics.New(metrics.Config{Store: fakeStore{}, Log: slog.Default()}); err == nil {
		t.Error("no AI budget guard: nil error")
	}
}

// Each view writes exactly one audit row, for the admin who looked, with the action and no details.
func TestOverview_WritesOneAuditRowPerView(t *testing.T) {
	var rows []store.CreateAdminAuditEntryParams

	svc, _ := build(t, fakeStore{audit: &rows}, nil)

	for range 2 {
		if _, err := svc.Overview(context.Background(), admin); err != nil {
			t.Fatal(err)
		}
	}

	if len(rows) != 2 {
		t.Fatalf("audit rows = %d after two views, want 2", len(rows))
	}

	if r := rows[0]; r.Action != "metrics.view" || r.AdminUserID.Bytes != admin || r.DetailsJson != nil ||
		r.TargetType == "" || r.Reason == "" {
		t.Fatalf("audit row = %+v", r)
	}
}

// A view that cannot be audited is refused, and nothing is read.
func TestOverview_AFailedAuditRefusesTheView(t *testing.T) {
	svc, _ := build(t, fakeStore{auditEr: errors.New("db down")}, nil)

	if o, err := svc.Overview(context.Background(), admin); err == nil || o.JobsOpen != 0 {
		t.Fatalf("Overview = %+v, %v; want an error and no figures", o, err)
	}
}

// v1-25 FR-007: a source's row carries its enabled flag and, only when it is disabled, the data's note. A source the
// settings do not list is disabled; with no settings read at all every source is enabled.
func TestOverview_RowsCarryTheSiteEnabledFlagAndNote(t *testing.T) {
	at := pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}
	st := fakeStore{runs: []store.AdminSourceRunsRow{
		{Source: "on", Outcome: "ok", StartedAt: at}, {Source: "off", Outcome: "failed", StartedAt: at},
		{Source: "gone", Outcome: "ok", StartedAt: at},
	}}
	sites := map[string]settings.SiteState{
		"on": {Enabled: true}, "off": {Enabled: false, Note: "Paused: terms review"},
	}

	for name, tc := range map[string]struct {
		sites func(context.Context) map[string]settings.SiteState
		want  []metrics.Source
	}{
		"settings read": {
			func(context.Context) map[string]settings.SiteState { return sites },
			[]metrics.Source{{Enabled: true}, {Note: "Paused: terms review"}, {}},
		},
		"no settings result": {
			func(context.Context) map[string]settings.SiteState { return nil },
			[]metrics.Source{{Enabled: true}, {Enabled: true}, {Enabled: true}},
		},
		"no settings wired": {nil, []metrics.Source{{Enabled: true}, {Enabled: true}, {Enabled: true}}},
	} {
		svc, _ := build(t, st, func(c *metrics.Config) { c.Sites = tc.sites })

		o, err := svc.Overview(context.Background(), admin)
		if err != nil {
			t.Fatal(err)
		}

		for i, w := range tc.want {
			if got := o.Sources[i]; got.Enabled != w.Enabled || got.Note != w.Note {
				t.Errorf(
					"%s: %s = enabled %v note %q, want enabled %v note %q",
					name,
					got.Name,
					got.Enabled,
					got.Note,
					w.Enabled,
					w.Note,
				)
			}
		}
	}
}

// The weekly active people are counts of people: under k they are {lt: k}, and the either-channel count is hidden too
// when it would pin a hidden channel count. Today's sign-ups are always exact (Q6 b), and so is the burst flag's input.
func TestOverview_SmallWeeklyActiveAreHiddenAndSignupsExact(t *testing.T) {
	const k = 5

	for _, tc := range []struct {
		name                      string
		weekly                    store.AdminWeeklyActiveRow
		signups                   int32
		threshold                 int
		total, web, mcp, signedUp kcut.Cell
		burst                     bool
	}{
		{
			"every figure small", store.AdminWeeklyActiveRow{WebUsers: 4, McpUsers: 2, TotalUsers: 5}, 3, 2,
			kcut.Cell{N: 5}, kcut.Cell{Lt: k}, kcut.Cell{Lt: k}, kcut.Cell{N: 3}, true,
		},
		{
			"either-channel count pins a hidden channel",
			store.AdminWeeklyActiveRow{WebUsers: 4, McpUsers: 4, TotalUsers: 8}, 9, 25,
			kcut.Cell{Lt: k}, kcut.Cell{Lt: k}, kcut.Cell{Lt: k}, kcut.Cell{N: 9}, false,
		},
		{
			"all visible", store.AdminWeeklyActiveRow{WebUsers: 9, McpUsers: 6, TotalUsers: 12}, 30, 25,
			kcut.Cell{N: 12}, kcut.Cell{N: 9}, kcut.Cell{N: 6}, kcut.Cell{N: 30}, true,
		},
		{
			"the warning is off", store.AdminWeeklyActiveRow{WebUsers: 9, McpUsers: 6, TotalUsers: 12}, 4, 0,
			kcut.Cell{N: 12}, kcut.Cell{N: 9}, kcut.Cell{N: 6}, kcut.Cell{N: 4}, false,
		},
	} {
		weekly := tc.weekly
		svc, _ := build(t, fakeStore{weekly: &weekly, signups: tc.signups}, func(c *metrics.Config) {
			c.SignupBurst = func(context.Context) int { return tc.threshold }
			c.MinGroup = func(context.Context) int { return k }
		})

		o, err := svc.Overview(context.Background(), admin)
		if err != nil {
			t.Fatal(err)
		}

		if o.WeeklyTotal != tc.total || o.WeeklyWeb != tc.web || o.WeeklyMCP != tc.mcp ||
			o.SignupsToday != tc.signedUp ||
			o.SignupBurst != tc.burst {
			t.Errorf("%s: total %+v web %+v mcp %+v signups %+v burst %v, want %+v %+v %+v %+v %v", tc.name,
				o.WeeklyTotal, o.WeeklyWeb, o.WeeklyMCP, o.SignupsToday, o.SignupBurst,
				tc.total, tc.web, tc.mcp, tc.signedUp, tc.burst)
		}
	}
}
