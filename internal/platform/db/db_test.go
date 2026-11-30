package db_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
)

// TestNew_InvalidDSNNeverLeaksCredentials needs no running Postgres: an
// invalid DSN fails inside pgxpool.ParseConfig, which is exactly the path
// most likely to echo the raw connection string back (C-010).
func TestNew_InvalidDSNNeverLeaksCredentials(t *testing.T) {
	cfg := &config.Config{DatabaseURL: "postgres://user:topsecret123@/no host with spaces"}

	_, _, err := db.New(context.Background(), cfg)
	if err == nil {
		t.Fatal("New() = nil error for a malformed DSN, want an error")
	}
	if strings.Contains(err.Error(), "topsecret123") {
		t.Fatalf("error leaked the password: %v", err)
	}
	if strings.Contains(err.Error(), "user:topsecret123") {
		t.Fatalf("error leaked the credential pair: %v", err)
	}
}

// TestNew_AndPing_AgainstLocalPostgres is the one integration test in this
// package. It skips with a clear reason when TEST_DATABASE_URL is unset,
// rather than failing — a contributor running unit tests without Docker
// should not see a red suite (WP02 test strategy).
func TestNew_AndPing_AgainstLocalPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg := &config.Config{DatabaseURL: dsn}
	pool, closeFn, err := db.New(ctx, cfg)
	if err != nil {
		t.Fatalf("New(): %v", err)
	}
	defer closeFn()

	if err := db.Ping(ctx, pool); err != nil {
		t.Fatalf("Ping(): %v", err)
	}
}
