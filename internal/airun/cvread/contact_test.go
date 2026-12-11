package cvread

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// CVs print links without a scheme; contact is never stored, so an odd contact value is tidied or dropped and never
// fails the read (v1-06: every 2-page CV read failed contact.v1's uri format on "linkedin.com/in/…").
func TestParse_ContactIsTidiedNotRefused(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	raw := `{"contact":{"name":" Ana ","email":"not an email","phone":"","city":"Lima",` +
		`"links":["linkedin.com/in/ana","http://example.com/ana","mailto:ana@example.com","not a link",` +
		`"https://github.com/ana"]},` +
		`"profile_cv_part":{"role_families":["engineering"],"seniority":"senior","skills":[{"name":"Go"}],` +
		`"languages":[{"code":"es","level":"native"}]},` +
		`"cv_content":{"summary":"Backend.","roles":[{"title":"Dev","bullets":["Built it."]}]}}`

	got, err := parse([]byte(raw), v)
	if err != nil {
		t.Fatalf("the read failed on the contact: %v", err)
	}

	want := `{"name":"Ana","city":"Lima","links":["https://linkedin.com/in/ana","http://example.com/ana",` +
		`"https://github.com/ana"]}`
	if jsonOf(got.contact) != want {
		t.Errorf("contact = %s, want %s", jsonOf(got.contact), want)
	}
}

// A schema failure logs the field pointer and the rule it broke, so it can be diagnosed, and still no value.
func TestReadCV_TheWarningNamesTheFieldNeverTheValue(t *testing.T) {
	var a map[string]any
	if err := json.Unmarshal([]byte(echoAnswer()), &a); err != nil {
		t.Fatal(err)
	}

	content, ok := a["cv_content"].(map[string]any)
	if !ok {
		t.Fatal("echoAnswer has no cv_content object")
	}

	content["summary"] = strings.Repeat("Backend ", 200) // over 1000 characters
	long := jsonOf(a)

	buf := logs(t)
	r := newRig(t, long, long)

	if code, _ := r.read(false, "cv_fixture.txt", fixture(t, "cv_fixture.txt")); code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", code)
	}

	out := buf.String()
	if !strings.Contains(out, "cv_content.v1: /summary") {
		t.Errorf("the log does not name the field: %s", out)
	}

	assertNone(t, "the logs", out, append(secrets, "<cv>", "Backend", "Valentina"))
}

// The CV read asks for the reasoning effort the settings name, and for none when they name none.
func TestReadCV_SendsTheSettingsReasoningEffort(t *testing.T) {
	for _, effort := range []string{"none", ""} {
		r := newRig(t, echoAnswer())
		r.svc.Shared.Model = func() airun.ModelEntry {
			return airun.ModelEntry{ID: "test/model", Hosts: []string{"host-a"}, CVReadReasoningEffort: effort}
		}

		if code, _ := r.read(false, "cv_fixture.txt", fixture(t, "cv_fixture.txt")); code != http.StatusOK {
			t.Fatalf("effort %q: status %d", effort, code)
		}

		if got := r.llm.reqs[0].ReasoningEffort; got != effort {
			t.Errorf("reasoning effort = %q, want %q", got, effort)
		}
	}
}

// Without a budget (no API timeout wired in) the read refuses before any model call: there is no default in code.
func TestReadCV_NoBudgetRefusesBeforeTheCall(t *testing.T) {
	r := newRig(t, echoAnswer())
	r.svc.Total = 0

	if code, _ := r.read(false, "cv_fixture.txt", fixture(t, "cv_fixture.txt")); code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", code)
	}

	if len(r.llm.reqs) != 0 {
		t.Errorf("%d model calls, want none", len(r.llm.reqs))
	}
}
