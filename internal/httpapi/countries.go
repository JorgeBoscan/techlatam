package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// CountriesBuild builds the countries.v1 document as the exact bytes to send: validated, and made by the code
// `cmd/stats countries` uses (countrystats.Current and Marshal).
type CountriesBuild func(ctx context.Context) ([]byte, error)

// CountriesConfig sets how the public countries answer is kept. Memory is how long a built document is reused (v1-64:
// 5 minutes by default); CacheSeconds is the max-age sent with a 200 so the edge keeps it; Now is the clock (nil is
// time.Now).
type CountriesConfig struct {
	Memory       time.Duration
	CacheSeconds int
	Now          func() time.Time
}

// countries is the memory copy of the built document. One build runs at a time: a caller that arrives while another
// builds waits, then reuses that result, so a burst of calls that skip the edge cache costs memory reads, not queries.
// An error is never kept.
type countries struct {
	build CountriesBuild
	cfg   CountriesConfig

	mu   sync.Mutex
	body []byte
	at   time.Time
}

// WithCountries sets what answers GET /v1/public/countries. Without it the route answers 501.
func WithCountries(build CountriesBuild, cfg CountriesConfig) ServerOption {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return func(s *Server) { s.countries = &countries{build: build, cfg: cfg} }
}

// get returns the document, from memory while it is younger than cfg.Memory.
func (c *countries) get(ctx context.Context) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.body != nil && c.cfg.Now().Sub(c.at) < c.cfg.Memory {
		return c.body, nil
	}

	// The build serves every caller that waits behind this one, so it must not die with this caller's request.
	body, err := c.build(context.WithoutCancel(ctx))
	if err != nil {
		return nil, err
	}

	c.body, c.at = body, c.cfg.Now()

	return body, nil
}

// GetPublicCountries answers the public country figures. It takes no sign-in and reads nothing from the request, so
// the answer is the same for everyone and the edge can keep it. A failure says nothing about its cause and is never
// cacheable.
func (s *Server) GetPublicCountries(w http.ResponseWriter, r *http.Request) {
	if s.countries == nil {
		w.Header().Set("Cache-Control", "no-store")
		notImplemented(w)

		return
	}

	body, err := s.countries.get(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "public countries: building the document failed", "err", err)
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(s.countries.cfg.CacheSeconds))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
