// Command api is the HTTP API (docs/ARCHITECTURE.md §3). In v0 it serves a
// real /healthz and a declared-but-not-yet-built 501 for every other
// approved route (internal/httpapi).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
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

func main() {
	if err := run(); err != nil {
		slog.Error("api: exiting", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("api: %w", err)
	}
	defer closePool()

	server := httpapi.NewServer(func(pingCtx context.Context) error {
		return db.Ping(pingCtx, pool)
	})
	handler, _ := httpapi.NewHandler(server,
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
// receives a secret or a DSN: callers pass only cfg.LogLevel, and every
// error logged elsewhere is already redacted (internal/config.RedactDSN).
func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})
	return slog.New(handler)
}
