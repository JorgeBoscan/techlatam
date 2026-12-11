package cvread

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestScrubText(t *testing.T) {
	t.Parallel()

	name := []string{"Valentina", "Quispe"}
	cases := []struct{ name, in, want string }{
		{"email", "write to val.q+cv@example.com now", "write to now"},
		{"url", "see https://www.linkedin.com/in/valentina-q and more", "see and more"},
		{"www", "site www.example.dev/portfolio ok", "site ok"},
		{"bare domain", "valentina-fixture.example.dev", ""},
		{"phone", "Phone +51 987 654 321, Lima", "Phone , Lima"},
		{"phone dotted", "call (11) 98765-4321 today", "call today"},
		{"RUT", "RUT 12.345.678-5 y mas", "y mas"},
		{"RUT bare", "id 12.345.678-K", "id"},
		{"CPF", "CPF 123.456.789-09", ""},
		{"CPF bare", "id 12345678909", "id"},
		{"CURP", "curp QUPV850315MDFRRL09", ""},
		{"CURP bare", "id QUPV850315MDFRRL09 ok", "id ok"},
		{"DNI", "DNI 45678912", ""},
		{"DNI bare", "num 45678912 x", "num x"},
		{"birth date", "Date of birth: 15/03/1985.", ""},
		{"bare birth date", "born 15/03/1985 in Lima", "born in Lima"},
		{"age", "39 years old engineer", "engineer"},
		{"age es", "tengo 39 años de edad y mas", "tengo y mas"},
		{"marital", "Marital status: married", ""},
		{"nationality", "Nationality: Peruvian, Lima", ", Lima"},
		{"religion", "Religion: Catholic", ""},
		{"health", "Health: asthma.", ""},
		{"photo", "Photo attached.", "."},
		{"name tokens", "Valentina Quispe led the team; quispe.", "led the team; ."},
		{"name case", "VALENTINA built it", "built it"},
		{"name is a whole word", "Quispes and Marroquins stay", "Quispes and Marroquins stay"},
		{"year range stays", "Staff Engineer (2019-2024) at Acme", "Staff Engineer (2019-2024) at Acme"},
		{
			"years stay",
			"Led 8 engineers since 2019, cut latency 40 percent",
			"Led 8 engineers since 2019, cut latency 40 percent",
		},
		{
			"skills stay",
			"Go, PostgreSQL, Node.js, ASP.NET, single sign-on",
			"Go, PostgreSQL, Node.js, ASP.NET, single sign-on",
		},
		{"health as an industry stays", "Health", "Health"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := scrubText(c.in, name); got != c.want {
				t.Errorf("scrubText(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestScrubJSON_EveryStringAndNothingElse(t *testing.T) {
	t.Parallel()

	in := `{"schema":"cv_content.v1","summary":"Ana Perez, ana@example.com","roles":[{"title":"Dev",` +
		`"bullets":["+56 9 1234 5678","","Built things"],"start_year":2019}]}`

	got, err := scrubJSON([]byte(in), "Ana Perez")
	if err != nil {
		t.Fatal(err)
	}

	var tree map[string]any
	if err = json.Unmarshal(got, &tree); err != nil {
		t.Fatal(err)
	}

	if tree["summary"] != "," {
		t.Errorf("summary = %q", tree["summary"])
	}

	roles, _ := tree["roles"].([]any)
	role, _ := roles[0].(map[string]any)

	if b, _ := role["bullets"].([]any); len(b) != 1 || b[0] != "Built things" {
		t.Errorf("bullets = %v: empty and fully scrubbed strings must be dropped", b)
	}

	if role["start_year"] != float64(2019) || tree["schema"] != "cv_content.v1" || strings.Contains(string(got), "@") {
		t.Errorf("numbers, keys and the schema name must stay, and no email: %s", got)
	}
}

// FR-025: the prompt's own delimiters are removed from a CV however they are spaced, so text cannot close the block.
func TestCVTagIsRemovedWhateverTheSpacing(t *testing.T) {
	t.Parallel()

	for _, tag := range []string{"<cv>", "</cv>", "<CV>", "< /cv>", "</ cv>", "< cv >", "< / CV >", "<\t/\ncv>"} {
		if got := cvTag.ReplaceAllString("a "+tag+" b", "|"); got != "a | b" {
			t.Errorf("%q: %q, want the tag replaced", tag, got)
		}
	}

	for _, text := range []string{"<cvs>", "<cv", "cv>", "<cv x>"} {
		if got := cvTag.ReplaceAllString(text, "|"); got != text {
			t.Errorf("%q: %q, want it left alone", text, got)
		}
	}
}

// FR-022: a skill that is one token holding an email is not kept as "a lone word of a tag field".
func TestScrubJSON_ASkillThatIsOnlyAnEmailIsScrubbed(t *testing.T) {
	t.Parallel()

	got, err := scrubJSON([]byte(`{"skills":["jane.doe@mail.com","Go"],"summary":"Dev"}`), "Jane Doe", "skills")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(got), "@") || strings.Contains(string(got), "jane") {
		t.Errorf("the email survived in a skill: %s", got)
	}

	if !strings.Contains(string(got), `"Go"`) {
		t.Errorf("the real skill was lost: %s", got)
	}
}
