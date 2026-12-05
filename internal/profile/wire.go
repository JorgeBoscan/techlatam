package profile

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// SchemaVersion is the stored profile's schema name (schemas/profile.v1.json).
const SchemaVersion = "profile.v1"

// defaultLanguageLevel is stored for a language that arrives as a bare code through
// the preferences wire shape, which has no level, because profile.v1 requires one.
// It is the lowest level, so it claims nothing the person did not say.
const defaultLanguageLevel = "A1"

// The CV part of profile.v1.
type (
	// Skill is one skill of the CV part.
	Skill struct {
		Name  string `json:"name"`
		Years *int   `json:"years,omitempty"`
		Level string `json:"level,omitempty"`
	}
	// Language is one language of the CV part.
	Language struct {
		Code  string `json:"code"`
		Level string `json:"level"`
	}
	// Leadership is the CV part's leadership summary.
	Leadership struct {
		PeopleManaged *int `json:"people_managed,omitempty"`
		Years         *int `json:"years,omitempty"`
	}
	// CV is the CV part of profile.v1: stored in profiles.cv_json.
	CV struct {
		Schema          string      `json:"schema"`
		RoleFamilies    []string    `json:"role_families,omitempty"`
		TargetTitles    []string    `json:"target_titles,omitempty"`
		Seniority       string      `json:"seniority,omitempty"`
		YearsExperience *int        `json:"years_experience,omitempty"`
		Skills          []Skill     `json:"skills,omitempty"`
		Leadership      *Leadership `json:"leadership,omitempty"`
		Domains         []string    `json:"domains,omitempty"`
		Languages       []Language  `json:"languages,omitempty"`
	}
)

// The preferences part of profile.v1.
type (
	// Location is where the person lives.
	Location struct {
		Country *string `json:"country,omitempty"`
		City    string  `json:"city,omitempty"`
	}
	// MinSalary is the least pay the person accepts. Period and Basis are empty when unknown.
	MinSalary struct {
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
		Period   string  `json:"period,omitempty"`
		Basis    string  `json:"basis,omitempty"`
	}
	// Prefs is the preferences part of profile.v1: stored in profiles.prefs_json.
	Prefs struct {
		Location        *Location  `json:"location,omitempty"`
		WorkModes       []string   `json:"work_modes,omitempty"`
		EmploymentTypes []string   `json:"employment_types,omitempty"`
		MinSalary       *MinSalary `json:"min_salary,omitempty"`
		ExcludeKeywords []string   `json:"exclude_keywords,omitempty"`
		// IncludeNoSalary false hides jobs with no published salary; absent means true.
		IncludeNoSalary *bool `json:"include_no_salary,omitempty"`
	}
)

// Document is the whole profile.v1: both parts flattened into one object.
type Document struct {
	CV
	Prefs
}

// Preferences is the provisional wire shape of GET and PUT /v1/me/preferences
// (api/openapi.yaml). It mirrors the contract's schema and is kept here, not
// taken from the generated code, because the generated type reads amounts as
// float32 and cannot tell an absent min_salary from a null one. A nil field is
// absent; MinSalary holds "null" when the client sent null.
type Preferences struct {
	TargetTitles       *[]string       `json:"target_titles,omitempty"`
	TargetRoleFamilies *[]string       `json:"target_role_families,omitempty"`
	Seniority          *string         `json:"seniority,omitempty"`
	Skills             *[]string       `json:"skills,omitempty"`
	Country            *string         `json:"country,omitempty"`
	WorkModes          *[]string       `json:"work_modes,omitempty"`
	MinSalary          json.RawMessage `json:"min_salary,omitempty"`
	Languages          *[]string       `json:"languages,omitempty"`
	Domains            *[]string       `json:"domains,omitempty"`
	ExcludedKeywords   *[]string       `json:"excluded_keywords,omitempty"`
	IncludeNoSalary    *bool           `json:"include_no_salary,omitempty"`
}

type wireMinSalary struct {
	Amount   *float64 `json:"amount"`
	Currency *string  `json:"currency"`
}

// overlay returns p with the preference fields named in sent replaced by those of in.
func (p Prefs) overlay(in Prefs, sent map[string]any) Prefs {
	has := func(key string) bool { _, ok := sent[key]; return ok }

	if has("location") {
		p.Location = in.Location
	}

	if has("work_modes") {
		p.WorkModes = in.WorkModes
	}

	if has("employment_types") {
		p.EmploymentTypes = in.EmploymentTypes
	}

	if has("min_salary") {
		p.MinSalary = in.MinSalary
	}

	if has("exclude_keywords") {
		p.ExcludeKeywords = in.ExcludeKeywords
	}

	if has("include_no_salary") {
		p.IncludeNoSalary = in.IncludeNoSalary
	}

	return p
}

// ParsePreferences decodes a preferences body strictly: unknown fields and wrong types are refused.
// Unknown fields are named by their JSON pointer (their name, never their value).
func ParsePreferences(raw []byte) (Preferences, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return Preferences{}, &ErrInvalid{Fields: []string{""}} // never the decoder's message: it names values
	}

	if unknown := unknownWireFields(keys); len(unknown) > 0 {
		return Preferences{}, invalid(unknown)
	}

	var w Preferences
	if err := json.Unmarshal(raw, &w); err != nil {
		return Preferences{}, &ErrInvalid{Fields: []string{""}}
	}

	return w, nil
}

// unknownWireFields returns the JSON pointers of the keys the wire shape does not have, in a stable order.
func unknownWireFields(keys map[string]json.RawMessage) []string {
	known := map[string]bool{}

	for f := range reflect.TypeFor[Preferences]().Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		known[name] = true
	}

	var out []string

	for key := range keys {
		if !known[key] {
			out = append(out, "/"+strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1"))
		}
	}

	slices.Sort(out)

	return out
}

// apply merges the wire preferences over the stored profile: an absent field
// keeps what is stored; skill and language names already stored keep their
// years and level; null min_salary clears it; a stored period and basis stay.
// The fields it cannot read are returned as JSON pointers.
func (w Preferences) apply(cv CV, pr Prefs) (CV, Prefs, []string) {
	set(&cv.TargetTitles, w.TargetTitles)
	set(&cv.RoleFamilies, w.TargetRoleFamilies)
	set(&cv.Seniority, w.Seniority)
	set(&cv.Domains, w.Domains)
	set(&pr.WorkModes, w.WorkModes)
	set(&pr.ExcludeKeywords, w.ExcludedKeywords)

	if w.Skills != nil {
		cv.Skills = mergeSkills(cv.Skills, *w.Skills)
	}

	if w.Languages != nil {
		cv.Languages = mergeLanguages(cv.Languages, *w.Languages)
	}

	if w.Country != nil {
		loc := Location{}
		if pr.Location != nil {
			loc = *pr.Location
		}

		loc.Country = w.Country
		pr.Location = &loc
	}

	var bad []string

	pr.MinSalary, bad = mergeMinSalary(pr.MinSalary, w.MinSalary)

	if w.IncludeNoSalary != nil {
		pr.IncludeNoSalary = w.IncludeNoSalary
	}

	return cv, pr, bad
}

// set copies *src over *dst when the client sent the field.
func set[T any](dst, src *T) {
	if src != nil {
		*dst = *src
	}
}

func mergeMinSalary(stored *MinSalary, raw json.RawMessage) (*MinSalary, []string) {
	switch {
	case len(raw) == 0:
		return stored, nil
	case string(raw) == "null":
		return nil, nil
	}

	var in wireMinSalary

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&in); err != nil || in.Amount == nil || in.Currency == nil {
		return stored, []string{"/min_salary"}
	}

	out := MinSalary{Amount: *in.Amount, Currency: *in.Currency}
	if stored != nil {
		out.Period, out.Basis = stored.Period, stored.Basis
	}

	return &out, nil
}

func mergeSkills(stored []Skill, names []string) []Skill {
	out := make([]Skill, 0, len(names))

	for _, name := range names {
		skill := Skill{Name: name}

		if i := slices.IndexFunc(stored, func(s Skill) bool { return s.Name == name }); i >= 0 {
			skill = stored[i]
		}

		out = append(out, skill)
	}

	return out
}

func mergeLanguages(stored []Language, codes []string) []Language {
	out := make([]Language, 0, len(codes))

	for _, code := range codes {
		lang := Language{Code: code, Level: defaultLanguageLevel}

		if i := slices.IndexFunc(stored, func(l Language) bool { return l.Code == code }); i >= 0 {
			lang = stored[i]
		}

		out = append(out, lang)
	}

	return out
}

// Wire renders the stored profile in the preferences wire shape. Fields the
// profile does not hold are left out.
func (d Document) Wire() Preferences {
	var w Preferences

	set := func(list []string) *[]string { return &list }

	if len(d.TargetTitles) > 0 {
		w.TargetTitles = set(d.TargetTitles)
	}

	if len(d.RoleFamilies) > 0 {
		w.TargetRoleFamilies = set(d.RoleFamilies)
	}

	if d.Seniority != "" {
		w.Seniority = &d.Seniority
	}

	w.Skills = namesOf(d.Skills, func(s Skill) string { return s.Name })
	w.Languages = namesOf(d.Languages, func(l Language) string { return l.Code })

	if len(d.Domains) > 0 {
		w.Domains = set(d.Domains)
	}

	if d.Location != nil && d.Location.Country != nil {
		w.Country = d.Location.Country
	}

	if len(d.WorkModes) > 0 {
		w.WorkModes = set(d.WorkModes)
	}

	if len(d.ExcludeKeywords) > 0 {
		w.ExcludedKeywords = set(d.ExcludeKeywords)
	}

	w.IncludeNoSalary = d.IncludeNoSalary

	if d.MinSalary != nil {
		// Marshalling two plain fields cannot fail.
		w.MinSalary, _ = json.Marshal(wireMinSalary{Amount: &d.MinSalary.Amount, Currency: &d.MinSalary.Currency})
	}

	return w
}

func namesOf[T any](items []T, name func(T) string) *[]string {
	if len(items) == 0 {
		return nil
	}

	out := make([]string, len(items))
	for i, item := range items {
		out[i] = name(item)
	}

	return &out
}

// wirePointer renames a profile.v1 JSON pointer to the preferences wire shape, so
// a client sees the field names it sent.
func wirePointer(p string) string {
	rename := []struct{ from, to string }{
		{"/role_families", "/target_role_families"},
		{"/exclude_keywords", "/excluded_keywords"},
		{"/location/country", "/country"},
	}

	for _, r := range rename {
		if rest, ok := strings.CutPrefix(p, r.from); ok {
			return r.to + rest
		}
	}

	// skills/N/name and languages/N/code are plain strings on the wire.
	for _, list := range []string{"/skills/", "/languages/"} {
		if rest, ok := strings.CutPrefix(p, list); ok {
			index, _, _ := strings.Cut(rest, "/")

			return list + index
		}
	}

	return p
}
