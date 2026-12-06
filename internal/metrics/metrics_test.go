package metrics_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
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

func (f fakeStore) AdminUserCounts(context.Context) (store.AdminUserCountsRow, error) {
	return store.AdminUserCountsRow{ActiveUsers: 5, WaitlistUsers: 3}, nil
}

func (f fakeStore) AdminWeeklyActive(context.Context) (store.AdminWeeklyActiveRow, error) {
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

func TestOverview_FillsTheTiles(t *testing.T) {
	oldest := pgtype.Timestamptz{Time: now.Add(-50 * time.Hour), Valid: true}
	svc, _ := build(t, fakeStore{
		reports: store.AdminJobReportsRow{OpenReports: 4, Oldest: oldest},
		parse:   store.AdminParseUnknownRow{ParsedJobs: 10, UnknownFields: 6},
		rating:  store.AdminServiceRatingRow{Average: 4.25, Reviews: 8},
		runs: []store.AdminSourceRunsRow{
			{Source: "getonbrd", Outcome: "ok", OpenJobs: 6, LastRunAt: pgtype.Timestamptz{Time: now, Valid: true}},
		},
	}, func(c *metrics.Config) {
		c.Paused = func(context.Context) bool { return true }
		c.Cap = func(context.Context) *int { n := 100; return &n }
		c.Spend = spendFunc(func(context.Context) (float64, error) { return 4.2, nil })
	})

	o, err := svc.Overview(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}

	if !o.Paused || o.JobsOpen != 7 || o.JobsClosedToday != 2 || o.UsersActive != 5 || o.UsersWaitlist != 3 ||
		o.UserCap == nil || *o.UserCap != 100 || o.WeeklyWeb != 4 || o.WeeklyMCP != 2 || o.WeeklyTotal != 5 ||
		o.AISpentUSD != 1.5 || o.AIBudgetUSD != 3 || o.AWSMonthUSD == nil || *o.AWSMonthUSD != 4.2 ||
		o.CeilingUSD != 10 || o.AlertUSD != 5 || o.RatingAverage == nil || *o.RatingAverage != 4.25 ||
		o.Reviews != 8 || o.ReportsOpen != 4 || o.ReportsOldestDays == nil || *o.ReportsOldestDays != 2 ||
		o.ReviewQueue != 9 || len(o.Sources) != 1 || o.Sources[0].Status != "ok" || o.Sources[0].Jobs != 6 ||
		!o.GeneratedAt.Equal(now) {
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
