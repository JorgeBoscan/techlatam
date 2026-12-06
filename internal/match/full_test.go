package match_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// These tests cover the full scorer of v0-20: parsed skills with related credit, languages, employment type,
// confidence over six inputs, the required-skills explanation and personalization from discards.

func sampleFS(t *testing.T, edit func(name string, body []byte) []byte) fs.FS {
	t.Helper()

	out := fstest.MapFS{}

	err := fs.WalkDir(os.DirFS(dataSample), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		body, err := fs.ReadFile(os.DirFS(dataSample), name)
		if err != nil {
			return err
		}

		if edit != nil {
			body = edit(name, body)
		}

		if body != nil {
			out[name] = &fstest.MapFile{Data: body}
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func loadFrom(t *testing.T, fsys fs.FS) *match.Config {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	c, err := match.Load(fsys, v)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return c
}

// loadLegacy is the sample with every block added in v0-20 removed: the data a deployment has before the new
// keys are committed (R8). The scorer must behave as it did before the mission.
func loadLegacy(t *testing.T) *match.Config {
	t.Helper()

	return loadFrom(t, sampleFS(t, func(name string, body []byte) []byte {
		if name != "scoring/weights.yaml" {
			return nil // no taxonomy either
		}

		var doc map[string]any
		if err := yaml.Unmarshal(body, &doc); err != nil {
			t.Fatal(err)
		}

		delete(doc, "personalization")

		params, _ := doc["params"].(map[string]any)
		for _, k := range []string{"skills", "languages", "employment"} {
			delete(params, k)
		}

		out, err := yaml.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}

		return out
	}))
}

func field(v string) parse.Field { return parse.Field{Value: v} }

func fields(vs ...string) []parse.Field {
	out := make([]parse.Field, len(vs))
	for i, v := range vs {
		out[i] = field(v)
	}

	return out
}

// fullProfile is a senior backend engineer in Chile who knows five of the six skills fullJob requires.
func fullProfile() match.Profile {
	return match.Profile{
		RoleFamilies: []string{"engineering"},
		TargetTitles: []string{"Backend Engineer"},
		Skills:       []string{"Go", "Postgres", "Docker", "AWS", "gRPC"}, // "Postgres" is an alias
		WorkModes:    []string{"remote"}, Seniority: "senior", Country: "CL",
		MinSalary:       minUSD(5000, "month", "gross"),
		Languages:       []match.Language{{Code: "en", Level: "C1"}, {Code: "es", Level: "native"}},
		EmploymentTypes: []string{"employee"},
	}
}

// fullJob states all six inputs: it requires six skills, English at B2 and an employee contract.
func fullJob() match.Job {
	j := baseJob()
	j.Features.Salary = usd(6000, 8000, "month", "gross")
	j.Features.Skills = parse.Skills{
		Required:   fields("Go", "PostgreSQL", "Docker", "AWS", "gRPC", "Kubernetes"),
		NiceToHave: fields("Terraform"),
	}
	j.Features.Languages = []parse.Language{{Lang: "en", Level: "B2", Required: true}}
	j.Features.HiringModel = parse.HiringModel{Engagement: "employee", PayCurrency: "USD"}

	return j
}

func rankFull(t *testing.T, edit func(*match.Profile, *match.Job)) match.Analysis {
	t.Helper()

	c := loadSample(t)
	p, j := fullProfile(), fullJob()

	if edit != nil {
		edit(&p, &j)
	}

	return c.Rank(p, j)
}

// FR-007: the explanation starts with the required-skills count, in each language.
func TestFull_RequiredSkillsExplanation(t *testing.T) {
	tests := []struct{ locale, want string }{
		{"en", "Matches 5/6 required skills (missing: Kubernetes). Senior ✓. Salary within range. " +
			"Language requirements met. Remote from Chile ✓."},
		{"es", "Cumple 5/6 habilidades requeridas (faltan: Kubernetes). Senior ✓. Salario dentro del rango. " +
			"Cumples los idiomas requeridos. Remoto desde Chile ✓."},
		{"pt", "Atende 5/6 habilidades exigidas (faltam: Kubernetes). Sênior ✓. Salário dentro da faixa. " +
			"Atende aos idiomas exigidos. Remoto a partir de Chile ✓."},
	}

	for _, tc := range tests {
		t.Run(tc.locale, func(t *testing.T) {
			a := rankFull(t, func(p *match.Profile, _ *match.Job) { p.Locale = tc.locale })
			if a.Why != tc.want {
				t.Errorf("why = %q\nwant  %q", a.Why, tc.want)
			}
		})
	}
}

// FR-003, FR-008: the summary counts exact holdings; related credit gives points but not a match.
func TestFull_SkillsSummaryAndCoverage(t *testing.T) {
	a := rankFull(t, nil)

	want := &match.SkillsSummary{Matched: 5, Total: 6, Missing: []string{"Kubernetes"}}
	if a.Skills == nil || a.Skills.Matched != want.Matched || a.Skills.Total != want.Total ||
		strings.Join(a.Skills.Missing, ",") != "Kubernetes" {
		t.Fatalf("Skills = %+v, want %+v", a.Skills, want)
	}

	// Kubernetes is related to Go and Docker at 0.4: required average (5+0.4)/6 = 0.9, nice-to-have 0 (Terraform
	// is not held, and nothing relates to it): 0.8*0.9 + 0.2*0 = 0.72 of 30 = 21.
	if got := component(t, a, "skills"); got.Points != 21 || got.State != match.StatePartial {
		t.Errorf("skills = %+v, want 21 points, partial", got)
	}
}

func TestFull_RelatedCreditIsNotAMatch(t *testing.T) {
	a := rankFull(t, func(p *match.Profile, j *match.Job) {
		p.Skills = []string{"Kotlin"}
		j.Features.Skills = parse.Skills{Required: fields("Java")}
	})

	if got := component(t, a, "skills"); got.Points != 21 { // 0.7 of 30
		t.Errorf("skills points = %d, want 21 (Kotlin counts 0.7 for Java)", got.Points)
	}

	if a.Skills == nil || a.Skills.Matched != 0 || a.Skills.Total != 1 || len(a.Skills.Missing) != 1 {
		t.Errorf("Skills = %+v, want 0 of 1 with Java missing", a.Skills)
	}
}

// FR-001: a relation that exists only in the data changes a score, with no code change.
func TestFull_RelationInDataChangesScore(t *testing.T) {
	score := func(relations string) int {
		c := loadFrom(t, sampleFS(t, func(name string, body []byte) []byte {
			if name == "taxonomy/skill_relations.yaml" {
				return []byte(relations)
			}

			return body
		}))
		p, j := fullProfile(), fullJob()
		p.Skills = []string{"Figma"}
		j.Features.Skills = parse.Skills{Required: fields("Sketch")}

		return component(t, c.Rank(p, j), "skills").Points
	}

	without := score("[]\n")
	with := score("- {a: Figma, b: Sketch, weight: 0.5}\n")

	if without != 0 || with != 15 { // 0.5 of 30
		t.Errorf("skills points without/with the relation = %d/%d, want 0/15", without, with)
	}
}

func TestFull_SkillsEdgeCases(t *testing.T) {
	t.Run("no skills listed is unknown", func(t *testing.T) {
		a := rankFull(t, func(_ *match.Profile, j *match.Job) { j.Features.Skills = parse.Skills{} })

		if got := component(t, a, "skills"); got.State != match.StateUnknown || got.Points != got.Max/2 {
			t.Errorf("skills = %+v, want unknown at the neutral points", got)
		}

		if a.Skills != nil {
			t.Errorf("Skills = %+v, want nil when the job lists none", a.Skills)
		}

		if strings.Contains(a.Why, "Matches") {
			t.Errorf("why = %q, want no skills line", a.Why)
		}
	})

	t.Run("profile with no skills holds 0 of N", func(t *testing.T) {
		a := rankFull(t, func(p *match.Profile, _ *match.Job) { p.Skills = nil })

		if got := component(t, a, "skills"); got.Points != 0 || got.State != match.StateNo {
			t.Errorf("skills = %+v, want 0 points, no", got)
		}

		if !strings.HasPrefix(
			a.Why,
			"Matches 0/6 required skills (missing: Go, PostgreSQL, Docker, AWS, gRPC, Kubernetes).",
		) {
			t.Errorf("why = %q", a.Why)
		}
	})

	t.Run("only nice-to-have skills gives them the full weight", func(t *testing.T) {
		a := rankFull(t, func(p *match.Profile, j *match.Job) {
			p.Skills = []string{"Terraform"}
			j.Features.Skills = parse.Skills{NiceToHave: fields("Terraform")}
		})

		if got := component(t, a, "skills"); got.Points != got.Max || got.State != match.StateYes {
			t.Errorf("skills = %+v, want full points", got)
		}
	})

	t.Run("missing names are capped at ten", func(t *testing.T) {
		a := rankFull(t, func(p *match.Profile, j *match.Job) {
			p.Skills = nil
			j.Features.Skills = parse.Skills{Required: fields(
				"Go", "Python", "Java", "Rust", "Ruby", "PHP", "Swift", "Scala", "Elixir", "SQL", "Redis", "Linux")}
		})

		if a.Skills.Total != 12 || len(a.Skills.Missing) != 10 {
			t.Errorf("Skills = %+v, want total 12 and ten names", a.Skills)
		}
	})

	t.Run("an alias held counts as the skill", func(t *testing.T) {
		a := rankFull(t, func(p *match.Profile, j *match.Job) {
			p.Skills = []string{"golang", "K8S"}
			j.Features.Skills = parse.Skills{Required: fields("Go", "Kubernetes")}
		})

		if a.Skills.Matched != 2 {
			t.Errorf("matched = %d, want 2", a.Skills.Matched)
		}
	})
}

// FR-004: a required language the profile lacks filters the job.
func TestFull_LanguageFilter(t *testing.T) {
	a := rankFull(t, func(p *match.Profile, _ *match.Job) {
		p.Languages = []match.Language{{Code: "es", Level: "native"}}
	})

	if a.Excluded != match.FilterLanguage {
		t.Fatalf("Excluded = %q, want %q", a.Excluded, match.FilterLanguage)
	}

	if want := "Excluded: a language it requires is not in your profile."; a.Why != want {
		t.Errorf("why = %q, want %q", a.Why, want)
	}
}

func TestFull_LanguageLevels(t *testing.T) {
	tests := []struct {
		name         string
		profile      string
		job          string
		required     bool
		wantPoints   int // of 10
		wantState    string
		wantExcluded string
	}{
		{"level met", "C1", "B2", true, 10, match.StateYes, ""},
		{"same level", "B2", "B2", true, 10, match.StateYes, ""},
		{"one level below", "B1", "B2", true, 7, match.StatePartial, ""}, // 1-0.25 = 0.75 of 10
		{"two levels below", "B1", "C1", true, 5, match.StatePartial, ""},
		{"far below floors at zero", "A1", "C2", true, 0, match.StatePartial, ""},
		{"native outranks C2", "native", "C2", true, 10, match.StateYes, ""},
		{"C2 is below a native requirement", "C2", "native", true, 7, match.StatePartial, ""},
		{"no level required counts as met", "A1", "", true, 10, match.StateYes, ""},
		{"not required adds nothing", "A1", "C2", false, 5, match.StateUnknown, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := rankFull(t, func(p *match.Profile, j *match.Job) {
				p.Languages = []match.Language{{Code: "en", Level: tc.profile}}
				j.Features.Languages = []parse.Language{{Lang: "en", Level: tc.job, Required: tc.required}}
			})

			got := component(t, a, "languages")
			if a.Excluded != tc.wantExcluded || got.Points != tc.wantPoints || got.State != tc.wantState {
				t.Errorf("excluded %q, languages %+v, want excluded %q, %d points, %s",
					a.Excluded, got, tc.wantExcluded, tc.wantPoints, tc.wantState)
			}
		})
	}
}

func TestFull_LanguagesNeverFilterOnWhatIsUnknown(t *testing.T) {
	a := rankFull(t, func(p *match.Profile, _ *match.Job) { p.Languages = nil })
	if a.Excluded != "" {
		t.Errorf("a profile that lists no language was excluded by %q", a.Excluded)
	}

	if got := component(t, a, "languages"); got.State != match.StateUnknown {
		t.Errorf("languages = %+v, want unknown", got)
	}

	a = rankFull(t, func(_ *match.Profile, j *match.Job) { j.Features.Languages = nil })
	if got := component(t, a, "languages"); a.Excluded != "" || got.State != match.StateUnknown {
		t.Errorf("a job with no languages: excluded %q, languages %+v", a.Excluded, got)
	}
}

// FR-005: employment type scores the second half of work_mode_type and filters excluded types.
func TestFull_Employment(t *testing.T) {
	tests := []struct {
		name         string
		hiring       parse.HiringModel
		types        []string
		wantExcluded string
		wantPoints   int // of 10: work mode half is full (5), employment half is 5, 2.5 neutral
	}{
		{
			"employee job for an employee profile",
			parse.HiringModel{Engagement: "employee"},
			[]string{"employee"},
			"",
			10,
		},
		{
			"contractor job for an employee-only profile",
			parse.HiringModel{Engagement: "contractor"},
			[]string{"employee"},
			match.FilterEmploymentType,
			0,
		},
		{
			"eor counts as an employee",
			parse.HiringModel{Engagement: "unknown", EOR: true},
			[]string{"employee"},
			"",
			10,
		},
		{"eor wins over a contractor engagement", parse.HiringModel{Engagement: "contractor", EOR: true},
			[]string{"employee"}, "", 10},
		{
			"unknown hiring is neutral and never filters",
			parse.HiringModel{Engagement: "unknown"},
			[]string{"employee"},
			"",
			7,
		},
		{"no preference accepts any known type", parse.HiringModel{Engagement: "contractor"}, nil, "", 10},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := rankFull(t, func(p *match.Profile, j *match.Job) {
				p.EmploymentTypes = tc.types
				j.Features.HiringModel = tc.hiring
			})

			if a.Excluded != tc.wantExcluded {
				t.Fatalf("Excluded = %q, want %q", a.Excluded, tc.wantExcluded)
			}

			if tc.wantExcluded == "" {
				if got := component(t, a, "work_mode_type"); got.Points != tc.wantPoints {
					t.Errorf("work_mode_type = %+v, want %d points", got, tc.wantPoints)
				}
			}
		})
	}
}

// FR-006: confidence is the share of the six inputs that are known.
func TestFull_ConfidenceOverSixInputs(t *testing.T) {
	a := rankFull(t, nil)
	if a.Confidence != match.ConfidenceHigh {
		t.Errorf("a fully known fixture has confidence %q, want high", a.Confidence)
	}

	if a.Score == 0 {
		t.Error("score is 0")
	}

	// Without the salary: 5 of 6 is still high; also without languages: 4 of 6 is medium.
	a = rankFull(t, func(_ *match.Profile, j *match.Job) { j.Features.Salary = parse.Salary{} })
	if a.Confidence != match.ConfidenceHigh {
		t.Errorf("5 of 6 known: confidence %q, want high", a.Confidence)
	}

	a = rankFull(t, func(_ *match.Profile, j *match.Job) {
		j.Features.Salary, j.Features.Languages = parse.Salary{}, nil
	})
	if a.Confidence != match.ConfidenceMedium {
		t.Errorf("4 of 6 known: confidence %q, want medium", a.Confidence)
	}

	// Half of the sixth input: the work mode is known and the hiring model is not.
	a = rankFull(t, func(_ *match.Profile, j *match.Job) {
		j.Features.Salary, j.Features.Languages = parse.Salary{}, nil
		j.Features.HiringModel = parse.HiringModel{Engagement: "unknown"}
	})
	if a.Confidence != match.ConfidenceMedium { // 3.5 of 6 = 0.58
		t.Errorf("3.5 of 6 known: confidence %q, want medium", a.Confidence)
	}
}

// Edge case: all six inputs unknown gives the neutral total and low confidence.
func TestFull_AllUnknownIsNeutralAndLow(t *testing.T) {
	c := loadSample(t)
	a := c.Rank(match.Profile{}, match.Job{Title: "Engineer"})

	want := 0

	for _, comp := range a.Components {
		if comp.State != match.StateUnknown {
			t.Errorf("%s state = %q, want unknown", comp.Key, comp.State)
		}

		want += comp.Max / 2 // neutral share 0.5 of each maximum, rounded down
	}

	if a.Score != want {
		t.Errorf("score = %d, want the neutral total %d", a.Score, want)
	}

	if a.Confidence != match.ConfidenceLow {
		t.Errorf("confidence = %q, want low", a.Confidence)
	}
}

// R8: without the new blocks the scorer is today's: word search for skills, four-input confidence, neutral
// languages and employment, maxima never changed.
func TestLegacy_BlocksAbsentIsToday(t *testing.T) {
	c := loadLegacy(t)
	p, j := fullProfile(), fullJob()
	p.DiscardCounts = map[string]int{"seniority": 10}

	a := c.Rank(p, j)

	if a.Skills != nil {
		t.Errorf("Skills = %+v, want none without params.skills", a.Skills)
	}

	for key, want := range map[string]int{"seniority": 15, "languages": 10} {
		if got := component(t, a, key).Max; got != want {
			t.Errorf("%s max = %d, want the family's %d", key, got, want)
		}
	}

	if got := component(t, a, "languages"); got.State != match.StateUnknown {
		t.Errorf("languages = %+v, want unknown (no params.languages)", got)
	}

	// A contractor job for an employee-only profile is not filtered without params.employment.
	j.Features.HiringModel.Engagement = "contractor"
	if a = c.Rank(p, j); a.Excluded != "" {
		t.Errorf("excluded %q without params.employment", a.Excluded)
	}

	// Required language the profile lacks: not filtered without params.languages.
	p.Languages = []match.Language{{Code: "es", Level: "native"}}
	if a = c.Rank(p, j); a.Excluded != "" {
		t.Errorf("excluded %q without params.languages", a.Excluded)
	}
}

func maxima(a match.Analysis) (map[string]int, int) {
	out, sum := map[string]int{}, 0

	for _, comp := range a.Components {
		out[comp.Key] = comp.Max
		sum += comp.Max
	}

	return out, sum
}

// FR-009, SC-005: ten seniority discards give multiplier 0.7 and the maxima still add up to 100.
func TestFull_PersonalizationFromDiscards(t *testing.T) {
	c := loadSample(t)

	m := c.Multipliers(map[string]int{"seniority": 10})
	if got := m["seniority"]; got < 0.6999 || got > 0.7001 {
		t.Errorf("seniority multiplier after 10 discards = %v, want 0.7", got)
	}

	if got := c.Multipliers(map[string]int{"seniority": 2})["seniority"]; got < 0.8999 || got > 0.9001 {
		t.Errorf("seniority multiplier after 2 discards = %v, want 0.9", got)
	}

	if got := c.Multipliers(map[string]int{"seniority": 1000})["seniority"]; got < 0.6999 || got > 0.7001 {
		t.Errorf("seniority multiplier after 1000 discards = %v, want the floor 0.7", got)
	}

	p, j := fullProfile(), fullJob()
	base, _ := maxima(c.Rank(p, j))

	p.DiscardCounts = map[string]int{"seniority": 10}
	a := c.Rank(p, j)
	got, sum := maxima(a)

	if sum != 100 {
		t.Errorf("maxima add up to %d, want 100", sum)
	}

	if got["seniority"] >= base["seniority"] {
		t.Errorf("seniority max %d, want below the family's %d", got["seniority"], base["seniority"])
	}

	points := 0
	for _, comp := range a.Components {
		points += comp.Points
	}

	if points != a.Score {
		t.Errorf("components add up to %d, score is %d", points, a.Score)
	}
}

func TestFull_UnmappedReasonsChangeNothing(t *testing.T) {
	c := loadSample(t)
	p, j := fullProfile(), fullJob()
	want := c.Rank(p, j)

	for _, reason := range []string{"company", "applied_elsewhere", "other", "something_new"} {
		p.DiscardCounts = map[string]int{reason: 40}
		if got := c.Rank(p, j); !sameAnalysis(got, want) {
			t.Errorf("%s discards changed the analysis:\n%+v\n%+v", reason, got, want)
		}
	}
}

func sameAnalysis(a, b match.Analysis) bool {
	if a.Score != b.Score || a.Why != b.Why || a.Confidence != b.Confidence || len(a.Components) != len(b.Components) {
		return false
	}

	for i := range a.Components {
		if a.Components[i] != b.Components[i] {
			return false
		}
	}

	return true
}

// R8: removing the personalization block restores the family's maxima exactly.
func TestFull_PersonalizationBlockAbsentRestoresMaxima(t *testing.T) {
	p, j := fullProfile(), fullJob()
	p.DiscardCounts = map[string]int{"seniority": 10, "salary": 6, "skills": 3}

	with := loadSample(t).Rank(p, j)
	without := loadLegacy(t).Rank(p, j)

	gotWith, _ := maxima(with)
	gotWithout, _ := maxima(without)

	if gotWithout["seniority"] != 15 || gotWithout["skills"] != 30 || gotWithout["salary"] != 10 {
		t.Errorf("maxima without the block = %v, want the family's 15/30/10", gotWithout)
	}

	if gotWith["seniority"] == gotWithout["seniority"] {
		t.Errorf("maxima with the block = %v, want them moved", gotWith)
	}
}

// The largest remainder breaks ties in component order, so the same discards always give the same maxima.
func TestFull_PersonalizationIsDeterministicAndFollowsComponentOrder(t *testing.T) {
	c := loadSample(t)
	p, j := fullProfile(), fullJob()
	p.DiscardCounts = map[string]int{"seniority": 3, "salary": 3, "role": 3, "skills": 3, "location": 3}

	first, _ := maxima(c.Rank(p, j))

	for range 20 {
		again, sum := maxima(c.Rank(p, j))
		if sum != 100 {
			t.Fatalf("maxima add up to %d", sum)
		}

		for k, v := range first {
			if again[k] != v {
				t.Fatalf("maxima differ between runs: %v and %v", first, again)
			}
		}
	}
}

// FR-010: families in the sample weigh role and title more outside engineering.
func TestFull_FamilyMaxima(t *testing.T) {
	c := loadSample(t)

	tests := []struct {
		family   string
		wantRole int
	}{{"data", 30}, {"design", 40}, {"sales", 40}, {"product", 35}, {"engineering", 25}}

	for _, tc := range tests {
		p := fullProfile()
		p.RoleFamilies = []string{tc.family}
		got, sum := maxima(c.Rank(p, fullJob()))

		if got["role_title"] != tc.wantRole || sum != 100 {
			t.Errorf(
				"%s: role_title max %d (want %d), maxima add up to %d",
				tc.family,
				got["role_title"],
				tc.wantRole,
				sum,
			)
		}
	}
}

// FR-014: the six components add up to the score for every family, with and without discards, filtered or not.
func TestFull_BreakdownSumsToScore(t *testing.T) {
	c := loadSample(t)
	discards := []map[string]int{nil, {"seniority": 10}, {"salary": 4, "role": 7, "location": 2, "skills": 20}}

	edits := map[string]func(*match.Profile, *match.Job){
		"full": func(*match.Profile, *match.Job) {},
		"filtered language": func(p *match.Profile, _ *match.Job) {
			p.Languages = []match.Language{{Code: "pt", Level: "C1"}}
		},
		"filtered type":      func(_ *match.Profile, j *match.Job) { j.Features.HiringModel.Engagement = "contractor" },
		"nothing known":      func(p *match.Profile, j *match.Job) { *p, *j = match.Profile{}, match.Job{Title: "x"} },
		"related skill only": func(p *match.Profile, _ *match.Job) { p.Skills = []string{"Kotlin", "Docker"} },
	}

	for name, edit := range edits {
		for _, family := range []string{"engineering", "product", "data", "design", "sales", "unlisted"} {
			for _, d := range discards {
				p, j := fullProfile(), fullJob()
				p.RoleFamilies = []string{family}
				edit(&p, &j)
				p.DiscardCounts = d

				a := c.Rank(p, j)
				sum, total := 0, 0

				for _, comp := range a.Components {
					sum += comp.Points
					total += comp.Max

					if comp.Points < 0 || comp.Points > comp.Max {
						t.Errorf("%s/%s: %s has %d of %d", name, family, comp.Key, comp.Points, comp.Max)
					}
				}

				if sum != a.Score || total != 100 || len(a.Components) != 6 {
					t.Errorf(
						"%s/%s/%v: components add up to %d (score %d), maxima to %d",
						name,
						family,
						d,
						sum,
						a.Score,
						total,
					)
				}
			}
		}
	}
}

// The data checks of Load that JSON Schema cannot express.
func TestLoad_NewBlocks(t *testing.T) {
	tests := []struct {
		name, from, to, wantErr string
	}{
		{"skills shares not adding to 1", "skills: {required_share: 0.8, nice_share: 0.2,",
			"skills: {required_share: 0.8, nice_share: 0.3,", "params.skills"},
		{"personalization floor above 1", "floor: 0.7", "floor: 1.2", "personalization"},
		{"personalization cap below 1", "cap: 1.3", "cap: 0.9", "personalization"},
		{"personalization reason to a bad component", "location: work_mode_type", "location: nope", "weights.yaml"},
		{"languages without its filter reason", "    reason_language:", "    reason_lang_x:", "reason_language"},
		{
			"employment without its filter reason",
			"    reason_employment_type:",
			"    reason_emp_x:",
			"reason_employment_type",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			yaml := sampleYAML(t)
			if !strings.Contains(yaml, tc.from) {
				t.Fatalf("fixture %q not in the sample", tc.from)
			}

			err := loadYAML(t, strings.ReplaceAll(yaml, tc.from, tc.to))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoad_BlocksAreOptional(t *testing.T) {
	loadLegacy(t) // fails the test when the sample minus the new blocks does not load

}
