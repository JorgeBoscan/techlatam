package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// publicDocument is a built public document kept in memory and sent with a max-age (v1-64 countries, v1-67 coverage).
// One build runs at a time: a caller that arrives while another builds waits, then reuses that result, so a burst of
// calls that skip the edge cache costs memory reads, not queries. An error is never kept.
type publicDocument struct {
	build        func(ctx context.Context) ([]byte, error)
	memory       time.Duration
	cacheSeconds int
	now          func() time.Time

	mu   sync.Mutex
	body []byte
	at   time.Time
}

// get returns the document, from memory while it is younger than d.memory.
func (d *publicDocument) get(ctx context.Context) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.body != nil && d.now().Sub(d.at) < d.memory {
		return d.body, nil
	}

	// The build serves every caller that waits behind this one, so it must not die with this caller's request.
	body, err := d.build(context.WithoutCancel(ctx))
	if err != nil {
		return nil, err
	}

	d.body, d.at = body, d.now()

	return body, nil
}

// serve answers the document. It takes no sign-in and reads nothing from the request, so the answer is the same for
// everyone and the edge can keep it. A failure says nothing about its cause and is never cacheable. A nil document is
// a route nobody configured: 501, also never cacheable. name only labels the log line.
func (d *publicDocument) serve(w http.ResponseWriter, r *http.Request, name string) {
	if d == nil {
		w.Header().Set("Cache-Control", "no-store")
		notImplemented(w)

		return
	}

	body, err := d.get(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "public "+name+": building the document failed", "err", err)
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(d.cacheSeconds))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// newPublicDocument keeps build's result for memory and tells the edge to keep it for cacheSeconds; a nil now is
// time.Now.
func newPublicDocument(
	build func(ctx context.Context) ([]byte, error), memory time.Duration, cacheSeconds int, now func() time.Time,
) *publicDocument {
	if now == nil {
		now = time.Now
	}

	return &publicDocument{build: build, memory: memory, cacheSeconds: cacheSeconds, now: now}
}
