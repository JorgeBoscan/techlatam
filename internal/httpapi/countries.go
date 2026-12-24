package httpapi

import (
	"context"
	"net/http"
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

// WithCountries sets what answers GET /v1/public/countries. Without it the route answers 501.
func WithCountries(build CountriesBuild, cfg CountriesConfig) ServerOption {
	return func(s *Server) { s.countries = newPublicDocument(build, cfg.Memory, cfg.CacheSeconds, cfg.Now) }
}

// GetPublicCountries answers the public country figures (see publicDocument.serve).
func (s *Server) GetPublicCountries(w http.ResponseWriter, r *http.Request) {
	s.countries.serve(w, r, "countries")
}
