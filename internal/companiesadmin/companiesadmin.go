// Package companiesadmin is the admin "Companies and sources" page (v1-41, F11): every ATS company the service knows
// of with its status and job counts, adding, activating and disabling companies, switching a source on or off, a
// one-company Check, and the export of the pending changes for the data repo.
//
// The changes an admin makes are rows in company_overrides and source_overrides (the pending-changes layer of
// internal/settings/overlay.go); the data repo stays the source of record. Every write is one transaction: the
// change, then its admin_audit row, then commit, so a refused action leaves neither. The one-company Check starts the
// ingest function with the source key and the board id, both validated against the configured set and the companies
// table first (AGENTS.md exception 7).
package companiesadmin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/platform/ingestrun"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Audit values (admin_audit: action, target_type and reason are all required).
const (
	actionView     = "companies.view"
	actionExport   = "companies.export"
	actionAdd      = "company.add"
	actionActivate = "company.activate"
	actionDisable  = "company.disable"
	actionCheck    = "company.check"
	actionSrcOn    = "source.enable"
	actionSrcOff   = "source.disable"

	targetCompanies = "companies"
	targetCompany   = "company"
	targetSource    = "source"

	reasonView   = "admin companies"
	reasonExport = "admin companies export"
	reasonChange = "pending change"
	reasonCheck  = "manual check"
)

// siteKindATS is the kind of a site whose companies the page lists.
const siteKindATS = "ats"

// Why a Check is refused with a conflict.
const (
	ReasonCooldown = "cooldown"
	ReasonRunning  = "running"
	ReasonDisabled = "disabled"
)

// Check states.
const (
	CheckStarting = "starting"
	CheckDropped  = "dropped"
)

// Errors a handler maps to a status.
var (
	// ErrNotFound is a target or a source the service does not know.
	ErrNotFound = errors.New("companiesadmin: not found")
	// ErrExists is a company that is already a target or already known.
	ErrExists = errors.New("companiesadmin: the company already exists")
	// ErrHostSite is an action that could add a host to the fetch allowlist: a site whose company ids are hosts.
	ErrHostSite = errors.New("companiesadmin: the site names hosts as company ids")
	// ErrMultiMatch is a company the data repo holds in an entry with several matches: its enabled cannot be changed
	// for one match alone, so a pending change would never settle.
	ErrMultiMatch = errors.New("companiesadmin: the company matches several entries of the data repo")
	// ErrUnavailable is a Check that could not be started; nothing was recorded.
	ErrUnavailable = errors.New("companiesadmin: the run could not be started")
)

// InvalidError is a request field that is not valid; Field is "name", "source" or "board".
type InvalidError struct{ Field string }

// ConflictError is a Check refused for now: Reason says why, NextAt (cooldown only) when it will be allowed.
type ConflictError struct {
	Reason string
	NextAt *time.Time
}

// Settings gives the active settings set. *settings.AuthSource implements it.
type Settings interface {
	ActiveSet(ctx context.Context) (*settings.Set, error)
}

// Config wires a Service. Pool, Settings, Starter, Schemas and Log are required.
type Config struct {
	Pool     *pgxpool.Pool
	Settings Settings
	Starter  ingestrun.Starter
	Schemas  *schema.Validator
	// IngestTimeout is the ingest run's own time limit: zero means unknown, and then no run is called interrupted.
	IngestTimeout time.Duration
	// MaxEventAge is how long the ingest function's queue keeps an async invoke before dropping it
	// (INGEST_MAX_EVENT_AGE_SECONDS); required, so a queued Check that never started can be told from one that will.
	MaxEventAge time.Duration
	Log         *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service reads the companies and applies the admin's changes.
type Service struct{ cfg Config }

// state is the active settings set, the admin's pending changes and the set with them applied.
type state struct {
	base    *settings.Set    // the active set as the data repo holds it
	set     *settings.Set    // base with the overlay applied: what the next run reads
	overlay settings.Overlay // every stored override
	pending settings.Overlay // the overrides that still differ from base
}

func (e *InvalidError) Error() string { return "companiesadmin: invalid " + e.Field }

func (e *ConflictError) Error() string { return "companiesadmin: check refused: " + e.Reason }

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Pool == nil || cfg.Settings == nil || cfg.Starter == nil || cfg.Schemas == nil || cfg.Log == nil {
		return nil, errors.New("companiesadmin: a pool, settings, a starter, the schemas and a logger are required")
	}

	if cfg.MaxEventAge <= 0 {
		return nil, errors.New("companiesadmin: the maximum event age must be positive")
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg}, nil
}

// load reads the active set and the overlay.
func (s *Service) load(ctx context.Context) (state, error) {
	base, err := s.cfg.Settings.ActiveSet(ctx)
	if err != nil {
		return state{}, fmt.Errorf("companiesadmin: reading the active settings: %w", err)
	}

	overlay, err := settings.LoadOverlay(ctx, store.New(s.cfg.Pool))
	if err != nil {
		return state{}, fmt.Errorf("companiesadmin: reading the pending changes: %w", err)
	}

	return state{
		base: base, set: base.WithOverlay(overlay, base.AddRule()), overlay: overlay,
		pending: overlay.Pending(base),
	}, nil
}

// inTx runs change and then writes the audit row in one transaction, and returns the audit row's time. A change that
// returns an error rolls everything back: the audit row is never written for a refused or failed action.
func (s *Service) inTx(
	ctx context.Context, entry store.CreateAdminAuditEntryParams, change func(q *store.Queries) error,
) (time.Time, error) {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("companiesadmin: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	if err = change(q); err != nil {
		return time.Time{}, err
	}

	row, err := q.CreateAdminAuditEntry(ctx, entry)
	if err != nil {
		return time.Time{}, fmt.Errorf("companiesadmin: audit: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return time.Time{}, fmt.Errorf("companiesadmin: commit: %w", err)
	}

	return row.CreatedAt.Time, nil
}

// cooldownEnd is when a cooldown that began at last ends, or nil when it has already ended (or there is none).
func cooldownEnd(last time.Time, cooldown time.Duration, now time.Time) *time.Time {
	end := last.Add(cooldown).UTC()
	if cooldown == 0 || !end.After(now) {
		return nil
	}

	return &end
}

func targetID(site, board string) string { return site + "/" + board }

func auditEntry(admin uuid.UUID, action, targetType, id, reason string) store.CreateAdminAuditEntryParams {
	arg := store.CreateAdminAuditEntryParams{
		ID:          pgtype.UUID{Bytes: uuid.New(), Valid: true},
		AdminUserID: pgtype.UUID{Bytes: admin, Valid: true},
		Action:      action, TargetType: targetType, Reason: reason,
	}

	if id != "" {
		arg.TargetID = pgtype.Text{String: id, Valid: true}
	}

	return arg
}
