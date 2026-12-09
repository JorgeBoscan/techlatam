package reports

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// An invalid problem is refused before anything is read or stored.
func TestFile_RefusesAnInvalidProblemFirst(t *testing.T) {
	svc := &Service{} // no database, no jobs: reaching either would panic

	for _, problem := range []string{"spam", ""} {
		if _, err := svc.File(context.Background(), uuid.New(), uuid.New(), problem); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: err = %v, want ErrInvalid", problem, err)
		}
	}
}

func TestHides_OnlyClosedAndLocation(t *testing.T) {
	for _, p := range Problems {
		if got, want := Hides(p), p == ProblemClosed || p == ProblemLocation; got != want {
			t.Errorf("Hides(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestRulesURL(t *testing.T) {
	if got := RulesURL(
		"example-owner/example-data",
		"main",
	); got != "https://github.com/example-owner/example-data/tree/main/parsing" {
		t.Errorf("RulesURL = %q", got)
	}

	if got := RulesURL("", "main"); got != "" {
		t.Errorf("no repository gave %q, want none", got)
	}
}

// FR-006: the snapshot holds the job's data as it is, and not the why line, which names the reporter's profile.
func TestSnapshotOf_HoldsTheJobAndNotTheWhy(t *testing.T) {
	it := jobs.Item{
		Title: "Backend Engineer", Company: "Acme", Location: "Remote, Chile",
		Source:      json.RawMessage(`{"name":"Greenhouse","url":"https://example.test/1"}`),
		Eligibility: "eligible", EligibilityJSON: json.RawMessage(`{"status":"eligible","countries":["CL"]}`),
		Features: parse.Features{Seniority: parse.Field{Value: "senior"}},
		Analysis: match.Analysis{
			Score: 77, Confidence: "high", Why: "Matches your Go and Postgres skills",
			Components: []match.Component{{Key: "skills", Points: 20, Max: 30, State: "partial"}},
			Skills:     &match.SkillsSummary{Matched: 1, Total: 2, Missing: []string{"Kubernetes"}},
		},
	}

	raw, err := json.Marshal(snapshotOf(it))
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err = json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"title", "company", "location", "source", "features", "eligibility", "analysis"} {
		if _, ok := got[key]; !ok {
			t.Errorf("snapshot has no %q", key)
		}
	}

	if strings.Contains(string(raw), "Go and Postgres") || strings.Contains(string(raw), `"why"`) {
		t.Errorf("the snapshot keeps the reporter's why line: %s", raw)
	}

	an, _ := got["analysis"].(map[string]any)
	if an["score"] != float64(77) || got["title"] != "Backend Engineer" ||
		!strings.Contains(string(raw), `"countries":["CL"]`) {
		t.Errorf("snapshot = %s", raw)
	}
}
