// Package rankset is the frozen ranking test set (invented personas, invented jobs and a recruiter's labels) and the
// rules ranking of it, importable by the quality eval and by the paid AI runner, so both rank the same pool the same
// way. It imports no HTTP client, no AWS SDK and no AI code.
package rankset

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// idSpace namespaces the stable UUIDs of fixture jobs, so a recording replays against the same ids.
var idSpace = uuid.MustParse("5e1a1b0c-0000-4000-8000-000000000042")

// Persona is one invented person: an id and a profile.v1 document.
type Persona struct {
	ID      string         `yaml:"id"`
	Profile map[string]any `yaml:"profile"`
}

// Job is one invented job of the shared pool: what a source could send. It carries no label.
type Job struct {
	ID           string   `yaml:"id"`
	Lang         string   `yaml:"lang"`
	Title        string   `yaml:"title"`
	Text         string   `yaml:"text"`
	Locations    []string `yaml:"locations"`
	CountryCodes []string `yaml:"country_codes"`
	WorkMode     string   `yaml:"work_mode"`
	// Department is the source's own department or category; role-family rules read it before the title.
	Department string  `yaml:"department"`
	Salary     *Salary `yaml:"salary"`
}

// Salary is the pay a source published.
type Salary struct {
	Min      *float64 `yaml:"min"`
	Max      *float64 `yaml:"max"`
	Currency string   `yaml:"currency"`
	Interval string   `yaml:"interval"`
}

// Set is a loaded test set: personas, jobs and, per persona, the ids of the jobs a recruiter called relevant.
type Set struct {
	Personas []Persona
	Jobs     []Job
	Relevant map[string][]string
}

// ItemID is the stable UUID of a fixture job: the id the service would hold, and the one the prompt carries.
func ItemID(fixtureID string) uuid.UUID { return uuid.NewSHA1(idSpace, []byte(fixtureID)) }

// ParseInput is what the parser is given, built the way ingestion builds it.
func (j Job) ParseInput() parse.Input {
	in := parse.Input{
		Title:      j.Title,
		Text:       j.Text,
		WorkMode:   j.WorkMode,
		Locations:  j.Locations,
		Department: j.Department,
	}
	if s := j.Salary; s != nil {
		in.Salary = &parse.SalaryFact{Min: s.Min, Max: s.Max, Currency: s.Currency, Interval: s.Interval}
	}
	return in
}

func readStrict(fsys fs.FS, name string, into any) error {
	raw, err := fs.ReadFile(fsys, name)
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

// Load reads personas.yaml, jobs.yaml and labels.yaml from fsys, strictly, and checks them.
func Load(fsys fs.FS) (Set, error) {
	var set Set
	var labels map[string]struct {
		Relevant []string `yaml:"relevant"`
	}
	raw, err := fs.ReadFile(fsys, "jobs.yaml")
	if err == nil {
		err = refuseExpect(raw)
	}
	if err != nil {
		return Set{}, fmt.Errorf("ranking: %w", err)
	}
	files := map[string]any{"personas.yaml": &set.Personas, "jobs.yaml": &set.Jobs, "labels.yaml": &labels}
	for name, into := range files {
		if err := readStrict(fsys, name, into); err != nil {
			return Set{}, err
		}
	}
	set.Relevant = map[string][]string{}
	for id, l := range labels {
		set.Relevant[id] = l.Relevant
	}
	return set, set.Check()
}

// refuseExpect refuses an `expect` label on a ranking job: the parser's job type has the field, but here the labels
// are the recruiter's relevance lists, and a leftover parser label would be read by nothing.
func refuseExpect(raw []byte) error {
	var rows []map[string]any
	if err := yaml.Unmarshal(raw, &rows); err != nil {
		return fmt.Errorf("jobs.yaml: %w", err)
	}
	for _, r := range rows {
		if _, ok := r["expect"]; ok {
			return fmt.Errorf("job %v has an expect field; ranking jobs carry no parser label", r["id"])
		}
	}
	return nil
}

// Check refuses a label for a job or a persona that does not exist, so a typo cannot lower a number silently.
func (s Set) Check() error {
	ids := map[string]bool{}
	for _, j := range s.Jobs {
		if ids[j.ID] {
			return fmt.Errorf("ranking: job id %s appears twice", j.ID)
		}
		ids[j.ID] = true
	}
	for _, p := range s.Personas {
		if len(s.Relevant[p.ID]) == 0 {
			return fmt.Errorf("ranking: persona %s has no labels", p.ID)
		}
		for _, id := range s.Relevant[p.ID] {
			if !ids[id] {
				return fmt.Errorf("ranking: persona %s labels unknown job %s", p.ID, id)
			}
		}
	}
	return nil
}

// RelevantSet is the persona's relevant job ids as a set.
func (s Set) RelevantSet(persona string) map[string]bool {
	rel := map[string]bool{}
	for _, id := range s.Relevant[persona] {
		rel[id] = true
	}
	return rel
}

// Document validates a persona's profile against profile.v1 with the repo's validator, then decodes it.
func (p Persona) Document(v *schema.Validator) (profile.Document, error) {
	raw, err := json.Marshal(p.Profile)
	if err != nil {
		return profile.Document{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return profile.Document{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	if err := v.Validate(profile.SchemaVersion, payload); err != nil {
		return profile.Document{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	var doc profile.Document
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return profile.Document{}, fmt.Errorf("ranking: persona %s: %w", p.ID, err)
	}
	return doc, nil
}

// MatchProfile is the persona as the scorer reads it.
func (p Persona) MatchProfile(v *schema.Validator) (match.Profile, error) {
	doc, err := p.Document(v)
	if err != nil {
		return match.Profile{}, err
	}
	return jobs.MatchProfile(doc), nil
}

// Evaluate is the one place a job is read: parse it, then decide eligibility through geo.Decide, as ingestion does.
func Evaluate(
	p *parse.Parser, g *geo.Gazetteer, ev geo.Evaluator, in parse.Input, countryCodes []string,
) (parse.Features, geo.Result) {
	feats := p.Parse(in)
	ids := make([]string, 0, len(feats.RedFlags))
	for _, f := range feats.RedFlags {
		ids = append(ids, f.ID)
	}
	gin := geo.Input{
		Locations: in.Locations, CountryCodes: countryCodes, WorkMode: feats.WorkMode.Value,
		Authorization: feats.Authorization,
	}
	if w := feats.TZWindow; w != nil {
		gin.TZWindow = &geo.TZWindow{MinUTCOffset: w.MinUTCOffset, MaxUTCOffset: w.MaxUTCOffset}
	}
	return feats, geo.Decide(g, ev, gin, ids)
}
