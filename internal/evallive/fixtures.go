package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// poolSize is how many jobs one persona is ranked against in the labelled pool: every job labelled relevant to it,
// filled up with others. The rules pool is F12's own (rankset.PoolSize).
const poolSize = 30

// topN is the size of the list the overlap is measured on.
const topN = 10

// fixture is one persona with its jobs and its hand labels. Everything in it is invented.
type fixture struct {
	ID       string
	Language string
	Doc      profile.Document
	Items    []jobs.Item
	// JobIDs are the fixture ids of Items, in the order they are sent.
	JobIDs   []string
	Relevant map[uuid.UUID]bool
}

// loadFixtures reads a ranking test set (internal/eval/testdata/ranking or testdata/realsize), read-only, with the
// labelled pool. Its jobs are given what a stored job carries (see item), parsed by parser.
func loadFixtures(fsys fs.FS, parser *parse.Parser) ([]fixture, error) {
	set, err := rankset.Load(fsys)
	if err != nil {
		return nil, fmt.Errorf("evallive: %w", err)
	}

	v, err := schema.New()
	if err != nil {
		return nil, err
	}

	out := make([]fixture, 0, len(set.Personas))

	for _, p := range set.Personas {
		doc, err := p.Document(v)
		if err != nil {
			return nil, fmt.Errorf("evallive: %w", err)
		}

		out = append(out, buildFixture(p.ID, doc, set, parser))
	}

	return out, nil
}

func buildFixture(id string, doc profile.Document, set rankset.Set, parser *parse.Parser) fixture {
	f := fixture{ID: id, Doc: doc, Relevant: map[uuid.UUID]bool{}}
	if len(doc.Languages) > 0 {
		f.Language = doc.Languages[0].Code
	}

	isRelevant := set.RelevantSet(id)
	fixtureOf := map[uuid.UUID]string{}

	for _, j := range set.Jobs {
		f.Items = append(f.Items, item(j, parser))
		f.Relevant[rankset.ItemID(j.ID)] = isRelevant[j.ID]
		fixtureOf[rankset.ItemID(j.ID)] = j.ID
	}

	f.Items = pick(id, f.Items, f.Relevant)
	for _, it := range f.Items {
		f.JobIDs = append(f.JobIDs, fixtureOf[it.ID])
	}

	return f
}

// item is a fixture job as the service would hold it: a company, an eligibility and the real parser's facts, which fill
// the prompt's skills, languages and salary. The labelled pool calls every job eligible.
func item(j rankset.Job, parser *parse.Parser) jobs.Item {
	return poolItem(j, parser.Parse(j.ParseInput()), "eligible")
}

func poolItem(j rankset.Job, feats parse.Features, eligibility string) jobs.Item {
	return jobs.Item{
		ID: rankset.ItemID(j.ID), Title: j.Title, Summary: j.Text, Location: strings.Join(j.Locations, "; "),
		Company: "Empresa " + strings.ToUpper(j.ID), Eligibility: eligibility, Features: feats,
	}
}

// useRulesPool gives every fixture F12's candidate list: the persona's best rankset.PoolSize regular matches by the
// rules, best first, each with the eligibility the pipeline decided. A persona with fewer than 10 candidates is
// reported on warn: a ranking of so few says little.
func useRulesPool(
	fx []fixture, fsys fs.FS, cfg *match.Config, parser *parse.Parser, g *geo.Gazetteer, v *schema.Validator,
	warn io.Writer,
) error {
	set, err := rankset.Load(fsys)
	if err != nil {
		return fmt.Errorf("evallive: %w", err)
	}

	ranker := rankset.NewRanker(set, cfg, parser, g)
	personas := map[string]rankset.Persona{}

	for _, p := range set.Personas {
		personas[p.ID] = p
	}

	for i := range fx {
		prof, err := personas[fx[i].ID].MatchProfile(v)
		if err != nil {
			return fmt.Errorf("evallive: %w", err)
		}

		pool := ranker.RulesPool(prof)
		fx[i].Items, fx[i].JobIDs = nil, rankset.PoolIDs(pool)

		for _, pj := range pool {
			fx[i].Items = append(fx[i].Items, poolItem(pj.Job, pj.Features, pj.Eligibility))
		}

		if len(pool) < rankset.Cutoff {
			_, _ = fmt.Fprintf(warn, "evallive: warning: %s has only %d rules matches to rank\n", fx[i].ID, len(pool))
		}
	}

	return nil
}

// pick keeps every relevant job and fills up to poolSize with the others, then orders them by a hash of the persona and
// the job, so the relevant ones are not first and the order is the same on every run.
func pick(personaID string, items []jobs.Item, relevant map[uuid.UUID]bool) []jobs.Item {
	key := func(it jobs.Item) string {
		sum := sha256.Sum256([]byte(personaID + it.ID.String()))

		return hex.EncodeToString(sum[:])
	}

	sort.Slice(items, func(i, j int) bool { return key(items[i]) < key(items[j]) })

	var chosen []jobs.Item

	for _, it := range items {
		if relevant[it.ID] {
			chosen = append(chosen, it)
		}
	}

	for _, it := range items {
		if !relevant[it.ID] && len(chosen) < poolSize {
			chosen = append(chosen, it)
		}
	}

	sort.Slice(chosen, func(i, j int) bool { return key(chosen[i]) < key(chosen[j]) })

	return chosen
}
