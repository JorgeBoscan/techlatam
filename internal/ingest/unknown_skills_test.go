package ingest_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

func sampleVocabulary(t *testing.T) *taxonomy.Vocabulary {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	voc, err := taxonomy.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	return voc
}

// FR-002: a skill term the vocabulary does not know, listed beside known ones, is a candidate for review.
func TestUnknownSkillTerms(t *testing.T) {
	voc := sampleVocabulary(t)

	tests := []struct {
		name, text string
		want       []string
	}{
		{"the example", "Requirements: Go, PostgreSQL, Temporal", []string{"temporal"}},
		{"known terms only", "We use Go, PostgreSQL and Docker", nil},
		{"a line with no known skill records nothing", "Benefits: gym, free lunch, Temporal", nil},
		{"aliases are known", "Stack: golang, k8s, Pulumi", []string{"pulumi"}},
		{"separators", "Go; Rust • Zig / Nim and Gleam y Roc e Odin", []string{"gleam", "nim", "odin", "roc", "zig"}},
		{"deduplicated, case-folded", "Go, Temporal\nGo, TEMPORAL\nPython, temporal", []string{"temporal"}},
		{"more than three words is prose", "Go, strong understanding of distributed systems design", nil},
		{"too short", "Go, X", nil},
		{"too long", "Go, " + string(make([]rune, 41)), nil},
		{"punctuation is trimmed", "Go, (Temporal).", []string{"temporal"}},
		{"nothing but separators", "Go, , ;", nil},
		{
			"a sentence end starts a new line",
			"Go, Rust. Benefits: gym, Pulumi. Node.js, Elixir, Gleam",
			[]string{"gleam"},
		},
		{"empty", "", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ingest.UnknownSkillTerms(tc.text, nil, voc, nil, "")
			if !slices.Equal(got, tc.want) {
				t.Errorf("UnknownSkillTerms(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestUnknownSkillTerms_NoVocabularyRecordsNothing(t *testing.T) {
	if got := ingest.UnknownSkillTerms("Go, Temporal", nil, nil, nil, ""); got != nil {
		t.Errorf("with no vocabulary got %q, want nothing", got)
	}
}

func TestUnknownSkillTerms_IsCapped(t *testing.T) {
	text := "Go"
	for i := range 3 * 50 {
		text += ", term" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}

	if got := ingest.UnknownSkillTerms(text, nil, sampleVocabulary(t), nil, ""); len(got) != 50 {
		t.Errorf("got %d terms, want the cap %d", len(got), 50)
	}
}

func skillTermCounts(w *uWorld, t *testing.T) map[string]int {
	t.Helper()

	return skillTermCountsIn(w.ctx, t, w.pool)
}

func skillTermCountsIn(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()

	rows, err := pool.Query(ctx, "SELECT term, count FROM unknown_terms WHERE kind = 'skill'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	out := map[string]int{}

	for rows.Next() {
		var term string
		var n int

		if err = rows.Scan(&term, &n); err != nil {
			t.Fatal(err)
		}

		out[term] = n
	}

	return out
}

// FR-002 end to end: a posting's unknown skill term becomes a row of kind skill with a count that grows by one
// for each posting that changes; a posting with no known skill on a list line, and a run with no vocabulary,
// record nothing.
func TestParsedUpsert_UnknownSkillTermsAreCounted(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	p.Vocabulary = sampleVocabulary(t)

	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.RawDescription = "<p>Requirements: Go, PostgreSQL, Temporal.</p> <p>Benefits: gym, Pulumi.</p>"
	w.upsert(raw, p)

	if got := skillTermCounts(w, t); len(got) != 1 || got["temporal"] != 1 {
		t.Errorf("counts = %v, want only temporal: 1", got)
	}

	other := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Engineer")
	other.RawDescription = "<p>Stack: Go, Temporal, Zig.</p>"
	w.upsert(other, p)

	if got := skillTermCounts(w, t); got["temporal"] != 2 || got["zig"] != 1 || len(got) != 2 {
		t.Errorf("counts = %v, want temporal 2 and zig 1", got)
	}

	p.Vocabulary = nil
	third := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/3", "Engineer")
	third.RawDescription = "<p>Stack: Go, Haskell.</p>"
	w.upsert(third, p)

	if got := skillTermCounts(w, t); got["haskell"] != 0 {
		t.Errorf("a run with no vocabulary counted %v", got)
	}
}

// A source's tags the vocabulary does not know are recorded like a text term: cleaned, deduplicated with the text's
// terms, sorted and capped. A known tag or alias is not.
func TestUnknownSkillTerms_SourceTags(t *testing.T) {
	voc := sampleVocabulary(t)

	tests := []struct {
		name, text string
		tags, want []string
	}{
		{"unknown tag, no text", "", []string{"Temporal"}, []string{"temporal"}},
		{"known tag and alias", "", []string{"Go", "k8s", "Docker"}, nil},
		{"cleaned", "", []string{" (Pulumi). ", "x", "a long sentence of many words"}, []string{"pulumi"}},
		{
			"dedup with the text", "Go, Temporal, Zig",
			[]string{"ZIG", "temporal", "Nim"}, []string{"nim", "temporal", "zig"},
		},
		{"sorted", "", []string{"Zig", "Nim", "Gleam"}, []string{"gleam", "nim", "zig"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ingest.UnknownSkillTerms(tc.text, tc.tags, voc, nil, ""); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnknownSkillTerms_SourceTagsAreCapped(t *testing.T) {
	text, tags := "Go", make([]string, 0, 60)
	for i := range 60 {
		text += ", term" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		tags = append(tags, "tag"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}

	if got := ingest.UnknownSkillTerms(text, tags, sampleVocabulary(t), nil, ""); len(got) != 50 {
		t.Errorf("got %d terms, want the cap 50", len(got))
	}
}

// A tag-only unknown term (nothing in the text) is counted with kind skill; a known tag is not.
func TestParsedUpsert_UnknownSourceTagsAreCounted(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	p.Vocabulary = sampleVocabulary(t)

	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.Facts.Tags = []string{"Temporal", "Go"}
	w.upsert(raw, p)

	if got := skillTermCounts(w, t); len(got) != 1 || got["temporal"] != 1 {
		t.Errorf("counts = %v, want only temporal: 1", got)
	}
}

// FR-009: the source's employment type reaches the parser, and a mapped one wins over the text.
func TestParsedUpsert_SourceEmploymentTypeReachesParser(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())

	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.RawDescription = "<p>This is a part-time position.</p>"
	raw.Facts.EmploymentType = "Full-time"
	w.upsert(raw, p)

	var f struct {
		EmploymentType struct{ Value, Origin string } `json:"employment_type"`
	}
	if err := json.Unmarshal(w.row(upsertJobURL).Features, &f); err != nil {
		t.Fatal(err)
	}

	if f.EmploymentType.Value != "full_time" || f.EmploymentType.Origin != "api" {
		t.Errorf("employment_type = %+v, want full_time from api", f.EmploymentType)
	}
}

// v1-51 (FR-002): the source's department reaches the parser and decides the role family before the title; the
// family is stored with the other features; a job whose source sends no department falls back to its title.
func TestParsedUpsert_SourceDepartmentReachesParser(t *testing.T) {
	family := func(department, title string) (value, origin string) {
		t.Helper()

		w := newUWorld(t)
		p := parsingFrom(t, parsingData(t, nil), placesEvaluator())

		raw := upsertGreenhouseJob(upsertJobURL, title)
		raw.Facts.Department = department
		w.upsert(raw, p)

		var f struct {
			RoleFamily struct{ Value, Origin string } `json:"role_family"`
		}
		if err := json.Unmarshal(w.row(upsertJobURL).Features, &f); err != nil {
			t.Fatal(err)
		}

		return f.RoleFamily.Value, f.RoleFamily.Origin
	}

	if v, o := family("Sales", "Product Designer"); v != "sales" || o != "api" {
		t.Errorf("department Sales, title Product Designer = %q from %q, want sales from api", v, o)
	}

	if v, o := family("", "Product Designer"); v != "design" || !strings.HasPrefix(o, "rule:") {
		t.Errorf("no department, title Product Designer = %q from %q, want design from a rule", v, o)
	}
}

// v1-04 (FR-002..004): what the review queue must never hold. Each case has a real unknown term ("temporal") as a
// positive control, so a test that records nothing at all cannot pass.
func TestUnknownSkillTerms_Junk(t *testing.T) {
	voc := sampleVocabulary(t)
	ignore := parsingSample(t).Parser.IgnoresSkillTerm
	eeo := "Requirements: Go, PostgreSQL, Temporal. Equal opportunity: race, color, religion, sex, national origin, " +
		"sexual orientation, gender identity, age, disability, veteran status, Go"
	acme := "Acme Robotics stack: Go, Acme Robotics, Temporal"

	tests := []struct {
		name, text, company string
		want                []string
	}{
		{"markup from a list item", "Go, p> <p>&nbsp, Temporal", "", []string{"temporal"}},
		{"markup from a tag fragment", "Go, ul> <p>&nbsp, Temporal", "", []string{"temporal"}},
		{"a tag fragment", "Go, <li>, Temporal", "", []string{"temporal"}},
		{"an entity", "Go, &nbsp;, &#160;, Temporal", "", []string{"temporal"}},
		{"a bare ampersand is not markup", "Go, AT&T, Temporal", "", []string{"at&t", "temporal"}},
		{"equal opportunity text", eeo, "", []string{"temporal"}},
		{"css", "Go, sans-serif, arial, Temporal", "", []string{"temporal"}},
		{
			"other companies", "Customers: Bayer, Rivian, Unilever and Mastercard; stack: Go, Temporal.", "",
			[]string{"temporal"},
		},
		{"the company's own name", acme, "Acme Robotics", []string{"temporal"}},
		{"the name is recorded without a company", acme, "", []string{"acme robotics", "temporal"}},
		{
			"an ignore pattern is a whole term",
			"Go, agent, manage, Temporal",
			"",
			[]string{"agent", "manage", "temporal"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ingest.UnknownSkillTerms(tc.text, nil, voc, ignore, tc.company)
			if !slices.Equal(got, tc.want) {
				t.Errorf("UnknownSkillTerms(%q, company %q) = %q, want %q", tc.text, tc.company, got, tc.want)
			}
		})
	}
}

// A source's tags go through the same filters as the text.
func TestUnknownSkillTerms_JunkTags(t *testing.T) {
	got := ingest.UnknownSkillTerms(
		"", []string{"Temporal", "p> <p>&nbsp", "Disability", "Acme Robotics"}, sampleVocabulary(t),
		parsingSample(t).Parser.IgnoresSkillTerm, "Acme Robotics",
	)
	if want := []string{"temporal"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// FR-002 end to end: a description escaped three times (what the field reported) goes through the real text
// cleaning and leaves no tag name or entity. The garbled list gives nothing, even for its real term ("temporal&amp"
// is not a name), so the positive control is a clean extra text piece.
func TestParsedUpsert_EscapedMarkupIsNotCounted(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	p.Vocabulary = sampleVocabulary(t)

	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.RawDescription = "&amp;amp;lt;ul&amp;amp;gt;&amp;amp;lt;li&amp;amp;gt;Go&amp;amp;lt;/li&amp;amp;gt;" +
		"&amp;amp;lt;li&amp;amp;gt;Temporal&amp;amp;lt;/li&amp;amp;gt;&amp;amp;lt;/ul&amp;amp;gt;" +
		"&amp;amp;lt;p&amp;amp;gt;&amp;amp;amp;nbsp;&amp;amp;lt;/p&amp;amp;gt;"
	raw.Facts.ExtraText = []string{"Stack: Go, Temporal"}
	w.upsert(raw, p)

	got := skillTermCounts(w, t)
	if got["temporal"] != 1 || len(got) != 1 {
		t.Errorf("counts = %v, want only temporal: 1", got)
	}
}

// FR-004 end to end: the company name given to Upsert is dropped from the posting's terms.
func TestParsedUpsert_OwnCompanyNameIsNotCounted(t *testing.T) {
	for _, tc := range []struct {
		company string
		want    map[string]int
	}{
		{"Acme Robotics", map[string]int{"temporal": 1}},
		{"", map[string]int{"acme robotics": 1, "temporal": 1}},
	} {
		t.Run(tc.company, func(t *testing.T) {
			w := newUWorld(t)
			p := parsingSample(t)
			p.Vocabulary = sampleVocabulary(t)

			raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
			raw.RawDescription = "<p>Stack: Go, Acme Robotics, Temporal</p>"
			w.upsert(raw, p, ingest.WithCompanyName(tc.company))

			if got := skillTermCounts(w, t); !maps.Equal(got, tc.want) {
				t.Errorf("company %q: counts = %v, want %v", tc.company, got, tc.want)
			}
		})
	}
}

// FR-004 through a run: an ATS company's own name (here "Acme", the curated company) is not counted for its jobs.
func TestRun_CompanyNameIsNotAnUnknownSkillTerm(t *testing.T) {
	e := newParsingEnv(t)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Engineer", "<p>Stack: Go, Acme, Temporal</p>", nil)))

	p := parsingSample(t)
	p.Vocabulary = sampleVocabulary(t)

	if _, err := e.run(p); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := skillTermCountsIn(e.ctx, t, e.pool); len(got) != 1 || got["temporal"] != 1 {
		t.Errorf("counts = %v, want only temporal: 1", got)
	}
}
