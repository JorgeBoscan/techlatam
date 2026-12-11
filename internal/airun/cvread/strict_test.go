package cvread

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// providerErr is a failed call that quotes the prompt in its text and names its class like the OpenRouter adapter.
type providerErr struct{ prompt, class string }

// failingLLM fails with a classed provider error when class is set, else answers from the script.
type failingLLM struct {
	inner *fakeLLM
	class string
}

// The schema sent to the provider is used with strict=true: every object lists all of its properties in `required`
// and sets additionalProperties false, or the provider refuses the call (a 503 for every CV).
func TestAnswerSchema_MeetsTheProvidersStrictRules(t *testing.T) {
	if problems := airun.StrictSchemaProblems(answerSchema); len(problems) > 0 {
		t.Fatalf("the CV read schema is not strict-compliant: %s", strings.Join(problems, "; "))
	}
}

// Optional values come back as null. A null-filled answer produces exactly what an answer that omits them does.
func TestParse_NullsAreTheSameAsAbsent(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	omitted := `{"contact":{"name":"Ana"},"profile_cv_part":{"role_families":["engineering"],"seniority":"senior",` +
		`"skills":[{"name":"Go"}],"languages":[{"code":"es","level":"native"}]},` +
		`"cv_content":{"summary":"Backend.","roles":[{"title":"Dev","bullets":["Built it."]}]}}`
	nulls := `{"contact":{"name":"Ana","email":null,"phone":null,"city":null,"links":[]},` +
		`"profile_cv_part":{"role_families":["engineering"],"target_titles":[],"seniority":"senior",` +
		`"years_experience":null,"skills":[{"name":"Go","years":null,"level":null}],` +
		`"leadership":{"people_managed":null,"years":null},"domains":[],` +
		`"languages":[{"code":"es","level":"native"}]},` +
		`"cv_content":{"summary":"Backend.","roles":[{"title":"Dev","company":null,"industry":null,` +
		`"company_size":null,"start_year":null,"duration_months":null,"bullets":["Built it."]}],` +
		`"education":[],"certifications":[]}}`

	want, err := parse([]byte(omitted), v)
	if err != nil {
		t.Fatalf("omitted answer: %v", err)
	}

	got, err := parse([]byte(nulls), v)
	if err != nil {
		t.Fatalf("null-filled answer: %v", err)
	}

	if jsonOf(got.contact) != jsonOf(want.contact) || string(got.profile) != string(want.profile) ||
		string(got.cvContent) != string(want.cvContent) {
		t.Errorf(
			"null-filled answer differs:\n got %s %s\nwant %s %s",
			got.profile,
			got.cvContent,
			want.profile,
			want.cvContent,
		)
	}
}

// The strict answer: an empty string or empty array is an absent value, and a number that may be a real 0 is null. It
// produces exactly what an answer that omits them does.
func TestParse_SentinelsAreTheSameAsAbsent(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	omitted := `{"contact":{"name":"Ana"},"profile_cv_part":{"role_families":["engineering"],"seniority":"senior",` +
		`"skills":[{"name":"Go"}],"languages":[{"code":"es","level":"native"}]},` +
		`"cv_content":{"summary":"Backend.","roles":[{"title":"Dev","bullets":["Built it."]}]}}`
	sentinels := `{"contact":{"name":"Ana","email":"","phone":"","city":"","links":[]},` +
		`"profile_cv_part":{"role_families":["engineering"],"target_titles":[],"seniority":"senior",` +
		`"years_experience":null,"skills":[{"name":"Go","years":null,"level":""}],` +
		`"leadership":{"people_managed":null,"years":null},"domains":[],` +
		`"languages":[{"code":"es","level":"native"}]},` +
		`"cv_content":{"summary":"Backend.","roles":[{"title":"Dev","company":"","industry":"",` +
		`"company_size":"","start_year":null,"duration_months":null,"bullets":["Built it."]}],` +
		`"education":[],"certifications":[]}}`

	want, err := parse([]byte(omitted), v)
	if err != nil {
		t.Fatalf("omitted answer: %v", err)
	}

	got, err := parse([]byte(sentinels), v)
	if err != nil {
		t.Fatalf("sentinel answer: %v", err)
	}

	if jsonOf(got.contact) != jsonOf(want.contact) || string(got.profile) != string(want.profile) ||
		string(got.cvContent) != string(want.cvContent) {
		t.Errorf(
			"sentinel answer differs:\n got %s %s\nwant %s %s",
			got.profile,
			got.cvContent,
			want.profile,
			want.cvContent,
		)
	}
}

// A real 0 survives: it is not a sentinel.
func TestParse_ARealZeroSurvives(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	raw := `{"contact":{"name":"Ana"},"profile_cv_part":{"role_families":["engineering"],"years_experience":0,` +
		`"skills":[{"name":"Go","years":0}],"leadership":{"people_managed":0,"years":null},` +
		`"languages":[{"code":"es","level":"native"}]},"cv_content":{"summary":"Backend."}}`

	got, err := parse([]byte(raw), v)
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{`"years_experience":0`, `"years":0`, `"people_managed":0`} {
		if !strings.Contains(string(got.profile), part) {
			t.Errorf("profile lost %s: %s", part, got.profile)
		}
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)

	return string(b)
}

func (e providerErr) Error() string        { return "provider failed on: " + e.prompt }
func (e providerErr) FailureClass() string { return e.class }

// The warning names why the model gave no usable answer (the class), and never the answer, the prompt or the CV.
func TestReadCV_TheWarningCarriesTheFailureClassAndNoContent(t *testing.T) {
	cases := []struct {
		name    string
		answers []string
		fail    string
		want    string
	}{
		{"provider status", nil, "provider_status_400_400", "provider_status_400_400"},
		{"schema invalid", []string{echoAnswer()[:20], echoAnswer()[:20]}, "", "schema_invalid"},
		{"empty object", []string{`{}`, "{}"}, "", "schema_invalid"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := logs(t)
			r := newRig(t, c.answers...)
			r.svc.Shared.LLM = failingLLM{inner: r.llm, class: c.fail}
			r.svc.Shared.Model = func() airun.ModelEntry { return airun.ModelEntry{ID: "test/model"} }

			code, _ := r.read(false, "cv_fixture.txt", fixture(t, "cv_fixture.txt"))
			if code != http.StatusServiceUnavailable {
				t.Fatalf("status %d, want 503", code)
			}

			out := buf.String()
			if !strings.Contains(out, "class="+c.want) {
				t.Errorf("the log does not carry class=%s: %s", c.want, out)
			}

			assertNone(t, "the logs", out, append(secrets, "provider failed on", "<cv>", "Backend", "Ana"))
		})
	}
}

func (f failingLLM) Complete(ctx context.Context, req airun.CompletionRequest) (airun.CompletionResult, error) {
	if f.class != "" {
		return airun.CompletionResult{}, providerErr{prompt: req.User, class: f.class}
	}

	return f.inner.Complete(ctx, req)
}

func TestFailureClass(t *testing.T) {
	for err, want := range map[error]string{
		providerErr{class: "provider_status_402_402"}: "provider_status_402_402",
		errInvalidOutput:                                  "schema_invalid",
		context.DeadlineExceeded:                          "timeout",
		errors.New("something with a secret in its text"): "unknown",
	} {
		if got := failureClass(err); got != want {
			t.Errorf("failureClass(%v) = %q, want %q", err, got, want)
		}
	}
}
