package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/evallive/recording"
)

func measureAI(t *testing.T, rs rankingSet, dirs aiDirs) (*AIRanking, string) {
	t.Helper()
	got, reason, err := rs.measureAI(os.DirFS(sampleData), dirs)
	if err != nil {
		t.Fatal(err)
	}
	return got, reason
}

// poolOf is today's rules pool of a persona, and how many of its jobs the labels call relevant.
func poolOf(t *testing.T, rs rankingSet, persona string) (pool []string, relevant int) {
	t.Helper()
	for _, per := range rs.set.Personas {
		if per.ID != persona {
			continue
		}
		prof, err := per.MatchProfile(rs.v)
		if err != nil {
			t.Fatal(err)
		}
		pool = rankset.PoolIDs(rs.ranker.RulesPool(prof))
		rel := rs.set.RelevantSet(persona)
		for _, id := range pool {
			if rel[id] {
				relevant++
			}
		}
	}
	return pool, relevant
}

// idealNDCG is NDCG@10 of a list that holds `hits` relevant jobs first, against `total` relevant jobs in the set.
func idealNDCG(hits, total int) float64 {
	sum := func(n int) float64 {
		s := 0.0
		for i := range min(n, 10) {
			s += 1 / math.Log2(float64(i+2))
		}
		return s
	}
	return sum(hits) / sum(total)
}

func TestAI_ScoresTheRecordedOrder(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1})
	got, reason := measureAI(t, rs, aiDirs{frozen: root})
	if got == nil {
		t.Fatalf("recording not used: %s", reason)
	}
	for _, per := range rs.set.Personas {
		_, hits := poolOf(t, rs, per.ID)
		want := AIPersona{
			P10: float64(min(hits, 10)) / 10, NDCG10: idealNDCG(hits, len(rs.set.Relevant[per.ID])),
		}
		if g := got.Personas[per.ID]; math.Abs(g.P10-want.P10) > 1e-9 || math.Abs(g.NDCG10-want.NDCG10) > 1e-9 ||
			g.FailedRuns != 0 {
			t.Errorf("%s: got %+v, want %+v", per.ID, g, want)
		}
	}
	if got.Model != "openai/gpt-6-luna" || got.ModelDisplay != "GPT Luna" || got.Recorded != "2026-12-01" ||
		got.Effort != "none" || got.RunsPerPersona != 1 || !got.RulesPoolCurrent {
		t.Errorf("header = %+v", got)
	}
}

// A run that fails scores as the rules order of its pool, which is what a person whose AI run failed keeps seeing.
func TestAI_AFailedRunScoresAsTheRulesOrder(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1, failed: map[string]bool{key("engineer_cl", 1): true}})
	got, _ := measureAI(t, rs, aiDirs{frozen: root})
	pool, _ := poolOf(t, rs, "engineer_cl")
	rel := rs.set.RelevantSet("engineer_cl")
	g := got.Personas["engineer_cl"]
	if g.FailedRuns != 1 || math.Abs(g.P10-rankset.PrecisionAt(pool, rel)) > 1e-9 ||
		math.Abs(g.NDCG10-rankset.NDCGAt(pool, rel)) > 1e-9 {
		t.Errorf("failed run scored %+v, want the rules order's %v / %v", g, rankset.PrecisionAt(pool, rel),
			rankset.NDCGAt(pool, rel))
	}
	if g.P10 == 0 {
		t.Error("a failed run scored 0")
	}
}

// The retry rule: an invalid first answer is retried, so the run counts as valid and its cost holds both calls.
func TestAI_AnInvalidFirstAnswerIsRetriedAndPriced(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1, invalidFirst: map[string]bool{key("designer_br", 1): true}})
	got, _ := measureAI(t, rs, aiDirs{frozen: root})
	if f := got.Personas["designer_br"].FailedRuns; f != 0 {
		t.Errorf("a retried run counted as failed: %d", f)
	}
	// 3 runs cost 0.0004; designer_br cost 0.0002 + 0.0004: mean over 4 runs.
	if want := (3*0.0004 + 0.0006) / 4; math.Abs(got.USDPerRanking-want) > 1e-12 {
		t.Errorf("usd_per_ranking = %v, want %v (the retry is part of the cost)", got.USDPerRanking, want)
	}
	if got.CostSource != "test_set" {
		t.Errorf("cost source = %q", got.CostSource)
	}
}

// An attempt with tokens and no reported cost is priced from the model's declared price, never shown as free.
func TestAI_ACostOfZeroIsPricedFromTokens(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1, noCost: map[string]bool{key("sales_mx", 1): true}})
	got, _ := measureAI(t, rs, aiDirs{frozen: root})
	priced := (6500*0.10 + 2100*0.50) / 1e6 // data-sample: GPT Luna, US$0.10 in and US$0.50 out per M tokens
	if want := (3*0.0004 + priced) / 4; math.Abs(got.USDPerRanking-want) > 1e-12 {
		t.Errorf("usd_per_ranking = %v, want %v", got.USDPerRanking, want)
	}
}

func TestAI_TheRealSizeRecordingGivesTheCost(t *testing.T) {
	rs := sampleRankingSet(t)
	frozen, realsize := t.TempDir(), t.TempDir()
	writeFakeRecording(t, rs, frozen, fakeScript{repeats: 1})
	writeFakeRecording(t, rs, realsize, fakeScript{repeats: 1, fixtures: "realsize", noCost: map[string]bool{
		key("engineer_cl", 1):      true,
		key("designer_br", 1):      true,
		key("sales_mx", 1):         true,
		key("data_engineer_co", 1): true,
	}})
	got, _ := measureAI(t, rs, aiDirs{frozen: frozen, realsize: realsize})
	if want := (6500*0.10 + 2100*0.50) / 1e6; got.CostSource != "realsize" || math.Abs(got.USDPerRanking-want) > 1e-12 {
		t.Errorf("cost %v from %q, want %v from the real-size recording", got.USDPerRanking, got.CostSource, want)
	}
}

// A real-size folder that is missing, or holds no folder for the model, leaves the frozen set's cost.
func TestAI_AnAbsentRealSizeRecordingFallsBackToTheTestSet(t *testing.T) {
	rs := sampleRankingSet(t)
	frozen := t.TempDir()
	writeFakeRecording(t, rs, frozen, fakeScript{repeats: 1})
	for name, dir := range map[string]string{
		"missing": filepath.Join(t.TempDir(), "nope"), "empty": t.TempDir(),
	} {
		got, _ := measureAI(t, rs, aiDirs{frozen: frozen, realsize: dir})
		if got.CostSource != "test_set" {
			t.Errorf("%s real-size folder: cost source = %q, want test_set", name, got.CostSource)
		}
	}
}

// A real-size folder that exists but cannot be loaded is an error, never a silent fall back to the test set.
func TestAI_ABrokenRealSizeRecordingIsAnError(t *testing.T) {
	rs := sampleRankingSet(t)
	frozen := t.TempDir()
	writeFakeRecording(t, rs, frozen, fakeScript{repeats: 1})
	sc := fakeScript{repeats: 1, fixtures: "realsize"}
	damage := map[string]func(root string){
		"damaged run": func(root string) {
			path := filepath.Join(root, recording.ModelDir(fakeModel), recording.RunName("engineer_cl", 1)+".json")
			if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"incomplete": func(root string) {
			path := filepath.Join(root, recording.ModelDir(fakeModel), recording.RunName("sales_mx", 1)+".json")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
		"other effort": func(root string) {
			m, err := recording.ReadManifest(root, fakeModel)
			if err != nil {
				t.Fatal(err)
			}
			m.Effort = "high"
			if err := recording.WriteManifest(root, m); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, hurt := range damage {
		realsize := t.TempDir()
		writeFakeRecording(t, rs, realsize, sc)
		hurt(realsize)
		if _, _, err := rs.measureAI(os.DirFS(sampleData), aiDirs{frozen: frozen, realsize: realsize}); err == nil {
			t.Errorf("%s: measureAI succeeded, want an error", name)
		}
	}
}

// The frozen recording must say it is of the frozen set and the real-size one of the real-size set.
func TestAI_ASwappedRecordingIsRefused(t *testing.T) {
	rs := sampleRankingSet(t)
	frozen, realsize, swapped := t.TempDir(), t.TempDir(), t.TempDir()
	writeFakeRecording(t, rs, frozen, fakeScript{repeats: 1})
	writeFakeRecording(t, rs, realsize, fakeScript{repeats: 1, fixtures: "realsize"})
	writeFakeRecording(t, rs, swapped, fakeScript{repeats: 1, fixtures: "other"})

	for name, dirs := range map[string]aiDirs{
		"real-size as frozen": {frozen: realsize},
		"frozen as real-size": {frozen: frozen, realsize: frozen},
		"other as frozen":     {frozen: swapped},
		"other as real-size":  {frozen: frozen, realsize: swapped},
	} {
		if _, _, err := rs.measureAI(os.DirFS(sampleData), dirs); err == nil {
			t.Errorf("%s: measureAI succeeded, want an error", name)
		}
	}
}

func TestAI_RepeatsAreAveraged(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 2, failed: map[string]bool{key("engineer_cl", 2): true}})
	got, _ := measureAI(t, rs, aiDirs{frozen: root})
	pool, hits := poolOf(t, rs, "engineer_cl")
	rel := rs.set.RelevantSet("engineer_cl")
	want := (float64(min(hits, 10))/10 + rankset.PrecisionAt(pool, rel)) / 2
	if g := got.Personas["engineer_cl"]; got.RunsPerPersona != 2 || g.FailedRuns != 1 || math.Abs(g.P10-want) > 1e-9 {
		t.Errorf("engineer_cl = %+v over %d runs, want p@10 %v", g, got.RunsPerPersona, want)
	}
}

// A recording is used only when it is whole and for the settings' model and effort: otherwise the comparison is left
// out, with the reason, and nothing fails.
func TestAI_AnUnusableRecordingIsAbsentWithItsReason(t *testing.T) {
	rs := sampleRankingSet(t)
	good := func() string {
		root := t.TempDir()
		writeFakeRecording(t, rs, root, fakeScript{repeats: 2})
		return root
	}
	rewrite := func(root string, edit func(*recording.Manifest)) {
		m, err := recording.ReadManifest(root, fakeModel)
		if err != nil {
			t.Fatal(err)
		}
		edit(&m)
		raw, _ := json.Marshal(m)
		if err = os.WriteFile(
			filepath.Join(root, recording.ModelDir(fakeModel), "manifest.json"),
			raw,
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}
	incomplete := good()
	if err := os.Remove(filepath.Join(incomplete, "openai__gpt-6-luna", "designer_br#2.json")); err != nil {
		t.Fatal(err)
	}
	otherModel, otherEffort := good(), good()
	rewrite(otherModel, func(m *recording.Manifest) { m.Model = "openai/other" })
	rewrite(otherEffort, func(m *recording.Manifest) { m.Effort = "high" })
	for _, c := range []struct{ reason, root string }{
		{"no recording", t.TempDir()}, {"no recording", ""}, {"incomplete", incomplete},
		{"other model", otherModel}, {"other effort", otherEffort},
	} {
		got, reason := measureAI(t, rs, aiDirs{frozen: c.root})
		if got != nil || reason != c.reason {
			t.Errorf("%s: got %v and reason %q", c.reason, got, reason)
		}
	}
}

// The recording's pool is frozen: a rules change shows as rules_pool_current false, never as a different score.
func TestAI_ARecordedPoolThatDiffersFromTodaysIsFlagged(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1})
	run, err := recording.ReadRun(root, fakeModel, "sales_mx")
	if err != nil {
		t.Fatal(err)
	}
	run.JobIDs[0], run.JobIDs[1] = run.JobIDs[1], run.JobIDs[0]
	if err = recording.WriteRun(root, fakeModel, "sales_mx", run); err != nil {
		t.Fatal(err)
	}
	got, _ := measureAI(t, rs, aiDirs{frozen: root})
	if got.RulesPoolCurrent {
		t.Error("rules_pool_current is true for a pool that is not today's")
	}
}

// With no recording, `make eval` still exits 0 and the release file says why there is no comparison.
func TestAI_ReleaseFileCarriesTheFiguresOrTheReason(t *testing.T) {
	rs := sampleRankingSet(t)
	root := t.TempDir()
	writeFakeRecording(t, rs, root, fakeScript{repeats: 1})
	rel := func(dir string) (map[string]json.RawMessage, []byte) {
		out := filepath.Join(t.TempDir(), "full.json")
		release := filepath.Join(t.TempDir(), "9.9.9.json")
		args := []string{"-data", sampleData, "-out", out, "-release", release}
		if dir != "" {
			args = append(args, "-ai-recordings", dir)
		}
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
		}
		raw, _ := os.ReadFile(release) //nolint:gosec // this test's own temporary file
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		return doc, raw
	}
	none, _ := rel("")
	if string(none["ai_ranking"]) != "null" || string(none["ai_ranking_absent"]) != `"no recording"` {
		t.Errorf("without a recording: ai_ranking %s, absent %s", none["ai_ranking"], none["ai_ranking_absent"])
	}
	with, first := rel(root)
	if string(with["ai_ranking"]) == "null" || with["ai_ranking_absent"] != nil {
		t.Errorf("with a recording: ai_ranking %s, absent %s", with["ai_ranking"], with["ai_ranking_absent"])
	}
	if _, again := rel(root); !bytes.Equal(first, again) {
		t.Error("two runs wrote different release files")
	}
}

// The committed fake recording is whole and scores: it exercises the invalid-first, failed and priced paths.
func TestFakeRecording_IsUsable(t *testing.T) {
	rs := sampleRankingSet(t)
	got, reason := measureAI(t, rs, aiDirs{frozen: fakeRecordingDir})
	if got == nil {
		t.Fatalf("the committed fake recording is not usable: %s", reason)
	}
	if got.RunsPerPersona != 2 || got.Personas["designer_br"].FailedRuns != 1 ||
		got.Personas["engineer_cl"].FailedRuns != 0 {
		t.Errorf("fake recording = %+v", got)
	}
}
