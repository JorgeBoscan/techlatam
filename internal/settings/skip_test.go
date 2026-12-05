package settings_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

var skipNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func strList(l settings.Layer, vs ...string) settings.List[string] {
	out := settings.List[string]{Set: true, Layer: l}
	for _, v := range vs {
		out.Items = append(out.Items, settings.Item[string]{Value: v, Layer: l})
	}
	return out
}

func maxAge(days int) settings.Scalar[int] {
	return settings.Scalar[int]{Value: days, Set: true, Layer: settings.LayerGlobal}
}

func disabled(l settings.Layer) settings.Scalar[bool] {
	return settings.Scalar[bool]{Value: false, Set: true, Layer: l}
}

// job is an input no setting skips; mod changes what a case needs.
func job(mod func(*settings.SkipInput)) settings.SkipInput {
	in := settings.SkipInput{
		ExternalID: "j-1", Title: "Backend Engineer", Description: "Build things.",
	}
	if mod != nil {
		mod(&in)
	}
	return in
}

func reason(setting string, l settings.Layer, value string) *settings.Reason {
	return &settings.Reason{Setting: setting, Layer: l, Value: value}
}

func TestSkip_Rules(t *testing.T) {
	const (
		g, s, c = settings.LayerGlobal, settings.LayerSite, settings.LayerCompany
	)
	tests := []struct {
		name string
		e    settings.Effective
		in   settings.SkipInput
		want *settings.Reason
	}{
		{"nothing set, nothing skipped", settings.Effective{}, job(nil), nil},

		// enabled
		{"global disabled", settings.Effective{Enabled: disabled(g)}, job(nil), reason("enabled", g, "false")},
		{"site disabled", settings.Effective{Enabled: disabled(s)}, job(nil), reason("enabled", s, "false")},
		{"company disabled", settings.Effective{Enabled: disabled(c)}, job(nil), reason("enabled", c, "false")},

		// exclude_job_ids
		{"job id is exact", settings.Effective{ExcludeJobIDs: strList(c, "j-1")}, job(nil),
			reason("exclude_job_ids", c, "j-1")},
		{"job id is not a prefix", settings.Effective{ExcludeJobIDs: strList(c, "j-")}, job(nil), nil},
		{"job id is case sensitive", settings.Effective{ExcludeJobIDs: strList(c, "J-1")}, job(nil), nil},
		{"empty external id never matches", settings.Effective{ExcludeJobIDs: strList(c, "")},
			job(func(in *settings.SkipInput) { in.ExternalID = "" }), nil},

		// max_age_days
		{"older than max age", settings.Effective{MaxAgeDays: maxAge(90)},
			job(func(in *settings.SkipInput) { in.PostedAt = skipNow.AddDate(0, 0, -91) }),
			reason("max_age_days", g, "90")},
		{"exactly max age is kept", settings.Effective{MaxAgeDays: maxAge(90)},
			job(func(in *settings.SkipInput) { in.PostedAt = skipNow.AddDate(0, 0, -90) }), nil},
		{"no date is never skipped for age", settings.Effective{MaxAgeDays: maxAge(1)}, job(nil), nil},
		{"future date is kept", settings.Effective{MaxAgeDays: maxAge(1)},
			job(func(in *settings.SkipInput) { in.PostedAt = skipNow.AddDate(0, 0, 3) }), nil},

		// allowed_work_modes (US1 #1, #2)
		{"onsite where only remote is allowed", settings.Effective{AllowedWorkModes: strList(s, "remote")},
			job(func(in *settings.SkipInput) { in.WorkMode = "onsite" }),
			reason("allowed_work_modes", s, "onsite")},
		{"hybrid where the company allows it", settings.Effective{AllowedWorkModes: strList(c, "remote", "hybrid")},
			job(func(in *settings.SkipInput) { in.WorkMode = "hybrid" }), nil},
		{
			"unknown work mode is never skipped",
			settings.Effective{AllowedWorkModes: strList(s, "remote")},
			job(nil),
			nil,
		},
		{"empty allowed list restricts nothing", settings.Effective{AllowedWorkModes: strList(s)},
			job(func(in *settings.SkipInput) { in.WorkMode = "onsite" }), nil},

		// countries (US5 #4)
		{"only open to an excluded country", settings.Effective{ExcludedCountries: strList(s, "VE")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"VE"} }),
			reason("excluded_countries", s, "VE")},
		{"open to one more country is kept", settings.Effective{ExcludedCountries: strList(s, "VE")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"VE", "CO"} }), nil},
		{"every country excluded, first one reported", settings.Effective{ExcludedCountries: strList(s, "VE", "CU")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"CU", "VE"} }),
			reason("excluded_countries", s, "CU")},
		{"only open to an unsupported country", settings.Effective{SupportedCountries: strList(g, "CO", "MX")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"US"} }),
			reason("supported_countries", g, "US")},
		{"one supported country is enough", settings.Effective{SupportedCountries: strList(g, "CO", "MX")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"US", "MX"} }), nil},
		{"excluded and unsupported mixed", settings.Effective{
			SupportedCountries: strList(g, "CO"), ExcludedCountries: strList(c, "CO")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"US", "CO"} }),
			reason("supported_countries", g, "US")},
		{"unknown places are never skipped", settings.Effective{
			SupportedCountries: strList(g, "CO"), ExcludedCountries: strList(s, "VE")}, job(nil), nil},
		{"codes compare without case", settings.Effective{ExcludedCountries: strList(s, "VE")},
			job(func(in *settings.SkipInput) { in.Countries = []string{"ve"} }),
			reason("excluded_countries", s, "VE")},

		// present but empty lists restrict nothing, like absent ones (maintainer, 2026-12-05)
		{"empty supported countries restricts nothing", settings.Effective{SupportedCountries: strList(g)},
			job(func(in *settings.SkipInput) { in.Countries = []string{"US"} }), nil},
		{"empty excluded countries restricts nothing", settings.Effective{ExcludedCountries: strList(g)},
			job(func(in *settings.SkipInput) { in.Countries = []string{"US"} }), nil},
		{"empty languages restricts nothing", settings.Effective{Languages: strList(g)},
			job(func(in *settings.SkipInput) { in.Language = "de" }), nil},

		// departments
		{"department keyword", settings.Effective{ExcludeDepartments: strList(s, "Sales")},
			job(func(in *settings.SkipInput) { in.Department = "Global sales team" }),
			reason("exclude_departments", s, "Sales")},
		{"no department is never skipped", settings.Effective{ExcludeDepartments: strList(s, "Sales")}, job(nil), nil},

		// languages
		{"language outside the list", settings.Effective{Languages: strList(g, "es", "en")},
			job(func(in *settings.SkipInput) { in.Language = "de" }),
			reason("languages", g, "de")},
		{"language in the list", settings.Effective{Languages: strList(g, "es", "en")},
			job(func(in *settings.SkipInput) { in.Language = "EN" }), nil},
		{"unknown language is never skipped", settings.Effective{Languages: strList(g, "es")}, job(nil), nil},

		// title keywords (US1 #3, #4)
		{
			"title lacks every include keyword",
			settings.Effective{IncludeTitleKeywords: strList(s, "engineer", "developer")},
			job(func(in *settings.SkipInput) { in.Title = "Sales Lead" }),
			reason("include_title_keywords", s, ""),
		},
		{"title has an include keyword", settings.Effective{IncludeTitleKeywords: strList(s, "engineer", "developer")},
			job(nil), nil},
		{"empty include list restricts nothing", settings.Effective{IncludeTitleKeywords: strList(s)}, job(nil), nil},
		{"exclude title keyword", settings.Effective{ExcludeTitleKeywords: strList(s, "intern")},
			job(func(in *settings.SkipInput) { in.Title = "Intern" }),
			reason("exclude_title_keywords", s, "intern")},
		{"intern is not international", settings.Effective{ExcludeTitleKeywords: strList(s, "intern")},
			job(func(in *settings.SkipInput) { in.Title = "International Sales" }), nil},
		{"accents fold: Gerente and gérente", settings.Effective{ExcludeTitleKeywords: strList(s, "Gerente")},
			job(func(in *settings.SkipInput) { in.Title = "gérente de ventas" }),
			reason("exclude_title_keywords", s, "Gerente")},
		{"several words with extra spaces", settings.Effective{ExcludeTitleKeywords: strList(s, "engineering manager")},
			job(func(in *settings.SkipInput) { in.Title = "Senior Engineering  Manager" }),
			reason("exclude_title_keywords", s, "engineering manager")},

		// description
		{"exclude description keyword", settings.Effective{ExcludeDescriptionKeywords: strList(g, "pyramid")},
			job(func(in *settings.SkipInput) { in.Description = "A PYRAMID scheme." }),
			reason("exclude_description_keywords", g, "pyramid")},
		{"description is not searched for title keywords", settings.Effective{ExcludeTitleKeywords: strList(s, "scam")},
			job(func(in *settings.SkipInput) { in.Description = "scam" }), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.e.Skip(tt.in, skipNow); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Skip = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Get on Board's category_name is its department, so exclude_departments
// applies to its jobs: facts built directly, no adapter.
func TestSkip_GetOnBoardDepartment(t *testing.T) {
	facts := source.Facts{Department: "Sales"}
	e := settings.Effective{Site: "getonbrd", ExcludeDepartments: strList(settings.LayerSite, "Sales")}
	in := job(func(in *settings.SkipInput) { in.Department = facts.Department })
	want := reason("exclude_departments", settings.LayerSite, "Sales")
	if got := e.Skip(in, skipNow); !reflect.DeepEqual(got, want) {
		t.Fatalf("Skip = %+v, want %+v", got, want)
	}
}

// Each item keeps its own layer: an item the company added says "company",
// one inherited from the job site says "job site" (T027).
func TestSkip_ReportsTheLayerOfTheMatchedItem(t *testing.T) {
	e := settings.Effective{ExcludeTitleKeywords: settings.List[string]{
		Set: true, Layer: settings.LayerSite,
		Items: []settings.Item[string]{
			{Value: "intern", Layer: settings.LayerSite},
			{Value: "manager", Layer: settings.LayerCompany},
		},
	}}
	for title, want := range map[string]settings.Layer{
		"Intern": settings.LayerSite, "Engineering Manager": settings.LayerCompany,
	} {
		got := e.Skip(job(func(in *settings.SkipInput) { in.Title = title }), skipNow)
		if got == nil || got.Layer != want {
			t.Fatalf("title %q: got %+v, want layer %q", title, got, want)
		}
	}
}

// US2 #3: several settings match, the first in R-6 order is the reason.
func TestSkip_FirstMatchInOrderWins(t *testing.T) {
	e := settings.Effective{
		ExcludeTitleKeywords:       strList(settings.LayerSite, "intern"),
		ExcludeDescriptionKeywords: strList(settings.LayerGlobal, "scam"),
		AllowedWorkModes:           strList(settings.LayerSite, "remote"),
	}
	in := job(func(in *settings.SkipInput) {
		in.Title, in.Description, in.WorkMode = "Intern", "a scam", "onsite"
	})
	if got := e.Skip(in, skipNow); got == nil || got.Setting != "allowed_work_modes" {
		t.Fatalf("got %+v, want allowed_work_modes first", got)
	}
}

// With the layering set (US1 #1 to #4, #8) through Resolve.
func TestSkip_WithResolvedSettings(t *testing.T) {
	set := layering(t)
	tests := []struct {
		name, company string
		in            settings.SkipInput
		want          *settings.Reason
	}{
		{"#1 onsite, no company entry", "nobody",
			job(func(in *settings.SkipInput) { in.WorkMode = "onsite" }),
			reason("allowed_work_modes", settings.LayerSite, "onsite")},
		{"#2 hybrid, company allows it", "examplelabs",
			job(func(in *settings.SkipInput) { in.WorkMode = "hybrid" }), nil},
		{"#3 intern and manager, extended list", "examplelabs",
			job(func(in *settings.SkipInput) { in.Title = "Intern" }),
			reason("exclude_title_keywords", settings.LayerSite, "intern")},
		{"#3 manager, extended list", "examplelabs",
			job(func(in *settings.SkipInput) { in.Title = "Engineering Manager" }),
			reason("exclude_title_keywords", settings.LayerCompany, "manager")},
		{"#3 other company only skips intern", "nobody",
			job(func(in *settings.SkipInput) { in.Title = "Engineering Manager" }), nil},
		{"#4 replaced list does not skip intern", "cedro-data",
			job(func(in *settings.SkipInput) { in.Title = "Intern" }), nil},
		{"#8 disabled company", "paused-co", job(nil),
			reason("enabled", settings.LayerCompany, "false")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := set.Resolve("lever", tt.company)
			if err != nil {
				t.Fatal(err)
			}
			if got := e.Skip(tt.in, skipNow); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Skip = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// R-6 by behaviour, not by name: an input and settings that trigger all ten
// rules, then rules 1..i are switched off one at a time and the reason must
// move to rule i+1. A swap of the check functions alone fails here.
func TestSkip_EvaluationOrderByBehaviour(t *testing.T) {
	const g = settings.LayerGlobal
	e := settings.Effective{
		Enabled:                    disabled(g),
		ExcludeJobIDs:              strList(g, "j-1"),
		MaxAgeDays:                 maxAge(1),
		AllowedWorkModes:           strList(g, "remote"),
		ExcludedCountries:          strList(g, "US"),
		SupportedCountries:         strList(g, "CO"),
		ExcludeDepartments:         strList(g, "sales"),
		Languages:                  strList(g, "es"),
		IncludeTitleKeywords:       strList(g, "engineer"),
		ExcludeTitleKeywords:       strList(g, "intern"),
		ExcludeDescriptionKeywords: strList(g, "scam"),
	}
	in := job(func(in *settings.SkipInput) {
		in.PostedAt = skipNow.AddDate(0, 0, -30)
		in.WorkMode, in.Countries, in.Department, in.Language = "onsite", []string{"US"}, "Sales", "de"
		in.Title, in.Description = "Sales intern", "a scam"
	})
	steps := []struct {
		want string
		off  func(*settings.Effective)
	}{
		{"enabled", func(e *settings.Effective) { e.Enabled = settings.Scalar[bool]{} }},
		{"exclude_job_ids", func(e *settings.Effective) { e.ExcludeJobIDs = settings.List[string]{} }},
		{"max_age_days", func(e *settings.Effective) { e.MaxAgeDays = settings.Scalar[int]{} }},
		{"allowed_work_modes", func(e *settings.Effective) { e.AllowedWorkModes = settings.List[string]{} }},
		{"excluded_countries", func(e *settings.Effective) {
			e.ExcludedCountries, e.SupportedCountries = settings.List[string]{}, settings.List[string]{}
		}},
		{"exclude_departments", func(e *settings.Effective) { e.ExcludeDepartments = settings.List[string]{} }},
		{"languages", func(e *settings.Effective) { e.Languages = settings.List[string]{} }},
		{"include_title_keywords", func(e *settings.Effective) { e.IncludeTitleKeywords = settings.List[string]{} }},
		{"exclude_title_keywords", func(e *settings.Effective) { e.ExcludeTitleKeywords = settings.List[string]{} }},
		{
			"exclude_description_keywords",
			func(e *settings.Effective) { e.ExcludeDescriptionKeywords = settings.List[string]{} },
		},
	}
	for _, st := range steps {
		got := e.Skip(in, skipNow)
		if got == nil || got.Setting != st.want {
			t.Fatalf("with the rules before %q off: got %+v", st.want, got)
		}
		st.off(&e)
	}
	if got := e.Skip(in, skipNow); got != nil {
		t.Fatalf("every rule off: got %+v, want nil", got)
	}
}

func TestSkipOrderIsPinned(t *testing.T) {
	want := []string{
		"enabled", "exclude_job_ids", "max_age_days", "allowed_work_modes", "supported_countries / excluded_countries",
		"exclude_departments", "languages", "include_title_keywords", "exclude_title_keywords",
		"exclude_description_keywords",
	}
	if got := settings.SkipOrder(); !slices.Equal(got, want) {
		t.Fatalf("skip order = %v\nwant       %v", got, want)
	}
}

// NFR-006: same input, same answer.
func TestSkip_IsDeterministic(t *testing.T) {
	e := settings.Effective{
		ExcludeTitleKeywords: strList(settings.LayerSite, "intern", "manager"),
		ExcludedCountries:    strList(settings.LayerSite, "VE", "CU"),
	}
	in := job(func(in *settings.SkipInput) {
		in.Title, in.Countries = "Intern Manager", []string{"VE", "CU"}
	})
	first := e.Skip(in, skipNow)
	for range 100 {
		if got := e.Skip(in, skipNow); !reflect.DeepEqual(got, first) {
			t.Fatalf("got %+v, then %+v", first, got)
		}
	}
}
