// Package ingest: this file (interpret.go, mission v0-03 WP06) reads one job
// before it is written: the full text, the features, the eligibility and the
// rule set version.
//
// Three rules shape it:
//
//   - A crash or an invalid result never costs the job. It is stored with
//     unknown features, unknown eligibility and no version, so the next run
//     reads it as out of date and tries again. Only a red flag survives: the
//     job stays restricted.
//   - Nothing that came from the job is kept in a value that fmt can print.
//     parse.Input holds the full text, and fmt prints a struct that sits in
//     an unexported field of another struct field by field, bypassing the
//     redaction on Input. So the Input is built in the call to Parse and
//     never stored in a variable, a field or a log.
//   - A panic is recovered and its value dropped without being looked at.
package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

// Schemas of the two stored documents (schemas/job_features.v1.json and
// schemas/eligibility.v1.json).
const (
	featuresSchemaName    = "job_features.v1"
	eligibilitySchemaName = "eligibility.v1"
	unknownValue          = "unknown"
)

// Parser is what ingestion needs of *parse.Parser. Parse is pure.
type Parser interface {
	Parse(parse.Input) parse.Features
	Version() string
	// IgnoresSkillTerm is true for a cleaned skill term that is never worth review (the skill_term_ignore rules).
	IgnoresSkillTerm(term string) bool
}

// Parsing is the part of Deps that reads a job. The zero value reads
// nothing: ingestion then behaves as it did before mission v0-03 (facts stay
// out of the fingerprint, stored features stay as they are, no regions).
type Parsing struct {
	Parser    Parser
	Gazetteer *geo.Gazetteer
	Evaluator geo.Evaluator // the zero value means geo.Unknown
	// Vocabulary is the skills vocabulary: with it, skill terms in a posting that it does not know are counted for
	// review (FR-002). Nil counts none.
	Vocabulary *taxonomy.Vocabulary
}

// interpreted is what one parse gives the write: the two documents, the
// version (null after a crash), the places to count, and whether the job
// fell back to unknown.
type interpreted struct {
	features, eligibility []byte
	version               pgtype.Text
	unresolved            []string
	unknownSkills         []string // skill terms of the posting that the vocabulary does not know, sorted
	crashed               bool
	facts                 eligibilityFacts // what the skip rules read of the eligibility
}

// factsInput is what the fingerprint adds when a parser is configured: every
// fact the job was read from, and a hash of the full text, so a change
// anywhere in the text (not only in the excerpt) is seen. Numbers are
// written as text, so a value json cannot encode still has a place.
type factsInput struct {
	Locations    []string     `json:"locations"`
	CountryCodes []string     `json:"country_codes"`
	WorkMode     string       `json:"work_mode"`
	Salary       *salaryInput `json:"salary"`
	TextHash     string       `json:"text_hash"`
	// Department and Language are what the skip rules read; they are left out
	// when the source sent none, so a job without them keeps its fingerprint.
	Department string `json:"department,omitempty"`
	Language   string `json:"language,omitempty"`
}

type salaryInput struct {
	Min      *string `json:"min"`
	Max      *string `json:"max"`
	Currency string  `json:"currency"`
	Interval string  `json:"interval"`
}

// jobSettings are one job's site and company choices, as the parser and the
// eligibility rules take them.
type jobSettings struct {
	parse *parse.Settings
	geo   *geo.Settings
}

func (p Parsing) active() bool { return p.Parser != nil }

// check refuses a parser with no gazetteer, before anything is requested.
func (p Parsing) check() error {
	if p.active() && p.Gazetteer == nil {
		return errors.New("ingest: a parser needs a gazetteer")
	}
	return nil
}

func (p Parsing) evaluator() geo.Evaluator {
	if p.Evaluator.Evaluate == nil {
		return geo.Unknown
	}
	return p.Evaluator
}

// version is the rule set version of a run with no settings: a hash over the
// parser's, the gazetteer's and the evaluator's versions, so a change in any of
// them re-parses unchanged jobs. Each part is length-prefixed, so two different
// sets of parts cannot give the same input to the hash.
func (p Parsing) version() string { return p.versionFor(pgtype.UUID{}) }

// versionFor is version for a run that judges by the settings set setID: the
// id is one more part, so a new set marks every stored job out of date and the
// next run reads each of them again (mission v0-09, FR-022). An invalid id
// adds nothing, and gives the version of a run with no settings.
func (p Parsing) versionFor(setID pgtype.UUID) string {
	h := sha256.New()
	parts := []string{p.Parser.Version(), p.Gazetteer.Version(), p.evaluator().Version}
	if setID.Valid {
		parts = append(parts, setID.String())
	}
	for _, part := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s;", len(part), part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// fullText is what the parser reads: the description and each extra-text
// piece cleaned on its own, joined with line breaks. Cleaning one piece at a
// time keeps an open tag in one from hiding the next, and the line break
// keeps a phrase from matching across two pieces (a space would let it).
func fullText(raw source.RawJob) string {
	pieces := make([]string, 0, 1+len(raw.Facts.ExtraText))
	for _, piece := range append([]string{raw.RawDescription}, raw.Facts.ExtraText...) {
		if clean := cleanText(piece); clean != "" {
			pieces = append(pieces, clean)
		}
	}
	return strings.Join(pieces, "\n")
}

// interpret parses the job and decides its eligibility. Anything that goes
// wrong gives fallback.
//
// js is the job's site and company settings, when the run has them: none or one.
func (p Parsing) interpret(
	v *schema.Validator, title, text, company string, facts source.Facts, js ...jobSettings,
) interpreted {
	var with jobSettings
	if len(js) > 0 {
		with = js[0]
	}
	feats, ok := p.safeParse(title, text, facts, with.parse)
	var flagIDs []string
	if ok {
		for _, flag := range feats.RedFlags {
			flagIDs = append(flagIDs, flag.ID)
		}
	}
	featuresJSON, ok := encode(v, featuresSchemaName, feats, ok)
	if !ok {
		return p.fallback(v, flagIDs)
	}
	in := geo.Input{
		Locations:     facts.Locations,
		CountryCodes:  facts.CountryCodes,
		WorkMode:      feats.WorkMode.Value,
		Settings:      with.geo,
		Authorization: feats.Authorization,
	}
	if w := feats.TZWindow; w != nil {
		in.TZWindow = &geo.TZWindow{MinUTCOffset: w.MinUTCOffset, MaxUTCOffset: w.MaxUTCOffset}
	}
	res, ok := safeDecide(p.Gazetteer, p.evaluator(), in, flagIDs)
	eligibilityJSON, ok := encode(v, eligibilitySchemaName, res.Eligibility, ok)
	if !ok {
		return p.fallback(v, flagIDs)
	}
	return interpreted{
		features: featuresJSON, eligibility: eligibilityJSON,
		version:       pgtype.Text{String: p.version(), Valid: true},
		unresolved:    cleanPlaces(res.Unresolved),
		unknownSkills: UnknownSkillTerms(text, facts.Tags, p.Vocabulary, p.Parser.IgnoresSkillTerm, company),
		facts:         factsFrom(res.WorkMode, res.Countries),
	}
}

// InterpretUserFields reads a job the user typed in (F18, "add a job from anywhere") with the rules that read a
// posting: the title, the place as the posting's place, and the salary and notes as its text. It returns the two
// documents to store; a parser that is missing, crashes or gives an invalid result gives the same unknown
// fallback as a posting, so an add never fails here. No settings are applied: an added job has no site or company
// of its own.
func (p Parsing) InterpretUserFields(
	v *schema.Validator, title, location, salary, notes string,
) (features, eligibility []byte) {
	if !p.active() || p.Gazetteer == nil {
		r := p.fallback(v, nil)
		return r.features, r.eligibility
	}

	var facts source.Facts
	if location != "" {
		facts.Locations = []string{location}
	}

	var text []string
	for _, piece := range []string{salary, notes} {
		if piece != "" {
			text = append(text, piece)
		}
	}

	r := p.interpret(v, title, strings.Join(text, "\n"), "", facts)

	return r.features, r.eligibility
}

// safeParse calls the parser. The Input is built inside the call and goes
// nowhere else. A panic is recovered and its value is never read.
func (p Parsing) safeParse(
	title, text string, facts source.Facts, with *parse.Settings,
) (feats parse.Features, ok bool) {
	defer func() {
		if recover() != nil {
			feats, ok = parse.Features{}, false
		}
	}()
	var salary *parse.SalaryFact
	if facts.Salary != nil {
		fact := parse.SalaryFact(*facts.Salary)
		salary = &fact
	}
	return p.Parser.Parse(parse.Input{
		Title: title, Text: text, Locations: facts.Locations, WorkMode: facts.WorkMode, Salary: salary,
		EmploymentType: facts.EmploymentType, Department: facts.Department, Settings: with,
	}), true
}

// safeDecide calls geo.Decide, recovering a panic without reading its value.
func safeDecide(g *geo.Gazetteer, e geo.Evaluator, in geo.Input, flagIDs []string) (res geo.Result, ok bool) {
	defer func() {
		if recover() != nil {
			res, ok = geo.Result{}, false
		}
	}()
	return geo.Decide(g, e, in, flagIDs), true
}

// encode marshals doc and validates it against the named schema, so what is
// stored always fits it. ok false (or an earlier failure passed in as ok)
// gives nothing.
func encode(v *schema.Validator, name string, doc any, ok bool) ([]byte, bool) {
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	var payload any
	if json.Unmarshal(b, &payload) != nil || v.Validate(name, payload) != nil {
		return nil, false
	}
	return b, true
}

// unknownFeatures is the features document of a job that could not be read.
func unknownFeatures() parse.Features {
	return (*parse.Parser)(nil).Parse(parse.Input{}) // a parser with no rules finds nothing: every part is unknown
}

// fallback is what a job gets when its parse crashed or did not fit its
// schema: unknown features and an empty version, so the next run retries it.
// A red flag found before the failure still restricts the job, through
// Decide, which does not call the evaluator when there is one.
func (p Parsing) fallback(v *schema.Validator, flagIDs []string) interpreted {
	features, _ := encode(v, featuresSchemaName, unknownFeatures(), true)
	unknown := geo.Eligibility{
		Countries: []string{}, Regions: []string{}, WorkMode: unknownValue,
		Status: geo.StatusUnknown, Reasons: []string{geo.ReasonInvalidResult},
	}
	eligibility := unknown
	if len(flagIDs) > 0 {
		if res, ok := safeDecide(nil, geo.Unknown, geo.Input{WorkMode: unknownValue}, flagIDs); ok {
			eligibility = res.Eligibility
		}
	}
	eligibilityJSON, ok := encode(v, eligibilitySchemaName, eligibility, true)
	if !ok {
		eligibilityJSON, _ = encode(v, eligibilitySchemaName, unknown, true)
	}
	return interpreted{features: features, eligibility: eligibilityJSON, crashed: true}
}

func newFactsInput(f source.Facts, text string) *factsInput {
	sum := sha256.Sum256([]byte(text))
	in := &factsInput{
		Locations:    append([]string{}, f.Locations...),
		CountryCodes: append([]string{}, f.CountryCodes...),
		WorkMode:     f.WorkMode,
		TextHash:     hex.EncodeToString(sum[:]),
		Department:   f.Department,
		Language:     f.Language,
	}
	if f.Salary != nil {
		in.Salary = &salaryInput{
			Min: formatAmount(f.Salary.Min), Max: formatAmount(f.Salary.Max),
			Currency: f.Salary.Currency, Interval: f.Salary.Interval,
		}
	}
	return in
}

func formatAmount(v *float64) *string {
	if v == nil {
		return nil
	}
	s := strconv.FormatFloat(*v, 'g', -1, 64)
	return &s
}

// settingsFor builds them from the job's effective settings: none when the run
// has no settings. Words are every language together, sorted, so the same
// settings always give the same value.
func settingsFor(eff *settings.Effective) []jobSettings {
	if eff == nil {
		return nil
	}
	js := jobSettings{
		parse: &parse.Settings{
			WorkModeMap:     itemValues(eff.WorkModeMap.Items),
			DefaultWorkMode: eff.DefaultWorkMode.Value,
		},
		geo: &geo.Settings{
			RemoteWords:              allWords(eff.Words.Remote),
			SeparatorWords:           allWords(eff.Words.Separators),
			Aliases:                  itemValues(eff.Aliases.Items),
			ExclusionWords:           listValues(eff.ExclusionWords),
			IgnoreSourceCountryCodes: eff.UseSourceCountryCodes.Set && !eff.UseSourceCountryCodes.Value,
			DefaultCountry:           eff.DefaultCountry.Value,
			RemoteWithoutPlace:       eff.RemoteWithoutPlace.Value,
			RemoteRegion:             eff.RemoteRegion.Value,
		},
	}
	if len(eff.Regions.Items) > 0 {
		js.geo.Regions = itemValues(eff.Regions.Items)
	}
	return []jobSettings{js}
}

func itemValues[V any](items map[string]settings.Item[V]) map[string]V {
	out := make(map[string]V, len(items))
	for k, it := range items {
		out[k] = it.Value
	}
	return out
}

func listValues(l settings.List[string]) []string {
	out := make([]string, len(l.Items))
	for i, it := range l.Items {
		out[i] = it.Value
	}
	return out
}

// allWords is the words of every language, sorted and without repeats.
func allWords(byLang map[string][]string) []string {
	var all []string
	for _, words := range byLang {
		all = append(all, words...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}
