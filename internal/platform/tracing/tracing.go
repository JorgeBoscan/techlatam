// Package tracing is the Tracer seam (docs/ARCHITECTURE.md §3, §17): business code starts spans through a Tracer
// and never knows where they go. The default is Noop, which does nothing and sends nothing; with tracing switched on
// and an AWS X-Ray daemon address (the Lambda sets one), the XRay exporter sends each finished span to it.
//
// Privacy by allowlist (AGENTS.md guardrails, FR-004): a span carries only attributes whose key is in the fixed set
// below and whose value matches a fixed pattern, enforced by the exporter itself, so a caller that converts any other
// string to a Key, or passes any other value, still leaks nothing. A span never carries a body, a query string, a raw
// path, a header, a user id, an error's text or SQL.
//
// Cost cap (v1-65): only an entry point opens a trace (StartRoot: the HTTP middleware and the ingest run), and only
// after the month's Budget grants it. Start never opens one, so a query made outside a request costs nothing. An
// incoming trace header is never read: no caller can start, join or force a trace.
package tracing

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
)

// The attribute keys a span may carry.
const (
	KeyMethod  Key = "method"  // HTTP method
	KeyRoute   Key = "route"   // the matched route pattern, never the request path
	KeyStatus  Key = "status"  // HTTP status code
	KeyTool    Key = "tool"    // MCP tool name
	KeySource  Key = "source"  // ingestion source key
	KeyOutcome Key = "outcome" // ok, error, tool_error, partial, failed, skipped
	KeyQuery   Key = "query"   // sqlc query name, never SQL text
)

// daemonAddressEnv is set by the Lambda runtime when active tracing is on.
const daemonAddressEnv = "AWS_XRAY_DAEMON_ADDRESS"

// allowed is the one place the allowlist lives.
var allowed = map[Key]bool{
	KeyMethod: true, KeyRoute: true, KeyStatus: true, KeyTool: true, KeySource: true, KeyOutcome: true, KeyQuery: true,
}

// Key names a span attribute. Only the keys above are ever sent.
type Key string

// Attr is one span attribute.
type Attr struct {
	Key   Key
	Value string
}

// Span is one timed unit of work. End sends it; SetAttr must not race with End.
type Span interface {
	// SetAttr adds attributes (keys outside the allowlist are dropped by the exporter).
	SetAttr(attrs ...Attr)
	// End finishes the span. err only marks it as failed: its text is never recorded.
	End(err error)
}

// Tracer starts spans. The returned context carries the new span, so spans started from it are its children.
type Tracer interface {
	// Start opens a child of the span in ctx; with no span in ctx it opens nothing (a Noop span).
	Start(ctx context.Context, name string, attrs ...Attr) (context.Context, Span)
	// StartRoot is the one way to open a trace: an entry point calls it, and it opens one only when the Budget
	// grants it. With a span already in ctx it is Start, never a second root.
	StartRoot(ctx context.Context, name string, attrs ...Attr) (context.Context, Span)
}

// Budget decides whether one more trace may start this month. Any doubt is false: a trace is never owed.
type Budget interface {
	Grant(ctx context.Context) bool
}

// LateBudget is a Budget whose store is wired after the tracer is built: the store needs the database pool, and the
// pool needs the tracer. Until Set is called it grants nothing.
type LateBudget struct{ b atomic.Pointer[Budget] }

// Noop is the tracer used when tracing is off: it opens no socket and allocates nothing.
type Noop struct{}

// Start implements Tracer.
func (Noop) Start(ctx context.Context, _ string, _ ...Attr) (context.Context, Span) {
	return ctx, Noop{}
}

// StartRoot implements Tracer.
func (Noop) StartRoot(ctx context.Context, _ string, _ ...Attr) (context.Context, Span) {
	return ctx, Noop{}
}

// SetAttr implements Span.
func (Noop) SetAttr(...Attr) {}

// End implements Span.
func (Noop) End(error) {}

// Set wires the real budget.
func (l *LateBudget) Set(b Budget) { l.b.Store(&b) }

// Grant implements Budget.
func (l *LateBudget) Grant(ctx context.Context) bool {
	b := l.b.Load()

	return b != nil && (*b).Grant(ctx)
}

// FromConfig is Noop when tracing is off, and the X-Ray exporter when it is on and the daemon address is set. On
// without an address (local runs) is Noop with one INFO line, never an error. Off never touches the budget.
func FromConfig(enabled bool, budget Budget) Tracer {
	if !enabled {
		return Noop{}
	}

	addr := os.Getenv(daemonAddressEnv)
	if addr == "" {
		slog.Info("tracing: switched on but no X-Ray daemon address is set; spans are not sent")

		return Noop{}
	}

	x, err := NewXRay(addr, budget)
	if err != nil {
		slog.Warn("tracing: the X-Ray daemon address is unusable; spans are not sent")

		return Noop{}
	}

	return x
}
