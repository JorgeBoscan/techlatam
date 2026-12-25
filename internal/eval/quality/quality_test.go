package quality

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reportA = `{"country_accuracy": 1,
 "features": {"salary": {"accuracy": 0.9, "unknown_share": 0.5}, "red_flags": {"accuracy": 1, "unknown_share": null}},
 "requirements": {"tz_window": {"accuracy": 1, "unknown_share": 0}},
 "regions": [{"name": "LATAM", "predicted": 3, "precision": 1, "recall": 0.5}],
 "ranking": {"p1": {"p_at_10": 0.8, "ndcg_at_10": 0.7, "top10": ["x"]}},
 "speed": {"avg_ms_per_job": 3}}`

const reportAI = `{"country_accuracy": 1,
 "ranking": {"p1": {"p_at_10": 0.7, "ndcg_at_10": 0.8, "top10": ["x"]}},
 "ai_ranking": {"model": "m/x", "model_display": "GPT Luna", "recorded": "2026-12-24", "effort": "none",
  "runs_per_persona": 3, "usd_per_ranking": 0.0017, "cost_source": "realsize", "rules_pool_current": true,
  "personas": {"p1": {"p_at_10": 0.9, "ndcg_at_10": 0.75, "failed_runs": 1}}}}`

func TestFlatten_GatedPathsOnly(t *testing.T) {
	m, err := Flatten([]byte(reportA))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{
		"country_accuracy": 1, "features.salary.accuracy": 0.9, "features.salary.unknown_share": 0.5,
		"requirements.tz_window.accuracy": 1, "regions.LATAM.precision": 1, "regions.LATAM.recall": 0.5,
		"ranking.p1.p_at_10": 0.8, "ranking.p1.ndcg_at_10": 0.7,
	}
	for path, v := range want {
		if m[path] == nil || *m[path] != v {
			t.Errorf("%s = %v, want %v", path, m[path], v)
		}
	}
	if v, ok := m["features.red_flags.unknown_share"]; !ok || v != nil {
		t.Errorf("a null must read as nil, got %v", v)
	}
	for path := range m {
		if strings.Contains(path, "speed") || strings.Contains(path, "top10") || strings.Contains(path, "predicted") {
			t.Errorf("%s is not a gated metric", path)
		}
	}
}

func TestLoad_SortsBySemverAndSkipsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"1.10.0.json", "1.9.0.json", "tolerances.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(reportA), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(dir)
	if err != nil || len(got) != 2 || got[0].Version != "1.9.0" || got[1].Version != "1.10.0" {
		t.Fatalf("got %v, %v; want 1.9.0 then 1.10.0", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "latest.json"), []byte(reportA), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("a .json file that is not a version must be an error")
	}
}

func f(v float64) *float64 { return &v }

func TestCell_ChangeInPoints(t *testing.T) {
	cases := []struct {
		name      string
		now, prev *float64
		want      string
	}{
		{"up", f(0.912), f(0.9), "91.2% (+1.2)"},
		{"down", f(0.895), f(0.9), "89.5% (\u22120.5)"},
		{"same", f(0.9), f(0.9), "90.0% (=)"},
		{"no previous", f(0.9), nil, "90.0%"},
		{"null", nil, f(0.9), "n/a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := cell("x", Metrics{"x": c.now}, Metrics{"x": c.prev}); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBlock_IsDeterministicAndHasThreeTables(t *testing.T) {
	a, _ := Flatten([]byte(reportA))
	b, _ := Flatten([]byte(strings.Replace(reportA, `"accuracy": 0.9`, `"accuracy": 0.8`, 1)))
	rel := []Release{{Version: "1.0.0", Metrics: b}, {Version: "1.1.0", Metrics: a}}
	first := Block(rel)
	if first != Block(rel) {
		t.Error("the same releases gave two different blocks")
	}
	for _, want := range []string{
		"Release 1.1.0, change in points since 1.0.0", "| Parser field |", "| Region |", "| Persona |",
		"| salary | 90.0% (+10.0) | 50.0% (=) |", "| LATAM | 100.0% (=) | 50.0% (=) |", "| p1 | 80.0%",
		"| red_flags | 100.0% (=) | n/a |",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("the block lacks %q:\n%s", want, first)
		}
	}
}

func TestSplice_ReplacesOnlyBetweenTheMarkers(t *testing.T) {
	in := "before\n" + StartMarker + "\nold\n" + EndMarker + "\nafter\n"
	got, err := Splice(in, "new\n")
	if err != nil || got != "before\n"+StartMarker+"\nnew\n"+EndMarker+"\nafter\n" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := Splice("no markers", "x"); err == nil {
		t.Error("missing markers must be an error")
	}
}

func TestStaleAndWrite(t *testing.T) {
	dir := t.TempDir()
	evals := filepath.Join(dir, "evals")
	if err := os.Mkdir(evals, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(evals, "1.0.0.json"), []byte(reportA), 0o600); err != nil {
		t.Fatal(err)
	}
	readme := filepath.Join(dir, "README.md")
	if err := os.WriteFile(readme, []byte("x\n"+StartMarker+"\nold\n"+EndMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if stale, err := Stale(readme, evals); err != nil || !stale {
		t.Fatalf("a README with old text must be stale, got %v, %v", stale, err)
	}
	if err := Write(readme, evals); err != nil {
		t.Fatal(err)
	}
	if stale, err := Stale(readme, evals); err != nil || stale {
		t.Errorf("a written README must not be stale, got %v, %v", stale, err)
	}
}

func TestFlatten_AIFiguresAreGatedAndCostIsNot(t *testing.T) {
	m, err := Flatten([]byte(reportAI))
	if err != nil {
		t.Fatal(err)
	}
	if v := m["ai_ranking.p1.p_at_10"]; v == nil || *v != 0.9 {
		t.Errorf("ai_ranking.p1.p_at_10 = %v", v)
	}
	if v := m["ai_ranking.p1.ndcg_at_10"]; v == nil || *v != 0.75 {
		t.Errorf("ai_ranking.p1.ndcg_at_10 = %v", v)
	}
	for path := range m {
		if strings.Contains(path, "usd") || strings.Contains(path, "failed") || strings.Contains(path, "runs") {
			t.Errorf("%s is not a gated metric", path)
		}
	}
}

func TestBlock_AIComparisonTable(t *testing.T) {
	m, _ := Flatten([]byte(reportAI))
	info, _, err := ParseAI([]byte(reportAI))
	if err != nil || info == nil {
		t.Fatalf("ParseAI = %v, %v", info, err)
	}
	got := Block([]Release{{Version: "9.9.9", Metrics: m, AI: info}})
	for _, want := range []string{
		"AI re-ranking vs rules (GPT Luna, recorded 2026-12-24)",
		"| Persona | Rules P@10 | AI P@10 | Difference | Rules NDCG@10 | AI NDCG@10 | Difference |",
		"| p1 | 70.0% | 90.0% | +20.0 | 80.0% | 75.0% | −5.0 |",
		"Cost per ranking request, failed calls included: US$0.0017 (real-size prompts).",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("README block lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "earlier rules") || strings.Contains(got, "No AI comparison") {
		t.Errorf("a current comparison says it is old or absent:\n%s", got)
	}
	info.RulesPoolCurrent, info.CostSource = false, "test_set"
	got = Block([]Release{{Version: "9.9.9", Metrics: m, AI: info}})
	if !strings.Contains(got, "Recorded against earlier rules.") || !strings.Contains(got, "(test-set prompts)") {
		t.Errorf("a stale pool or a test-set cost is not said:\n%s", got)
	}
}

func TestBlock_NoAIComparisonRecorded(t *testing.T) {
	m, _ := Flatten([]byte(reportA))
	got := Block([]Release{{Version: "9.9.9", Metrics: m}})
	if !strings.Contains(got, "No AI comparison recorded.") || strings.Contains(got, "AI re-ranking vs rules") {
		t.Errorf("an absent comparison is not said plainly:\n%s", got)
	}
}
