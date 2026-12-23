// Command fx reads the ECB daily reference rates into the local database: the same step the scheduled ingest run
// makes (internal/fx), for a developer's machine. The address comes from FX_SOURCE_URL and the database from
// DATABASE_URL, both read by internal/config.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

func main() {
	if err := load(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func load(ctx context.Context, out io.Writer) error {
	cfg, err := config.Load(config.DatabaseSource)
	if err != nil {
		return fmt.Errorf("fx: %w", err)
	}

	return run(ctx, out, cfg)
}

func run(ctx context.Context, out io.Writer, cfg *config.Config) error {
	url := cfg.FXSourceURL
	if url == "" {
		return errors.New("fx: FX_SOURCE_URL is not set")
	}

	if err := cfg.ResolveDatabaseURL(ctx, secrets.ReadParameter); err != nil {
		return fmt.Errorf("fx: %w", err)
	}

	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return errors.New("fx: opening the database failed")
	}
	defer closePool()

	ctx, cancel := context.WithTimeout(ctx, fx.Timeout)
	defer cancel()

	if err = fx.Refresh(ctx, url, pool, time.Now()); err != nil {
		return err
	}

	_, _ = fmt.Fprintln(out, "fx: exchange rates stored")

	return nil
}
