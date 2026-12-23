package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()

	for _, k := range config.Keys() {
		t.Setenv(k, "")
	}

	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func TestRun_StoresTheRatesInTheLocalDatabase(t *testing.T) {
	raw, err := os.ReadFile("../../internal/fx/testdata/eurofxref-daily.xml")
	if err != nil {
		t.Fatal(err)
	}

	body := strings.Replace(string(raw), "2026-12-22", time.Now().UTC().Format(time.DateOnly), 1)
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }),
	)
	t.Cleanup(srv.Close)

	dsn := testdb.Fresh(t)
	setEnv(t, map[string]string{"DATABASE_URL": dsn})

	// Config refuses a plain-http address, which is all an httptest server has; its https rule is tested there.
	cfg := loadTestConfig(t)
	cfg.FXSourceURL = srv.URL

	var out bytes.Buffer
	if err = run(context.Background(), &out, cfg); err != nil {
		t.Fatalf("run: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	var n int
	if err = pool.QueryRow(context.Background(), "SELECT count(*) FROM fx_rates").Scan(&n); err != nil || n != 6 {
		t.Errorf("rows = %d (%v), want 6", n, err)
	}
}

func TestRun_NeedsTheAddress(t *testing.T) {
	//nolint:gosec // fake fixture credentials for a test, never real (C-010)
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5432/db"})

	err := run(context.Background(), io.Discard, loadTestConfig(t))
	if err == nil || !strings.Contains(err.Error(), "FX_SOURCE_URL is not set") {
		t.Errorf("run without FX_SOURCE_URL = %v, want the not-set error", err)
	}
}

func TestLoadConfig_RefusesAPlainHTTPAddress(t *testing.T) {
	//nolint:gosec // fake fixture credentials for a test, never real (C-010)
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5432/db", "FX_SOURCE_URL": "http://x"})

	if _, err := config.Load(config.DatabaseSource); err == nil || !strings.Contains(err.Error(), "FX_SOURCE_URL") {
		t.Errorf("Load = %v, want an error naming FX_SOURCE_URL", err)
	}
}

func loadTestConfig(t *testing.T) *config.Config {
	t.Helper()

	cfg, err := config.Load(config.DatabaseSource)
	if err != nil {
		t.Fatal(err)
	}

	return cfg
}
