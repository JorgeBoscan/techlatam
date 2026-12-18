package tailor

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// faithful is an answer that keeps everything, rewords one bullet and moves the roles' bullets around.
const faithful = `{
  "summary": {"text": "Backend engineer focused on payment APIs in Go.", "origin": "summary", "unsupported": false},
  "roles": [
    {"origin": "roles[0]", "bullets": [
      {"text": "Built a Go ledger service for 2M daily transactions.",
       "origin": "roles[0].bullets[0]", "unsupported": false},
      {"text": "Cut settlement API p95 latency from 900 ms to 180 ms.",
       "origin": "roles[0].bullets[1]", "unsupported": false}
    ]},
    {"origin": "roles[1]", "bullets": [
      {"text": "Moved the checkout flow of a PHP monolith to Go.",
       "origin": "roles[1].bullets[0]", "unsupported": false}
    ]}
  ],
  "education": [{"origin": "education[0]"}],
  "certifications": [{"origin": "certifications[0]"}],
  "changes": [
    {"origin": "summary", "kind": "summary", "description": "Focused the summary on payment APIs."},
    {"origin": "roles[0].bullets[2]", "kind": "removed",
     "description": "Dropped the mentoring bullet; the job does not ask for it."}
  ],
  "uncovered_requirements": []
}`

func TestCheck_AFullyTracedAnswerPasses(t *testing.T) {
	orig := fixture(t)

	out, changes, err := Check(orig, decode(t, faithful))
	if err != nil {
		t.Fatal(err)
	}

	if out.Schema != SchemaVersion || out.Summary != "Backend engineer focused on payment APIs in Go." {
		t.Errorf("summary or schema = %q, %q", out.Schema, out.Summary)
	}

	if len(out.Roles) != 2 || len(out.Roles[0].Bullets) != 2 || len(out.Roles[1].Bullets) != 1 {
		t.Fatalf("roles = %+v", out.Roles)
	}

	if out.Roles[0].Bullets[0] != "Built a Go ledger service for 2M daily transactions." {
		t.Errorf("the reworded bullet = %q", out.Roles[0].Bullets[0])
	}

	if len(out.Education) != 1 || len(out.Certifications) != 1 || len(changes) != 2 {
		t.Errorf(
			"education %d, certifications %d, changes %d",
			len(out.Education),
			len(out.Certifications),
			len(changes),
		)
	}
}

// fixture is an invented CV: two roles, one degree, one certificate.
func fixture(t *testing.T) CVContent {
	t.Helper()

	raw, err := os.ReadFile("testdata/cv.json")
	if err != nil {
		t.Fatal(err)
	}

	var c CVContent
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}

	return c
}

// decode reads an answer the way the service does, so a field the answer type does not have is dropped, as in use.
func decode(t *testing.T, raw string) Answer {
	t.Helper()

	var a Answer
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}

	return a
}

// Origin existence: an item whose origin is not in the original never reaches the output.
func TestCheck_AnInventedItemIsDropped(t *testing.T) {
	cases := map[string]string{
		"an invented role": `{"origin": "roles[7]",
			"bullets": [{"text": "Led a team at Fake Corp.", "origin": "roles[7].bullets[0]", "unsupported": false}]}`,
		"a role with a made-up path":  `{"origin": "roles[x]", "bullets": []}`,
		"a negative index":            `{"origin": "roles[-1]", "bullets": []}`,
		"an index past the CV (1000)": `{"origin": "roles[1000]", "bullets": []}`,
	}

	for name, role := range cases {
		t.Run(name, func(t *testing.T) {
			raw := `{"summary": {"text": "", "origin": "", "unsupported": false}, "roles": [` + role + `,
				{"origin": "roles[0]", "bullets": []}],
			"education": [], "certifications": [], "changes": [], "uncovered_requirements": []}`

			out, _, err := Check(fixture(t), decode(t, raw))
			if err != nil {
				t.Fatal(err)
			}

			if len(out.Roles) != 1 || out.Roles[0].Company != "Zorblax Payments" {
				t.Errorf("roles = %+v, want only the real one", out.Roles)
			}
		})
	}
}

func TestCheck_AnOutOfRangeBulletOrEducationIsDropped(t *testing.T) {
	raw := `{"summary": {"text": "x", "origin": "summary", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": [
			{"text": "Real.", "origin": "roles[0].bullets[0]", "unsupported": false},
			{"text": "Past the end.", "origin": "roles[0].bullets[9]", "unsupported": false}]}],
		"education": [{"origin": "education[0]"}, {"origin": "education[3]"}],
		"certifications": [{"origin": "certifications[1]"}], "changes": [], "uncovered_requirements": []}`

	out, _, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	if got := out.Roles[0].Bullets; len(got) != 1 || got[0] != "Real." {
		t.Errorf("bullets = %q", got)
	}

	if len(out.Education) != 1 || len(out.Certifications) != 0 {
		t.Errorf("education %d, certifications %d; want 1 and 0", len(out.Education), len(out.Certifications))
	}
}

// Same-role bullets: a bullet cites a bullet of another role.
func TestCheck_ABulletOfAnotherRoleIsDropped(t *testing.T) {
	raw := `{"summary": {"text": "", "origin": "", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": [
			{"text": "Moved checkout to Go.", "origin": "roles[1].bullets[0]", "unsupported": false},
			{"text": "Mentored juniors.", "origin": "roles[0].bullets[2]", "unsupported": false}]}],
		"education": [], "certifications": [], "changes": [], "uncovered_requirements": []}`

	out, _, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	if got := out.Roles[0].Bullets; len(got) != 1 || got[0] != "Mentored juniors." {
		t.Errorf("bullets = %q, want only the bullet of its own role", got)
	}
}

// Copy from the origin: whatever the answer claims for a title, company or year, the output carries the original's.
func TestCheck_StructuralFactsAreCopiedFromTheOrigin(t *testing.T) {
	raw := `{"summary": {"text": "", "origin": "", "unsupported": false},
		"roles": [{"origin": "roles[1]", "title": "CTO", "company": "Globex Invented", "industry": "Space",
			"company_size": "10000+", "start_year": 1999, "duration_months": 600, "bullets": []}],
		"education": [{"origin": "education[0]", "degree": "PhD", "year": 1990}],
		"certifications": [{"origin": "certifications[0]", "name": "Invented Cert", "year": 2001}],
		"changes": [], "uncovered_requirements": []}`

	orig := fixture(t)

	out, _, err := Check(orig, decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	want := orig.Roles[1]
	want.Bullets = nil

	if got := out.Roles[0]; got.Title != want.Title || got.Company != want.Company || got.Industry != want.Industry ||
		got.CompanySize != want.CompanySize || *got.StartYear != *want.StartYear ||
		*got.DurationMonths != *want.DurationMonths {
		t.Errorf("role = %+v, want the original's %+v", got, want)
	}

	if out.Education[0].Degree != "BSc Computer Science" || *out.Education[0].Year != 2015 {
		t.Errorf("education = %+v", out.Education[0])
	}

	if out.Certifications[0].Name != "Certified Kubernetes Application Developer" ||
		*out.Certifications[0].Year != 2022 {
		t.Errorf("certification = %+v", out.Certifications[0])
	}
}

func TestCheck_UnsupportedTextGetsTheConfirmMark(t *testing.T) {
	raw := `{"summary": {"text": "Expert in Rust.", "origin": "summary", "unsupported": true},
		"roles": [{"origin": "roles[0]", "bullets": [
			{"text": "Wrote Rust services.", "origin": "roles[0].bullets[0]", "unsupported": true}]}],
		"education": [], "certifications": [], "changes": [], "uncovered_requirements": []}`

	out, changes, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	if out.Summary != "Expert in Rust. [confirm]" || out.Roles[0].Bullets[0] != "Wrote Rust services. [confirm]" {
		t.Errorf("summary %q, bullet %q", out.Summary, out.Roles[0].Bullets[0])
	}

	var confirms []string

	for _, c := range changes {
		if c.Kind == KindConfirm {
			confirms = append(confirms, c.Origin)
		}
	}

	if !slices.Equal(confirms, []string{"summary", "roles[0].bullets[0]"}) {
		t.Errorf("confirm changes on %q", confirms)
	}
}

func TestCheck_AnAnswerWithNoTraceableRoleIsRefused(t *testing.T) {
	raw := `{"summary": {"text": "Fine summary.", "origin": "summary", "unsupported": false},
		"roles": [{"origin": "roles[5]", "bullets": []}], "education": [{"origin": "education[0]"}],
		"certifications": [], "changes": [], "uncovered_requirements": []}`

	if _, _, err := Check(fixture(t), decode(t, raw)); !errors.Is(err, errUntraceable) {
		t.Errorf("Check = %v, want errUntraceable (the original has roles, none was kept)", err)
	}

	empty := `{"summary": {"text": "", "origin": "", "unsupported": false}, "roles": [], "education": [],
		"certifications": [], "changes": [], "uncovered_requirements": []}`
	if _, _, err := Check(fixture(t), decode(t, empty)); !errors.Is(err, errUntraceable) {
		t.Errorf("an empty answer: Check = %v, want errUntraceable", err)
	}

	// An original with no content at all has nothing to trace: an empty answer is not refused.
	if _, _, err := Check(CVContent{}, decode(t, empty)); err != nil {
		t.Errorf("empty original, empty answer: Check = %v", err)
	}
}

func TestCheck_ChangesNeedARealOriginAndAGivableKind(t *testing.T) {
	raw := `{"summary": {"text": "", "origin": "", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": []}], "education": [], "certifications": [],
		"changes": [
			{"origin": "roles[0].bullets[1]", "kind": "rewritten", "description": "Shortened."},
			{"origin": "roles[0].bullets[8]", "kind": "rewritten", "description": "Invented origin."},
			{"origin": "summary", "kind": "confirm", "description": "A confirm the model made up."},
			{"origin": "roles[1]", "kind": "bogus", "description": "Unknown kind."},
			{"origin": "roles[1]", "kind": "removed", "description": ""}
		], "uncovered_requirements": []}`

	_, changes, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	if len(changes) != 1 || changes[0].Origin != "roles[0].bullets[1]" {
		t.Errorf("changes = %+v, want only the first", changes)
	}
}

func TestCheck_RepeatedOriginsAreKeptOnce(t *testing.T) {
	raw := `{"summary": {"text": "", "origin": "", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": [
			{"text": "A.", "origin": "roles[0].bullets[0]", "unsupported": false},
			{"text": "A again.", "origin": "roles[0].bullets[0]", "unsupported": false}]},
		{"origin": "roles[0]", "bullets": []}],
		"education": [{"origin": "education[0]"}, {"origin": "education[0]"}], "certifications": [],
		"changes": [], "uncovered_requirements": []}`

	out, _, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	if len(out.Roles) != 1 || len(out.Roles[0].Bullets) != 1 || len(out.Education) != 1 {
		t.Errorf(
			"roles %d, bullets %d, education %d; want each once",
			len(out.Roles),
			len(out.Roles[0].Bullets),
			len(out.Education),
		)
	}
}

// The output stays inside cv_content.v1's limits even when the answer does not.
func TestCheck_TextIsCutToTheSchemaLimits(t *testing.T) {
	long := strings.Repeat("é", 2000)
	raw := `{"summary": {"text": "` + long + `", "origin": "summary", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": [
			{"text": "` + long + `", "origin": "roles[0].bullets[0]", "unsupported": false},
			{"text": "` + long + `", "origin": "roles[0].bullets[1]", "unsupported": true}]}],
		"education": [], "certifications": [],
		"changes": [{"origin": "summary", "kind": "summary", "description": "` + long + `"}],
		"uncovered_requirements": []}`

	out, changes, err := Check(fixture(t), decode(t, raw))
	if err != nil {
		t.Fatal(err)
	}

	n := utf8.RuneCountInString
	if n(out.Summary) != 1000 || n(out.Roles[0].Bullets[0]) != 300 || n(out.Roles[0].Bullets[1]) != 300 ||
		!strings.HasSuffix(out.Roles[0].Bullets[1], confirmMark) || n(changes[0].Description) != 300 {
		t.Errorf("lengths %d %d %d %d", n(out.Summary), n(out.Roles[0].Bullets[0]), n(out.Roles[0].Bullets[1]),
			n(changes[0].Description))
	}
}

func TestCheck_ASummaryNeedsAnOriginInTheCV(t *testing.T) {
	noSummary := fixture(t)
	noSummary.Summary = ""

	raw := `{"summary": {"text": "Invented summary.", "origin": "summary", "unsupported": false},
		"roles": [{"origin": "roles[0]", "bullets": []}], "education": [], "certifications": [], "changes": [],
		"uncovered_requirements": []}`

	out, _, err := Check(noSummary, decode(t, raw))
	if err != nil || out.Summary != "" {
		t.Errorf("summary = %q, %v; want none, the CV has no summary to come from", out.Summary, err)
	}

	// A summary may come from a role or a bullet of the CV.
	fromRole := strings.Replace(raw, `"origin": "summary"`, `"origin": "roles[0]"`, 1)
	if out, _, err = Check(fixture(t), decode(t, fromRole)); err != nil || out.Summary == "" {
		t.Errorf("summary from roles[0] = %q, %v", out.Summary, err)
	}
}
