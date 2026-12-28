package auth

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// The two stamps the database already limits to one write per window (v1-76). The gate keeps this process from asking
// again inside a short part of that window, because the conditional UPDATE would change nothing: it saves the round
// trip, not the rule. The gate is a fraction of the SQL window, not the whole of it: a request that arrives while the
// database is not yet due would otherwise push the stamp a whole window late (the gate would be closed when it falls
// due), and another instance may have stamped meanwhile. So a stamp is never later than today's by more than the gate.
const (
	// webActivityGate is a twelfth of the one hour in TouchWebActivity (queries/15_admin_metrics.sql).
	webActivityGate = 5 * time.Minute
	// tokenTouchGate is a twelfth of the one minute in TouchToken (queries/13_tokens_and_status.sql).
	tokenTouchGate = 5 * time.Second
	// maxGateEntries bounds the map; past it, expired entries go first and a full map of live ones lets calls through.
	maxGateEntries = 10_000
)

// stampGate lets one call per id through each window. The zero value is not ready; a nil gate lets everything through.
type stampGate struct {
	mu     sync.Mutex
	last   map[uuid.UUID]time.Time
	window time.Duration
	now    func() time.Time
}

func newStampGate(window time.Duration, now func() time.Time) *stampGate {
	return &stampGate{last: map[uuid.UUID]time.Time{}, window: window, now: now}
}

// allow reports whether the stamp for id should be sent now, and counts it as sent.
func (g *stampGate) allow(id uuid.UUID) bool {
	if g == nil {
		return true
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := g.now()
	if at, ok := g.last[id]; ok && now.Sub(at) < g.window {
		return false
	}

	if len(g.last) >= maxGateEntries {
		for k, at := range g.last {
			if now.Sub(at) >= g.window {
				delete(g.last, k)
			}
		}
	}

	if len(g.last) < maxGateEntries {
		g.last[id] = now
	}

	return true
}

// forget reopens the gate for id, after a send that failed.
func (g *stampGate) forget(id uuid.UUID) {
	if g == nil {
		return
	}

	g.mu.Lock()
	delete(g.last, id)
	g.mu.Unlock()
}
