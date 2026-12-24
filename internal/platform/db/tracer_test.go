package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing/tracingtest"
)

func TestQueryName(t *testing.T) {
	for name, tc := range map[string]struct{ sql, want string }{
		"sqlc comment":        {"-- name: ListNewJobs :many\nSELECT 1", "ListNewJobs"},
		"leading whitespace":  {"\n  -- name: GetJob :one\nSELECT 1", "GetJob"},
		"multi-line sql":      {"-- name: UpsertJob :exec\nINSERT INTO jobs (a,\n b)\nVALUES ($1,\n $2)", "UpsertJob"},
		"no comment":          {"SELECT 'SECRETSQL'", "unnamed"},
		"other comment":       {"-- hello\nSELECT 1", "unnamed"},
		"name is not a word":  {"-- name: has space'; DROP :one\nSELECT 1", "unnamed"},
		"name is too long":    {"-- name: " + strings.Repeat("A", 200) + " :one\nSELECT 1", "unnamed"},
		"comment without sql": {"-- name: Only :exec", "Only"},
		"empty":               {"", "unnamed"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := queryName(tc.sql); got != tc.want {
				t.Errorf("queryName(%q) = %q, want %q", tc.sql, got, tc.want)
			}
		})
	}
}

// FR-004: a database span carries the query's name and nothing from the statement or its arguments.
func TestQueryTracer_RecordsTheNameNeverTheSQLOrArgs(t *testing.T) {
	rec := &tracingtest.Recorder{}
	qt := queryTracer{t: rec}

	ctx, parent := rec.StartRoot(context.Background(), "tool")
	ctx = qt.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{
		SQL:  "-- name: FindUser :one\nSELECT * FROM users WHERE email = 'SECRETSQL' AND id = $1",
		Args: []any{"SECRETARG"},
	})
	qt.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: errors.New("ERRTEXT SECRETSQL")})

	spans := rec.Named("db")
	if len(spans) != 1 {
		t.Fatalf("db spans = %d, want 1", len(spans))
	}

	s := spans[0]
	if s.Parent == nil || s.Parent.Name != "tool" || parent == nil {
		t.Errorf("the db span is not a child of the span in ctx: %+v", s.Parent)
	}

	if len(s.Attrs) != 1 || s.Attrs[tracing.KeyQuery] != "FindUser" {
		t.Errorf("attrs = %v, want only query=FindUser", s.Attrs)
	}

	for _, v := range s.Attrs {
		for _, secret := range []string{"SECRETSQL", "SECRETARG", "ERRTEXT", "SELECT"} {
			if strings.Contains(v, secret) {
				t.Errorf("attribute %q carries %q", v, secret)
			}
		}
	}

	if !s.Ended || s.Err == nil {
		t.Errorf("span ended=%v err=%v, want ended with the error flag", s.Ended, s.Err)
	}
}

func TestQueryTracer_EndWithoutStartIsHarmless(t *testing.T) {
	queryTracer{t: tracing.Noop{}}.TraceQueryEnd(context.Background(), nil, pgx.TraceQueryEndData{})
}
