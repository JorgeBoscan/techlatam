// Package sourcesadmin is the admin Sources tab (v1-21, F11): every configured source with its last run, and a
// manual re-run of one source. The cooldown is read from admin_audit (action source.rerun), so there is no table of
// its own. The source key is validated against the active settings set before anything starts, and the starter is
// handed nothing but that key (AGENTS.md exception 7).
package sourcesadmin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/platform/ingestrun"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Audit values (admin_audit: action, target_type and reason are all required).
const (
	actionRerun  = "source.rerun"
	targetSource = "source"
	reasonRerun  = "manual re-run"

	actionView = "sources.view"
	targetView = "sources"
	reasonView = "admin sources"

	actionFailures = "sources.failures_view"
	reasonFailures = "admin source failures"
)

// Why a re-run is refused with a conflict.
const (
	ReasonCooldown = "cooldown"
	ReasonRunning  = "running"
	ReasonDisabled = "disabled"
)

// Re-run states.
const (
	RerunStarting = "starting"
	RerunRunning  = "running"
	RerunDropped  = "dropped"
)

var (
	// ErrUnknownSource is a key that is not a source of the active settings set.
	ErrUnknownSource = errors.New("sourcesadmin: not a configured source")
	// ErrUnavailable is a re-run that could not be started; nothing was recorded.
	ErrUnavailable = errors.New("sourcesadmin: the run could not be started")
)

// ConflictError is a re-run refused for now: Reason says why, NextAt (cooldown only) when it will be allowed.
type ConflictError struct {
	Reason string
	NextAt *time.Time
}

// Settings gives the active settings set. *settings.AuthSource implements it.
type Settings interface {
	ActiveSet(ctx context.Context) (*settings.Set, error)
}

// Config wires a Service. Pool, Settings, Starter and Log are required.
type Config struct {
	Pool     *pgxpool.Pool
	Settings Settings
	Starter  ingestrun.Starter
	// IngestTimeout is the ingest run's own time limit (as metrics.Config): zero means unknown, and then no run is
	// called interrupted.
	IngestTimeout time.Duration
	// MaxEventAge is how long the ingest function's queue keeps an async invoke before dropping it
	// (INGEST_MAX_EVENT_AGE_SECONDS); required, so a queued re-run that never started can be told from one that will.
	MaxEventAge time.Duration
	Log         *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service reads the sources and starts re-runs.
type Service struct{ cfg Config }

// Status is one source of the tab.
type Status struct {
	Source  string
	Enabled bool
	// NextRerunAt is when the cooldown ends; nil when it allows a re-run now.
	NextRerunAt *time.Time
	// Run is the Overview's row for the source; nil when it has never run.
	Run *metrics.Source
	// Note is the site's note from the settings data, set only while the source is disabled.
	Note string
	// Rerun is the state of the last accepted re-run; nil when there is nothing to show, and for a disabled source.
	Rerun *Rerun
}

// Rerun is the state of the last accepted manual re-run of a source, derived when read.
type Rerun struct {
	RequestedAt time.Time
	State       string
}

// Sources is the tab.
type Sources struct {
	GeneratedAt   time.Time
	CooldownHours int
	Sources       []Status
}

func (e *ConflictError) Error() string { return "sourcesadmin: re-run refused: " + e.Reason }

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Pool == nil || cfg.Settings == nil || cfg.Starter == nil || cfg.Log == nil {
		return nil, errors.New("sourcesadmin: a pool, settings, a starter and a logger are required")
	}

	if cfg.MaxEventAge <= 0 {
		return nil, errors.New("sourcesadmin: the maximum event age must be positive")
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg}, nil
}

// List writes the audit row of this view, then reads every configured source with its last run and its cooldown. The
// audit comes first and a failed audit refuses the view (ARCHITECTURE §16), as for the Overview.
func (s *Service) List(ctx context.Context, admin uuid.UUID) (Sources, error) {
	q := store.New(s.cfg.Pool)

	if _, err := q.CreateAdminAuditEntry(ctx, auditEntry(admin, actionView, targetView, "", reasonView)); err != nil {
		return Sources{}, fmt.Errorf("sourcesadmin: audit the view: %w", err)
	}

	set, lim, err := s.active(ctx)
	if err != nil {
		return Sources{}, err
	}

	runs, err := q.AdminSourceRuns(ctx)
	if err != nil {
		return Sources{}, fmt.Errorf("sourcesadmin: reading the runs: %w", err)
	}

	last, err := q.LastSourceReruns(ctx)
	if err != nil {
		return Sources{}, fmt.Errorf("sourcesadmin: reading the last re-runs: %w", err)
	}

	now := s.cfg.Now()
	cooldown := set.Global.Admin.SourceRerunCooldown()
	out := Sources{GeneratedAt: now.UTC(), CooldownHours: int(cooldown / time.Hour)}
	sites := set.SiteStates()

	for _, l := range lim.Sources() {
		out.Sources = append(out.Sources, s.statusOf(l, sites[l.Key].Note, runs, last, cooldown, now))
	}

	return out, nil
}

// statusOf is one source's row: its run, its cooldown and, while it is enabled, the state of its last re-run.
func (s *Service) statusOf(
	l source.SourceLimit, note string, runs []store.AdminSourceRunsRow, last []store.LastSourceRerunsRow,
	cooldown time.Duration, now time.Time,
) Status {
	st := Status{Source: l.Key, Enabled: l.Enabled, Note: note}

	var run *store.AdminSourceRunsRow

	for i, r := range runs {
		if r.Source == l.Key {
			row := metrics.SourceFromRun(r, now, s.cfg.IngestTimeout)
			row.Enabled, row.Note = l.Enabled, note
			st.Run, run = &row, &runs[i]
		}
	}

	for _, r := range last {
		if r.Source.String == l.Key {
			st.NextRerunAt = cooldownEnd(r.LastAt.Time, cooldown, now)

			if l.Enabled {
				st.Rerun = s.rerunState(r.LastAt.Time, run, now)
			}
		}
	}

	return st
}

// rerunState derives what a source's last accepted re-run (at requested) is doing from the source's run row (nil: it
// never ran): the run began after the request and is unfinished (running) or finished (nothing to show: the row shows
// the new last run); with no run begun since, the request is starting until the ingest queue's maximum event age has
// passed, and dropped from then on (the queue discarded it). Any later run of the source, a scheduled one too, ends a
// dropped state.
func (s *Service) rerunState(requested time.Time, run *store.AdminSourceRunsRow, now time.Time) *Rerun {
	out := &Rerun{RequestedAt: requested.UTC()}

	switch {
	case run != nil && run.StartedAt.Valid && !run.StartedAt.Time.Before(requested):
		if run.FinishedAt.Valid || metrics.Interrupted(*run, now, s.cfg.IngestTimeout) {
			return nil
		}

		out.State = RerunRunning
	case now.Before(requested.Add(s.cfg.MaxEventAge)):
		out.State = RerunStarting
	default:
		out.State = RerunDropped
	}

	return out
}

// Rerun starts collection for one source, in one transaction: lock the source, check the key, the source's state and
// its cooldown, start, write the audit row, commit. A start that fails rolls everything back, so a run that did not
// start leaves no audit row and uses no cooldown. It returns when the next re-run of the source is allowed (nil with
// no cooldown).
func (s *Service) Rerun(ctx context.Context, admin uuid.UUID, key string) (*time.Time, error) {
	set, lim, err := s.active(ctx)
	if err != nil {
		return nil, err
	}

	enabled, known := enabledSource(lim, key)
	if !known {
		return nil, ErrUnknownSource
	}

	if !enabled {
		return nil, &ConflictError{Reason: ReasonDisabled}
	}

	// The key and disabled checks above run before the advisory lock: they only read, so nothing is written or
	// started before checkRerun takes the lock.
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("sourcesadmin: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)
	cooldown := set.Global.Admin.SourceRerunCooldown()

	if err = s.checkRerun(ctx, q, key, cooldown); err != nil {
		return nil, err
	}

	if err = s.cfg.Starter.Start(ctx, key, ""); err != nil {
		s.cfg.Log.ErrorContext(ctx, "source re-run: the run could not be started", "source", key, "err", err)

		return nil, ErrUnavailable
	}

	next, err := s.record(ctx, tx, admin, key, cooldown)
	if err != nil {
		// The run has started and the audit row could not be written: say so where an operator will see it.
		s.cfg.Log.ErrorContext(ctx, "source re-run: re-run started but not audited", "source", key, "err", err)

		return nil, fmt.Errorf("sourcesadmin: audit the re-run: %w", err)
	}

	return next, nil
}

// record writes the re-run's audit row and commits, and returns when the next re-run is allowed (nil: no cooldown).
func (s *Service) record(
	ctx context.Context, tx pgx.Tx, admin uuid.UUID, key string, cooldown time.Duration,
) (*time.Time, error) {
	audit := auditEntry(admin, actionRerun, targetSource, key, reasonRerun)
	audit.DetailsJson = []byte(fmt.Sprintf(`{"cooldown_hours":%d}`, int(cooldown/time.Hour)))

	row, err := store.New(tx).CreateAdminAuditEntry(ctx, audit)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}

	if cooldown == 0 {
		return nil, nil //nolint:nilnil // no cooldown means no next time: the caller reports null
	}

	next := row.CreatedAt.Time.Add(cooldown).UTC()

	return &next, nil
}

// checkRerun takes the source's lock and refuses a source that is running or still cooling down. The lock is held
// until the transaction ends, so two admins cannot both pass it.
func (s *Service) checkRerun(ctx context.Context, q *store.Queries, key string, cooldown time.Duration) error {
	if err := q.LockSourceRerun(ctx, key); err != nil {
		return fmt.Errorf("sourcesadmin: lock: %w", err)
	}

	runs, err := q.AdminSourceRuns(ctx)
	if err != nil {
		return fmt.Errorf("sourcesadmin: reading the runs: %w", err)
	}

	now := s.cfg.Now()

	for _, r := range runs {
		if r.Source == key && !r.FinishedAt.Valid && !metrics.Interrupted(r, now, s.cfg.IngestTimeout) {
			return &ConflictError{Reason: ReasonRunning}
		}
	}

	last, err := q.LastSourceRerun(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("sourcesadmin: reading the last re-run: %w", err)
	}

	if next := cooldownEnd(last.Time, cooldown, now); next != nil {
		return &ConflictError{Reason: ReasonCooldown, NextAt: next}
	}

	return nil
}

// active is the active settings set with the admin's pending changes applied, and the source limits read from it, the
// same way the ingest command reads them (v1-41).
func (s *Service) active(ctx context.Context) (*settings.Set, source.Limits, error) {
	base, err := s.cfg.Settings.ActiveSet(ctx)
	if err != nil {
		return nil, source.Limits{}, fmt.Errorf("sourcesadmin: reading the active settings: %w", err)
	}

	overlay, err := settings.LoadOverlay(ctx, store.New(s.cfg.Pool))
	if err != nil {
		return nil, source.Limits{}, fmt.Errorf("sourcesadmin: reading the pending changes: %w", err)
	}

	set := base.WithOverlay(overlay, source.AddRule(base))

	lim, err := source.LimitsFrom(set)
	if err != nil {
		return nil, source.Limits{}, fmt.Errorf("sourcesadmin: reading the source limits: %w", err)
	}

	return set, lim, nil
}

// enabledSource says whether key is a configured source and, if so, whether it is enabled.
func enabledSource(lim source.Limits, key string) (enabled, known bool) {
	for _, l := range lim.Sources() {
		if l.Key == key {
			return l.Enabled, true
		}
	}

	return false, false
}

// cooldownEnd is when a cooldown that began at last ends, or nil when it has already ended (or there is none).
func cooldownEnd(last time.Time, cooldown time.Duration, now time.Time) *time.Time {
	end := last.Add(cooldown).UTC()
	if cooldown == 0 || !end.After(now) {
		return nil
	}

	return &end
}

func auditEntry(admin uuid.UUID, action, targetType, targetID, reason string) store.CreateAdminAuditEntryParams {
	arg := store.CreateAdminAuditEntryParams{
		ID:          pgtype.UUID{Bytes: uuid.New(), Valid: true},
		AdminUserID: pgtype.UUID{Bytes: admin, Valid: true},
		Action:      action, TargetType: targetType, Reason: reason,
	}

	if targetID != "" {
		arg.TargetID = pgtype.Text{String: targetID, Valid: true}
	}

	return arg
}
