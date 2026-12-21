// Package usage is the read model behind the admin usage dashboard (F15) and the counters that feed it. Every figure
// is a count, a share or a sum: nothing it returns names, or could be traced to, one account. Admin and test accounts
// (the settings' excluded list) are left out of every figure computed from account data and are never counted by the
// per-screen, per-tool and request counters. Days are UTC.
package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The tabs, as written in the audit row.
const (
	TabOperations = "operations"
	TabTraffic    = "traffic"
	TabProduct    = "product"
)

// Audit values of the one row each view writes (admin_audit: action, target_type and reason are required).
const (
	auditAction = "usage.view"
	auditTarget = "usage"
	auditReason = "admin usage dashboard"
)

// defaultMinGroup is the small-group threshold when the settings give none.
const defaultMinGroup = kcut.DefaultMinGroup

// Ranges are the day counts an admin may ask for.
var Ranges = []int{7, 30, 90}

// ErrInvalidRange means days is not one of Ranges.
var ErrInvalidRange = errors.New("usage: days must be 7, 30 or 90")

// Store is every read and the audit insert the tabs need. *store.Queries implements it.
type Store interface {
	CreateAdminAuditEntry(
		ctx context.Context, arg store.CreateAdminAuditEntryParams,
	) (store.CreateAdminAuditEntryRow, error)
	UsageDailyCounts(ctx context.Context, arg store.UsageDailyCountsParams) ([]store.UsageDailyCountsRow, error)
	UsageJobsOpenByDay(ctx context.Context, arg store.UsageJobsOpenByDayParams) ([]store.UsageJobsOpenByDayRow, error)
	UsageCounters(ctx context.Context, arg store.UsageCountersParams) ([]store.UsageCountersRow, error)
	UsageCounterStarts(ctx context.Context, families []string) ([]store.UsageCounterStartsRow, error)
	UsageChannelStart(ctx context.Context) (pgtype.Date, error)
	UsageFunnel(ctx context.Context, arg store.UsageFunnelParams) ([]store.UsageFunnelRow, error)
	UsageRetention(ctx context.Context, arg store.UsageRetentionParams) ([]store.UsageRetentionRow, error)
	UsageSourceValue(ctx context.Context, excluded []string) ([]store.UsageSourceValueRow, error)
	UsageFunnelTotals(ctx context.Context, arg store.UsageFunnelTotalsParams) (store.UsageFunnelTotalsRow, error)
	UsageChannelPeople(ctx context.Context, arg store.UsageChannelPeopleParams) ([]store.UsageChannelPeopleRow, error)
	UsageReviewsAverage(ctx context.Context, arg store.UsageReviewsAverageParams) (store.UsageReviewsAverageRow, error)
	UsageWaitlist(ctx context.Context, excluded []string) (int64, error)
}

// Auditor is the audit insert; *store.Queries implements it.
type Auditor interface {
	CreateAdminAuditEntry(
		ctx context.Context,
		arg store.CreateAdminAuditEntryParams,
	) (store.CreateAdminAuditEntryRow, error)
}

// Overview is the admin overview's own figures (sources, spend, users, the sign-up threshold), read without an
// audit row. *metrics.Service implements it.
type Overview interface {
	Snapshot(ctx context.Context) (metrics.Overview, error)
}

// Config wires a Service. Store, Overview and Excluded are required.
type Config struct {
	Store    Store
	Overview Overview
	// Excluded is the lower-cased emails of the admins and test accounts; an error refuses the view.
	Excluded func(ctx context.Context) ([]string, error)
	// MinGroup is the fewest people a funnel or retention cell may show; nil or a value under 1 means 5.
	MinGroup func(ctx context.Context) int
	// ErrorRatePercent is the server-error percent above which the page warns (settings
	// admin.server_error_rate_percent); nil, 0 or less means no warning.
	ErrorRatePercent func(ctx context.Context) float64
	// SummarySchedule is the site-summary job's schedule expression (SITE_SUMMARY_SCHEDULE); only a plain daily
	// cron(M H * * ? *) gives the page a time.
	SummarySchedule string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service builds the three tabs.
type Service struct{ cfg Config }

// view is what every tab needs before it reads a figure: the audit row is already written, the range is valid.
type view struct {
	w        window
	excluded []string
	minGroup int
	now      time.Time
}

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil || cfg.Overview == nil || cfg.Excluded == nil {
		return nil, errors.New("usage: a store, the overview and the excluded list are required")
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg}, nil
}

// AuditView writes the audit row of one view of the usage dashboard (details holds its tab). Every view calls it before
// it reads a figure, and a failure refuses the view: an unaudited view is not allowed (ARCHITECTURE §16).
func AuditView(ctx context.Context, st Auditor, admin uuid.UUID, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("usage: audit details: %w", err)
	}

	_, err = st.CreateAdminAuditEntry(ctx, store.CreateAdminAuditEntryParams{
		ID:          pgtype.UUID{Bytes: uuid.New(), Valid: true},
		AdminUserID: pgtype.UUID{Bytes: admin, Valid: true},
		Action:      auditAction, TargetType: auditTarget, Reason: auditReason, DetailsJson: raw,
	})
	if err != nil {
		return fmt.Errorf("usage: audit the view: %w", err)
	}

	return nil
}

// begin validates the range, writes the audit row of the view and only then loads what every tab shares.
func (s *Service) begin(ctx context.Context, admin uuid.UUID, tab string, days int) (view, error) {
	if !slices.Contains(Ranges, days) {
		return view{}, ErrInvalidRange
	}

	if err := AuditView(ctx, s.cfg.Store, admin, map[string]any{"tab": tab, "days": days}); err != nil {
		return view{}, err
	}

	excluded, err := s.cfg.Excluded(ctx)
	if err != nil {
		return view{}, fmt.Errorf("usage: the excluded accounts: %w", err)
	}

	if excluded == nil {
		excluded = []string{} // a NULL array would make every "NOT (email = ANY(..))" filter drop every account
	}

	now := s.cfg.Now().UTC()
	v := view{
		w:        window{today: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), days: days},
		excluded: excluded, minGroup: defaultMinGroup, now: now,
	}

	if s.cfg.MinGroup != nil {
		if k := s.cfg.MinGroup(ctx); k >= 1 {
			v.minGroup = k
		}
	}

	return v, nil
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// firstDays maps each counter family to the first day it has data, as a figure's first day.
func (s *Service) firstDays(ctx context.Context, families ...string) (map[string]*time.Time, error) {
	rows, err := s.cfg.Store.UsageCounterStarts(ctx, families)
	if err != nil {
		return nil, fmt.Errorf("usage: counter starts: %w", err)
	}

	out := make(map[string]*time.Time, len(rows))

	for _, r := range rows {
		if r.FirstDay.Valid {
			d := r.FirstDay.Time.UTC()
			out[r.Family] = &d
		}
	}

	return out, nil
}

// counters reads the daily counters of the range and indexes them by key, then day.
func (s *Service) counters(ctx context.Context, v view, keys, prefixes []string) (map[string]byDay, error) {
	rows, err := s.cfg.Store.UsageCounters(ctx, store.UsageCountersParams{
		FromDay: pgDate(v.w.start()), ToDay: pgDate(v.w.today), Keys: keys, Prefixes: prefixes,
	})
	if err != nil {
		return nil, fmt.Errorf("usage: counters: %w", err)
	}

	out := map[string]byDay{}

	for _, r := range rows {
		if out[r.Metric] == nil {
			out[r.Metric] = byDay{}
		}

		out[r.Metric][r.Date.Time.UTC().Format(dateLayout)] += r.Value
	}

	return out, nil
}

// daily reads the account-based daily figures (kind, then day).
func (s *Service) daily(ctx context.Context, v view) (map[string]byDay, error) {
	rows, err := s.cfg.Store.UsageDailyCounts(ctx, store.UsageDailyCountsParams{
		Since:    pgtype.Timestamptz{Time: v.w.start(), Valid: true},
		FromDay:  pgDate(v.w.start()),
		Excluded: v.excluded,
	})
	if err != nil {
		return nil, fmt.Errorf("usage: daily counts: %w", err)
	}

	out := map[string]byDay{}

	for _, r := range rows {
		if out[r.Kind] == nil {
			out[r.Kind] = byDay{}
		}

		out[r.Kind][r.Day.Time.UTC().Format(dateLayout)] += float64(r.N)
	}

	return out, nil
}

// sum is the values of a counter over days; ok is false when no day had data.
func sum(vals byDay, first *time.Time, days []time.Time) (total float64, ok bool) {
	f := figure{values: vals, first: first}
	if t := f.total(days); t != nil {
		return *t, true
	}

	return 0, false
}
