package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing/tracingtest"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// captureLogs sends slog's default logger to a buffer for the test and returns the lines logged as JSON objects.
func captureLogs(t *testing.T) func() []map[string]any {
	t.Helper()

	var buf bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	return func() []map[string]any {
		var out []map[string]any

		for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
			var m map[string]any
			if json.Unmarshal(line, &m) == nil {
				out = append(out, m)
			}
		}

		return out
	}
}

// toolCallLines is the "mcp tool call" lines (the contract the SLO metric filters read) for one tool.
func toolCallLines(lines []map[string]any, tool string) []map[string]any {
	var out []map[string]any

	for _, m := range lines {
		if m["msg"] == "mcp tool call" && m["tool"] == tool {
			out = append(out, m)
		}
	}

	return out
}

// tracedRig is newRig's server with the tracer on all three layers: the request middleware, the tools and the pool.
func tracedRig(t *testing.T, rec tracing.Tracer) *rig {
	t.Helper()

	toolsPool(t) // migrates and empties the tables; the rig's own pool below is the traced one

	cfg := &config.Config{DatabaseURL: testdb.Migrated(t)}

	pool, closePool, err := db.NewWithTracer(context.Background(), cfg, rec)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(closePool)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	profiles := profile.NewService(pool, v, 30*24*time.Hour, time.Hour)
	tokens := auth.NewTokens(store.New(pool))
	jobsSvc := jobs.NewService(store.New(pool), profiles, jobs.FixedScoring(ranker))
	services := &Services{
		Profiles: profiles, Jobs: jobsSvc, Schemas: v, Tracer: rec,
		UserLocale: func(ctx context.Context, id uuid.UUID) (string, error) {
			u, uerr := store.New(pool).GetUserByID(ctx, pgtype.UUID{Bytes: id, Valid: true})

			return u.Locale, uerr
		},
	}

	srv := httptest.NewServer(tracing.Middleware(rec,
		Authenticate("aws", tokens, New(Config{Name: "t", Version: "0", Services: services}))))
	t.Cleanup(srv.Close)

	r := &rig{t: t, pool: pool, tokens: tokens, v: v, profs: profiles, jobs: jobsSvc, url: srv.URL, company: uuid.New()}
	r.exec("INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', 'acme')", r.company)

	return r
}

// SC-001: one list_new_jobs call is one trace, request -> tool -> database queries; and the SLO line is logged.
func TestTracing_ListNewJobsIsOneTraceFromRequestToQueries(t *testing.T) {
	logs := captureLogs(t)
	rec := &tracingtest.Recorder{}
	r := tracedRig(t, rec)
	_, token := r.user()
	s := r.as(token)
	mustSetProfile(t, s)
	r.seedJob("Senior Backend Engineer", "Go and Postgres on AWS")

	before := len(rec.Spans())

	if got := r.list(s, nil); len(got) != 1 {
		t.Fatalf("list_new_jobs returned %d jobs, want 1", len(got))
	}

	var tool *tracingtest.Span

	for _, sp := range rec.Spans()[before:] {
		if sp.Name == ToolListNewJobs {
			tool = sp
		}
	}

	if tool == nil || tool.Parent == nil || tool.Parent.Name != "http" || tool.Parent.Parent != nil {
		t.Fatalf("the tool span is not a child of the request span: %+v", tool)
	}

	if tool.Attrs[tracing.KeyTool] != ToolListNewJobs || tool.Attrs[tracing.KeyOutcome] != "ok" || !tool.Ended {
		t.Errorf("tool span attrs = %v ended=%v", tool.Attrs, tool.Ended)
	}

	queries := 0

	for _, sp := range rec.Named("db") {
		if sp.Parent == tool {
			queries++

			if sp.Root() != tool.Root() || sp.Attrs[tracing.KeyQuery] == "" || len(sp.Attrs) != 1 || !sp.Ended {
				t.Errorf("db span %+v is not a named query of the same trace", sp.Attrs)
			}
		}
	}

	if queries == 0 {
		t.Error("no db span is a child of the tool span")
	}

	lines := toolCallLines(logs(), ToolListNewJobs)
	if len(lines) == 0 {
		t.Fatal(`no "mcp tool call" line for list_new_jobs`)
	}

	last := lines[len(lines)-1]
	if ms, isNumber := last["duration_ms"].(float64); !isNumber || ms < 0 || last["outcome"] != "ok" {
		t.Errorf("tool call line = %v, want outcome ok and a numeric duration_ms", last)
	}
}

// The outcomes the SLO and the span carry: ok, tool_error (a failure result), error (an unexpected error).
func TestTracing_OutcomeOfAToolCall(t *testing.T) {
	logs := captureLogs(t)
	rec := &tracingtest.Recorder{}
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	tl := &tools{svc: Services{Tracer: rec, Schemas: v}, now: time.Now}
	args := json.RawMessage(`{"id":"` + uuid.NewString() + `"}`)
	// The tool span is a child of the request's root: without one it opens nothing.
	rootCtx, root := rec.StartRoot(context.Background(), "http")
	defer root.End(nil)

	ctx := auth.WithIdentity(rootCtx, auth.Identity{UserID: uuid.New(), Status: auth.StatusActive})
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: args}}

	for outcome, run := range map[string]handler{
		"ok": func(context.Context, uuid.UUID, json.RawMessage) (result, error) { return result{}, nil },
		"tool_error": func(context.Context, uuid.UUID, json.RawMessage) (result, error) {
			return result{}, &toolError{"no"}
		},
		"error": func(context.Context, uuid.UUID, json.RawMessage) (result, error) {
			return result{}, errors.New("boom with SECRETERR")
		},
	} {
		if _, err := tl.wrap("get_job", run)(ctx, req); err != nil {
			t.Fatal(err)
		}

		lines := toolCallLines(logs(), "get_job")
		if got := lines[len(lines)-1]["outcome"]; got != outcome {
			t.Errorf("outcome = %v, want %s", got, outcome)
		}

		spans := rec.Named("get_job")
		if got := spans[len(spans)-1]; got.Attrs[tracing.KeyOutcome] != outcome ||
			(outcome == "error") != (got.Err != nil) {
			t.Errorf("span for %s: attrs=%v err=%v", outcome, got.Attrs, got.Err)
		}
	}
}

func TestTracing_NotSignedInIsAToolErrorOutcome(t *testing.T) {
	logs := captureLogs(t)
	tl := &tools{svc: Services{}, now: time.Now}

	res, err := tl.wrap("get_job", nil)(context.Background(), &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{}})
	if err != nil || !res.IsError {
		t.Fatalf("res = %v, err = %v", res, err)
	}

	if lines := toolCallLines(logs(), "get_job"); len(lines) != 1 || lines[0]["outcome"] != "tool_error" {
		t.Errorf("lines = %v, want one tool_error line", lines)
	}
}
