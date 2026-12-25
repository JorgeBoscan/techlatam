package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/airun/rankout"
	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/evallive/recording"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const (
	fakeModel  = "openai/gpt-6-luna"
	fakeEffort = "none"
	// fakeRecordingDir is the committed fake recording: test data made by hand from the frozen set, never read by
	// `make eval`. Regenerate it with REGENERATE_AIRECORDED=1 go test -run TestFakeRecording ./internal/eval.
	fakeRecordingDir = "testdata/airecorded"
)

// fakeScript says what each persona's runs of a fake recording hold.
type fakeScript struct {
	repeats int
	// invalidFirst lists "persona#repeat" runs whose first attempt is not a valid ranking (the retry is).
	invalidFirst map[string]bool
	// failed lists "persona#repeat" runs that end in a provider error.
	failed map[string]bool
	// noCost lists runs whose attempt reports tokens and no cost.
	noCost map[string]bool
	// fixtures is the manifest's fixture set; empty means "frozen".
	fixtures string
}

func key(persona string, n int) string { return fmt.Sprintf("%s#%d", persona, n) }

// writeFakeRecording writes a v2 recording of the model "openai/gpt-6-luna" for today's rules pool of every persona,
// answered by a ranker that puts every relevant job of the pool first, in pool order, and the rest after, in pool
// order. Nothing is called: the answers are made here.
func writeFakeRecording(t *testing.T, rs rankingSet, root string, sc fakeScript) {
	t.Helper()
	m := recording.Manifest{
		Model: fakeModel, Recorded: "2026-12-01", Effort: fakeEffort, Repeats: sc.repeats,
		Pool: recording.PoolRules, Fixtures: cmp.Or(sc.fixtures, "frozen"),
	}
	if err := recording.WriteManifest(root, m); err != nil {
		t.Fatal(err)
	}
	for _, per := range rs.set.Personas {
		prof, err := per.MatchProfile(rs.v)
		if err != nil {
			t.Fatal(err)
		}
		pool := rankset.PoolIDs(rs.ranker.RulesPool(prof))
		for n := 1; n <= sc.repeats; n++ {
			run := recording.Run{JobIDs: pool, Attempts: fakeAttempts(rs, per.ID, pool, sc, n)}
			if err := recording.WriteRun(root, fakeModel, recording.RunName(per.ID, n), run); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func fakeAttempts(rs rankingSet, persona string, pool []string, sc fakeScript, n int) []recording.Attempt {
	k := key(persona, n)
	good := recording.Attempt{
		JSON:  relevantFirst(pool, rs.set.RelevantSet(persona)),
		Usage: recording.Usage{InputTokens: 6500, OutputTokens: 2100, CostUSD: 0.0004}, LatencyMS: 900,
	}
	if sc.noCost[k] {
		good.Usage.CostUSD = 0
	}
	invalid := recording.Attempt{
		JSON:  json.RawMessage(`{"items":[]}`),
		Usage: recording.Usage{InputTokens: 6500, OutputTokens: 10, CostUSD: 0.0002}, LatencyMS: 400,
		Error: recording.ErrInvalidOutput,
	}
	switch {
	case sc.failed[k]:
		return []recording.Attempt{
			{Usage: recording.Usage{CostUSD: 0.0001}, LatencyMS: 45000, Error: "openrouter: the call timed out"},
		}
	case sc.invalidFirst[k]:
		return []recording.Attempt{invalid, good}
	}
	return []recording.Attempt{good}
}

// relevantFirst is the ai_ranking.v1 answer listing the relevant jobs of the pool first, then the others.
func relevantFirst(pool []string, rel map[string]bool) json.RawMessage {
	var items []rankout.Item
	for _, want := range []bool{true, false} {
		for _, id := range pool {
			if rel[id] == want {
				items = append(items, rankout.Item{JobID: rankset.ItemID(id).String(), Reason: "r", Confidence: 0.8})
			}
		}
	}
	raw, _ := json.Marshal(rankout.Output{Items: items})
	return raw
}

func sampleRankingSet(t *testing.T) rankingSet {
	t.Helper()
	var p *parse.Parser
	var g *geo.Gazetteer
	p, g = load(t, sampleData)
	rs, err := loadRankingSet(os.DirFS(sampleData), p, g)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// The committed fake recording is test data. REGENERATE_AIRECORDED=1 rewrites it from today's rules pool.
func TestFakeRecording_Regenerate(t *testing.T) {
	if os.Getenv("REGENERATE_AIRECORDED") == "" {
		t.Skip("set REGENERATE_AIRECORDED=1 to rewrite testdata/airecorded")
	}
	root := filepath.Join(fakeRecordingDir)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	writeFakeRecording(t, sampleRankingSet(t), root, committedScript())
}

// committedScript: two repeats; one run whose first answer is invalid, one that fails, one priced from tokens.
func committedScript() fakeScript {
	return fakeScript{
		repeats:      2,
		invalidFirst: map[string]bool{key("engineer_cl", 1): true},
		failed:       map[string]bool{key("designer_br", 2): true},
		noCost:       map[string]bool{key("sales_mx", 1): true},
	}
}
