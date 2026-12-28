package main

// v1-76 WP02 (FR-008): database statements and bytes per request, per route, through the API as production wires it
// (buildAPI and apiHandler, dev sign-in, the real middleware, rate limits and usage counters), on a pool whose reads
// and statements are counted. `TRANSFER_MEASURE=1 go test -run TestRoundTrips -v ./cmd/api/` logs one line per route.
// A warm request is the second call of a route; a miss is the first. Bytes are client-socket bytes received from
// Postgres (local, no TLS). The jobs are 300 synthetic rows: the bytes of the job list itself are WP01's measurement.

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// roundTripProfile is a profile with 40 skills, near a real CV's size (cv_json is the largest part of a profile row).
var roundTripProfile = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
	`"seniority":"senior","skills":[` + strings.TrimSuffix(strings.Repeat(`{"name":"Go"},`, 40), ",") + `],` +
	`"languages":[{"code":"en","level":"B2"}],"location":{"country":"CL"},"work_modes":["remote"]}`

// roundTripRig is the production API over a metered pool.
type roundTripRig struct {
	t    *testing.T
	m    *meter
	pool *pgxpool.Pool
	port int
}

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

func newRoundTripRig(t *testing.T) *roundTripRig {
	t.Helper()

	dsn := migratedTestDB(t)
	setEnv(t, map[string]string{"DATABASE_URL": dsn, "LOG_LEVEL": "error", "API_PORT": "1"})

	cfg, err := config.Load(requiredSettings...)
	if err != nil {
		t.Fatal(err)
	}

	plain, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(plain.Close)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(plain, v).Activate(
		context.Background(), os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatal(err)
	}

	m := &meter{}
	pool := meteredPool(t, dsn, m)
	logger := newLogger(io.Discard, "error")
	slog.SetDefault(logger)

	parts, err := buildAPI(context.Background(), cfg, pool, nil, logger)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(
		apiHandler(store.New(pool), parts.authn, parts.paused, rateLimit(cfg, pool), parts.opts...),
	)
	t.Cleanup(srv.Close)

	rig := &roundTripRig{
		t:    t,
		m:    m,
		pool: pool,
		port: srv.Listener.Addr().(*net.TCPAddr).Port, //nolint:errcheck // an httptest TCP listener
	}
	rig.seedJobs(plain)

	return rig
}

// seedJobs stores 300 open, parsed jobs the dev user's profile matches.
func (r *roundTripRig) seedJobs(db *pgxpool.Pool) {
	ctx := context.Background()

	for _, q := range []string{
		`INSERT INTO companies (id, name, source, board) VALUES (gen_random_uuid(), 'Acme', 'greenhouse', 'acme')`,
		`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
			SELECT gen_random_uuid(), (SELECT id FROM companies LIMIT 1), 'greenhouse', g::text,
			       'https://example.test/rt/' || g, 'Senior Backend Engineer ' || g,
			       'We use Go, Postgres and Kubernetes on AWS. ' || repeat('Lorem ipsum. ', 20), 'h', 'open'
			FROM generate_series(1, 300) AS g`,
		`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
			SELECT id, '{"work_mode":{"value":"remote"},"seniority":{"value":"senior"},"salary":{},
			                  "red_flags":[]}'::jsonb,
			       '{"countries":["CL"],"regions":[],"work_mode":"remote","status":"eligible","reasons":[]}'::jsonb,
			       '{"name":"Greenhouse","type":"ats","url":"https://example.test","attribution":"x",
			         "retrieved_at":"2026-12-05T10:00:00Z"}'::jsonb, 'r1'
			FROM jobs`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			r.t.Fatal(err)
		}
	}
}

// call sends one request and returns its status, with the statements and bytes it cost.
func (r *roundTripRig) call(method, path, bearer, body string) (status int, queries, bytes int64) {
	r.t.Helper()

	r.m.mu.Lock()
	r.m.names = nil
	r.m.mu.Unlock()

	q0, b0 := r.m.queries.Load(), r.m.bytes.Load()
	status, _ = send(r.t, r.port, method, path, bearer, body)

	return status, r.m.queries.Load() - q0, r.m.bytes.Load() - b0
}

// report logs the route's miss (first call) and warm (second call) cost.
func (r *roundTripRig) report(label, method, path, bearer, body string) {
	r.t.Helper()

	s1, q1, b1 := r.call(method, path, bearer, body)
	s2, q2, b2 := r.call(method, path, bearer, body)

	r.m.mu.Lock()
	names := strings.Join(r.m.names, " ")
	r.m.mu.Unlock()

	r.t.Logf("%-46s | first %d: %d statements %d bytes | warm %d: %d statements %d bytes\n    warm statements: %s",
		label, s1, q1, b1, s2, q2, b2, names)
}

// TestRoundTrips logs the statements and bytes of every route the website and MCP use.
func TestRoundTrips(t *testing.T) {
	if os.Getenv("TRANSFER_MEASURE") == "" {
		t.Skip("TRANSFER_MEASURE is not set")
	}

	r := newRoundTripRig(t)
	const user = "dev-user"

	// The account is created on the first call; give it a profile and a job to act on.
	if s, _, _ := r.call(http.MethodGet, "/v1/me", user, ""); s != http.StatusOK {
		t.Fatalf("GET /v1/me = %d", s)
	}

	if s, body := send(t, r.port, http.MethodPut, "/v1/me/profile", user, roundTripProfile); s != http.StatusOK {
		t.Fatalf("PUT /v1/me/profile = %d %s", s, body)
	}

	_, list := send(t, r.port, http.MethodGet, "/v1/jobs?limit=1", user, "")
	jobID := between(list, `"id":"`, `"`)

	r.report("GET /v1/me", http.MethodGet, "/v1/me", user, "")
	r.report("GET /v1/me/settings", http.MethodGet, "/v1/me/settings", user, "")
	r.report("PATCH /v1/me/settings", http.MethodPatch, "/v1/me/settings", user, `{"locale":"es"}`)
	r.report("GET /v1/me/profile", http.MethodGet, "/v1/me/profile", user, "")
	r.report("GET /v1/me/consents", http.MethodGet, "/v1/me/consents", user, "")
	r.report("GET /v1/jobs", http.MethodGet, "/v1/jobs", user, "")
	r.report("GET /v1/jobs/{id}", http.MethodGet, "/v1/jobs/"+jobID, user, "")
	r.report("PATCH /v1/jobs/{id}/status", http.MethodPatch, "/v1/jobs/"+jobID+"/status", user, `{"status":"saved"}`)
	r.report("POST /v1/usage/screen", http.MethodPost, "/v1/usage/screen", user, `{"screen":"today"}`)
	r.report("GET /v1/public/countries (miss, then hit)", http.MethodGet, "/v1/public/countries", "", "")
	r.report("GET /v1/public/coverage (miss, then hit)", http.MethodGet, "/v1/public/coverage", "", "")

	verifyDevAdmin(t, r.port)
	r.report("GET /v1/admin/users (admin)", http.MethodGet, "/v1/admin/users", "dev-admin", "")
	r.report("GET /v1/me as admin", http.MethodGet, "/v1/me", "dev-admin", "")
}

// between returns the text after prefix up to the next end, or "".
func between(s, prefix, end string) string {
	i := strings.Index(s, prefix)
	if i < 0 {
		return ""
	}

	s = s[i+len(prefix):]
	if j := strings.Index(s, end); j >= 0 {
		return s[:j]
	}

	return ""
}

// v1-76 (FR-010): the statements a warm request costs, held as a test. Sign-in is one read (the account) and the rate
// limit one write; the account row is not read again, the profile comes as three flags, the activity stamp goes once
// per window, and the usage counts are buffered (no statement per request).
func TestRoundTrips_WarmRequestsCostTheirFloor(t *testing.T) {
	r := newRoundTripRig(t)
	const user = "dev-user"

	for _, c := range []struct {
		method, path, body string
		want               int64
	}{
		{http.MethodGet, "/v1/me", "", 3},
		{http.MethodGet, "/v1/me/settings", "", 3},
		{http.MethodPatch, "/v1/me/settings", `{"locale":"es"}`, 4},
		{http.MethodPost, "/v1/usage/screen", `{"screen":"today"}`, 2},
	} {
		r.call(c.method, c.path, user, c.body) // the first call creates the account and opens the stamp's window

		if status, queries, _ := r.call(c.method, c.path, user, c.body); status >= 300 || queries != c.want {
			t.Errorf("%s %s: status %d with %d statements, want %d", c.method, c.path, status, queries, c.want)
		}
	}
}
