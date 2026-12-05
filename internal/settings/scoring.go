package settings

import (
	"context"
	"errors"
	"fmt"
	"sync"

	scoring "github.com/JorgeBoscan/techlatam/internal/match"
)

// errNoScoringSet is what a ranking request fails with before any settings set is active.
var errNoScoringSet = errors.New(
	`scoring data: no active settings set: run "admin load-data <dir>" or "admin refresh-config"`,
)

// Scoring serves the scoring file (scoring/weights.yaml) of the active settings set to the API and the MCP server.
// It reads it on the first request that ranks jobs, so a database that is down does not stop either from starting,
// and follows AuthSource's cache: at most once every activeSetCheckInterval it checks the active set's id and
// parses the file again only when the set changed, so a refresh applies without a restart. A failed load is not
// kept: the next request tries again.
type Scoring struct {
	sets *AuthSource

	mu  sync.Mutex
	set *Set // the set cfg was parsed from
	cfg *scoring.Config
}

// NewScoring builds the source over store.
func NewScoring(store *Store) *Scoring { return &Scoring{sets: NewAuthSource(store)} }

// Config returns the scoring configuration of the active set; it fits jobs.ScoringSource.
func (s *Scoring) Config(ctx context.Context) (*scoring.Config, error) {
	set, err := s.sets.current(ctx)
	if errors.Is(err, ErrNoActiveSet) {
		return nil, errNoScoringSet
	}

	if err != nil {
		return nil, fmt.Errorf("scoring data: reading the active settings set: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if set == s.set {
		return s.cfg, nil
	}

	cfg, err := scoring.Load(set.FS(), s.sets.store.v)
	if err != nil {
		s.set, s.cfg = nil, nil

		return nil, fmt.Errorf("scoring data: %w", err)
	}

	s.set, s.cfg = set, cfg

	return cfg, nil
}
