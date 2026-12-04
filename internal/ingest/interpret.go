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
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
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
}

// Parsing is the part of Deps that reads a job. The zero value reads
// nothing: ingestion then behaves as it did before mission v0-03 (facts stay
// out of the fingerprint, stored features stay as they are, no regions).
type Parsing struct {
	Parser    Parser
	Gazetteer *geo.Gazetteer
	Evaluator geo.Evaluator // the zero value means geo.Unknown
}

// interpreted is what one parse gives the write: the two documents, the
// version (null after a crash), the places to count, and whether the job
// fell back to unknown.
type interpreted struct {
	features, eligibility []byte
	version               pgtype.Text
	unresolved            []string
	crashed               bool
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
}

type salaryInput struct {
	Min      *string `json:"min"`
	Max      *string `json:"max"`
	Currency string  `json:"currency"`
	Interval string  `json:"interval"`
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

// version is the rule set version: a hash over the parser's, the
// gazetteer's and the evaluator's versions, so a change in any of them
// re-parses unchanged jobs. Each part is length-prefixed, so two different
// sets of parts cannot give the same input to the hash.
func (p Parsing) version() string {
	h := sha256.New()
	for _, part := range []string{p.Parser.Version(), p.Gazetteer.Version(), p.evaluator().Version} {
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
func (p Parsing) interpret(v *schema.Validator, title, text string, facts source.Facts) interpreted {
	feats, ok := p.safeParse(title, text, facts)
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
	in := geo.Input{Locations: facts.Locations, CountryCodes: facts.CountryCodes, WorkMode: feats.WorkMode.Value}
	res, ok := safeDecide(p.Gazetteer, p.evaluator(), in, flagIDs)
	eligibilityJSON, ok := encode(v, eligibilitySchemaName, res.Eligibility, ok)
	if !ok {
		return p.fallback(v, flagIDs)
	}
	return interpreted{
		features: featuresJSON, eligibility: eligibilityJSON,
		version:    pgtype.Text{String: p.version(), Valid: true},
		unresolved: cleanPlaces(res.Unresolved),
	}
}

// safeParse calls the parser. The Input is built inside the call and goes
// nowhere else. A panic is recovered and its value is never read.
func (p Parsing) safeParse(title, text string, facts source.Facts) (feats parse.Features, ok bool) {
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
	return parse.Features{
		WorkMode:  parse.Field{Value: unknownValue},
		Seniority: parse.Field{Value: unknownValue},
		Salary:    parse.Salary{Currency: unknownValue, Period: unknownValue, Basis: unknownValue},
		RedFlags:  []parse.RedFlag{},
	}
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
