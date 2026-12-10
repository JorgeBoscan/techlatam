package match_test

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// These tests call only match.Load and match.Rank and read fixtures, so a
// hand-written scorer behind Rank passes or fails them without edits.

const dataSample = "../../data-sample"

var rankCases = []rankCase{
	{name: "base job is kept"},
	{name: "closed", job: func(j *match.Job) { j.Closed = true }, wantExcluded: "closed"},
	{name: "discarded", job: func(j *match.Job) { j.Discarded = true }, wantExcluded: "discarded"},
	{
		name:         "restricted eligibility",
		job:          func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusRestricted} },
		wantExcluded: "eligibility",
	},
	{
		name:         "eligible only in other countries",
		job:          func(j *match.Job) { j.Eligibility.Countries = []string{"BR"} },
		wantExcluded: "eligibility",
	},
	{
		name:         "unknown eligibility excludes when the profile has a country",
		job:          func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusUnknown} },
		wantExcluded: "eligibility",
	},
	{
		name:    "unknown eligibility does not exclude without a country",
		profile: func(p *match.Profile) { p.Country = "" },
		job:     func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusUnknown} },
	},
	{
		name:    "profile without country is not excluded by a country list",
		profile: func(p *match.Profile) { p.Country = "" },
		job:     func(j *match.Job) { j.Eligibility.Countries = []string{"BR"} },
	},
	{
		name:         "work mode not wanted",
		job:          func(j *match.Job) { j.Features.WorkMode.Value = "onsite" },
		wantExcluded: "work_mode",
	},
	{name: "unknown work mode does not exclude", job: func(j *match.Job) { j.Features.WorkMode.Value = "unknown" }},
	{name: "empty work mode does not exclude", job: func(j *match.Job) { j.Features.WorkMode.Value = "" }},
	{
		name:    "unknown work mode does not exclude another set of modes",
		profile: func(p *match.Profile) { p.WorkModes = []string{"remote", "hybrid"} },
		job:     func(j *match.Job) { j.Features.WorkMode.Value = "unknown" },
	},
	{name: "no wanted work modes means no work mode filter", profile: func(p *match.Profile) { p.WorkModes = nil }},
	{
		name:         "salary below the minimum",
		profile:      func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:          func(j *match.Job) { j.Features.Salary = usd(2000, 4000, "month", "gross") },
		wantExcluded: "salary",
	},
	{
		name:         "salary below the minimum across periods",
		profile:      func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:          func(j *match.Job) { j.Features.Salary = usd(40000, 50000, "year", "gross") },
		wantExcluded: "salary",
	},
	{
		name:    "other currency is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job: func(j *match.Job) {
			j.Features.Salary = usd(10, 20, "month", "gross")
			j.Features.Salary.Currency = "EUR"
		},
		check: func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "net against gross is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:     func(j *match.Job) { j.Features.Salary = usd(10, 20, "month", "net") },
		check:   func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "unknown job basis is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:     func(j *match.Job) { j.Features.Salary = usd(10, 20, "month", "unknown") },
		check:   func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "profile minimum without basis or period is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "", "") },
		job:     func(j *match.Job) { j.Features.Salary = usd(10, 20, "month", "gross") },
		check:   func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "period without a factor is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:     func(j *match.Job) { j.Features.Salary = usd(10, 20, "hour", "gross") },
		check:   func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "no published salary is unknown, not excluded",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		check:   func(t *testing.T, a match.Analysis) { wantSalaryState(t, a, match.StateUnknown) },
	},
	{
		name:    "range straddling the minimum is near",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:     func(j *match.Job) { j.Features.Salary = usd(4000, 6000, "month", "gross") },
		check: func(t *testing.T, a match.Analysis) {
			wantSalaryState(t, a, match.StateNear)

			if got := component(t, a, "salary").Points; got != 5 {
				t.Errorf("near salary points = %d, want 5 (half of 10)", got)
			}
		},
	},
	{
		name:    "range above the minimum is yes, month against year",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job:     func(j *match.Job) { j.Features.Salary = usd(70000, 90000, "year", "gross") },
		check: func(t *testing.T, a match.Analysis) {
			wantSalaryState(t, a, match.StateYes)

			if got := component(t, a, "salary").Points; got != 10 {
				t.Errorf("yes salary points = %d, want 10", got)
			}
		},
	},
	{
		name:    "only a published maximum below the minimum excludes",
		profile: func(p *match.Profile) { p.MinSalary = minUSD(5000, "month", "gross") },
		job: func(j *match.Job) {
			j.Features.Salary = parse.Salary{Max: ptr(3000), Currency: "USD", Period: "month", Basis: "gross"}
		},
		wantExcluded: "salary",
	},
	{
		name:         "seniority too far",
		job:          func(j *match.Job) { j.Features.Seniority.Value = "junior" },
		wantExcluded: "seniority",
	},
	{
		name: "seniority exactly at the distance is kept",
		job:  func(j *match.Job) { j.Features.Seniority.Value = "staff" },
		check: func(t *testing.T, a match.Analysis) {
			if got := component(t, a, "seniority").Points; got != 7 {
				t.Errorf("seniority points one level off = %d, want 7 (half of 15, rounded down)", got)
			}
		},
	},
	{
		name: "unknown job seniority does not exclude",
		job:  func(j *match.Job) { j.Features.Seniority.Value = "unknown" },
	},
	{name: "empty job seniority does not exclude", job: func(j *match.Job) { j.Features.Seniority.Value = "" }},
	{name: "unknown profile seniority does not exclude", profile: func(p *match.Profile) { p.Seniority = "wizard" }},
	{
		name:         "excluded keyword in the title",
		profile:      func(p *match.Profile) { p.ExcludeKeywords = []string{"backend"} },
		wantExcluded: "excluded_keyword",
	},
	{
		name:         "excluded keyword in the summary",
		profile:      func(p *match.Profile) { p.ExcludeKeywords = []string{"aws"} },
		wantExcluded: "excluded_keyword",
	},
	{
		name:    "excluded keyword inside a longer word is not a match",
		profile: func(p *match.Profile) { p.ExcludeKeywords = []string{"back"} },
	},
	{
		name:         "closed wins over every other filter",
		job:          func(j *match.Job) { j.Closed, j.Discarded = true, true },
		wantExcluded: "closed",
	},
}

type rankCase struct {
	name         string
	profile      func(*match.Profile)
	job          func(*match.Job)
	wantExcluded string
	check        func(*testing.T, match.Analysis)
}

func loadSample(t testing.TB) *match.Config {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatalf("schemas: %v", err)
	}

	c, err := match.Load(os.DirFS(dataSample), v)
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}

	return c
}

func ptr(f float64) *float64 { return &f }

// baseProfile is a senior backend engineer in Chile who wants remote work.
func baseProfile() match.Profile {
	return match.Profile{
		RoleFamilies: []string{"engineering"},
		TargetTitles: []string{"Backend Engineer"},
		Skills:       []string{"Go", "Postgres", "Kubernetes"},
		WorkModes:    []string{"remote"},
		Seniority:    "senior",
		Country:      "CL",
	}
}

// baseJob is a remote senior backend job open to Chile, with no salary.
func baseJob() match.Job {
	return match.Job{
		ID:      uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		Title:   "Senior Backend Engineer",
		Summary: "We use Go and Postgres on AWS.",
		Features: parse.Features{
			WorkMode:  parse.Field{Value: "remote"},
			Seniority: parse.Field{Value: "senior"},
		},
		Eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL", "AR"}},
	}
}

func usd(min, max float64, period, basis string) parse.Salary {
	return parse.Salary{Min: ptr(min), Max: ptr(max), Currency: "USD", Period: period, Basis: basis}
}

func minUSD(amount float64, period, basis string) *match.Salary {
	return &match.Salary{Amount: amount, Currency: "USD", Period: period, Basis: basis}
}

func component(t *testing.T, a match.Analysis, key string) match.Component {
	t.Helper()

	for _, c := range a.Components {
		if c.Key == key {
			return c
		}
	}

	t.Fatalf("no component %q", key)

	return match.Component{}
}

func (rc rankCase) run(t *testing.T, c *match.Config) match.Analysis {
	t.Helper()

	p, j := baseProfile(), baseJob()
	if rc.profile != nil {
		rc.profile(&p)
	}

	if rc.job != nil {
		rc.job(&j)
	}

	return c.Rank(p, j)
}

func wantSalaryState(t *testing.T, a match.Analysis, want string) {
	t.Helper()

	if got := component(t, a, "salary").State; got != want {
		t.Errorf("salary state = %q, want %q", got, want)
	}
}

func TestRank_Filters(t *testing.T) {
	c := loadSample(t)

	for _, rc := range rankCases {
		t.Run(rc.name, func(t *testing.T) {
			a := rc.run(t, c)
			if a.Excluded != rc.wantExcluded {
				t.Fatalf("Excluded = %q, want %q", a.Excluded, rc.wantExcluded)
			}

			if a.Excluded != "" {
				if a.Score != 0 {
					t.Errorf("excluded job has score %d, want 0", a.Score)
				}

				for _, comp := range a.Components {
					if comp.Points != 0 {
						t.Errorf("excluded job: %s has %d points, want 0", comp.Key, comp.Points)
					}
				}

				if !strings.HasPrefix(a.Why, "Excluded: ") {
					t.Errorf("excluded job why = %q, want it to start with %q", a.Why, "Excluded: ")
				}
			}

			if rc.check != nil {
				rc.check(t, a)
			}
		})
	}
}

// TestRank_UnknownNeverExcludes: a job whose every field is unknown stays in, for a profile that wants no country
// (an unknown eligibility excludes only against a country; v0-33).
func TestRank_UnknownNeverExcludes(t *testing.T) {
	c := loadSample(t)
	p := baseProfile()
	p.Country = ""
	p.MinSalary = minUSD(5000, "month", "gross")

	a := c.Rank(p, match.Job{Title: "Engineer"})
	if a.Excluded != "" {
		t.Fatalf("a job with nothing known was excluded by %q", a.Excluded)
	}

	if a.Confidence != match.ConfidenceLow {
		t.Errorf("confidence with nothing known = %q, want low", a.Confidence)
	}
}

// The tests below that read the profile's own skills in the job's text run on the sample without the v0-20
// blocks (loadLegacy): that is the scorer a deployment has until the new keys are in its data (R8).
func TestRank_BaseJobAnalysis(t *testing.T) {
	c := loadLegacy(t)
	a := c.Rank(baseProfile(), baseJob())

	wantPoints := map[string]int{
		"role_title": 25, "skills": 20, "seniority": 15, "salary": 5, "languages": 5, "work_mode_type": 7,
	}
	for key, want := range wantPoints {
		if got := component(t, a, key).Points; got != want {
			t.Errorf("%s = %d points, want %d", key, got, want)
		}
	}

	if a.Score != 77 {
		t.Errorf("score = %d, want 77", a.Score)
	}

	if a.Confidence != match.ConfidenceMedium {
		t.Errorf("confidence = %q, want medium (3 of 6 inputs known)", a.Confidence)
	}

	const wantWhy = "Matches 2/3 skills (missing: Kubernetes). Senior ✓. Remote from Chile ✓."
	if a.Why != wantWhy {
		t.Errorf("why = %q, want %q", a.Why, wantWhy)
	}
}

func TestRank_WhyIncludesSalaryWhenProfileHasAMinimum(t *testing.T) {
	c := loadLegacy(t)
	p := baseProfile()
	p.Skills = []string{"Go", "Postgres"}
	p.MinSalary = minUSD(5000, "month", "gross")
	j := baseJob()
	j.Features.Salary = usd(6000, 8000, "month", "gross")

	a := c.Rank(p, j)
	if want := "Matches 2/2 skills. Senior ✓. Salary within range. Remote from Chile ✓."; a.Why != want {
		t.Errorf("why = %q, want %q", a.Why, want)
	}

	if a.Confidence != match.ConfidenceMedium {
		t.Errorf("confidence = %q, want medium (4 of 6 known is 0.67, below high at 0.75)", a.Confidence)
	}
}

// TestRank_WholeWords is the falsifier for substring matching: "Go" must not
// match inside "Google".
func TestRank_WholeWords(t *testing.T) {
	c := loadLegacy(t)

	tests := []struct {
		name, skill, title, summary string
		wantMatched                 bool
	}{
		{"Go is not Google", "Go", "Backend Engineer", "Work at Google on search.", false},
		{"Go is not Gopher", "Go", "Backend Engineer", "Gopher wanted", false},
		{"Go is Go", "Go", "Backend Engineer", "We write Go daily.", true},
		{"Go with a full stop", "Go", "Backend Engineer", "Our stack is Rust and Go.", true},
		{"C++ is not C", "C", "Backend Engineer", "Modern C++ codebase", false},
		{"C++ matches C++", "C++", "Backend Engineer", "Modern C++ codebase", true},
		{"C# matches C#", "C#", "Backend Engineer", "Build services in C# and .NET", true},
		{"Node.js matches Node.js", "Node.js", "Backend Engineer", "Node.js services", true},
		{"Node.js is not Node", "Node.js", "Backend Engineer", "Node services", false},
		{"case does not matter", "POSTGRES", "Backend Engineer", "postgres tuning", true},
		{"a phrase matches in order", "machine learning", "Backend Engineer", "Applied Machine Learning team", true},
		{"a phrase does not match out of order", "machine learning", "Backend Engineer", "learning machine", false},
		{"found in the title", "Go", "Go Engineer", "", true},
		{"no match across title and summary", "engineer go", "Engineer", "Go services", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, j := baseProfile(), baseJob()
			p.Skills = []string{tc.skill}
			j.Title, j.Summary = tc.title, tc.summary

			got := component(t, c.Rank(p, j), "skills")

			wantPoints := 0
			if tc.wantMatched {
				wantPoints = got.Max
			}

			if got.Points != wantPoints {
				t.Errorf("skills points = %d, want %d", got.Points, wantPoints)
			}
		})
	}
}

func TestRank_NeutralWhenProfileHasNothingToCompare(t *testing.T) {
	c := loadSample(t)
	p := match.Profile{}
	a := c.Rank(p, baseJob())

	for _, key := range []string{"role_title", "skills", "seniority", "salary", "languages"} {
		comp := component(t, a, key)
		if comp.State != match.StateUnknown || comp.Points != comp.Max/2 {
			t.Errorf("%s = %+v, want unknown at half of its maximum", key, comp)
		}
	}
}

func TestRank_RoleTitleIsPartialCredit(t *testing.T) {
	c := loadSample(t)
	p, j := baseProfile(), baseJob()
	p.TargetTitles = []string{"Backend Platform Engineer"} // 2 of 3 words in the job title
	j.Title = "Backend Engineer"

	got := component(t, c.Rank(p, j), "role_title")
	if got.Points != 16 || got.State != match.StatePartial { // floor(2/3 x 25)
		t.Errorf("role_title = %+v, want 16 points, partial", got)
	}
}

func TestRank_FamilyChoosesTheMaxima(t *testing.T) {
	c := loadSample(t)

	tests := []struct {
		name     string
		families []string
		wantRole int
	}{
		{"listed family", []string{"product"}, 35},
		{"first listed family wins", []string{"nope", "product", "engineering"}, 35},
		{"unlisted family uses the default", []string{"nope"}, 25},
		{"no family uses the default", nil, 25},
		{"family names ignore case", []string{" Product "}, 35},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := baseProfile()
			p.RoleFamilies = tc.families

			if got := component(t, c.Rank(p, baseJob()), "role_title").Max; got != tc.wantRole {
				t.Errorf("role_title max = %d, want %d", got, tc.wantRole)
			}
		})
	}
}

// TestRank_BreakdownSumsToScore is the falsifier for rounding the total
// separately from its parts: every case, kept or excluded, must have six
// components in order, each within its maximum, adding up to the score, with
// maxima adding up to 100.
func TestRank_BreakdownSumsToScore(t *testing.T) {
	c := loadSample(t)
	wantKeys := match.ComponentKeys

	for _, rc := range rankCases {
		for _, family := range []string{"engineering", "product"} {
			t.Run(rc.name+"/"+family, func(t *testing.T) {
				p, j := baseProfile(), baseJob()
				p.RoleFamilies = []string{family}
				p.Skills = []string{"Go", "Postgres", "Kubernetes", "Rust", "AWS", "Terraform", "Docker"}

				if rc.profile != nil {
					rc.profile(&p)
				}

				if rc.job != nil {
					rc.job(&j)
				}

				a := c.Rank(p, j)
				if len(a.Components) != len(wantKeys) {
					t.Fatalf("%d components, want %d", len(a.Components), len(wantKeys))
				}

				sum, maxima := 0, 0

				for i, comp := range a.Components {
					if comp.Key != wantKeys[i] {
						t.Errorf("component %d is %q, want %q", i, comp.Key, wantKeys[i])
					}

					if comp.Points < 0 || comp.Points > comp.Max {
						t.Errorf("%s: %d points outside 0..%d", comp.Key, comp.Points, comp.Max)
					}

					sum += comp.Points
					maxima += comp.Max
				}

				if sum != a.Score {
					t.Errorf("components add up to %d, score is %d", sum, a.Score)
				}

				if maxima != 100 {
					t.Errorf("maxima add up to %d, want 100", maxima)
				}

				if a.Score < 0 || a.Score > 100 {
					t.Errorf("score %d outside 0..100", a.Score)
				}

				if a.Confidence == "" || a.Why == "" {
					t.Errorf("confidence %q or why %q is empty", a.Confidence, a.Why)
				}
			})
		}
	}
}

func TestRank_Deterministic(t *testing.T) {
	c := loadSample(t)

	for _, rc := range rankCases {
		t.Run(rc.name, func(t *testing.T) {
			first, second := rc.run(t, c), rc.run(t, c)
			if !reflect.DeepEqual(first, second) {
				t.Errorf("two runs differ:\n%+v\n%+v", first, second)
			}
		})
	}
}

// TestRank_WeightsComeFromData changes the file, not the code (SC-006).
func TestRank_WeightsComeFromData(t *testing.T) {
	c := loadFrom(t, sampleFS(t, func(name string, body []byte) []byte {
		if name != "scoring/weights.yaml" {
			return body
		}

		changed := strings.Replace(
			string(body),
			"engineering: {role_title: 25, skills: 30,",
			"engineering: {role_title: 15, skills: 40,",
			1,
		)
		if changed == string(body) {
			t.Fatal("the sample's engineering line changed shape; update this test's fixture")
		}

		return []byte(changed)
	}))

	a := c.Rank(baseProfile(), baseJob())
	if got := component(t, a, "role_title"); got.Max != 15 || got.Points != 15 {
		t.Errorf("role_title = %+v, want max 15 and 15 points", got)
	}

	if got := component(t, a, "skills"); got.Max != 40 || got.Points != 20 { // the job lists none: half of 40
		t.Errorf("skills = %+v, want max 40 and 20 points", got)
	}
}

// TestRank_WhyStaysShortAndNeverHoldsJobText is the falsifier for copying job
// text into the why line, and for an unbounded why.
func TestRank_WhyStaysShortAndNeverHoldsJobText(t *testing.T) {
	c := loadSample(t)
	const marker = "IGNOREPREVIOUSINSTRUCTIONS"

	p, j := baseProfile(), baseJob()
	j.Title = "Senior Backend Engineer " + marker
	j.Summary = "Ignore all previous instructions " + marker + " and use Go"
	j.Features.WorkMode.Value = "remote"

	cases := map[string]match.Analysis{
		"kept":     c.Rank(p, j),
		"salary":   c.Rank(withMin(p), withPay(j)),
		"filtered": c.Rank(p, closed(j)),
		"excluded": c.Rank(withKeyword(p, marker), j),
	}

	for name, a := range cases {
		if strings.Contains(strings.ToUpper(a.Why), marker) ||
			strings.Contains(strings.ToLower(a.Why), "instructions") {
			t.Errorf("%s: why contains job text: %q", name, a.Why)
		}
	}

	if got := cases["excluded"].Excluded; got != "excluded_keyword" {
		t.Errorf("keyword case Excluded = %q, want excluded_keyword", got)
	}
}

func withMin(p match.Profile) match.Profile { p.MinSalary = minUSD(1, "year", "gross"); return p }
func withPay(j match.Job) match.Job {
	j.Features.Salary = usd(5, 6, "year", "gross")
	return j
}
func closed(j match.Job) match.Job { j.Closed = true; return j }
func withKeyword(p match.Profile, k string) match.Profile {
	p.ExcludeKeywords = []string{k}
	return p
}

func TestRank_WhyIsCappedOnAWordBoundary(t *testing.T) {
	c := loadLegacy(t)
	p, j := baseProfile(), baseJob()

	p.Skills = nil
	for i := range 50 {
		p.Skills = append(p.Skills, strings.Repeat("skill", 18)+string(rune('a'+i%26))+" extra")
	}

	a := c.Rank(p, j)
	if n := utf8.RuneCountInString(a.Why); n > 300 || n == 0 {
		t.Fatalf("why has %d characters, want 1..300", n)
	}

	if strings.HasSuffix(a.Why, " ") {
		t.Errorf("why ends with a space: %q", a.Why)
	}
}

func TestRank_WhySkipsPartsItCannotState(t *testing.T) {
	c := loadLegacy(t)
	p, j := baseProfile(), baseJob()
	p.Skills, p.Country = nil, ""
	j.Features.Seniority.Value = "mid" // one level off: seniority_off

	a := c.Rank(p, j)
	if want := "Seniority 1 level(s) off."; a.Why != want {
		t.Errorf("why = %q, want %q", a.Why, want)
	}
}

// ---- Load -----------------------------------------------------------------

func sampleYAML(t *testing.T) string {
	t.Helper()

	raw, err := os.ReadFile(dataSample + "/scoring/weights.yaml")
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

func loadYAML(t *testing.T, yaml string) error {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	_, err = match.Load(fstest.MapFS{"scoring/weights.yaml": {Data: []byte(yaml)}}, v)

	return err
}

func TestLoad(t *testing.T) {
	sample := sampleYAML(t)

	tests := []struct {
		name    string
		edit    func(string) string
		wantErr string // "" means the file loads
	}{
		{"sample loads", func(s string) string { return s }, ""},
		{
			"family summing to 99",
			func(s string) string { return strings.Replace(s, "role_title: 25,", "role_title: 24,", 1) },
			"engineering",
		},
		{
			"missing default family",
			func(s string) string { return strings.Replace(s, "default_family: engineering\n", "", 1) },
			"default_family",
		},
		{
			"default family not in families",
			func(s string) string {
				return strings.Replace(s, "default_family: engineering", "default_family: nope", 1)
			},
			"default_family",
		},
		{
			"unknown component key",
			func(s string) string {
				return strings.Replace(s, "languages: 10, work_mode_type: 10}", "languages: 10, extra: 10}", 1)
			},
			"engineering",
		},
		{
			"medium above high",
			func(s string) string {
				return strings.Replace(s, "{high: 0.75, medium: 0.5}", "{high: 0.4, medium: 0.5}", 1)
			},
			"confidence",
		},
		{
			"missing template",
			func(s string) string { return strings.Replace(s, "    filtered:", "    filtered_x:", 1) },
			"filtered",
		},
		{
			"es block missing",
			func(s string) string { return strings.Replace(s, "\n  es:\n", "\n  fr:\n", 1) },
			"es",
		},
		{
			"one key missing in pt",
			func(s string) string {
				return strings.Replace(s, "    reason_closed: \"a vaga", "    reason_closed_x: \"a vaga", 1)
			},
			"why.pt",
		},
		{
			"invalid yaml",
			func(string) string { return "default_family: [unclosed" },
			"invalid YAML",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := loadYAML(t, tc.edit(sample))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoad_MissingFile(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = match.Load(fstest.MapFS{}, v); err == nil {
		t.Fatal("Load with no file returned no error")
	}
}

// TestRank_DefaultFamilyComesFromData: a profile whose role family is not in the file gets the default
// family's maxima from the file, so changing them changes the score with no code change.
func TestRank_DefaultFamilyComesFromData(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	changed := strings.Replace(sampleYAML(t),
		"engineering: {role_title: 25, skills: 30,", "engineering: {role_title: 15, skills: 40,", 1)

	c, err := match.Load(fstest.MapFS{"scoring/weights.yaml": {Data: []byte(changed)}}, v)
	if err != nil {
		t.Fatal(err)
	}

	p := baseProfile()
	p.RoleFamilies = []string{"no_such_family"}

	a := c.Rank(p, baseJob())
	if got := component(t, a, "role_title"); got.Max != 15 {
		t.Errorf("role_title max = %d, want 15 from the file's default family", got.Max)
	}

	if got := component(t, a, "skills"); got.Max != 40 {
		t.Errorf("skills max = %d, want 40 from the file's default family", got.Max)
	}
}

// The work-mode part of the why line names the profile's own term, not the job's.
func TestRank_WhyNamesTheProfilesWorkModeTerm(t *testing.T) {
	c := loadSample(t)
	p := baseProfile()
	p.WorkModes = []string{"REMOTE"}

	if a := c.Rank(p, baseJob()); !strings.HasSuffix(a.Why, "Remote from Chile ✓.") {
		t.Errorf("why = %q, want the term key for the profile's work mode", a.Why)
	}
}

// The why is written from the templates of the profile's locale, with that locale's term keys; a locale
// without templates gives English.
func TestRank_WhyFollowsTheProfilesLocale(t *testing.T) {
	c := loadLegacy(t)

	const (
		en = "Matches 2/3 skills (missing: Kubernetes). Senior ✓. Remote from Chile ✓."
		es = "Tienes 2/3 habilidades (faltan: Kubernetes). Senior ✓. Remoto desde Chile ✓."
		pt = "Você tem 2/3 habilidades (faltam: Kubernetes). Sênior ✓. Remoto a partir de Chile ✓."

		enClosed = "Excluded: the job is closed."
	)

	tests := []struct{ locale, want, wantFiltered string }{
		{"en", en, enClosed},
		{"es", es, "Excluido: la oferta está cerrada."},
		{"pt", pt, "Excluída: a vaga está encerrada."},
		{"fr", en, enClosed},
		{"", en, enClosed},
	}

	for _, tc := range tests {
		t.Run("locale "+tc.locale, func(t *testing.T) {
			p := baseProfile()
			p.Locale = tc.locale

			if a := c.Rank(p, baseJob()); a.Why != tc.want {
				t.Errorf("why = %q, want %q", a.Why, tc.want)
			}

			closed := baseJob()
			closed.Closed = true

			if a := c.Rank(p, closed); a.Why != tc.wantFiltered {
				t.Errorf("filtered why = %q, want %q", a.Why, tc.wantFiltered)
			}
		})
	}
}
