// Package db is the one place in the repository that opens a database
// connection (docs/ARCHITECTURE.md §3: "Database"). Every follow-on
// package shares its pooling, timeouts and health behaviour through this
// package rather than dialing Postgres itself.
package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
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
// with a close function the caller must defer. Its errors never contain any
// part of the address (user, password, host, database name or query), and
// they do not wrap the driver's own error, because that text can echo the
// address back (C-010). The cost is a less detailed message.
func New(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, func(), error) {
	return NewWithTracer(ctx, cfg, tracing.Noop{})
}

// NewWithTracer is New with one span per query on t (tracer.go). A nil or Noop tracer hooks nothing into the driver.
func NewWithTracer(ctx context.Context, cfg *config.Config, t tracing.Tracer) (*pgxpool.Pool, func(), error) {
	if config.AmbiguousDatabaseAddress(cfg.DatabaseURL) {
		return nil, nil, errors.New("db: the database address is ambiguous")
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, nil, errors.New("db: the database address could not be parsed")
	}
	poolCfg.MaxConns = defaultMaxConns
	poolCfg.MaxConnLifetime = defaultMaxConnLifetime
	poolCfg.ConnConfig.ConnectTimeout = defaultConnectTimeout

	if _, off := t.(tracing.Noop); t != nil && !off {
		poolCfg.ConnConfig.Tracer = queryTracer{t: t}
	}

	connectCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
	if err != nil {
		return nil, nil, errors.New("db: could not open the connection pool")
	}

	return pool, pool.Close, nil
}

// Ping is a cheap, schema-free round trip with a short timeout, never a
// query against a table, so it works before any migration exists. /healthz
// does not use it: the health check says only that the app is running, so a
// database outage never makes the platform restart a healthy API. Like New,
// its error is a fixed message that does not wrap the driver's error.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		return errors.New("db: the database did not answer")
	}
	return nil
}
