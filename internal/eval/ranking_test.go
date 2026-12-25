package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// The frozen set is never edited: a changed byte changes a sum. The sums are those the set was handed over with.
func TestRankingFixturesAreFrozen(t *testing.T) {
	want := map[string]string{
		"jobs.yaml":     "1c8ea3efc0fb4bf8ed263b8e48242450c1ebdeafbbf698e8866e75d7aae69bc6",
		"labels.yaml":   "1395227dc18caf206e92f9242c789ce4cb18418ca62a4087b108d1cfdf0dd80d",
		"personas.yaml": "e0652c5161f86161fcbc5e53193754724980d22ed77f330ac99a62d04f5af505",
		"README.md":     "db60f3c2683527531d919a6ae604cd72b37e2b31a1c1f5b192b2df8a1fa2f68e",
	}
	for name, sum := range want {
		raw, err := rankingFiles.ReadFile(rankingDir + "/" + name)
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
	rs, err := loadRankingSet(os.DirFS(sampleData), p, g)
	if err != nil {
		t.Fatal(err)
	}
	out, err := rs.measureRanking()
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
