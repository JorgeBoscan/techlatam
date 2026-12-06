package ingest_test

import (
	"os"
	"slices"
	"testing"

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
			got := ingest.UnknownSkillTerms(tc.text, voc)
			if !slices.Equal(got, tc.want) {
				t.Errorf("UnknownSkillTerms(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestUnknownSkillTerms_NoVocabularyRecordsNothing(t *testing.T) {
	if got := ingest.UnknownSkillTerms("Go, Temporal", nil); got != nil {
		t.Errorf("with no vocabulary got %q, want nothing", got)
	}
}

func TestUnknownSkillTerms_IsCapped(t *testing.T) {
	text := "Go"
	for i := range 3 * 50 {
		text += ", term" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}

	if got := ingest.UnknownSkillTerms(text, sampleVocabulary(t)); len(got) != 50 {
		t.Errorf("got %d terms, want the cap %d", len(got), 50)
	}
}

func skillTermCounts(w *uWorld, t *testing.T) map[string]int {
	t.Helper()

	rows, err := w.pool.Query(w.ctx, "SELECT term, count FROM unknown_terms WHERE kind = 'skill'")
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
