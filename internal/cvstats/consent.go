// Package cvstats is CV statistics (F15): the person's consent to be counted, and the admin figures computed on
// request from the people who gave it. Nothing is stored for the purpose, so a withdrawal only appends the withdrawal
// record and the next computation leaves the person out.
package cvstats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// ErrNotConfigured means no consent text version is set, so the consent cannot be shown or given. A withdrawal still
// works.
var ErrNotConfigured = errors.New("cvstats: no consent text version is configured")

// Store is every read and write the service needs. *store.Queries implements it.
type Store interface {
	usage.Auditor
	LatestCVStatisticsConsent(ctx context.Context, userID pgtype.UUID) (store.LatestCVStatisticsConsentRow, error)
	InsertCVStatisticsConsent(ctx context.Context, arg store.InsertCVStatisticsConsentParams) error
	CVStatisticsConsentingAt(ctx context.Context, arg store.CVStatisticsConsentingAtParams) (int64, error)
	CVStatisticsUsers(ctx context.Context, excluded []string) (int64, error)
	CVStatisticsApplications(
		ctx context.Context, arg store.CVStatisticsApplicationsParams,
	) ([]store.CVStatisticsApplicationsRow, error)
}

// Config wires a Service. Store, Version, Excluded, MinGroup, MaxPersonShare and Vocabulary are required.
type Config struct {
	Store Store
	// Version is the consent text version in force now, read on every call so a settings refresh takes effect; empty
	// means the consent is unavailable.
	Version func(ctx context.Context) string
	// Excluded is the lower-cased emails of the admins and test accounts, left out of every figure; an error refuses
	// the report.
	Excluded func(ctx context.Context) ([]string, error)
	// MinGroup is cv_statistics_min_group: the fewest people a group may show.
	MinGroup func(ctx context.Context) int
	// MaxPersonShare is cv_statistics_max_person_share: the most one person may make up of a group's applications, in
	// percent. The service never uses more than 50 whatever this returns.
	MaxPersonShare func(ctx context.Context) int
	// Vocabulary is the role-family keys and seniority levels of the active settings set: the only values the
	// role-family and seniority groups count (v1-46); a failure refuses the report.
	Vocabulary func(ctx context.Context) (families, seniority []string, err error)
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service is the consent and the statistics.
type Service struct{ cfg Config }

// ConsentState is the caller's consent, in the response shape of the AI run's (AIRunConsent).
type ConsentState struct {
	Granted            bool       `json:"granted"`
	TextVersion        *string    `json:"text_version,omitempty"`
	CurrentTextVersion string     `json:"current_text_version"`
	GrantedAt          *time.Time `json:"granted_at,omitempty"`
}

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil || cfg.Version == nil || cfg.Excluded == nil || cfg.MinGroup == nil ||
		cfg.MaxPersonShare == nil ||
		cfg.Vocabulary == nil {
		return nil, errors.New(
			"cvstats: a store, the text version, the excluded list, the minimum group, the person share and the " +
				"vocabulary are required",
		)
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg}, nil
}

// State is the person's consent. With no text version configured it is ErrNotConfigured.
func (s *Service) State(ctx context.Context, userID uuid.UUID) (ConsentState, error) {
	version := s.cfg.Version(ctx)
	if version == "" {
		return ConsentState{}, ErrNotConfigured
	}

	out := ConsentState{CurrentTextVersion: version}

	c, err := s.cfg.Store.LatestCVStatisticsConsent(ctx, pgUUID(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}

	if err != nil {
		return out, fmt.Errorf("cvstats: reading the consent: %w", err)
	}

	out.Granted = c.Granted && c.TextVersion == version
	if out.Granted {
		out.GrantedAt = &c.CreatedAt.Time
	}

	if c.Granted {
		out.TextVersion = &c.TextVersion
	}

	return out, nil
}

// Grant records consent to the current text version (append-only; a grant that is already current adds nothing).
func (s *Service) Grant(ctx context.Context, userID uuid.UUID) error {
	st, err := s.State(ctx, userID)
	if err != nil || st.Granted {
		return err
	}

	return s.insert(ctx, userID, true, st.CurrentTextVersion)
}

// Withdraw appends the withdrawal. It works whether or not a text version is configured: it is the person's right. The
// row carries the current version, else the one last agreed to, else "none".
func (s *Service) Withdraw(ctx context.Context, userID uuid.UUID) error {
	version := s.cfg.Version(ctx)

	if version == "" {
		version = "none"

		if c, err := s.cfg.Store.LatestCVStatisticsConsent(ctx, pgUUID(userID)); err == nil {
			version = c.TextVersion
		}
	}

	return s.insert(ctx, userID, false, version)
}

func (s *Service) insert(ctx context.Context, userID uuid.UUID, granted bool, version string) error {
	err := s.cfg.Store.InsertCVStatisticsConsent(ctx, store.InsertCVStatisticsConsentParams{
		ID: pgUUID(uuid.New()), UserID: pgUUID(userID), Granted: granted, TextVersion: version,
	})
	if err != nil {
		return fmt.Errorf("cvstats: recording the consent: %w", err)
	}

	return nil
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
