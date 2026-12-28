//go:build !stdio

package main

// v1-76 WP02 (FR-008): database statements and bytes per MCP request, through the server as production wires it
// (newServices, newHTTPServer, personal token sign-in, usage counter). `TRANSFER_MEASURE=1 go test -run
// TestRoundTrips -v ./cmd/mcp/` logs one line per call, first and warm (second) call. See cmd/api/roundtrips_test.go.

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// meter counts what the client socket reads from Postgres and the statements the pool runs.
type meter struct {
	bytes   atomic.Int64
	queries atomic.Int64
	mu      sync.Mutex
	names   []string // the sqlc name of each statement since the last reset
}

type meteredConn struct {
	net.Conn
	m *meter
}

func (c meteredConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.m.bytes.Add(int64(n))

	return n, err
}

func (m *meter) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err //nolint:wrapcheck // a test dialer
	}

	return meteredConn{Conn: conn, m: m}, nil
}

func (m *meter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	m.queries.Add(1)

	name := strings.TrimSpace(d.SQL)
	if i := strings.Index(name, "-- name: "); i >= 0 {
		name = strings.Fields(name[i+len("-- name: "):])[0]
	} else if len(name) > 40 {
		name = name[:40]
	}

	m.mu.Lock()
	m.names = append(m.names, name)
	m.mu.Unlock()

	return ctx
}

func (*meter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// meteredPool opens a pool on dsn whose reads and statements go into m.
func meteredPool(t *testing.T, dsn string, m *meter) *pgxpool.Pool {
	t.Helper()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}

	cfg.ConnConfig.DialFunc, cfg.ConnConfig.Tracer = m.dial, m
	cfg.HealthCheckPeriod = time.Hour
	cfg.MaxConns = 4

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

// names returns the statements since the last call and the counts at that moment.
func (m *meter) snapshot() (queries, bytes int64, names string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	names = strings.Join(m.names, " ")
	m.names = nil

	return m.queries.Load(), m.bytes.Load(), names
}

// measure runs fn and logs the statements and bytes it cost.
func measure(t *testing.T, m *meter, label string, fn func()) {
	t.Helper()

	q0, b0, _ := m.snapshot()
	fn()
	q1, b1, names := m.snapshot()
	t.Logf("%-34s | %d statements %d bytes\n    statements: %s", label, q1-q0, b1-b0, names)
}

func TestRoundTrips(t *testing.T) {
	if os.Getenv("TRANSFER_MEASURE") == "" {
		t.Skip("TRANSFER_MEASURE is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dsn := testdb.Fresh(t)
	plain, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(plain.Close)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(plain, v).Activate(
		ctx, os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatal(err)
	}

	owner := uuid.New()
	seedRoundTrips(t, plain, owner)

	created, err := auth.NewTokens(store.New(plain)).Create(ctx, owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}

	m := &meter{}
	pool := meteredPool(t, dsn, m)
	cfg := &config.Config{AuthMode: config.AuthModeAWS, MCPURL: publicURL}
	mcpURL, _ := url.Parse(publicURL)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	services, err := newServices(cfg, pool)
	if err != nil {
		t.Fatal(err)
	}

	paused, err := newPauseSource(pool, log)
	if err != nil {
		t.Fatal(err)
	}

	handler := newHTTPServer(cfg, mcpURL, services, pool, paused, log).Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = publicHost
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)

	var session *mcp.ClientSession

	measure(t, m, "initialize", func() {
		session, err = client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{created.Token}},
		}, nil)
	})

	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	for _, pass := range []string{"first", "warm"} {
		measure(t, m, "tools/list "+pass, func() { _, err = session.ListTools(ctx, nil) })
		measure(t, m, "get_profile "+pass, func() {
			_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"})
		})
		measure(t, m, "search_jobs "+pass, func() {
			_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "search_jobs", Arguments: map[string]any{}})
		})
	}
}

// seedRoundTrips gives the owner an email, a profile and 300 open parsed jobs.
func seedRoundTrips(t *testing.T, db *pgxpool.Pool, owner uuid.UUID) {
	t.Helper()

	stmts := []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO users (id, email) VALUES ($1, $2)", []any{owner, "o@example.test"}},
		{`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1,
			'{"role_families":["engineering"],"target_titles":["Backend Engineer"],"seniority":"senior",
			  "skills":[` + strings.TrimSuffix(strings.Repeat(`{"name":"Go"},`, 40), ",") + `],
			  "languages":[{"code":"en","level":"B2"}]}',
			'{"location":{"country":"CL"},"work_modes":["remote"]}', 'profile.v1')`, []any{owner}},
		{
			`INSERT INTO companies (id, name, source, board) VALUES (gen_random_uuid(), 'Acme', 'greenhouse', 'acme')`,
			nil,
		},
		{`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
			SELECT gen_random_uuid(), (SELECT id FROM companies LIMIT 1), 'greenhouse', g::text,
			       'https://example.test/rt/' || g, 'Senior Backend Engineer ' || g,
			       'We use Go, Postgres and Kubernetes on AWS. ' || repeat('Lorem ipsum. ', 20), 'h', 'open'
			FROM generate_series(1, 300) AS g`, nil},
		{`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
			SELECT id, '{"work_mode":{"value":"remote"},"seniority":{"value":"senior"},"salary":{},
			                  "red_flags":[]}'::jsonb,
			       '{"countries":["CL"],"regions":[],"work_mode":"remote","status":"eligible","reasons":[]}'::jsonb,
			       '{"name":"Greenhouse","type":"ats","url":"https://example.test","attribution":"x",
			         "retrieved_at":"2026-12-05T10:00:00Z"}'::jsonb, 'r1'
			FROM jobs`, nil},
	}
	for _, s := range stmts {
		if _, err := db.Exec(context.Background(), s.sql, s.args...); err != nil {
			t.Fatal(err)
		}
	}
}
