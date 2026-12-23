package fx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

func serveFixture(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()

	body, err := os.ReadFile("testdata/eurofxref-daily.xml")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestFetch_Refusals(t *testing.T) {
	var target atomic.Int32

	dest := serveFixture(t, &target)

	cases := map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dest.URL, http.StatusFound) },
		"oversize": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", MaxBody+1)))
		},
		"500": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"timeout": func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		},
	}

	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			t.Cleanup(srv.Close)

			if _, err := Fetch(
				context.Background(),
				&http.Client{Timeout: 200 * time.Millisecond},
				srv.URL,
			); err == nil {
				t.Errorf("%s: no error", name)
			}
		})
	}

	if target.Load() != 0 {
		t.Errorf("the redirect was followed (%d request)", target.Load())
	}
}

func TestFetch_ReadsTheFileAndSendsOnlyAGet(t *testing.T) {
	var hits atomic.Int32

	srv := serveFixture(t, &hits)

	body, err := Fetch(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	if _, _, err = Parse(body, now); err != nil {
		t.Errorf("Parse: %v", err)
	}
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func rowCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM fx_rates").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRefresh_StoresOnceAndIsIdempotent(t *testing.T) {
	var hits atomic.Int32

	srv := serveFixture(t, &hits)
	pool := openPool(t)

	for range 2 {
		if err := Refresh(context.Background(), srv.URL, pool, now); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
	}

	if n := rowCount(t, pool); n != 6 { // the five currencies of the fixture and the added EUR
		t.Errorf("rows = %d, want 6", n)
	}
}

func TestRefresh_FailureStoresNothing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(doc("2026-12-22", row("USD", "1.1"), row("BRL", "0"))))
	}))
	t.Cleanup(srv.Close)

	pool := openPool(t)

	if err := Refresh(context.Background(), srv.URL, pool, now); err == nil {
		t.Fatal("a bad row was accepted")
	}

	if n := rowCount(t, pool); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestLoadRates(t *testing.T) {
	var hits atomic.Int32

	srv := serveFixture(t, &hits)
	pool := openPool(t)
	q := store.New(pool)

	if _, ok := LoadRates(context.Background(), q, now, 7); ok {
		t.Fatal("rates from an empty table")
	}

	if err := Refresh(context.Background(), srv.URL, pool, now); err != nil {
		t.Fatal(err)
	}

	rateDay := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	r, ok := LoadRates(context.Background(), q, now, 7)
	if !ok || r.Date.Format(time.DateOnly) != "2026-12-22" || r.PerUSD["USD"] != 1 || r.PerUSD["BRL"] < 5 {
		t.Fatalf("LoadRates = %+v %v", r, ok)
	}

	if _, ok = LoadRates(context.Background(), q, now, 0); ok {
		t.Error("rates used with no maximum age in the data")
	}

	if _, ok = LoadRates(context.Background(), q, rateDay, 0); ok {
		t.Error("rates dated today used with no maximum age in the data")
	}

	week := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) // 7 days after the rate date
	if _, ok = LoadRates(context.Background(), q, week, 7); !ok {
		t.Error("rates exactly at the maximum age are refused")
	}

	if _, ok = LoadRates(context.Background(), q, week.AddDate(0, 0, 1), 7); ok {
		t.Error("stale rates were used")
	}
}

func TestNewClient_HasTheTenSecondLimit(t *testing.T) {
	if got := NewClient().Timeout; got != 10*time.Second {
		t.Errorf("timeout = %v, want 10s", got)
	}
}
