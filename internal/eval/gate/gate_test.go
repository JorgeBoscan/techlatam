package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/eval/quality"
)

const (
	reportOK  = `{"country_accuracy": 1, "features": {"salary": {"accuracy": 1, "unknown_share": 0.5}}}` + "\n"
	reportLow = `{"country_accuracy": 1, "features": {"salary": {"accuracy": 0.9, "unknown_share": 0.5}}}` + "\n"
	tolZero   = "default: 0\nfamilies:\n  accuracy: 0\n"
	aiReport  = `{"ranking": {"engineer_cl": {"p_at_10": 0.7, "ndcg_at_10": 0.8}},
 "ai_ranking": {"personas": {"engineer_cl": {"p_at_10": 0.9, "ndcg_at_10": 0.95, "failed_runs": 0}}}}` + "\n"
	aiLower = `{"ranking": {"engineer_cl": {"p_at_10": 0.7, "ndcg_at_10": 0.8}},
 "ai_ranking": {"personas": {"engineer_cl": {"p_at_10": 0.85, "ndcg_at_10": 0.95, "failed_runs": 0}}}}` + "\n"
	aiAbsent = `{"ranking": {"engineer_cl": {"p_at_10": 0.7, "ndcg_at_10": 0.8}}, "ai_ranking": null,
 "ai_ranking_absent": "other model"}` + "\n"
	tolPrefix = "default: 0\nprefixes:\n  ai_ranking: 0.1\nfamilies:\n  p_at_10: 0\n  ndcg_at_10: 0\n"
)

func f(v float64) *float64 { return &v }

func TestCompare(t *testing.T) {
	zero := Tolerances{}
	loose := Tolerances{Default: 0.01, Families: map[string]float64{"accuracy": 0.05, "unknown_share": 0.02}}
	const acc, unk = "features.salary.accuracy", "features.salary.unknown_share"
	cases := []struct {
		name       string
		tol        Tolerances
		base, head quality.Metrics
		want       []string // regressed paths
	}{
		{"same", zero, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: f(0.9)}, nil},
		{"better", zero, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: f(1)}, nil},
		{
			"any drop fails at zero tolerance",
			zero,
			quality.Metrics{acc: f(0.9)},
			quality.Metrics{acc: f(0.8999)},
			[]string{acc},
		},
		{"drop at the tolerance passes", loose, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: f(0.85)}, nil},
		{"drop just under passes", loose, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: f(0.851)}, nil},
		{"drop just over fails", loose, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: f(0.849)}, []string{acc}},
		{
			"unknown share rising fails",
			zero,
			quality.Metrics{unk: f(0.5)},
			quality.Metrics{unk: f(0.51)},
			[]string{unk},
		},
		{"unknown share falling passes", zero, quality.Metrics{unk: f(0.5)}, quality.Metrics{unk: f(0.1)}, nil},
		{
			"unknown share rise at tolerance passes",
			loose,
			quality.Metrics{unk: f(0.5)},
			quality.Metrics{unk: f(0.52)},
			nil,
		},
		{
			"unknown share rise just over fails",
			loose,
			quality.Metrics{unk: f(0.5)},
			quality.Metrics{unk: f(0.521)},
			[]string{unk},
		},
		{
			"unknown share falling is never a regression",
			loose,
			quality.Metrics{unk: f(0.5)},
			quality.Metrics{unk: f(0)},
			nil,
		},
		{"base null skipped", zero, quality.Metrics{acc: nil}, quality.Metrics{acc: f(0)}, nil},
		{"base set and head null fails", zero, quality.Metrics{acc: f(0.9)}, quality.Metrics{acc: nil}, []string{acc}},
		{"base set and head missing fails", zero, quality.Metrics{acc: f(0.9)}, quality.Metrics{}, []string{acc}},
		{"head only skipped", zero, quality.Metrics{}, quality.Metrics{acc: f(0.1)}, nil},
		{"default used without a family", Tolerances{Default: 0.1}, quality.Metrics{"country_accuracy": f(1)},
			quality.Metrics{"country_accuracy": f(0.91)}, nil},
		{
			"family beats default",
			Tolerances{Default: 0.1, Families: map[string]float64{"recall": 0}},
			quality.Metrics{
				"regions.X.recall": f(1),
			},
			quality.Metrics{"regions.X.recall": f(0.95)},
			[]string{"regions.X.recall"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := Compare(c.base, c.head, c.tol)
			var paths []string
			for _, r := range got {
				paths = append(paths, r.Path)
			}
			if strings.Join(paths, ",") != strings.Join(c.want, ",") {
				t.Errorf("regressed %v, want %v", paths, c.want)
			}
		})
	}
}

func TestRegression_Line(t *testing.T) {
	r := Regression{Path: "features.salary.accuracy", Base: f(1), Now: f(0.9608), Drop: 0.0392}
	want := "eval-gate: REGRESSION features.salary.accuracy base(origin/main)=1.0000 now=0.9608 " +
		"drop=0.0392 tolerance=0.0000"
	if got := r.Line("origin/main"); got != want {
		t.Errorf("got %q", got)
	}
	r.Now = nil
	if !strings.Contains(r.Line("main"), "now=null") {
		t.Errorf("a null head must print now=null: %q", r.Line("main"))
	}
}

// setup writes the files a gate run reads and returns their folder.
func setup(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func gate(t *testing.T, dir string, args ...string) (code int, said string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code = run(append([]string{"-tolerances", filepath.Join(dir, "tol.yaml")}, args...), &stdout, &stderr)
	return code, stdout.String() + stderr.String()
}

func TestRun_PassFailAndNoBaseline(t *testing.T) {
	dir := setup(
		t,
		map[string]string{"tol.yaml": tolZero, "head.json": reportOK, "low.json": reportLow, "base.json": reportOK},
	)
	p := func(n string) string { return filepath.Join(dir, n) }

	code, said := gate(t, dir, "-head", p("head.json"), "-base", p("base.json"))
	if code != exitOK || !strings.Contains(said, "eval-gate: ok (3 metrics compared against") {
		t.Errorf("pass: code %d, %q", code, said)
	}
	code, said = gate(t, dir, "-head", p("low.json"), "-base", p("base.json"), "-ref", "HEAD")
	if code != exitFailed ||
		!strings.Contains(said, "REGRESSION features.salary.accuracy base(HEAD)=1.0000 now=0.9000") ||
		!strings.Contains(said, "raise the tolerance in evals/tolerances.yaml in the same PR") {
		t.Errorf("regression: code %d, %q", code, said)
	}
	code, said = gate(t, dir, "-head", p("low.json"), "-ref", "origin/main")
	if code != exitOK || !strings.Contains(said, "eval-gate: no baseline on origin/main; nothing to compare") {
		t.Errorf("no baseline: code %d, %q", code, said)
	}
}

func TestRun_StaleReleaseAndReadme(t *testing.T) {
	dir := setup(t, map[string]string{"tol.yaml": tolZero, "head.json": reportOK, "stale.json": reportLow})
	p := func(n string) string { return filepath.Join(dir, n) }

	code, said := gate(t, dir, "-head", p("head.json"), "-release", p("head.json"))
	if code != exitOK {
		t.Errorf("a release file equal to head must pass: %d, %q", code, said)
	}
	code, said = gate(t, dir, "-head", p("head.json"), "-release", p("stale.json"))
	if code != exitFailed || !strings.Contains(said, "STALE "+p("stale.json")+" (run make eval)") {
		t.Errorf("stale release: code %d, %q", code, said)
	}
	code, said = gate(t, dir, "-head", p("head.json"), "-release", p("missing.json"))
	if code != exitFailed || !strings.Contains(said, "STALE") {
		t.Errorf("missing release: code %d, %q", code, said)
	}

	if err := os.Mkdir(p("evals"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p("evals/1.0.0.json"), []byte(reportOK), 0o600); err != nil {
		t.Fatal(err)
	}
	readme := p("README.md")
	if err := os.WriteFile(readme, []byte(quality.StartMarker+"\nold\n"+quality.EndMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, said = gate(t, dir, "-head", p("head.json"), "-readme", readme, "-evals", p("evals"))
	if code != exitFailed || !strings.Contains(said, "eval-gate: STALE "+readme+" quality section (run make eval)") {
		t.Errorf("stale README: code %d, %q", code, said)
	}
	if err := quality.Write(readme, p("evals")); err != nil {
		t.Fatal(err)
	}
	if code, said = gate(t, dir, "-head", p("head.json"), "-readme", readme, "-evals", p("evals")); code != exitOK {
		t.Errorf("a generated README must pass: %d, %q", code, said)
	}
}

func TestRun_BadStart(t *testing.T) {
	for name, tc := range map[string]struct{ tol, args string }{
		"no head":           {tolZero, ""},
		"unknown key":       {"default: 0\nfamilies: {}\nextra: 1\n", "head"},
		"negative default":  {"default: -0.1\n", "head"},
		"negative family":   {"families:\n  accuracy: -1\n", "head"},
		"missing tolerance": {"", "head"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := setup(t, map[string]string{"head.json": reportOK})
			if tc.tol != "" {
				if err := os.WriteFile(filepath.Join(dir, "tol.yaml"), []byte(tc.tol), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var args []string
			if tc.args == "head" {
				args = []string{"-head", filepath.Join(dir, "head.json")}
			}
			if code, said := gate(t, dir, args...); code != exitBadStart {
				t.Errorf("code %d, want 2: %q", code, said)
			}
		})
	}
}

// The AI figures are gated like the rules ones: a lower AI p@10 fails and the line names its path.
func TestRun_AnAIDropFailsNamingThePath(t *testing.T) {
	dir := setup(t, map[string]string{"tol.yaml": tolZero + "prefixes:\n  ai_ranking: 0\n",
		"base.json": aiReport, "head.json": aiLower})
	p := func(n string) string { return filepath.Join(dir, n) }
	code, said := gate(t, dir, "-head", p("head.json"), "-base", p("base.json"))
	if code != 1 || !strings.Contains(said, "REGRESSION ai_ranking.engineer_cl.p_at_10") {
		t.Errorf("exit %d, said %q", code, said)
	}
	if strings.Contains(said, "REGRESSION ranking.") {
		t.Errorf("a rules figure is reported as worse: %q", said)
	}
}

// A model change leaves the recorded figures out of the head: the base has them, so the gate fails until a new
// recording is committed.
func TestRun_AMissingAIComparisonIsARegression(t *testing.T) {
	dir := setup(t, map[string]string{"tol.yaml": tolPrefix, "base.json": aiReport, "head.json": aiAbsent})
	p := func(n string) string { return filepath.Join(dir, n) }
	code, said := gate(t, dir, "-head", p("head.json"), "-base", p("base.json"))
	if code != 1 || !strings.Contains(said, "REGRESSION ai_ranking.engineer_cl.p_at_10") ||
		!strings.Contains(said, "now=null") {
		t.Errorf("exit %d, said %q", code, said)
	}
	// And the other way round: a base without the comparison is not held to it.
	code, said = gate(t, dir, "-head", p("base.json"), "-base", p("head.json"))
	if code != 0 {
		t.Errorf("a base with no AI comparison failed the gate: %q", said)
	}
}

// A prefix tolerance is the AI figures' own: 0.05 of AI drop passes under 0.1 while the same drop of a rules figure
// still fails at its family's 0.
func TestCompare_APrefixToleranceIsOwnToTheAIFigures(t *testing.T) {
	tol := Tolerances{
		Default: 0, Families: map[string]float64{"p_at_10": 0}, Prefixes: map[string]float64{"ai_ranking": 0.1},
	}
	const ai, rules = "ai_ranking.engineer_cl.p_at_10", "ranking.engineer_cl.p_at_10"
	base := quality.Metrics{ai: f(0.9), rules: f(0.9)}
	got, _ := Compare(base, quality.Metrics{ai: f(0.85), rules: f(0.9)}, tol)
	if len(got) != 0 {
		t.Errorf("an AI drop of 0.05 under a 0.1 tolerance failed: %v", got)
	}
	got, _ = Compare(base, quality.Metrics{ai: f(0.9), rules: f(0.85)}, tol)
	if len(got) != 1 || got[0].Path != rules {
		t.Errorf("a rules drop of 0.05 passed or the wrong path failed: %v", got)
	}
}

func TestLoadTolerances_TheCommittedFileHasAnAIPrefix(t *testing.T) {
	tol, err := loadTolerances("../../../evals/tolerances.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := tol.Prefixes["ai_ranking"]; !ok || v != 0 {
		t.Errorf("prefixes = %v, want ai_ranking: 0", tol.Prefixes)
	}
}
