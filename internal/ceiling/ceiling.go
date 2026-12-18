// Package ceiling is the automatic service pause at the cost ceiling (ARCHITECTURE §16 "Spend ceiling", v1-39).
//
// When this UTC month's spend (the AWS Budgets actual spend plus the AI ledger) reaches the configured ceiling, one
// row goes into cost_ceiling_trips and the service is paused for every API and MCP instance until an admin resumes
// it. The decision reads no role: an admin is paused like everyone else.
//
// Three rules the tests pin:
//   - A spend that cannot be read never pauses and never resumes (fail safe): the check logs an error and stops.
//   - A trip never ends by itself: not when the spend falls, not at a month change, not after a read failure. Only
//     Resume ends it, and only for an admin who writes the audit row in the same transaction.
//   - After a resume no second trip is recorded for the rest of that UTC month.
package ceiling

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// SpendSource says what AWS charged this UTC month, in USD (internal/platform/budgets in production).
type SpendSource interface {
	MonthSpendUSD(ctx context.Context) (float64, error)
}

// Trip is one cost-ceiling trip: the UTC month it belongs to, when it happened and what the spend and the ceiling were.
type Trip struct {
	Month      time.Time
	TrippedAt  time.Time
	SpendUSD   float64
	CeilingUSD float64
}

// Config wires a Service.
type Config struct {
	// Pool is the database; required.
	Pool Pool
	// AWS and AISpend read the month's spend. Both nil (the MCP server, ingestion) means the service only reads the
	// trip state and never checks. A check also needs CeilingUSD above zero (FR-007).
	AWS     SpendSource
	AISpend func(ctx context.Context) (float64, error)
	// CeilingUSD is COST_CEILING_USD; zero means no automatic pause.
	CeilingUSD float64
	// StateTTL is how long the trip state is reused before the database is read again (60 s in production); zero
	// reads it on every call.
	StateTTL time.Duration
	// CheckEvery is the least time between two spend checks of this instance (the API passes the Budgets interval).
	CheckEvery time.Duration
	// Log defaults to slog.Default(); Now to time.Now.
	Log *slog.Logger
	Now func() time.Time
}

// Pool is the database the service reads and writes: *pgxpool.Pool fits.
type Pool interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// trips is the three trip queries the pause decision needs. *store.Queries implements it.
type trips interface {
	GetOpenCeilingTrip(ctx context.Context) (store.GetOpenCeilingTripRow, error)
	CeilingTripExistsForMonth(ctx context.Context, arg store.CeilingTripExistsForMonthParams) (bool, error)
	InsertCeilingTrip(ctx context.Context, arg store.InsertCeilingTripParams) (int64, error)
}

// Service answers "is the service paused by the cost ceiling?" and ends a trip.
type Service struct {
	cfg  Config
	pool Pool
	q    trips

	// mu guards the cache and the check clock. It is held across the database read and the spend read: both are
	// bounded (the Budgets call has its own timeout), and one reader refreshing is cheaper than twenty.
	// ponytail: one lock per instance; split the read from the cache if a slow refresh ever shows in latency.
	mu        sync.Mutex
	loaded    bool
	loadedAt  time.Time
	open      *Trip
	lastCheck time.Time
	checked   bool
}

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Pool == nil {
		return nil, errors.New("ceiling: a database is required")
	}

	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg, pool: cfg.Pool, q: store.New(cfg.Pool)}, nil
}

// Paused reports whether an unresolved trip exists. It serves a cache of the trip state for StateTTL; when there is no
// trip and a check is due, it runs the check first. A database read that fails keeps the last answer (a failure
// never resumes the service) and logs a warning without the database's text.
func (s *Service) Paused(ctx context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.cfg.Now()
	if s.loaded && now.Sub(s.loadedAt) < s.cfg.StateTTL {
		return s.open != nil
	}

	open, err := s.readOpen(ctx)
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "cost ceiling: the pause state could not be read; keeping the last answer")

		s.loaded, s.loadedAt = true, now // one warning per TTL, not one per request

		return s.open != nil
	}

	if open == nil && s.checkDue(now) && s.check(ctx, now) {
		if open, err = s.readOpen(context.WithoutCancel(ctx)); err != nil { // the check just wrote it, hang-up or not
			open = nil // the check just ran against this database; a failing read now is the same outage
		}
	}

	s.open, s.loaded, s.loadedAt = open, true, now

	return open != nil
}

// Trip is the open trip read from the database now (no cache), or nil. The admin overview shows it.
func (s *Service) Trip(ctx context.Context) (*Trip, error) { return s.readOpen(ctx) }

func (s *Service) readOpen(ctx context.Context) (*Trip, error) {
	row, err := s.q.GetOpenCeilingTrip(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no open trip is a valid answer
	}

	if err != nil {
		return nil, fmt.Errorf("ceiling: read the open trip: %w", err)
	}

	return &Trip{
		Month: row.Month.Time, TrippedAt: row.TrippedAt.Time, SpendUSD: row.SpendUsd, CeilingUSD: row.CeilingUsd,
	}, nil
}

func (s *Service) checkEnabled() bool {
	return s.cfg.CeilingUSD > 0 && s.cfg.AWS != nil && s.cfg.AISpend != nil
}

// checkDue says whether this instance may run a spend check now: enabled, and the interval has passed.
func (s *Service) checkDue(now time.Time) bool {
	return s.checkEnabled() && (!s.checked || now.Sub(s.lastCheck) >= s.cfg.CheckEvery)
}

// check reads the month's spend and records a trip when it has reached the ceiling. It answers whether the state may
// have changed (a trip written here, or already there for this month), so Paused reads the state again. Every
// failure answers false and is logged: a guess never pauses the service.
func (s *Service) check(ctx context.Context, now time.Time) bool {
	s.lastCheck, s.checked = now, true

	// A client that hangs up must not cancel the check: that would log a false error and delay the next check by an
	// interval. The Budgets source has its own timeout (5 s).
	ctx = context.WithoutCancel(ctx)

	start := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	month := pgtype.Date{Time: start, Valid: true}

	// A month with a trip of its own, or in which an admin resumed one, never trips again (FR-005, Q2).
	exists, err := s.q.CeilingTripExistsForMonth(ctx, store.CeilingTripExistsForMonthParams{
		Month:  month,
		FromAt: pgtype.Timestamptz{Time: start, Valid: true},
		ToAt:   pgtype.Timestamptz{Time: start.AddDate(0, 1, 0), Valid: true},
	})
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "cost ceiling: the month's trip could not be looked up; not pausing")

		return false
	}

	if exists {
		return true // a trip another instance wrote a moment ago is open: Paused reads the state again
	}

	spend, ok := s.monthSpend(ctx)
	if !ok || spend < s.cfg.CeilingUSD {
		return false
	}

	n, err := s.q.InsertCeilingTrip(ctx, store.InsertCeilingTripParams{
		Month: month, SpendUsd: spend, CeilingUsd: s.cfg.CeilingUSD,
	})
	if err != nil {
		s.cfg.Log.ErrorContext(ctx, "cost ceiling: the trip could not be recorded")

		return false
	}

	if n == 1 { // 0: another instance recorded this month's trip first
		s.cfg.Log.WarnContext(ctx, "cost ceiling reached; service paused",
			"spend_usd", spend, "ceiling_usd", s.cfg.CeilingUSD)
	}

	return true
}

// monthSpend is the AWS actual spend plus the AI ledger. ok is false when either could not be read: the log line
// names which source, never the provider's error text.
func (s *Service) monthSpend(ctx context.Context) (float64, bool) {
	aws, err := s.cfg.AWS.MonthSpendUSD(ctx)
	if err != nil {
		s.cfg.Log.ErrorContext(ctx, "cost ceiling: this month's spend could not be read; not pausing", "source", "aws")

		return 0, false
	}

	ai, err := s.cfg.AISpend(ctx)
	if err != nil {
		s.cfg.Log.ErrorContext(ctx, "cost ceiling: this month's spend could not be read; not pausing", "source", "ai")

		return 0, false
	}

	return aws + ai, true
}

// Resume ends the open trip in one transaction: the trip row gets who resumed it and when, then audit runs inside the
// same transaction, and a failure of either rolls both back. With no open trip it returns false and writes nothing.
// On success the cache is dropped, so this instance serves again at once; the others do within StateTTL.
func (s *Service) Resume(
	ctx context.Context, admin uuid.UUID, audit func(context.Context, *store.Queries, Trip) error,
) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("ceiling: begin resume: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	row, err := q.ResumeCeilingTrip(ctx, store.ResumeCeilingTripParams{
		ResumedAt: pgtype.Timestamptz{Time: s.cfg.Now(), Valid: true}, AdminID: pgtype.UUID{Bytes: admin, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.forget()

		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("ceiling: resume: %w", err)
	}

	if err = audit(
		ctx,
		q,
		Trip{Month: row.Month.Time, SpendUSD: row.SpendUsd, CeilingUSD: row.CeilingUsd},
	); err != nil {
		return false, fmt.Errorf("ceiling: audit the resume: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("ceiling: commit resume: %w", err)
	}

	s.forget()

	return true, nil
}

// forget drops the cached trip state, so the next Paused reads the database.
func (s *Service) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.loaded, s.open = false, nil
}
