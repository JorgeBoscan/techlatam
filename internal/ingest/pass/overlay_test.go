package pass

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	greenhouseHost = "boards-api.greenhouse.io"
	northwindPath  = greenhouseHost + "/v1/boards/northwind-software/jobs"
)

// requestLog records "host/path" of every request the stubbed sources get.
type requestLog struct {
	mu   sync.Mutex
	seen []string
	// failing, when set, answers the paths it names with a 404.
	failing func(hostPath string) bool
}

func (l *requestLog) add(r *http.Request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, r.Host+r.URL.Path)
	return l.failing != nil && l.failing(r.Host+r.URL.Path)
}

func (l *requestLog) setFailing(f func(hostPath string) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failing = f
}

func (l *requestLog) has(want string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.seen, want)
}

func (l *requestLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.seen)
}

func recordingSources(t *testing.T) *requestLog {
	t.Helper()
	l := &requestLog{}
	serveSources(t, l.add)
	return l
}

func companyOverride(t *testing.T, pool *pgxpool.Pool, site, board, name string, enabled bool) {
	t.Helper()
	err := store.New(pool).UpsertCompanyOverride(context.Background(), store.UpsertCompanyOverrideParams{
		Source: site, Board: board, Name: pgtype.Text{String: name, Valid: name != ""}, Enabled: enabled,
		UpdatedBy: pgtype.UUID{Bytes: uuid.New(), Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sourceOverride(t *testing.T, pool *pgxpool.Pool, site string, enabled bool) {
	t.Helper()
	err := store.New(pool).UpsertSourceOverride(context.Background(), store.UpsertSourceOverrideParams{
		Source: site, Enabled: enabled, UpdatedBy: pgtype.UUID{Bytes: uuid.New(), Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A company an admin disabled is not fetched; the same run without the override fetches it.
func TestRun_OverlayDisabledCompanyIsNotFetched(t *testing.T) {
	for name, disable := range map[string]bool{"control": false, "override": true} {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			log := recordingSources(t)
			activate(t, pool, sampleFS(t))
			if disable {
				companyOverride(t, pool, "greenhouse", "northwind-software", "", false)
			}

			if err := Run(context.Background(), pool, &bytes.Buffer{}, Options{Only: "greenhouse"}); err != nil {
				t.Fatalf("Run = %v", err)
			}

			if got := log.has(northwindPath); got == disable {
				t.Errorf("Northwind fetched = %v with the override %v", got, disable)
			}
			if !log.has(greenhouseHost + "/v1/boards/cedro-data/jobs") {
				t.Error("control: the other greenhouse company was not fetched")
			}
		})
	}
}

// An added Greenhouse company is fetched, at the adapter's fixed host, and stored as a curated-like company.
func TestRun_OverlayAddedCompanyIsFetchedAtTheFixedHost(t *testing.T) {
	pool := freshPool(t)
	log := recordingSources(t)
	activate(t, pool, sampleFS(t))
	companyOverride(t, pool, "greenhouse", "new-board", "New Board Inc", true)
	// Not addable, so never fetched: a company_hosts site, a board id with a path and a host.
	companyOverride(t, pool, "teamtailor", "evil.example", "Evil", true)
	companyOverride(t, pool, "greenhouse", "evil.com/x", "Evil", true)

	if err := Run(context.Background(), pool, &bytes.Buffer{}, Options{}); err != nil {
		t.Fatalf("Run = %v", err)
	}

	if !log.has(greenhouseHost + "/v1/boards/new-board/jobs") {
		t.Error("the added company was not fetched at the greenhouse host")
	}
	for _, seen := range log.seen {
		if seen == "evil.example/jobs.rss" || seen == "evil.com/x" {
			t.Errorf("an override made the run request %s", seen)
		}
	}
	var name, via string
	err := pool.QueryRow(context.Background(),
		`SELECT name, discovered_via FROM companies WHERE source='greenhouse' AND board='new-board'`).Scan(&name, &via)
	if err != nil || name != "New Board Inc" || via != "manual" {
		t.Errorf("companies row = %q, %q, %v", name, via, err)
	}
	var n int
	refused := `SELECT count(*) FROM companies WHERE board IN ('evil.example','evil.com/x')`
	if err = pool.QueryRow(context.Background(), refused).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows for refused overrides, %v", n, err)
	}
}

// A source switched off opens no run row on the daily run and cannot be re-run; no request reaches its host.
func TestRun_OverlaySwitchedOffSourceOpensNoRun(t *testing.T) {
	pool := freshPool(t)
	log := recordingSources(t)
	activate(t, pool, sampleFS(t))
	sourceOverride(t, pool, "lever", false)
	ctx := context.Background()

	if err := Run(ctx, pool, &bytes.Buffer{}, Options{}); err != nil {
		t.Fatalf("Run = %v", err)
	}
	rows := runRows(ctx, t, pool)
	if rows["lever"] != "" || rows["greenhouse"] == "" {
		t.Errorf(
			"run rows: lever %q greenhouse %q; want none for lever and one for greenhouse",
			rows["lever"],
			rows["greenhouse"],
		)
	}
	for _, seen := range log.seen {
		if len(seen) >= 12 && seen[:12] == "api.lever.co" {
			t.Errorf("a switched-off source was requested: %s", seen)
		}
	}

	err := Run(ctx, pool, &bytes.Buffer{}, Options{Only: "lever"})
	if err == nil || exitCode(err) != exitStartupFailed {
		t.Errorf("a re-run of the switched-off source: %v, want a startup error", err)
	}
}
