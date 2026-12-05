// Command api is the HTTP API (docs/ARCHITECTURE.md §3). In v0 it serves a
// real /healthz and a declared-but-not-yet-built 501 for every other
// approved route (internal/httpapi).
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
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/cognito"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Explicit server timeouts: gosec flags their absence, and NFR-004 allows
// zero findings.
const (
	readTimeout       = 10 * time.Second
	readHeaderTimeout = 5 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
	// jwksTimeout bounds the Cognito signing-key fetch (the verifier also applies its own limit).
	jwksTimeout = 5 * time.Second
)

// requiredSettings is everything the API reads: its log level, its port, a
// database source (DATABASE_URL locally, DATABASE_URL_PARAMETER on AWS) and
// the sign-in settings. The two Cognito names are listed so the Lambda gets
// them; config.Load makes them mandatory only when AUTH_MODE=aws. Nothing
// else is required, so the Lambda needs no made-up values.
var requiredSettings = []string{
	"LOG_LEVEL", "API_PORT", "AUTH_MODE", "COGNITO_USER_POOL_ID", "COGNITO_APP_CLIENT_ID", config.DatabaseSource,
}

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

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

	if err = resolveDatabaseURL(ctx, cfg, readParameter); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	// db.New opens the pool lazily, so a database that is down does not stop
	// the API from starting or from answering /healthz.
	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	defer closePool()

	authn, err := newAuthn(cfg, pool, logger)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	handler := apiHandler(store.New(pool), authn)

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

// apiHandler is the one place the middleware order is chosen: httpapi.Middlewares puts authn outside
// AdminGuard, so the guard always sees the identity authn set.
func apiHandler(me httpapi.MeStore, authn httpapi.MiddlewareFunc) http.Handler {
	handler, _ := httpapi.NewHandler(httpapi.NewServer(me), httpapi.Middlewares(authn)...)
	return answerPreflight(handler)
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

// newAuthn builds the sign-in middleware for the configured mode. It fails at startup, never on a request.
func newAuthn(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger) (httpapi.MiddlewareFunc, error) {
	verifier, admins, userCap, err := authFor(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.AuthMode == config.AuthModeAWS {
		logger.Warn("auth: nobody is an admin and sign-ups are uncapped until the settings store is wired")
	}
	return auth.Middleware(auth.Config{
		Verifier: verifier,
		Admins:   admins,
		Accounts: auth.NewAccounts(pool, userCap, logger),
		Public:   httpapi.PublicRoutes(),
		Log:      logger,
	})
}

// authFor picks the verifier, admin source and user cap for AUTH_MODE. Dev login is built only under dev;
// config.Load already refuses dev on AWS, and any other mode is refused here too.
func authFor(cfg *config.Config) (auth.Verifier, auth.AdminSource, auth.UserCap, error) {
	switch cfg.AuthMode {
	case config.AuthModeDev:
		return auth.DevVerifier{}, auth.NewEmailAdmins(auth.DevAdminEmail), auth.Uncapped{}, nil
	case config.AuthModeAWS:
		verifier := cognito.New(cognito.Config{
			Region:      cfg.CognitoRegion(),
			UserPoolID:  cfg.CognitoUserPoolID,
			AppClientID: cfg.CognitoAppClientID,
			HTTPClient:  &http.Client{Timeout: jwksTimeout},
		})
		// WP08 swaps DenyAll and Uncapped for v0-09's settings adapters. Until then nobody is an admin
		// (fail closed) and sign-ups are uncapped.
		return verifier, auth.DenyAll{}, auth.Uncapped{}, nil
	default:
		return nil, nil, nil, errors.New("unknown AUTH_MODE")
	}
}

// resolveDatabaseURL fetches the database address from the parameter store
// when DATABASE_URL_PARAMETER names one. Errors never contain the address.
func resolveDatabaseURL(ctx context.Context, cfg *config.Config, readParameter parameterReader) error {
	if cfg.DatabaseURLParameter == "" {
		return nil
	}
	value, err := readParameter(ctx, cfg.DatabaseURLParameter)
	if err != nil {
		return fmt.Errorf("database address: %w", err)
	}
	return cfg.SetDatabaseURL(value)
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
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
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
