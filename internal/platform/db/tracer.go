package db

import (
	"context"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
)

// unnamed is the span's query name when the statement has no sqlc name comment.
const unnamed = "unnamed"

// sqlcName reads the name of sqlc's leading "-- name: <Name> :<kind>" comment. Only a plain word is accepted, so
// nothing but a name can ever reach a span.
var sqlcName = regexp.MustCompile(`^\s*-- name: ([A-Za-z0-9_]{1,64}) :[a-z]+`)

// queryTracer is the pgx tracer that makes one span, named "db", per query. It records the query's name, never its
// text or arguments (FR-004), and the error flag, never the error's text.
type queryTracer struct{ t tracing.Tracer }

type spanKey struct{}

// queryName is the sqlc name of sql, or "unnamed".
func queryName(sql string) string {
	if m := sqlcName.FindStringSubmatch(sql); m != nil {
		return m[1]
	}

	return unnamed
}

// TraceQueryStart implements pgx.QueryTracer.
func (q queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	ctx, span := q.t.Start(ctx, "db", tracing.Attr{Key: tracing.KeyQuery, Value: queryName(data.SQL)})

	return context.WithValue(ctx, spanKey{}, span)
}

// TraceQueryEnd implements pgx.QueryTracer.
func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if span, ok := ctx.Value(spanKey{}).(tracing.Span); ok {
		span.End(data.Err)
	}
}
