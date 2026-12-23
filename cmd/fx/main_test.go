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
	setEnv(t, map[string]string{"DATABASE_URL": dsn, "FX_SOURCE_URL": srv.URL})

	var out bytes.Buffer
	if err = run(context.Background(), &out); err != nil {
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

	if err := run(context.Background(), io.Discard); err == nil {
		t.Error("run without FX_SOURCE_URL succeeded")
	}
}
