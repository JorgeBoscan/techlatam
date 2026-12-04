package db_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
)

// Each part of the address carries its own marker, so a leak says which part.
const (
	markUser  = "MARKUSER"
	markPass  = "MARKPASS"
	markHost  = "markhost.invalid"
	markDB    = "MARKDBNAME"
	markQuery = "MARKQUERYPASS"
)

// TestNew_ErrorsNeverContainAnyPartOfTheAddress needs no running Postgres:
// each address fails inside pgxpool.ParseConfig, whose own message echoes the
// address (C-010). The query password and the bad value are separate markers.
func TestNew_ErrorsNeverContainAnyPartOfTheAddress(t *testing.T) {
	base := "postgres://" + markUser + ":" + markPass + "@" + markHost + ":5432/" + markDB
	for name, dsn := range map[string]string{
		"bad sslmode with query password": base + "?sslmode=bogus&password=" + markQuery,
		"bad connect_timeout":             base + "?connect_timeout=x" + markQuery,
		"space in the database name":      "postgres://" + markUser + ":" + markPass + "@/no host " + markDB,
		"raw at sign in the password":     strings.Replace(base, "@", "@"+markQuery+"@", 1),
		"sslpassword with bad sslmode":    base + "?sslmode=bogus&sslpassword=" + markQuery,
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := db.New(context.Background(), &config.Config{DatabaseURL: dsn})
			if err == nil {
				t.Fatal("New() = nil error for an address pgx rejects, want an error")
			}
			assertFixedError(t, err)
		})
	}
}

// assertFixedError fails when the text of err, or of any error it wraps,
// holds a marker whole or any 6-character run of one, or driver wording.
func assertFixedError(t *testing.T, err error) {
	t.Helper()
	const run = 6
	for ; err != nil; err = errors.Unwrap(err) {
		msg := err.Error()
		for _, m := range []string{"sslmode", "postgres://"} {
			if strings.Contains(msg, m) {
				t.Errorf("error contains %q: %v", m, err)
			}
		}
		for _, m := range []string{markUser, markPass, markHost, markDB, markQuery} {
			for i := 0; i+run <= len(m); i++ {
				if strings.Contains(msg, m[i:i+run]) {
					t.Errorf("error contains part of %q: %v", m, err)
					break
				}
			}
		}
	}
}

// Ping fails against a closed local port without a real database; its error
// is a fixed message that does not wrap the driver's error.
func TestPing_ErrorIsFixed(t *testing.T) {
	var lc net.ListenConfig
	ln, lerr := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if lerr != nil {
		t.Fatal(lerr)
	}
	port := ln.Addr().(*net.TCPAddr).Port //nolint:errcheck // a TCP listener always has a TCP address
	_ = ln.Close()
	dsn := fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/%s?connect_timeout=1&sslpassword=%s",
		markUser, markPass, port, markDB, markQuery)
	pool, closeFn, err := db.New(context.Background(), &config.Config{DatabaseURL: dsn})
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	defer closeFn()
	err = db.Ping(context.Background(), pool)
	if err == nil {
		t.Fatal("Ping() = nil error for a closed port, want an error")
	}
	assertFixedError(t, err)
	if errors.Unwrap(err) != nil {
		t.Errorf("Ping() error wraps another error: %v", errors.Unwrap(err))
	}
}

// A valid address opens a pool without touching the network, even when
// nothing listens there: the API relies on that to start and answer /healthz
// while the database is down.
func TestNew_ValidAddressOpensLazily(t *testing.T) {
	dsn := "postgres://" + markUser + ":" + markPass + "@" + markHost + ":5432/" + markDB
	_, closeFn, err := db.New(context.Background(), &config.Config{DatabaseURL: dsn})
	if err != nil {
		t.Fatalf("New() = %v, want a pool without contacting the host", err)
	}
	closeFn()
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
