package main

import (
	"embed"
	"errors"
	"io/fs"

	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const rankingDir = "testdata/ranking"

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

// rankingSet loads the frozen set and everything the rules ranking and the AI comparison read of it.
type rankingSet struct {
	set    rankset.Set
	v      *schema.Validator
	ranker *rankset.Ranker
}

func loadRankingSet(data fs.FS, p *parse.Parser, g *geo.Gazetteer) (rankingSet, error) {
	sub, err := fs.Sub(rankingFiles, rankingDir)
	if err != nil {
		return rankingSet{}, err
	}
	set, err := rankset.Load(sub)
	if err != nil {
		return rankingSet{}, err
	}
	v, err := schema.New()
	if err != nil {
		return rankingSet{}, errors.New("ranking: cannot load the schemas")
	}
	cfg, err := match.Load(data, v)
	if err != nil {
		return rankingSet{}, err
	}
	return rankingSet{set: set, v: v, ranker: rankset.NewRanker(set, cfg, p, g)}, nil
}

// measureRanking ranks the shared pool for each persona. It reports numbers and enforces none (NFR-004).
func (rs rankingSet) measureRanking() (map[string]PersonaRanking, error) {
	out := map[string]PersonaRanking{}
	for _, per := range rs.set.Personas {
		prof, err := per.MatchProfile(rs.v)
		if err != nil {
			return nil, err
		}
		rel := rs.set.RelevantSet(per.ID)
		ranked := rankset.IDs(rs.ranker.Rank(prof))
		out[per.ID] = PersonaRanking{
			P10: rankset.PrecisionAt(ranked, rel), NDCG10: rankset.NDCGAt(ranked, rel),
			Relevant: len(rel), Top10: ranked[:min(rankset.Cutoff, len(ranked))],
		}
	}
	return out, nil
}
