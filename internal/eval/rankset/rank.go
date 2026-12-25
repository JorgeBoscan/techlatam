package rankset

import (
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const (
	// Cutoff is the list length P@10 and NDCG@10 are measured on.
	Cutoff = 10
	// PoolSize is how many of a person's best rules matches the AI ranks. It equals airun/rank.TopMatches (a test in
	// internal/evallive pins that, so this package never imports the AI run).
	PoolSize = 30
)

// Scored is one job as one persona's scorer sees it.
type Scored struct {
	ID       string
	Analysis match.Analysis
}

// PoolJob is one job of the AI's candidate list: the fixture job, what the pipeline read from it and its eligibility.
type PoolJob struct {
	Job         Job
	UUID        uuid.UUID
	Features    parse.Features
	Eligibility string
	Analysis    match.Analysis
}

// Ranker ranks a set's jobs with the rules. Every job has been through the real pipeline once, at construction.
type Ranker struct {
	cfg  *match.Config
	jobs []Job
	pool []match.Job
	elig []string
}

// NewRanker reads every job of set as ingestion does: parse, then decide eligibility.
func NewRanker(set Set, cfg *match.Config, p *parse.Parser, g *geo.Gazetteer) *Ranker {
	r := &Ranker{cfg: cfg, jobs: set.Jobs, pool: make([]match.Job, len(set.Jobs)), elig: make([]string, len(set.Jobs))}
	for i, j := range set.Jobs {
		feats, res := Evaluate(p, g, geo.Current(), j.ParseInput(), j.CountryCodes)
		r.pool[i] = match.Job{Title: j.Title, Summary: j.Text, Features: feats, Eligibility: res.Eligibility}
		r.elig[i] = res.Status
	}
	return r
}

// Rank scores every job through match.Rank: filtered jobs last, then score descending, then id ascending.
func (r *Ranker) Rank(prof match.Profile) []Scored {
	ids := make([]string, len(r.jobs))
	for i, j := range r.jobs {
		ids[i] = j.ID
	}
	return rankJobs(r.cfg, prof, r.pool, ids)
}

// RulesPool is the candidate list F12 sends a person: the best PoolSize of their regular matches (no filtered job, as
// jobs.List drops them), best first, ties by the job's UUID string as the service orders them.
func (r *Ranker) RulesPool(prof match.Profile) []PoolJob {
	var out []PoolJob
	for i, j := range r.jobs {
		a := r.cfg.Rank(prof, r.pool[i])
		if a.Excluded != "" {
			continue
		}
		out = append(out, PoolJob{
			Job: j, UUID: ItemID(j.ID), Features: r.pool[i].Features, Eligibility: r.elig[i], Analysis: a,
		})
	}
	slices.SortFunc(out, func(a, b PoolJob) int {
		if a.Analysis.Score != b.Analysis.Score {
			return b.Analysis.Score - a.Analysis.Score
		}
		return strings.Compare(a.UUID.String(), b.UUID.String())
	})
	return out[:min(PoolSize, len(out))]
}

// PoolIDs are the fixture ids of a pool, in order.
func PoolIDs(pool []PoolJob) []string {
	ids := make([]string, len(pool))
	for i, p := range pool {
		ids[i] = p.Job.ID
	}
	return ids
}

func rankJobs(cfg *match.Config, prof match.Profile, pool []match.Job, ids []string) []Scored {
	out := make([]Scored, len(pool))
	for i, j := range pool {
		out[i] = Scored{ID: ids[i], Analysis: cfg.Rank(prof, j)}
	}
	slices.SortFunc(out, func(a, b Scored) int {
		if x, y := a.Analysis.Excluded != "", b.Analysis.Excluded != ""; x != y {
			if x {
				return 1
			}
			return -1
		}
		if a.Analysis.Score != b.Analysis.Score {
			return b.Analysis.Score - a.Analysis.Score
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// IDs is the fixture ids of a ranking, in order.
func IDs(r []Scored) []string {
	ids := make([]string, len(r))
	for i, s := range r {
		ids[i] = s.ID
	}
	return ids
}

// PrecisionAt is the relevant jobs in the first Cutoff, over min(Cutoff, len(ranked)).
func PrecisionAt(ranked []string, relevant map[string]bool) float64 {
	top := ranked[:min(Cutoff, len(ranked))]
	if len(top) == 0 {
		return 0
	}
	hits := 0
	for _, id := range top {
		if relevant[id] {
			hits++
		}
	}
	return float64(hits) / float64(len(top))
}

// NDCGAt uses binary gains: DCG = sum of rel_i / log2(i+1) over the first Cutoff ranks; the ideal DCG has
// min(Cutoff, |relevant|) ones.
func NDCGAt(ranked []string, relevant map[string]bool) float64 {
	dcg := 0.0
	for i, id := range ranked[:min(Cutoff, len(ranked))] {
		if relevant[id] {
			dcg += 1 / math.Log2(float64(i+2))
		}
	}
	ideal := 0.0
	for i := range min(Cutoff, len(relevant)) {
		ideal += 1 / math.Log2(float64(i+2))
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}
