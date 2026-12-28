package usage

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
)

// Note is what the code inside one request tells the request counter that wraps it: the signed-in account (set once
// sign-in has run) and the MCP tool being called. The counter then writes everything in one statement after the
// response. It is never stored or logged.
type Note struct {
	mu   sync.Mutex
	user uuid.UUID
	tool string
	keys []string // more keys this request counts under (a screen view)
}

type noteKey struct{}

// WithNote returns ctx carrying a new Note.
func WithNote(ctx context.Context) (context.Context, *Note) {
	n := &Note{}

	return context.WithValue(ctx, noteKey{}, n), n
}

func noteFrom(ctx context.Context) *Note {
	n, _ := ctx.Value(noteKey{}).(*Note)

	return n
}

// NoteUser records the signed-in account on ctx's note; with no note it does nothing.
func NoteUser(ctx context.Context, user uuid.UUID) {
	if n := noteFrom(ctx); n != nil {
		n.mu.Lock()
		n.user = user
		n.mu.Unlock()
	}
}

// NoteTool records the MCP tool being called on ctx's note; with no note it does nothing. The caller has checked the
// name against the registered tools.
func NoteTool(ctx context.Context, tool string) {
	if n := noteFrom(ctx); n != nil {
		n.mu.Lock()
		n.tool = tool
		n.mu.Unlock()
	}
}

// NoteKey records one more key the request counts under, and says whether ctx has a note to hold it. The request
// counter then writes it with the request's own keys, in the same statement. With no note it does nothing and says
// false: the caller counts it itself.
func NoteKey(ctx context.Context, key string) bool {
	n := noteFrom(ctx)
	if n == nil {
		return false
	}

	n.mu.Lock()
	n.keys = append(n.keys, key)
	n.mu.Unlock()

	return true
}

// User is the account noted, or uuid.Nil when sign-in never ran or refused the request.
func (n *Note) User() uuid.UUID {
	n.mu.Lock()
	defer n.mu.Unlock()

	return n.user
}

// Keys are the counters of one finished request: the channel's request keys for status and, for a tool call, the
// tool's key and the overview's call total.
func (n *Note) Keys(channel string, status int) []string {
	keys := RequestKeys(channel, status)

	n.mu.Lock()
	defer n.mu.Unlock()

	if n.tool != "" {
		keys = append(keys, ToolKey(n.tool), metrics.MCPCalls)
	}

	for _, k := range n.keys {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}

	return keys
}
