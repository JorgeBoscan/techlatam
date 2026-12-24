package httpapi

import (
	"context"
	"net/http"
	"time"
)

// CoverageBuild builds the coverage.v1 document as the exact bytes to send: validated, and made by the code
// `cmd/stats coverage` uses (coverage.Current and Marshal).
type CoverageBuild func(ctx context.Context) ([]byte, error)

// CoverageConfig sets how the public coverage answer is kept, as CountriesConfig does for the countries one.
type CoverageConfig struct {
	Memory       time.Duration
	CacheSeconds int
	Now          func() time.Time
}

// WithCoverage sets what answers GET /v1/public/coverage. Without it the route answers 501.
func WithCoverage(build CoverageBuild, cfg CoverageConfig) ServerOption {
	return func(s *Server) { s.coverage = newPublicDocument(build, cfg.Memory, cfg.CacheSeconds, cfg.Now) }
}

// GetPublicCoverage answers the public coverage figures (v1-67, PRD F9 and F19): aggregates only (see
// publicDocument.serve).
func (s *Server) GetPublicCoverage(w http.ResponseWriter, r *http.Request) {
	s.coverage.serve(w, r, "coverage")
}
