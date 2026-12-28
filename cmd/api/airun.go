package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/review"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/platform/lambdarun"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// modeEnv selects what this binary does: unset it serves the API; modeAIRank runs one ranking (the airank Lambda).
const (
	modeEnv    = "TECHLATAM_MODE"
	modeAIRank = "airank"
)

// The hooks the two AI run work packages set (in an init of their own file, so the files stay apart). A nil hook leaves
// that part at 501 (the ranking mode refuses to start). newCVPart is only called when newRankPart is set, because it
// needs the Shared the rank part gives.
var (
	newRankPart func(Base) (airun.RankPart, airun.Shared, error)
	newCVPart   func(Base, airun.Shared) (airun.CVPart, error)
	runAIRank   func(ctx context.Context, base Base, rankingID string) error
	// newTailorPart builds CV tailoring (F22), which shares the rank part's guards, ledger and allowance count.
	newTailorPart func(Base, airun.Shared, airun.RankPart) (httpapi.TailorService, error)
)

// Base is what the AI run parts are built from.
type Base struct {
	Config    *config.Config
	Pool      *pgxpool.Pool
	Queries   *store.Queries
	Validator *schema.Validator
	Profiles  *profile.Service
	Jobs      *jobs.Service
	Settings  *settings.Store
	Source    *settings.AuthSource // the process's one cached reader of the active set
	// Vocabulary is the active settings set's role families and seniority levels: what the profile write checks against
	// and what the CV read tells the model (v1-58).
	Vocabulary profile.Vocabulary
}

// cvLimited gives the profile routes the caller's CV cooldown from the limits policy: an admin has none.
// MCP personal tokens are never admin, so they get the ordinary one.
type cvLimited struct {
	*profile.Service
	policy limits.Policy
}

// airankEvent is the payload of the airank Lambda invocation: only the ranking's id.
type airankEvent struct {
	RankingID string `json:"ranking_id"`
}

// wireAIRun builds the AI run parts and turns on the /v1/ai-run* routes; with no hook set it adds nothing.
func wireAIRun(base Base) ([]httpapi.ServerOption, error) {
	if newRankPart == nil {
		return nil, nil
	}

	rank, shared, err := newRankPart(base)
	if err != nil {
		return nil, fmt.Errorf("ai run: %w", err)
	}

	// The one place the role is read for a review: an admin gets no prompt and no review (F12).
	mayReview := func(u airun.User) bool { return !u.Admin }
	service := airun.Service{Rank: rank, Review: review.New(base.Queries, mayReview, slog.Default())}

	if newCVPart != nil {
		if service.CV, err = newCVPart(base, shared); err != nil {
			return nil, fmt.Errorf("ai run: %w", err)
		}
	}

	opts := []httpapi.ServerOption{
		httpapi.WithAIRun(service), httpapi.WithAdminReviews(review.Admin{Q: base.Queries}),
		httpapi.WithAPITimeout(base.Config.APITimeout),
	}

	if newTailorPart != nil {
		tailoring, err := newTailorPart(base, shared, rank)
		if err != nil {
			return nil, fmt.Errorf("ai run: %w", err)
		}

		opts = append(opts, httpapi.WithTailor(tailoring))
	}

	return opts, nil
}

// serveAIRank runs the Lambda handler that ranks one run; the API never serves in this mode.
func serveAIRank(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger) error {
	if runAIRank == nil {
		return errors.New("api: TECHLATAM_MODE=airank but ranking is not built")
	}

	base, err := newBase(cfg, pool)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}

	lambdarun.StartWithEvent(func(ctx context.Context, e airankEvent) error {
		if err := runAIRank(ctx, base, e.RankingID); err != nil {
			logger.Error("airank: run failed", "error", err)

			return err
		}

		return nil
	})

	return nil
}

// newBase builds the services the API and the ranking mode both need.
func newBase(cfg *config.Config, pool *pgxpool.Pool) (Base, error) {
	validator, err := schema.New()
	if err != nil {
		return Base{}, fmt.Errorf("schemas: %w", err)
	}

	settingsStore := settings.NewStore(pool, validator)

	src, err := newSettingsSource(pool)
	if err != nil {
		return Base{}, err
	}
	// The scoring file comes from the active settings set (admin load-data / refresh-config), read on first use.
	scoring := settings.NewScoringFrom(src)
	ranker := scoring.Config

	profiles := profile.NewService(
		pool, validator,
		time.Duration(cfg.ProfileCVCooldownDays)*24*time.Hour,
		time.Duration(cfg.ProfileCorrectionWindowHours)*time.Hour,
	).WithVocabulary(scoring.Vocabulary) // role families and seniority come from the active set (v1-46)

	return Base{
		Config:    cfg,
		Pool:      pool,
		Queries:   store.New(pool),
		Validator: validator,
		Profiles:  profiles,
		Jobs: jobs.NewService(
			store.New(pool),
			profiles,
			ranker,
		),
		Settings:   settingsStore,
		Source:     src,
		Vocabulary: scoring.Vocabulary,
	}, nil
}

// limitsPolicy is the one limits policy of the API: every cap an admin skips is read from it (ARCHITECTURE §16).
func limitsPolicy(cfg *config.Config) limits.Policy {
	return limits.NewPolicy(cfg.AddedJobsDailyLimit, cfg.AddedJobsTotalLimit).
		WithAIRunsPerMonth(cfg.AIRunsPerMonth).
		WithTailoringsPerMonth(cfg.TailoringsPerMonth).
		WithRateLimits(cfg.APICallsPerMinute, cfg.MCPCallsPerHour, cfg.MCPJobsPerDay).
		WithUserMCPLimits(cfg.MCPCallsPerHourPerUser, cfg.MCPJobsPerDayPerUser).
		WithCVCooldown(
			time.Duration(cfg.ProfileCVCooldownDays)*24*time.Hour,
			time.Duration(cfg.ProfileCorrectionWindowHours)*time.Hour,
		)
}

func (c cvLimited) limited(ctx context.Context) context.Context {
	id, ok := auth.FromContext(ctx)
	admin := ok && id.Admin && id.Method == auth.MethodSession

	return profile.WithLimits(ctx, c.policy.For(admin))
}

func (c cvLimited) PutCV(
	ctx context.Context, userID uuid.UUID, body json.RawMessage, src profile.Source,
) (profile.Result, error) {
	return c.Service.PutCV(c.limited(ctx), userID, body, src)
}

func (c cvLimited) PutPreferences(ctx context.Context, userID uuid.UUID, body json.RawMessage) (profile.Result, error) {
	return c.Service.PutPreferences(c.limited(ctx), userID, body)
}

// isAIRankMode reports whether this process is the airank Lambda.
func isAIRankMode() bool { return os.Getenv(modeEnv) == modeAIRank }
