//go:build !stdio

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/addedjobs"
	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
	"github.com/JorgeBoscan/techlatam/internal/reports"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// Explicit net/http.Server timeouts: an MCP server with none of these set
// is a gosec finding (G112, slowloris) and a real resource exposure. These
// bound the HTTP listener; internal/mcpserver already bounds the request
// body size independently of this listener, so a Lambda adapter reusing
// that handler is bounded the same way without these net/http.Server-specific
// fields.
//
// writeTimeout: the MCP transport is stateless with JSON responses, so there
// is no long-lived stream and every answer is one short response. 30 s stays
// above the mcp Lambda timeout (at most 29 s, infra/modules/api/variables.tf
// mcp_timeout), so a normal call is never cut here before the function's own
// timeout would cut it.
//
// http.TimeoutHandler is deliberately not used to bound this instead: its
// timeoutWriter buffers every Write and implements neither Flush nor Unwrap.
// Do not add it back under gosec pressure.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// listenHost is the only address the server listens on. The web adapter in
// front of it runs in the same function and reaches it here; nothing else
// may. mcpPath is the only path served, whatever path MCP_URL has.
const (
	listenHost = "127.0.0.1"
	mcpPath    = "/mcp"
)

// pauseStateTTL is how long this server reuses the trip state before reading the database again (NFR-002).
const pauseStateTTL = time.Minute

// requiredSettings is everything the MCP server reads: its port, its public
// address (its hostname, and the resource named in the OAuth metadata), the API address (the OAuth issuer), the
// sign-in mode, a database source
// (DATABASE_URL locally, DATABASE_URL_PARAMETER on AWS) and the two profile
// limits. The scoring file comes from the active settings set in the database. Nothing else is required,
// so the Lambda needs no made-up values.
var requiredSettings = []string{
	"MCP_PORT", "MCP_URL", "API_URL", "AUTH_MODE", config.DatabaseSource,
	"PROFILE_CV_COOLDOWN_DAYS", "PROFILE_CORRECTION_WINDOW_HOURS",
}

// settingsSources holds the one settings source of each pool (v1-76). A process has one pool, so one source: the pause
// flag, the usage exclusion list, the admin list, scoring and the checklist and report cap share its one cache and its
// one refresh rule, instead of each asking the database for the set again. Keyed by pool so a test gets its own.
var settingsSources sync.Map // *pgxpool.Pool -> *settings.AuthSource

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, os.Stdout, secrets.ReadParameter)
	stop()
	if err != nil {
		slog.Error("mcp: exiting", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logOut io.Writer, readParameter parameterReader) error {
	cfg, err := config.Load(requiredSettings...)
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	// config.Load already validated MCP_URL has a scheme and a host.
	mcpURL, err := url.Parse(cfg.MCPURL)
	if err != nil {
		return fmt.Errorf("mcp: invalid MCP_URL: %w", err)
	}

	if err = cfg.ResolveDatabaseURL(ctx, readParameter); err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	// db.New opens the pool lazily, so a database that is down does not stop the server from starting.
	// Noop unless TRACING_ENABLED and the X-Ray daemon address are set; one tracer for pool, tools and handler.
	// Each trace root asks the monthly budget first (cfg.TraceMonthlyCap); the budget reads the pool made below.
	grants := &tracing.LateBudget{}
	tracer := tracing.FromConfig(cfg.TracingEnabled, grants)
	pool, closePool, err := db.NewWithTracer(ctx, cfg, tracer)
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	defer closePool()
	grants.Set(store.NewTraceGrants(pool, cfg.TraceMonthlyCap, time.Now))

	services, err := newServices(cfg, pool)
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}

	services.Tracer = tracer
	logger := newLogger(logOut)
	slog.SetDefault(logger) // the tools log through the package-level slog (the SLO lines): same JSON, same sink
	paused, err := newPauseSource(pool, logger)
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	srv := newHTTPServer(cfg, mcpURL, services, pool, paused, logger)
	// Outermost, so the MCP handler and the tools run inside the request span.
	srv.Handler = tracing.Middleware(tracer, srv.Handler)

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(listenHost, strconv.Itoa(cfg.MCPPort)))
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}

	logListening(logger, cfg, listener)

	return serve(ctx, logger, srv, listener)
}

// logListening says where and how the server listens.
func logListening(logger *slog.Logger, cfg *config.Config, listener net.Listener) {
	logger.Info("mcp: listening",
		"transport", "streamable-http",
		"addr", listener.Addr().String(),
		"path", mcpPath,
		"auth_mode", cfg.AuthMode,
		"server_name", serverName,
		"server_version", serverVersion,
		"registered_tools", len(mcpserver.ToolNames()),
	)
}

// settingsSource is the pool's one source of the active settings set.
func settingsSource(pool *pgxpool.Pool) (*settings.AuthSource, error) {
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

// newPauseSource is the service pause as the MCP server reads it (ARCHITECTURE §16): the manual flag of the active
// settings set, read the way the API reads it, or an open cost-ceiling trip. The trip is read from its stored state
// only: this server has no spend source, so it makes no Budgets call and never writes a trip (the API decides).
func newPauseSource(pool *pgxpool.Pool, logger *slog.Logger) (func(context.Context) bool, error) {
	src, err := settingsSource(pool)
	if err != nil {
		return nil, err
	}

	ceil, err := ceiling.New(ceiling.Config{Pool: pool, StateTTL: pauseStateTTL, Log: logger})
	if err != nil {
		return nil, err
	}

	manual := src.Paused

	return func(ctx context.Context) bool { return manual(ctx) || ceil.Paused(ctx) }, nil
}

// newHTTPServer builds the listener's server: the pause switch outermost (while paused every request gets 503, with
// no allowlist), then the sign-in gate, the hostname check and the MCP handler on mcpPath only. Every tool call is
// counted in metrics_daily.
func newHTTPServer(
	cfg *config.Config,
	mcpURL *url.URL,
	services *mcpserver.Services,
	pool *pgxpool.Pool,
	paused func(context.Context) bool,
	logger *slog.Logger,
) *http.Server {
	return httpServerCounting(cfg, mcpURL, services, pool, paused, logger, newUsageCounter(cfg, pool, logger))
}

// httpServerCounting is newHTTPServer with the usage counter given (nil counts nothing), so a test can watch it.
func httpServerCounting(
	cfg *config.Config,
	mcpURL *url.URL,
	services *mcpserver.Services,
	pool *pgxpool.Pool,
	paused func(context.Context) bool,
	logger *slog.Logger,
	counter *usage.Counter,
) *http.Server {
	mcpCfg := mcpserver.Config{
		Name: serverName, Version: serverVersion, Services: services,
		// The tool is noted for the request counter, which writes it with the request in one statement.
		CountTool: usage.NoteTool,
		IsAdmin:   newAdminCheck(cfg, pool, logger),
	}
	if counter == nil {
		// Without the usage counter the overview's call total is still written, by itself.
		mcpCfg.CountCall = metrics.MCPCallCounter(store.New(pool), logger)
	}

	mux := http.NewServeMux()
	mux.Handle(mcpPath, mcpserver.AcceptHostname(mcpURL.Hostname(), mcpserver.New(mcpCfg)))

	gate := mcpserver.Authenticate(cfg.AuthMode, auth.NewTokens(store.New(pool)),
		httpapi.NoteIdentity(mux), mcpserver.WithMetadataURL(mcpserver.MetadataURL(cfg.MCPURL)))
	if counter != nil {
		// Around the sign-in gate, so a refused request is counted too; an excluded account is not counted.
		gate = httpapi.CountRequests(counter, "mcp")(gate)
	}

	return &http.Server{
		Handler:           httpapi.PauseAll(paused)(withMetadata(cfg, gate)),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		// Otherwise Go answers `OPTIONS *` with 200 before any handler,
		// including the sign-in gate, runs.
		DisableGeneralOptionsHandler: true,
	}
}

// newUsageCounter is the daily usage counter (F15): requests and tool calls carry no account, and admin and test
// accounts are skipped (the active settings' lists; the fixed dev admin in dev mode). Nil when the settings schemas
// cannot be loaded: nothing is counted rather than counted without the list.
func newUsageCounter(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger) *usage.Counter {
	if cfg.AuthMode == config.AuthModeDev {
		return usage.NewBufferedCounter(
			store.New(pool), usage.ExcludedFrom(nil, auth.DevAdminEmail), logger, usage.FlushEvery)
	}

	src, err := settingsSource(pool)
	if err != nil {
		logger.Error("mcp: usage counting is off: the settings schemas cannot be loaded")

		return nil
	}

	return usage.NewBufferedCounter(store.New(pool), usage.ExcludedFrom(src), logger, usage.FlushEvery)
}

// newAdminCheck is the admin rule of the one admin tool: an OAuth connection of an account whose stored email the
// admin source accepts right now. The source is the one cmd/api uses: the fixed dev address in dev mode, otherwise the
// admin emails of the active settings set. If the settings cannot be set up, nobody is an admin.
func newAdminCheck(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger) mcpserver.AdminCheck {
	var admins auth.AdminSource = auth.NewEmailAdmins(auth.DevAdminEmail)

	if cfg.AuthMode != config.AuthModeDev {
		src, err := settingsSource(pool)
		if err != nil {
			logger.Error("mcp: the admin tools are off: the settings schemas cannot be loaded")

			return nil
		}

		admins = src
	}

	q := store.New(pool)

	return mcpserver.AdminOnOAuth(admins, func(ctx context.Context, id auth.Identity) (mcpserver.AdminAccount, error) {
		row, err := q.GetMCPAdminAccount(ctx, store.GetMCPAdminAccountParams{
			UserID: pgtype.UUID{Bytes: id.UserID, Valid: true}, TokenID: pgtype.UUID{Bytes: id.TokenID, Valid: true},
		})

		return mcpserver.AdminAccount{
			Email: row.Email, FactorConfirmed: row.FactorConfirmed, GrantVerified: row.GrantVerified,
		}, err
	})
}

// withMetadata serves the OAuth protected-resource metadata, the one thing an unauthenticated client may read, and
// sends every other request through the sign-in gate untouched (no routing, so no path cleaning or redirect happens
// first). Only GET and HEAD on exactly the metadata paths skip the gate.
func withMetadata(cfg *config.Config, gate http.Handler) http.Handler {
	prm := mcpserver.ProtectedResourceMetadata(cfg.MCPURL, strings.TrimRight(cfg.APIURL, "/"))
	paths := mcpserver.MetadataPaths(cfg.MCPURL)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && slices.Contains(paths, r.URL.Path) {
			prm.ServeHTTP(w, r)

			return
		}

		gate.ServeHTTP(w, r)
	})
}

// userLocale reads an account's stored language for the profile_from_cv prompt: one single-row read by primary key.
func userLocale(q *store.Queries) func(context.Context, uuid.UUID) (string, error) {
	return func(ctx context.Context, id uuid.UUID) (string, error) {
		u, err := q.GetUserByID(ctx, pgtype.UUID{Bytes: id, Valid: true})

		return u.Locale, err
	}
}

// newServices builds what the tools call. The scoring file comes from the active settings set, read on the first
// ranking request.
func newServices(cfg *config.Config, pool *pgxpool.Pool) (*mcpserver.Services, error) {
	validator, err := schema.New()
	if err != nil {
		return nil, fmt.Errorf("schemas: %w", err)
	}

	src, err := settingsSource(pool)
	if err != nil {
		return nil, err
	}

	scoring := settings.NewScoringFrom(src)
	ranker := scoring.Config

	profiles := profile.NewService(
		pool, validator,
		time.Duration(cfg.ProfileCVCooldownDays)*24*time.Hour,
		time.Duration(cfg.ProfileCorrectionWindowHours)*time.Hour,
	).WithVocabulary(scoring.Vocabulary) // role families and seniority come from the active set (v1-46)

	jobsSvc := jobs.NewService(store.New(pool), profiles, ranker)
	// The one limits policy of this server: the added-jobs caps and the rate limits, from the configuration.
	policy := limits.NewPolicy(cfg.AddedJobsDailyLimit, cfg.AddedJobsTotalLimit).
		WithRateLimits(cfg.APICallsPerMinute, cfg.MCPCallsPerHour, cfg.MCPJobsPerDay).
		WithUserMCPLimits(cfg.MCPCallsPerHourPerUser, cfg.MCPJobsPerDayPerUser)
	added := addedjobs.New(pool, jobsSvc, policy, addedjobs.SettingsParsing(pool, validator), validator)
	global := src // the active set's checklist and report cap

	return &mcpserver.Services{
		Profiles: profiles, Jobs: jobsSvc, AddedJobs: added, Schemas: validator,
		Kit: applykit.NewService(jobsSvc, global), Reports: reports.NewService(pool, jobsSvc, global),
		UserLocale: userLocale(store.New(pool)), AdminTerms: mcpserver.NewTermsReader(pool),
		Limiter: ratelimit.New(store.New(pool), time.Now), Limits: policy,
	}, nil
}

// serve runs srv on listener until ctx is cancelled, then drains with
// shutdownTimeout.
func serve(ctx context.Context, logger *slog.Logger, srv *http.Server, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("mcp: shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		err := srv.Shutdown(shutdownCtx)
		usage.Shutdown(shutdownCtx) // the last request is answered: write the buffered usage counts
		if err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return nil
	}
}
