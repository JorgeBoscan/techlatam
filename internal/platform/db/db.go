// Package db is the one place in the repository that opens a database
// connection (docs/ARCHITECTURE.md §3: "Database"). Every follow-on
// package shares its pooling, timeouts and health behaviour through this
// package rather than dialing Postgres itself.
package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
)

// Explicit defaults, deliberately not inherited from the driver, so a
// connection cannot silently pool unbounded or hang forever (T009).
const (
	defaultMaxConns        = 10
	defaultMaxConnLifetime = 30 * time.Minute
	defaultConnectTimeout  = 5 * time.Second
	defaultPingTimeout     = 2 * time.Second
)

// New opens a pgx connection pool for cfg.DatabaseURL and returns it along
// with a close function the caller must defer. Any error names what failed
// without ever including the DSN's credentials (C-010).
func New(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, func(), error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"db: parse DATABASE_URL (%s): %w", config.RedactDSN(cfg.DatabaseURL), scrubDSNError(cfg.DatabaseURL, err),
		)
	}
	poolCfg.MaxConns = defaultMaxConns
	poolCfg.MaxConnLifetime = defaultMaxConnLifetime
	poolCfg.ConnConfig.ConnectTimeout = defaultConnectTimeout

	connectCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
	if err != nil {
		return nil, nil, fmt.Errorf(
			"db: connect to %s: %w", config.RedactDSN(cfg.DatabaseURL), scrubDSNError(cfg.DatabaseURL, err),
		)
	}

	return pool, pool.Close, nil
}

// Ping is a cheap, schema-free health check: one round trip with a short
// timeout, never a query against a table. cmd/api's /healthz depends on
// this staying schema-free, so it works before any migration exists.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("db: ping failed: %w", err)
	}
	return nil
}

// scrubDSNError removes the DSN's username and password from err's message
// wherever they appear, so a malformed-DSN error can still describe the
// problem without ever printing the credential (C-010).
func scrubDSNError(dsn string, err error) error {
	msg := err.Error()
	u, parseErr := url.Parse(dsn)
	if parseErr != nil || u.User == nil {
		return errors.New(msg)
	}
	if pw, ok := u.User.Password(); ok && pw != "" {
		msg = strings.ReplaceAll(msg, pw, "***")
	}
	if user := u.User.Username(); user != "" {
		msg = strings.ReplaceAll(msg, user, "***")
	}
	return errors.New(msg)
}
