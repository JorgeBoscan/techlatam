// Package rank is the ranking half of the monthly AI run (F12): the guards, the usage ledger, consent, the state and
// result routes, the vote and the job that ranks the user's matches. CV reading is internal/airun/cvread's. Every model
// call goes through airun.LLM after the guards, and is written to the ledger whether it succeeds or not.
package rank

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/platform/invoke"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// TopMatches is how many of the user's best regular matches the AI ranks (FR-009).
	TopMatches = 30
	// StuckAfter is how long a ranking may stay running before the poll calls it failed (NFR-002).
	StuckAfter = 120 * time.Second

	// Error codes of a failed ranking (ai_rankings.error_code).
	codeUnavailable   = "unavailable"
	codeInvalidOutput = "invalid_output"
	codeTimeout       = "timeout"
	codeInternal      = "internal"

	subjectPrefix = "google:"
)

// Refusal reasons the ranking part gives (api/openapi.yaml AIRunRefused).
const (
	ReasonUsed        = "used"
	ReasonPaused      = "paused"
	ReasonBudget      = "budget"
	ReasonNoConsent   = "no_consent"
	ReasonUnavailable = "unavailable"
	ReasonNoMatches   = "no_matches"
	ReasonRunning     = "running"

	ReasonNotEligible   = "not_eligible"
	ReasonNewAccountCap = "new_account_cap"
)

// ErrNoSubject means the person's provider id is unknown, so the monthly allowance cannot be counted: the run is
// refused rather than counted loosely (a deleted and recreated account would get a new run).
var ErrNoSubject = errors.New("rank: no provider id for the subject key")

var googleUserName = regexp.MustCompile(`^Google_(.+)$`)

var _ airun.RankPart = (*Service)(nil)

// Budget is the global monthly AI budget guard (*aibudget.Guard).
type Budget interface {
	Check(ctx context.Context) error
}

// Settings is the active settings set: the pause and the AI models (*settings.AuthSource).
type Settings interface {
	Paused(ctx context.Context) bool
	ActiveGlobal(ctx context.Context) (settings.Global, error)
}

// Matches is the user's ranked jobs (*jobs.Service).
type Matches interface {
	List(ctx context.Context, userID uuid.UUID, q jobs.Query) (jobs.Page, error)
}

// Profiles reads a user's profile and its CV dates (*profile.Service).
type Profiles interface {
	Get(ctx context.Context, userID uuid.UUID) (profile.Result, error)
}

// Deps is everything the ranking part needs; cmd/api builds it from the configuration.
type Deps struct {
	Pool      *pgxpool.Pool
	Queries   *store.Queries
	LLM       airun.LLM
	Secrets   secrets.Secrets
	Settings  Settings
	Budget    Budget
	Matches   Matches
	Profiles  Profiles
	Invoker   invoke.Invoker
	Validator *schema.Validator
	// Policy is the one place the monthly allowance and the admin exemption are decided (internal/limits).
	Policy limits.Policy
	// RankTimeout bounds one ranking call.
	RankTimeout time.Duration
	Log         *slog.Logger
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Service is the ranking part: it implements airun.RankPart, and gives the Shared the CV part is built with.
type Service struct {
	Deps

	purgeMu    sync.Mutex
	purgedWhen string // the UTC month (YYYY-MM) the subject keys of earlier months were last purged in
}

// New returns the ranking part.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}

	if d.Log == nil {
		d.Log = slog.Default()
	}

	return &Service{Deps: d}
}

// Shared is what the CV part is built with: the same model client, ledger and guards.
func (s *Service) Shared() airun.Shared {
	return airun.Shared{LLM: s.LLM, Ledger: Ledger{s}, Guards: Guards{s}, Model: s.ModelEntry}
}

// model is the active settings entry; false when AI is not configured (no ai block, or the set cannot be read).
func (s *Service) model(ctx context.Context) (settings.AIModel, bool) {
	g, err := s.Settings.ActiveGlobal(ctx)
	if err != nil {
		return settings.AIModel{}, false
	}

	return g.AI.ActiveModel()
}

// ModelEntry is airun.Shared.Model: the active model, or the zero entry when AI is not configured.
func (s *Service) ModelEntry() airun.ModelEntry {
	g, err := s.Settings.ActiveGlobal(context.Background())
	if err != nil {
		return airun.ModelEntry{}
	}

	m, ok := g.AI.ActiveModel()
	if !ok {
		return airun.ModelEntry{}
	}

	slugs := make([]string, 0, len(m.Hosts))
	for _, h := range m.Hosts {
		slugs = append(slugs, h.Slug)
	}

	return airun.ModelEntry{
		ID: m.ID, Maker: m.Maker, Hosts: slugs, RetentionCopy: m.RetentionCopy,
		InputUSDPerMTok: m.PricePerM.Input, OutputUSDPerMTok: m.PricePerM.Output,
		ConsentTextVersion: m.ConsentTextVersion, CVReadReasoningEffort: g.AI.CVReadReasoningEffort,
	}
}

// subjectKey is HMAC-SHA256(secret, "google:" + the person's Google id): what counts a person's monthly runs across
// account deletion. The provider id comes from the verified sign-in token (Claims.ExternalID), with the `Google_<id>`
// user name as the fallback; the raw id is never stored or logged.
func (s *Service) subjectKey(ctx context.Context, user airun.User) ([]byte, error) {
	id := externalID(ctx, user)
	if id == "" {
		return nil, ErrNoSubject
	}

	secret, err := s.Secrets.AISubjectKeySecret(ctx)
	if err != nil {
		return nil, err
	}

	if secret == "" {
		return nil, ErrNoSubject
	}

	return SubjectKey(secret, id), nil
}

// SubjectKey makes the subject key from the secret and a provider id.
func SubjectKey(secret, externalID string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(subjectPrefix + externalID))

	return mac.Sum(nil)
}

func externalID(ctx context.Context, user airun.User) string {
	if id, ok := auth.FromContext(ctx); ok && id.Method == auth.MethodSession && id.ExternalID != "" {
		return id.ExternalID
	}

	if m := googleUserName.FindStringSubmatch(user.Username); m != nil {
		return m[1]
	}

	return ""
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func toUUID(id pgtype.UUID) uuid.UUID { return uuid.UUID(id.Bytes) }

// monthStart is the first instant of now's UTC month.
func monthStart(now time.Time) time.Time {
	n := now.UTC()

	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
}
