// Command api is the HTTP API (docs/ARCHITECTURE.md §3). In v0 it serves
// /healthz, the profile, preferences and job routes, and a declared-but-not-yet-built
// 501 for every other approved route (internal/httpapi).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/addedjobs"
	"github.com/JorgeBoscan/techlatam/internal/airun/grant"
	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/cognito"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/identity"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
	"github.com/JorgeBoscan/techlatam/internal/reports"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// Explicit server timeouts: gosec flags their absence, and NFR-004 allows
// zero findings.
const (
	readTimeout       = 10 * time.Second
	readHeaderTimeout = 5 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
	// refreshWriteMargin is what the settings refresh route leaves for the JSON write after the refresh and its
	// failure audit.
	refreshWriteMargin = 3 * time.Second
)

// requiredSettings is everything the API reads: its log level, its port, a
// database source (DATABASE_URL locally, DATABASE_URL_PARAMETER on AWS), the
// sign-in settings and the two profile limits (the scoring file comes from the
// active settings set in the database). The two Cognito names are listed so the Lambda gets
// them; config.Load makes them mandatory only when AUTH_MODE=aws. ID_TOKEN_TTL_MINUTES is listed so the Lambda
// gets the pool client's token lifetime (the deletion tombstone must outlive it); config.Load defaults it. Nothing
// else is required, so the Lambda needs no made-up values. The three public addresses are named for the OAuth
// endpoints; the OAUTH_* lifetimes are optional and default in config.Load.
var requiredSettings = []string{
	"LOG_LEVEL", "API_PORT", "AUTH_MODE", "COGNITO_USER_POOL_ID", "COGNITO_APP_CLIENT_ID", config.DatabaseSource,
	"PROFILE_CV_COOLDOWN_DAYS", "PROFILE_CORRECTION_WINDOW_HOURS", "ID_TOKEN_TTL_MINUTES",
	"AI_MONTHLY_BUDGET_USD", "COST_CEILING_USD", "COST_ALERT_USD", "INGEST_TIMEOUT_SECONDS",
	"SITE_URL", "API_URL", "MCP_URL", // the OAuth endpoints build their redirects and metadata from these (v0-23)
	// The admin second factor's sealing key: ADMIN_TOTP_KEY locally, ADMIN_TOTP_KEY_PARAMETER on AWS (admin-totp).
	// The API does not start without one, so the admin area is never served without a factor.
	config.AdminTOTPKeySource,
}

// settingsSources holds the one settings source of each pool (v1-76). A process has one pool, so one source: every
// part that reads the active set (admins, the user cap, the pause flag, scoring, the checklist and report cap, the
// public documents) shares its one cache and its one refresh rule, instead of each asking the database for the set
// again. Keyed by pool so a test that builds its own pool gets its own source.
var settingsSources sync.Map // *pgxpool.Pool -> *settings.AuthSource

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

// apiParts is what apiHandler is built from: sign-in, the service pause and every service option.
type apiParts struct {
	authn  httpapi.MiddlewareFunc
	paused func(context.Context) bool
	opts   []httpapi.ServerOption
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, os.Stdout, secrets.ReadParameter)
	stop()
	if err != nil {
		slog.Error("api: exiting", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logOut io.Writer, readParameter parameterReader) error {
	cfg, err := config.Load(requiredSettings...)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}

	logger := newLogger(logOut, cfg.LogLevel)
	slog.SetDefault(logger)

	if err = cfg.ResolveDatabaseURL(ctx, readParameter); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	// db.New opens the pool lazily, so a database that is down does not stop
	// the API from starting or from answering /healthz.
	// Noop unless TRACING_ENABLED and the X-Ray daemon address are set; one tracer for the pool and the handler.
	// Each trace root asks the monthly budget first (cfg.TraceMonthlyCap); the budget reads the pool made below.
	grants := &tracing.LateBudget{}
	tracer := tracing.FromConfig(cfg.TracingEnabled, grants)
	pool, closePool, err := db.NewWithTracer(ctx, cfg, tracer)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	defer closePool()
	grants.Set(store.NewTraceGrants(pool, cfg.TraceMonthlyCap, time.Now))

	if isAIRankMode() {
		return serveAIRank(cfg, pool, logger)
	}

	parts, err := buildAPI(ctx, cfg, pool, readParameter, logger)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}

	handler := tracing.Middleware(
		tracer, apiHandler(store.New(pool), parts.authn, parts.paused, rateLimit(cfg, pool), parts.opts...),
	)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.APIPort),
		Handler:           handler,
		ReadTimeout:       readTimeout,
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	return serve(ctx, httpServer, logger)
}

// buildAPI builds the sign-in, the pause (the manual flag and the cost-ceiling trip, read by the kill switch, the
// overview and the AI guards alike) and the services. It fails at startup, never on a request.
func buildAPI(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	readParameter parameterReader,
	logger *slog.Logger,
) (apiParts, error) {
	src, err := newSettingsSource(pool)
	if err != nil {
		return apiParts{}, err
	}
	authn, err := newAuthn(cfg, pool, src, logger)
	if err != nil {
		return apiParts{}, err
	}
	pause, err := newPauseWiring(ctx, cfg, pool, src, logger)
	if err != nil {
		return apiParts{}, err
	}
	opts, err := allOptions(ctx, cfg, pool, readParameter, src, pause, logger)
	if err != nil {
		return apiParts{}, err
	}

	return apiParts{authn: authn, paused: pause.Paused, opts: opts}, nil
}

// allOptions is every service the API turns on: profiles, jobs, tokens, the account service, the admin resume of the
// automatic pause and, when SETTINGS_REPO is set, the settings refresh.
func allOptions(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	readParameter parameterReader,
	src *settings.AuthSource,
	pause *pauseWiring,
	logger *slog.Logger,
) ([]httpapi.ServerOption, error) {
	opts, err := serviceOptions(cfg, pool)
	if err != nil {
		return nil, err
	}
	accountOpts, err := accountOptions(ctx, cfg, pool, src, logger)
	if err != nil {
		return nil, err
	}
	refreshOpts, err := settingsOptions(cfg, pool, readParameter)
	if err != nil {
		return nil, err
	}
	metricsOpt, err := metricsOptions(cfg, pool, src, pause, logger)
	if err != nil {
		return nil, err
	}
	sourcesOpt, err := sourcesOption(cfg, pool, src, logger)
	if err != nil {
		return nil, err
	}
	companiesOpt, err := companiesOption(cfg, pool, src, logger)
	if err != nil {
		return nil, err
	}
	factorOpt, err := secondFactorOption(ctx, cfg, pool, readParameter)
	if err != nil {
		return nil, err
	}
	usageOpts, err := usageOptions(cfg, pool, src, pause, logger)
	if err != nil {
		return nil, err
	}
	opts = append(opts, metricsOpt, sourcesOpt, companiesOpt, factorOpt, httpapi.WithServiceResume(pause.ceil))
	opts = append(opts, usageOpts...)
	opts = append(opts, accountOpts...)

	return append(opts, refreshOpts...), nil
}

// rateLimit is the API's rate limit as production wires it: the configured limits through the one limits policy, over
// the shared Postgres counters.
func rateLimit(cfg *config.Config, pool *pgxpool.Pool) httpapi.MiddlewareFunc {
	return httpapi.Limits(limitsPolicy(cfg), ratelimit.New(store.New(pool), time.Now))
}

// apiHandler is the one place the middleware order is chosen: httpapi.MiddlewaresWithLimits puts authn outside
// AdminGuard, so the guard always sees the identity authn set. paused is the service pause, the manual flag or the
// cost-ceiling trip (nil: never paused). limit is the rate limit (httpapi.Limits in production; the tests that are
// not about it pass httpapi.NoLimits).
func apiHandler(
	me httpapi.MeStore,
	authn httpapi.MiddlewareFunc,
	paused func(context.Context) bool,
	limit httpapi.MiddlewareFunc,
	opts ...httpapi.ServerOption,
) http.Handler {
	srv := httpapi.NewServer(me, opts...)
	// The admin guard asks the server's own second factor, so no admin route can be mounted without one.
	handler, _ := httpapi.NewHandler(
		srv,
		srv.Counted(httpapi.MiddlewaresWithLimits(authn, paused, srv.FactorStates(), limit))...)
	return answerPreflight(handler)
}

// serviceOptions builds the profile, job, token, Apply kit and report services. The scoring file comes from the
// active settings set (admin load-data / refresh-config), read on the first ranking request.
func serviceOptions(cfg *config.Config, pool *pgxpool.Pool) ([]httpapi.ServerOption, error) {
	base, err := newBase(cfg, pool)
	if err != nil {
		return nil, err
	}

	profiles, jobsSvc, validator := base.Profiles, base.Jobs, base.Validator
	added := addedjobs.New(
		pool, jobsSvc, limitsPolicy(cfg),
		addedjobs.SettingsParsing(pool, validator), validator,
	)
	global := base.Source // the active set's checklist and report cap

	aiRunOpts, err := wireAIRun(base)
	if err != nil {
		return nil, err
	}

	return append([]httpapi.ServerOption{
		httpapi.WithProfiles(cvLimited{Service: profiles, policy: limitsPolicy(cfg)}),
		httpapi.WithJobs(jobsSvc),
		httpapi.WithAddedJobs(added),
		httpapi.WithTokens(auth.NewTokens(base.Queries)),
		httpapi.WithAIGrants(grant.New(pool)),
		httpapi.WithOAuth(newOAuth(cfg, pool)),
		httpapi.WithApplyKit(applykit.NewService(jobsSvc, global)),
		countriesOption(cfg, base),
		coverageOption(cfg, base),
		httpapi.WithReports(
			reports.NewService(pool, jobsSvc, global), reports.RulesURL(cfg.SettingsRepo, cfg.SettingsRef),
		),
	}, aiRunOpts...), nil
}

// newOAuth is the OAuth authorization server for MCP clients; every lifetime and limit comes from configuration.
func newOAuth(cfg *config.Config, pool *pgxpool.Pool) *oauth.Service {
	return oauth.New(pool, oauth.Config{
		APIURL: cfg.APIURL, SiteURL: cfg.SiteURL, MCPURL: cfg.MCPURL,
		AccessTTL: cfg.OAuthAccessTTL, RefreshTTL: cfg.OAuthRefreshTTL, CodeTTL: cfg.OAuthCodeTTL,
		RequestTTL: cfg.OAuthRequestTTL, UnusedClientTTL: cfg.OAuthUnusedClientTTL,
		RegistrationsPerHour: cfg.OAuthRegistrationsPerHour,
	})
}

// answerPreflight answers every OPTIONS under /v1/ with 204 and no body, before authentication and routing. API
// Gateway's ANY /v1/{proxy+} route forwards the browser's CORS preflight here, and its cors_configuration adds the
// CORS headers to our answer; no /v1 operation uses OPTIONS, so nothing else is shadowed.
func answerPreflight(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions && strings.HasPrefix(r.URL.Path, "/v1/") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// accountOptions turns on DELETE /v1/me, GET /v1/me/export and the admin Users routes (list, suggestions, ban and
// unban). One identity provider client serves the deletion and the ban sign-out.
func accountOptions(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	logger *slog.Logger,
) ([]httpapi.ServerOption, error) {
	idp, err := newIdentity(ctx, cfg)
	if err != nil {
		return nil, err
	}

	users := account.NewAdminUsers(
		account.AdminUsersConfig{
			Pool: pool, Admins: adminSource(cfg, src), Signer: idp, SubjectSecret: subjectSecret(cfg), Log: logger,
		},
	)
	limits := httpapi.AdminUsersLimits{SuggestLimit: cfg.AdminSuggestLimit, SuggestPerMinute: cfg.AdminSuggestPerMinute}

	return []httpapi.ServerOption{
		httpapi.WithAccount(newAccountService(cfg, pool, idp, logger)),
		httpapi.WithAdminUsers(users, limits),
	}, nil
}

// adminSource is the one admin decision: authFor gives it to the sign-in middleware and accountOptions to the ban, so
// both refuse the same admins. Dev has the one fixed address; on AWS the admins come from the active settings set.
func adminSource(cfg *config.Config, src *settings.AuthSource) auth.AdminSource {
	if cfg.AuthMode == config.AuthModeDev {
		return auth.NewEmailAdmins(auth.DevAdminEmail)
	}

	return src
}

// newAccountService is the one place the account service is built. TombstoneTTLMinutes is the sign-in token
// lifetime (never zero after config.Load): the same value authAccounts gives the sign-in side.
func newAccountService(
	cfg *config.Config,
	pool *pgxpool.Pool,
	deleter account.IdentityDeleter,
	logger *slog.Logger,
) *account.Service {
	return account.New(account.Config{
		Pool:                pool,
		Deleter:             deleter,
		TombstoneTTLMinutes: cfg.IDTokenTTLMinutes,
		SubjectSecret:       subjectSecret(cfg),
		Log:                 logger,
	})
}

// subjectSecret reads the AI subject-key secret, the one key behind the quota record and the consent receipts the
// account service keeps (v1-26): the same value, so a receipt is found with the Google id the way a quota row is.
func subjectSecret(cfg *config.Config) func(context.Context) (string, error) {
	return secrets.New(cfg, readAIParameter).AISubjectKeySecret
}

// authAccounts is the one place the sign-in side's accounts are built, with the same tombstone lifetime as
// newAccountService.
func authAccounts(cfg *config.Config, pool *pgxpool.Pool, userCap auth.UserCap, logger *slog.Logger) *auth.Accounts {
	return auth.NewAccounts(pool, userCap, logger, auth.WithTombstoneTTL(cfg.IDTokenTTLMinutes))
}

// newDeleter picks the sign-in identity deleter: see newIdentity.
func newDeleter(ctx context.Context, cfg *config.Config) (account.IdentityDeleter, error) {
	return newIdentity(ctx, cfg)
}

// newIdentity picks the identity provider client: Cognito on AWS (the one pool; sign-out for a ban, sign-out and delete
// for an account deletion; AGENTS.md exception 3), a no-op for dev sign-in. Building the client makes no network call.
func newIdentity(ctx context.Context, cfg *config.Config) (account.Identity, error) {
	if cfg.AuthMode != config.AuthModeAWS {
		return identity.Noop{}, nil
	}
	d, err := identity.New(ctx, cfg.CognitoRegion(), cfg.CognitoUserPoolID)
	if err != nil {
		return nil, err
	}

	return d, nil
}

// settingsOptions turns on the admin settings refresh when SETTINGS_REPO is set. The refresher reads the
// token parameter on every run, so a rotated token needs no restart; the fetch is settings/github's.
func settingsOptions(
	cfg *config.Config,
	pool *pgxpool.Pool,
	readParameter parameterReader,
) ([]httpapi.ServerOption, error) {
	if cfg.SettingsRepo == "" {
		return nil, nil
	}
	v, err := schema.New()
	if err != nil {
		return nil, errors.New("the settings schemas cannot be loaded")
	}
	write, run, err := refreshTimeouts(cfg.APITimeout)
	if err != nil {
		return nil, err
	}
	r := &settings.Refresher{
		Store: settings.NewStore(pool, v), Pool: pool, Repo: cfg.SettingsRepo, Ref: cfg.SettingsRef,
		Token: cfg.SettingsToken, TokenParam: cfg.SettingsTokenParam, ReadParam: readParameter, Timeout: run,
	}
	return []httpapi.ServerOption{httpapi.WithSettingsRefresh(r, refreshAge(pool), write)}, nil
}

// refreshTimeouts derives the settings refresh route's write deadline and the refresher's own time limit from the api
// function's timeout, so the answer always reaches the browser before the function is cut: run + failure audit +
// margin = write < apiTimeout. A timeout that leaves no room fails at startup, never on a request.
func refreshTimeouts(apiTimeout time.Duration) (write, run time.Duration, err error) {
	write = apiTimeout - time.Second
	run = write - refreshWriteMargin - settings.FailureAuditTimeout
	if run <= 0 {
		return 0, 0, fmt.Errorf("the settings refresh needs an API timeout over %v; got %v",
			time.Second+refreshWriteMargin+settings.FailureAuditTimeout, apiTimeout)
	}
	return write, run, nil
}

// refreshAge reads how long ago the newest settings refresh attempt was, from the audit trail and on the database's
// clock, so a CLI refresh counts too and the Lambda clock never feeds the cooldown.
func refreshAge(pool *pgxpool.Pool) httpapi.LastRefreshFunc {
	return func(ctx context.Context) (time.Duration, bool, error) {
		ms, err := store.New(pool).SettingsRefreshAgeMs(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return time.Duration(ms) * time.Millisecond, err == nil, err
	}
}

// newAuthn builds the sign-in middleware for the configured mode. It fails at startup, never on a request.
func newAuthn(
	cfg *config.Config, pool *pgxpool.Pool, src *settings.AuthSource, logger *slog.Logger,
) (httpapi.MiddlewareFunc, error) {
	verifier, admins, userCap, err := authFor(cfg, src)
	if err != nil {
		return nil, err
	}
	return auth.Middleware(auth.Config{
		Verifier: verifier,
		Admins:   admins,
		Accounts: authAccounts(cfg, pool, userCap, logger),
		Public:   httpapi.PublicRoutes(),
		Log:      logger,
		Activity: store.New(pool),
	})
}

// newSettingsSource is the active settings set as the API reads it: admins, the user cap and the pause flag all come
// from this one cached source, and so does everything else that reads the set.
func newSettingsSource(pool *pgxpool.Pool) (*settings.AuthSource, error) {
	if src, ok := settingsSources.Load(pool); ok {
		return src.(*settings.AuthSource), nil //nolint:errcheck,forcetypeassert // only this function stores here
	}

	v, err := schema.New()
	if err != nil {
		return nil, errors.New("the settings schemas cannot be loaded")
	}

	src, _ := settingsSources.LoadOrStore(pool, settings.NewAuthSource(settings.NewStore(pool, v)))

	return src.(*settings.AuthSource), nil //nolint:errcheck,forcetypeassert // only this function stores here
}

// authFor picks the verifier, admin source and user cap for AUTH_MODE. Dev login is built only under dev;
// config.Load already refuses dev on AWS, and any other mode is refused here too.
// On AWS the admins and the user cap come from the active settings set (src), read on every call.
func authFor(cfg *config.Config, src *settings.AuthSource) (auth.Verifier, auth.AdminSource, auth.UserCap, error) {
	switch cfg.AuthMode {
	case config.AuthModeDev:
		return auth.DevVerifier{}, adminSource(cfg, src), auth.Uncapped{}, nil
	case config.AuthModeAWS:
		verifier := cognito.New(cognito.Config{
			Region:      cfg.CognitoRegion(),
			UserPoolID:  cfg.CognitoUserPoolID,
			AppClientID: cfg.CognitoAppClientID,
		})
		return verifier, adminSource(cfg, src), src, nil
	default:
		return nil, nil, nil, errors.New("unknown AUTH_MODE")
	}
}

// serve runs httpServer until ctx is cancelled (SIGINT/SIGTERM), then drains
// connections with shutdownTimeout before returning.
func serve(ctx context.Context, httpServer *http.Server, logger *slog.Logger) error {
	serveErr := make(chan error, 1)
	go func() {
		logger.Info("api: listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	logger.Info("api: shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := httpServer.Shutdown(shutdownCtx)
	usage.Shutdown(shutdownCtx) // the last request is answered: write the buffered usage counts
	if err != nil {
		return fmt.Errorf("api: shutdown: %w", err)
	}
	return nil
}

// newLogger builds the structured JSON logger (ARCHITECTURE §17). It never
// receives a secret or a database address: callers pass only the log level,
// and no startup log line carries the address.
func newLogger(out io.Writer, level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	handler := slog.NewJSONHandler(out, &slog.HandlerOptions{Level: lvl})
	return slog.New(handler)
}
