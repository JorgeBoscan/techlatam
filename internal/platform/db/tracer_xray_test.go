package db_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// grantByQuery is a budget that itself queries the database, as the real one does.
type grantByQuery struct {
	exec func(ctx context.Context) error
}

// datagrams reads every datagram a UDP listener gets until it has been quiet for a moment.
func datagrams(pc net.PacketConn) []map[string]any {
	var out []map[string]any

	buf := make([]byte, 65536)

	for {
		_ = pc.SetReadDeadline(time.Now().Add(300 * time.Millisecond))

		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return out
		}

		_, body, _ := bytes.Cut(buf[:n], []byte("\n"))

		var m map[string]any
		if json.Unmarshal(body, &m) == nil {
			out = append(out, m)
		}
	}
}

func (g grantByQuery) Grant(ctx context.Context) bool { return g.exec(ctx) == nil }

// Falsifier (a), FR-005: a query made outside a request opens no trace, and neither does the budget's own query; the
// same query inside an entry point's root is one child of it.
func TestQueryTracer_OnlyAQueryUnderARootIsSent(t *testing.T) {
	pc, err := (&net.ListenConfig{}).ListenPacket(context.Background(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = pc.Close() })

	var p *pgxpool.Pool

	budget := grantByQuery{exec: func(ctx context.Context) error {
		_, qerr := p.Exec(ctx, "-- name: GrantProbe :exec\nSELECT 1")

		return qerr
	}}

	x, err := tracing.NewXRay(pc.LocalAddr().String(), budget)
	if err != nil {
		t.Fatal(err)
	}

	pl, closePool, err := db.NewWithTracer(context.Background(), &config.Config{DatabaseURL: testdb.DSN(t)}, x)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(closePool)

	p = pl

	// Outside any request: one query on a bare context.
	if _, err = p.Exec(context.Background(), "-- name: Stray :exec\nSELECT 1"); err != nil {
		t.Fatal(err)
	}

	if got := datagrams(pc); len(got) != 0 {
		t.Fatalf("a query on context.Background() sent %d datagrams, want 0: %v", len(got), got)
	}

	// Inside a root: the grant's query is untraced, the request's own query is a child, and the root closes the trace.
	ctx, root := x.StartRoot(context.Background(), "http")
	if _, err = p.Exec(ctx, "-- name: Probe :exec\nSELECT 1"); err != nil {
		t.Fatal(err)
	}

	root.End(nil)

	got := datagrams(pc)
	if len(got) != 2 || got[0]["name"] != "db" || got[1]["name"] != "http" || got[0]["parent_id"] != got[1]["id"] {
		t.Fatalf("datagrams = %v, want one db child then the http root", got)
	}

	if raw, _ := json.Marshal(
		got,
	); strings.Contains(string(raw), "GrantProbe") ||
		strings.Contains(string(raw), "Stray") {
		t.Errorf("an untraced query reached a datagram: %s", raw)
	}
}
