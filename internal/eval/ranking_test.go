package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPrecisionAt(t *testing.T) {
	rel := map[string]bool{"a": true, "b": true}
	if got := precisionAt([]string{"a", "b", "x"}, rel); !near(got, 2.0/3) {
		t.Errorf("P@10 of a 3-job list with 2 hits = %v, want 2/3 (denominator min(10, jobs))", got)
	}
	ten := []string{"a", "x", "x", "x", "x", "x", "x", "x", "x", "x", "b"}
	if got := precisionAt(ten, rel); !near(got, 0.1) {
		t.Errorf("P@10 = %v, want 0.1 (the hit at rank 11 does not count)", got)
	}
}

func TestNDCGAt(t *testing.T) {
	rel := map[string]bool{"a": true, "b": true}
	if got := ndcgAt([]string{"a", "b", "x"}, rel); !near(got, 1) {
		t.Errorf("a perfect ranking gives NDCG %v, want 1", got)
	}
	one := map[string]bool{"a": true}
	if got, want := ndcgAt([]string{"x", "a", "y"}, one), 1/math.Log2(3); !near(got, want) {
		t.Errorf("one relevant job at rank 2 gives NDCG %v, want 1/log2(3) = %v", got, want)
	}
	if got := ndcgAt([]string{"x", "y"}, one); got != 0 {
		t.Errorf("no relevant job in the list gives NDCG %v, want 0", got)
	}
}

// The frozen set is never edited: a changed byte changes a sum. The sums are those the set was handed over with.
func TestRankingFixturesAreFrozen(t *testing.T) {
	want := map[string]string{
		"jobs.yaml":     "1c8ea3efc0fb4bf8ed263b8e48242450c1ebdeafbbf698e8866e75d7aae69bc6",
		"labels.yaml":   "1395227dc18caf206e92f9242c789ce4cb18418ca62a4087b108d1cfdf0dd80d",
		"personas.yaml": "e0652c5161f86161fcbc5e53193754724980d22ed77f330ac99a62d04f5af505",
		"README.md":     "db60f3c2683527531d919a6ae604cd72b37e2b31a1c1f5b192b2df8a1fa2f68e",
	}
	for name, sum := range want {
		raw, err := rankingFiles.ReadFile(rankingDir + name)
		if err != nil {
			t.Fatal(err)
		}
		if got := sha256.Sum256(raw); hex.EncodeToString(got[:]) != sum {
			t.Errorf("%s changed: the frozen ranking set must stay byte-identical", name)
		}
	}
}

func measured(t *testing.T) map[string]PersonaRanking {
	t.Helper()
	p, g := load(t, sampleData)
	out, err := measureRanking(os.DirFS(sampleData), p, g)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRanking_EveryPersonaIsReported(t *testing.T) {
	got := measured(t)
	for _, id := range []string{"engineer_cl", "designer_br", "sales_mx", "data_engineer_co"} {
		r, ok := got[id]
		if !ok {
			t.Fatalf("no ranking for %s", id)
		}
		if len(r.Top10) != 10 || r.Relevant < 8 || r.P10 < 0 || r.P10 > 1 || r.NDCG10 < 0 || r.NDCG10 > 1 {
			t.Errorf("%s: odd ranking %+v", id, r)
		}
	}
}

// NFR-004: two runs give the same bytes.
func TestRanking_SameInputSameJSON(t *testing.T) {
	first, _ := json.Marshal(measured(t))
	for range 3 {
		if again, _ := json.Marshal(measured(t)); string(again) != string(first) {
			t.Fatal("two runs gave different rankings")
		}
	}
}

func TestRanking_LabelForUnknownJobIsRefused(t *testing.T) {
	set, err := loadRankingSet()
	if err != nil {
		t.Fatal(err)
	}
	set.relevant["engineer_cl"] = append([]string{"j999"}, set.relevant["engineer_cl"]...)
	if set.check() == nil {
		t.Error("a label for a job that does not exist was accepted")
	}
}

// A persona the real profile.v1 validator refuses stops the run; nothing is fixed silently.
func TestRanking_PersonaOutsideSchemaIsRefused(t *testing.T) {
	set, err := loadRankingSet()
	if err != nil {
		t.Fatal(err)
	}
	if len(set.personas) != 4 || len(set.jobs) < 80 {
		t.Fatalf("%d personas, %d jobs", len(set.personas), len(set.jobs))
	}
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range set.personas {
		if _, err := p.matchProfile(v); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
	bad := set.personas[0]
	bad.Profile = map[string]any{"schema": "profile.v1", "email": "x@example.com"}
	if _, err := bad.matchProfile(v); err == nil {
		t.Error("an invalid profile was accepted")
	}
}

// Two jobs with the same score rank by id, ascending, whatever order they were supplied in.
func TestRanking_TieBreaksByIDAscending(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := match.Load(os.DirFS(sampleData), v)
	if err != nil {
		t.Fatal(err)
	}
	prof := match.Profile{RoleFamilies: []string{"engineering"}, TargetTitles: []string{"Backend Engineer"}}
	same := match.Job{Title: "Backend Engineer"}
	got := rankedIDs(rankJobs(cfg, prof, []match.Job{same, same, same}, []string{"j3", "j2", "j1"}))
	if want := []string{"j1", "j2", "j3"}; !slices.Equal(got, want) {
		t.Errorf("tied jobs ranked %v, want %v", got, want)
	}
}

func TestRanking_JobWithExpectIsRefused(t *testing.T) {
	if err := refuseExpect([]byte("- id: j1\n  title: x\n  expect: {work_mode: remote}\n")); err == nil {
		t.Error("a ranking job with an expect field was accepted")
	}
	if err := refuseExpect([]byte("- id: j1\n  title: x\n")); err != nil {
		t.Errorf("a ranking job without expect was refused: %v", err)
	}
}
