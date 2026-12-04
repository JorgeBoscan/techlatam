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
	"syscall"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

// Explicit server timeouts: gosec flags their absence, and NFR-004 allows
// zero findings.
const (
	readTimeout       = 10 * time.Second
	readHeaderTimeout = 5 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// requiredSettings is everything the API reads: its log level, its port and
// a database source (DATABASE_URL locally, DATABASE_URL_PARAMETER on AWS).
// Nothing else is required, so the Lambda needs no made-up values.
var requiredSettings = []string{"LOG_LEVEL", "API_PORT", config.DatabaseSource}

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
	_, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	defer closePool()

	handler, _ := httpapi.NewHandler(httpapi.NewServer(),
		httpapi.AuthMiddleware,
		httpapi.LimitsMiddleware,
		httpapi.KillSwitchMiddleware,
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
