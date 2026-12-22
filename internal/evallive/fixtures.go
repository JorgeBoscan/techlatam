package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

// poolSize is how many jobs one persona is ranked against: every job labelled relevant to it, filled up with others.
const poolSize = 30

// topN is the size of the list the overlap is measured on.
const topN = 10

var idSpace = uuid.MustParse("5e1a1b0c-0000-4000-8000-000000000042")

// fixture is one persona with its jobs and its hand labels. Everything in it is invented.
type fixture struct {
	ID       string
	Language string
	Doc      profile.Document
	Items    []jobs.Item
	Relevant map[uuid.UUID]bool
}

type personaRow struct {
	ID      string         `yaml:"id"`
	Profile map[string]any `yaml:"profile"`
}

type jobRow struct {
	ID         string   `yaml:"id"`
	Title      string   `yaml:"title"`
	Text       string   `yaml:"text"`
	Locations  []string `yaml:"locations"`
	WorkMode   string   `yaml:"work_mode"`
	Department string   `yaml:"department"`
}

// itemID is the stable UUID of a fixture job, so recordings replay against the same ids.
func itemID(fixtureID string) uuid.UUID { return uuid.NewSHA1(idSpace, []byte(fixtureID)) }

// loadFixtures reads a ranking test set (internal/eval/testdata/ranking or testdata/realsize), read-only. Its jobs are
// given what a stored job carries (see item), parsed by parser.
func loadFixtures(fsys fs.FS, parser *parse.Parser) ([]fixture, error) {
	var (
		personas []personaRow
		pool     []jobRow
		labels   map[string]struct {
			Relevant []string `yaml:"relevant"`
		}
	)

	for name, dst := range map[string]any{"personas.yaml": &personas, "jobs.yaml": &pool, "labels.yaml": &labels} {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("evallive: %w", err)
		}

		if err = yaml.Unmarshal(raw, dst); err != nil {
			return nil, fmt.Errorf("evallive: %s: %w", name, err)
		}
	}

	out := make([]fixture, 0, len(personas))

	for _, p := range personas {
		f, err := buildFixture(p, pool, labels[p.ID].Relevant, parser)
		if err != nil {
			return nil, err
		}

		out = append(out, f)
	}

	return out, nil
}

func buildFixture(p personaRow, pool []jobRow, relevant []string, parser *parse.Parser) (fixture, error) {
	raw, err := json.Marshal(p.Profile)
	if err != nil {
		return fixture{}, fmt.Errorf("evallive: persona %s: %w", p.ID, err)
	}

	f := fixture{ID: p.ID, Relevant: map[uuid.UUID]bool{}}

	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()

	if err = dec.Decode(&f.Doc); err != nil {
		return fixture{}, fmt.Errorf("evallive: persona %s: %w", p.ID, err)
	}

	if len(f.Doc.Languages) > 0 {
		f.Language = f.Doc.Languages[0].Code
	}

	isRelevant := map[string]bool{}
	for _, id := range relevant {
		isRelevant[id] = true
	}

	for _, j := range pool {
		f.Items = append(f.Items, item(j, parser))
		f.Relevant[itemID(j.ID)] = isRelevant[j.ID]
	}

	f.Items = pick(p.ID, f.Items, f.Relevant)

	return f, nil
}

// item is a fixture job as the service would hold it: a company, an eligibility and the real parser's facts, which fill
// the prompt's skills, languages and salary.
func item(j jobRow, parser *parse.Parser) jobs.Item {
	return jobs.Item{
		ID: itemID(j.ID), Title: j.Title, Summary: j.Text, Location: strings.Join(j.Locations, "; "),
		Company: "Empresa " + strings.ToUpper(j.ID), Eligibility: "eligible",
		Features: parser.Parse(parse.Input{
			Title: j.Title, Text: j.Text, WorkMode: j.WorkMode, Locations: j.Locations, Department: j.Department,
		}),
	}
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
