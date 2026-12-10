package applykit

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const source = `{"name":"Greenhouse","type":"ats","url":"https://example.test/job/1",` +
	`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`

type fakeJobs struct {
	item jobs.Item
	err  error
}

type fakeGlobal struct {
	g   settings.Global
	err error
}

func fields(names ...string) []parse.Field {
	out := make([]parse.Field, 0, len(names))
	for _, n := range names {
		out = append(out, parse.Field{Value: n})
	}

	return out
}

func components(states map[string]string) []match.Component {
	out := make([]match.Component, 0, len(match.ComponentKeys))
	for _, k := range match.ComponentKeys {
		s := states[k]
		if s == "" {
			s = match.StateUnknown
		}

		out = append(out, match.Component{Key: k, State: s})
	}

	return out
}

// item is a job requiring Go, PostgreSQL and Kubernetes whose analysis says the profile misses Kubernetes, matches
// the seniority, and has no usable language fact.
func item() jobs.Item {
	return jobs.Item{
		ID:     uuid.New(),
		Source: json.RawMessage(source),
		Features: parse.Features{
			Seniority: parse.Field{Value: "senior"},
			Skills:    parse.Skills{Required: fields("Go", "PostgreSQL", "Kubernetes")},
		},
		Eligibility: "unknown",
		Analysis: match.Analysis{
			Components: components(map[string]string{match.KeySeniority: match.StateYes}),
			Skills:     &match.SkillsSummary{Matched: 2, Total: 3, Missing: []string{"Kubernetes"}},
		},
	}
}

func labels(items []Item, kind string) []string {
	out := []string{}

	for _, it := range items {
		if it.Kind == kind {
			out = append(out, it.Label)
		}
	}

	return out
}

// SC-001: matched skills in meets, missing in to_confirm, none in both; unknown facts produce nothing.
func TestBuild_MeetsAndToConfirm(t *testing.T) {
	kit := Build(item(), nil)

	if got := labels(kit.Meets, KindSkill); !slices.Equal(got, []string{"Go", "PostgreSQL"}) {
		t.Errorf("meets skills = %v", got)
	}

	if got := labels(kit.ToConfirm, KindSkill); !slices.Equal(got, []string{"Kubernetes"}) {
		t.Errorf("to_confirm skills = %v", got)
	}

	if got := labels(kit.Meets, KindSeniority); !slices.Equal(got, []string{"Senior level"}) {
		t.Errorf("meets seniority = %v", got)
	}

	if len(kit.Meets) != 3 || len(kit.ToConfirm) != 1 {
		t.Errorf(
			"meets = %v, to_confirm = %v; the unknown language and eligibility must add no row",
			kit.Meets,
			kit.ToConfirm,
		)
	}

	for _, m := range kit.Meets {
		if slices.Contains(kit.ToConfirm, m) {
			t.Errorf("%v is in both lists", m)
		}
	}

	if kit.OfficialURL != "https://example.test/job/1" {
		t.Errorf("official_url = %q", kit.OfficialURL)
	}
}

func TestBuild_LanguagesSeniorityEligibilityAndContractor(t *testing.T) {
	it := item()
	it.Features.Languages = []parse.Language{{Lang: "en", Level: "C1", Required: true}, {Lang: "pt", Required: false}}
	it.Features.HiringModel.Engagement = "contractor"
	it.Eligibility = "restricted"
	it.Analysis.Components = components(map[string]string{
		match.KeyLanguages: match.StateYes, match.KeySeniority: match.StateNo,
	})

	kit := Build(it, nil)

	if got := labels(kit.Meets, KindLanguage); !slices.Equal(got, []string{"English C1"}) {
		t.Errorf("meets languages = %v (only required languages count)", got)
	}

	if got := labels(kit.ToConfirm, KindSeniority); !slices.Equal(got, []string{"Senior level"}) {
		t.Errorf("to_confirm seniority = %v", got)
	}

	if got := labels(kit.ToConfirm, KindEligibility); len(got) != 2 {
		t.Errorf("to_confirm eligibility = %v, want the restriction and the contractor arrangement", got)
	}

	it.Eligibility = "eligible"
	if got := labels(Build(it, nil).Meets, KindEligibility); len(got) != 1 {
		t.Errorf("meets eligibility = %v", got)
	}
}

// v0-40 FR-004: the web localizes a line from its canonical value (and level), never from the English label. Only
// vocabulary goes there (a seniority value, a language code, a CEFR level, an eligibility code), never job text, and
// skills carry none.
// The contract caps Item.value at 64 characters, as the label: an over-long seniority value is clipped, not sent on.
func TestBuild_ASeniorityValueIsClippedToTheContractsLimit(t *testing.T) {
	it := item()
	it.Features.Seniority = parse.Field{Value: strings.Repeat("s", 200)}

	for _, i := range slices.Concat(Build(it, nil).Meets, Build(it, nil).ToConfirm) {
		if i.Kind == KindSeniority && len([]rune(i.Value)) > 64 {
			t.Errorf("seniority value has %d characters, want at most 64", len([]rune(i.Value)))
		}
	}
}

func TestBuild_ItemsCarryCanonicalValues(t *testing.T) {
	it := item()
	it.Features.Languages = []parse.Language{{Lang: "pt", Level: "c1", Required: true}}
	it.Features.HiringModel.Engagement = "contractor"
	it.Eligibility = "restricted"
	it.Analysis.Components = components(map[string]string{
		match.KeyLanguages: match.StateYes, match.KeySeniority: match.StateYes,
	})

	kit := Build(it, nil)
	got := map[string][2]string{}

	for _, i := range slices.Concat(kit.Meets, kit.ToConfirm) {
		got[i.Kind+"/"+i.Value] = [2]string{i.Label, i.Level}
	}

	want := map[string][2]string{
		"seniority/senior":       {"Senior level", ""},
		"language/pt":            {"Portuguese C1", "C1"},
		"eligibility/restricted": {"Location or work authorization to confirm", ""},
		"eligibility/contractor": {"Contractor arrangement", ""},
	}

	for _, i := range slices.Concat(kit.Meets, kit.ToConfirm) {
		if i.Kind == KindSkill && (i.Value != "" || i.Level != "") {
			t.Errorf("skill line %+v carries a value, want none", i)
		}
	}

	for k, v := range want {
		if got[k] != v {
			t.Errorf("item %q = %v, want %v", k, got[k], v)
		}
	}

	it.Eligibility = "eligible"
	if g := Build(
		it,
		nil,
	).Meets; !slices.ContainsFunc(
		g,
		func(i Item) bool { return i.Kind == KindEligibility && i.Value == "eligible" },
	) {
		t.Errorf("meets = %v, want an eligibility line with value eligible", g)
	}
}

// The fields are for the website only: MCP serializes Item as it always did, labels in English.
func TestItem_MCPJSONIsUnchanged(t *testing.T) {
	raw, err := json.Marshal(Item{Kind: KindLanguage, Label: "English C1", Value: "en", Level: "C1"})
	if err != nil || string(raw) != `{"kind":"language","label":"English C1"}` {
		t.Errorf("json = %s, %v", raw, err)
	}
}

// With no skills block in the analysis nothing is claimed about skills; a capped missing list never moves an
// unnamed missing skill into meets.
func TestBuild_UnknownSkillsAreNeverGuessed(t *testing.T) {
	it := item()
	it.Analysis.Skills = nil

	if kit := Build(it, nil); len(labels(kit.Meets, KindSkill))+len(labels(kit.ToConfirm, KindSkill)) != 0 {
		t.Errorf("skills without an analysis summary: %+v", kit)
	}

	it = item()
	it.Analysis.Skills = &match.SkillsSummary{Matched: 1, Total: 3, Missing: []string{"Kubernetes"}} // one unnamed

	kit := Build(it, nil)
	if got := labels(kit.Meets, KindSkill); len(got) != 0 {
		t.Errorf("meets skills = %v with an unnamed missing skill; want none", got)
	}

	if got := labels(kit.ToConfirm, KindSkill); !slices.Equal(got, []string{"Kubernetes"}) {
		t.Errorf("to_confirm skills = %v", got)
	}
}

func TestBuild_QuestionsChecklistAndEmptyLists(t *testing.T) {
	it := item()
	it.Questions = []jobs.Question{{Label: "Why us?", Required: true}}

	kit := Build(it, []string{"Read", "Apply"})
	if !reflect.DeepEqual(kit.Questions, it.Questions) || !slices.Equal(kit.Checklist, []string{"Read", "Apply"}) {
		t.Errorf("kit = %+v", kit)
	}

	empty := Build(jobs.Item{Source: json.RawMessage(source)}, nil)
	if empty.Meets == nil || empty.ToConfirm == nil || empty.Questions == nil || empty.Checklist == nil {
		t.Errorf("lists must never be nil: %+v", empty)
	}
}

func (f fakeJobs) Get(context.Context, uuid.UUID, uuid.UUID, string) (jobs.Item, error) {
	return f.item, f.err
}

func (f fakeGlobal) ActiveGlobal(context.Context) (settings.Global, error) { return f.g, f.err }

func TestService_ChecklistInTheRequestsLanguageAndEnglishForMCP(t *testing.T) {
	g := settings.Global{ApplyChecklist: []settings.Step{{EN: "Read", ES: "Lee", PT: "Leia"}}}
	svc := NewService(fakeJobs{item: item()}, fakeGlobal{g: g})

	for lang, want := range map[string]string{"es": "Lee", "pt": "Leia", "en": "Read", "fr": "Read"} {
		kit, err := svc.Get(context.Background(), uuid.New(), uuid.New(), "en", lang)
		if err != nil || !slices.Equal(kit.Checklist, []string{want}) {
			t.Errorf("%s: checklist = %v, err = %v; want %q", lang, kit.Checklist, err, want)
		}
	}
}

func TestService_PassesTheJobsErrorOnAndSurvivesASettingsError(t *testing.T) {
	boom := errors.New("boom")
	if _, err := NewService(fakeJobs{err: boom}, fakeGlobal{}).Get(
		context.Background(), uuid.New(), uuid.New(), "en", "en",
	); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the jobs error passed through", err)
	}

	kit, err := NewService(fakeJobs{item: item()}, fakeGlobal{err: boom}).Get(
		context.Background(), uuid.New(), uuid.New(), "en", "en",
	)
	if err != nil || kit.Checklist == nil || len(kit.Checklist) != 0 {
		t.Errorf("a settings error must leave the kit with an empty checklist: %+v, %v", kit, err)
	}
}
