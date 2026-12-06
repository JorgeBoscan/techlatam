package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	rankingDir = "testdata/ranking/"
	rankCutoff = 10
)

// rankingFiles is the frozen ranking test set: invented personas and jobs, and the labels a recruiter wrote blind to
// the scorer. Nothing in it is ever edited to improve a number (the checksum test refuses it).
//
//go:embed testdata/ranking
var rankingFiles embed.FS

// PersonaRanking is how one persona's relevant jobs rank. Top10 holds job ids, never job text.
type PersonaRanking struct {
	P10      float64  `json:"p_at_10"`
	NDCG10   float64  `json:"ndcg_at_10"`
	Relevant int      `json:"relevant"`
	Top10    []string `json:"top10"`
}

// rankingJob is one invented job of the shared pool: a parser-fixture job with an id and no label.
type rankingJob struct {
	ID  string `yaml:"id"`
	job `       yaml:",inline"`
}

type persona struct {
	ID      string         `yaml:"id"`
	Profile map[string]any `yaml:"profile"`
}

type rankingSet struct {
	personas []persona
	jobs     []rankingJob
	relevant map[string][]string
}

// scoredJob is one job as one persona's scorer sees it.
type scoredJob struct {
	id       string
	analysis match.Analysis
}

func readStrict(name string, into any) error {
	raw, err := rankingFiles.ReadFile(rankingDir + name)
	if err != nil {
		return fmt.Errorf("ranking: %w", err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("ranking: %s: %w", name, err)
	}
	return nil
}

func loadRankingSet() (rankingSet, error) {
	var set rankingSet
	var labels map[string]struct {
		Relevant []string `yaml:"relevant"`
	}
	files := map[string]any{"personas.yaml": &set.personas, "jobs.yaml": &set.jobs, "labels.yaml": &labels}
	for name, into := range files {
		if err := readStrict(name, into); err != nil {
			return rankingSet{}, err
		}
	}
	raw, err := rankingFiles.ReadFile(rankingDir + "jobs.yaml")
	if err == nil {
		err = refuseExpect(raw)
	}
	if err != nil {
		return rankingSet{}, err
	}
	set.relevant = map[string][]string{}
	for id, l := range labels {
		set.relevant[id] = l.Relevant
	}
	return set, set.check()
}

// refuseExpect refuses an `expect` label on a ranking job: the shared job type has the field, but here the labels
// are the recruiter's relevance lists, and a leftover parser label would be read by nothing.
func refuseExpect(raw []byte) error {
	var rows []map[string]any
	if err := yaml.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("ranking: jobs.yaml: %w", err)
	}
	for _, r := range rows {
		if _, ok := r["expect"]; ok {
			return fmt.Errorf("ranking: job %v has an expect field; ranking jobs carry no parser label", r["id"])
		}
	}
	return nil
}

// check refuses a label for a job or a persona that does not exist, so a typo cannot lower a number silently.
func (s rankingSet) check() error {
	ids := map[string]bool{}
	for _, j := range s.jobs {
		if ids[j.ID] {
			return fmt.Errorf("ranking: job id %s appears twice", j.ID)
		}
		ids[j.ID] = true
	}
	for _, p := range s.personas {
		if len(s.relevant[p.ID]) == 0 {
			return fmt.Errorf("ranking: persona %s has no labels", p.ID)
		}
		for _, id := range s.relevant[p.ID] {
			if !ids[id] {
				return fmt.Errorf("ranking: persona %s labels unknown job %s", p.ID, id)
			}
		}
	}
	return nil
}

// matchProfile validates a persona's profile against profile.v1 with the repo's validator, then decodes it.
func (p persona) matchProfile(v *schema.Validator) (match.Profile, error) {
	raw, err := json.Marshal(p.Profile)
	if err != nil {
		return match.Profile{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return match.Profile{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	if err := v.Validate(profile.SchemaVersion, payload); err != nil {
		return match.Profile{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	var doc profile.Document
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return match.Profile{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	return jobs.MatchProfile(doc), nil
}

// rankJobs scores every job through match.Rank: filtered jobs last, then score descending, then id ascending.
func rankJobs(cfg *match.Config, prof match.Profile, pool []match.Job, ids []string) []scoredJob {
	out := make([]scoredJob, len(pool))
	for i, j := range pool {
		out[i] = scoredJob{id: ids[i], analysis: cfg.Rank(prof, j)}
	}
	slices.SortFunc(out, func(a, b scoredJob) int {
		if x, y := a.analysis.Excluded != "", b.analysis.Excluded != ""; x != y {
			if x {
				return 1
			}
			return -1
		}
		if a.analysis.Score != b.analysis.Score {
			return b.analysis.Score - a.analysis.Score
		}
		return strings.Compare(a.id, b.id)
	})
	return out
}

// precisionAt is the relevant jobs in the first rankCutoff, over min(rankCutoff, len(ranked)).
func precisionAt(ranked []string, relevant map[string]bool) float64 {
	top := ranked[:min(rankCutoff, len(ranked))]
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

// ndcgAt uses binary gains: DCG = sum of rel_i / log2(i+1) over the first rankCutoff ranks; the ideal DCG has
// min(rankCutoff, |relevant|) ones.
func ndcgAt(ranked []string, relevant map[string]bool) float64 {
	dcg := 0.0
	for i, id := range ranked[:min(rankCutoff, len(ranked))] {
		if relevant[id] {
			dcg += 1 / math.Log2(float64(i+2))
		}
	}
	ideal := 0.0
	for i := range min(rankCutoff, len(relevant)) {
		ideal += 1 / math.Log2(float64(i+2))
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}

func rankedIDs(r []scoredJob) []string {
	ids := make([]string, len(r))
	for i, s := range r {
		ids[i] = s.id
	}
	return ids
}

// poolJobs runs every job through the real pipeline, as ingestion does: parse, then decide eligibility.
func poolJobs(set rankingSet, p *parse.Parser, g *geo.Gazetteer) ([]match.Job, []string) {
	pool := make([]match.Job, len(set.jobs))
	ids := make([]string, len(set.jobs))
	for i, j := range set.jobs {
		o := evaluateJob(p, g, geo.Current(), j.job)
		pool[i] = match.Job{Title: j.Title, Summary: j.Text, Features: o.features, Eligibility: o.result.Eligibility}
		ids[i] = j.ID
	}
	return pool, ids
}

// measureRanking ranks the shared pool for each persona. It reports numbers and enforces none (NFR-004).
func measureRanking(data fs.FS, p *parse.Parser, g *geo.Gazetteer) (map[string]PersonaRanking, error) {
	set, err := loadRankingSet()
	if err != nil {
		return nil, err
	}
	v, err := schema.New()
	if err != nil {
		return nil, errors.New("ranking: cannot load the schemas")
	}
	cfg, err := match.Load(data, v)
	if err != nil {
		return nil, err
	}
	pool, ids := poolJobs(set, p, g)
	out := map[string]PersonaRanking{}
	for _, per := range set.personas {
		prof, err := per.matchProfile(v)
		if err != nil {
			return nil, err
		}
		rel := map[string]bool{}
		for _, id := range set.relevant[per.ID] {
			rel[id] = true
		}
		ranked := rankedIDs(rankJobs(cfg, prof, pool, ids))
		out[per.ID] = PersonaRanking{
			P10: precisionAt(ranked, rel), NDCG10: ndcgAt(ranked, rel),
			Relevant: len(rel), Top10: ranked[:min(rankCutoff, len(ranked))],
		}
	}
	return out, nil
}
