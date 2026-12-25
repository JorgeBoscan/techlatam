package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/airun/rankout"
	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/evallive/recording"
)

// Where the cost per ranking comes from: the real-size recording, or the frozen test set's own.
const (
	costRealSize = "realsize"
	costTestSet  = "test_set"
	// The fixture sets the two recordings must say they were made on (their manifests' fixtures).
	fixturesFrozen   = "frozen"
	fixturesRealSize = "realsize"
	settingsFile     = "settings/global.yaml"
)

// AIRanking is the monthly AI re-ranking scored on the same personas, labels and p@10 / NDCG@10 as the rules ranking,
// from a committed recording. Figures only: no job id, title or model text.
type AIRanking struct {
	Model            string               `json:"model"`
	ModelDisplay     string               `json:"model_display"`
	Recorded         string               `json:"recorded"`
	Effort           string               `json:"effort"`
	RunsPerPersona   int                  `json:"runs_per_persona"`
	USDPerRanking    float64              `json:"usd_per_ranking"`
	CostSource       string               `json:"cost_source"`
	RulesPoolCurrent bool                 `json:"rules_pool_current"`
	Personas         map[string]AIPersona `json:"personas"`
}

// AIPersona is one persona's mean over the recorded runs. A failed run scores as the rules order of its pool, because
// that is what a person whose AI run fails keeps seeing; FailedRuns says how many did.
type AIPersona struct {
	P10        float64 `json:"p_at_10"`
	NDCG10     float64 `json:"ndcg_at_10"`
	FailedRuns int     `json:"failed_runs"`
}

// aiDirs are the committed recordings: the frozen set's, and the real-size one the cost comes from (either may be "").
type aiDirs struct{ frozen, realsize string }

// aiModel is what the AI comparison needs of the settings: the model, its effort, its name and its declared price.
// Only these four fields are read, here and not through internal/settings, because that package reaches the network
// (the settings refresh) and `make eval` never does (a test pins this package's imports).
type aiModel struct {
	ID, Display, Effort string
	PricePerM           aiPrice
}

type aiPrice struct {
	Input  float64 `yaml:"input"`
	Output float64 `yaml:"output"`
}

func loadAIModel(data fs.FS) (aiModel, error) {
	raw, err := fs.ReadFile(data, settingsFile)
	if err != nil {
		return aiModel{}, fmt.Errorf("ai comparison: %w", err)
	}

	var doc struct {
		AI struct {
			Model  string `yaml:"model"`
			Effort string `yaml:"rank_reasoning_effort"`
			Models []struct {
				ID        string  `yaml:"id"`
				Display   string  `yaml:"display"`
				PricePerM aiPrice `yaml:"price_per_m"`
			} `yaml:"models"`
		} `yaml:"ai"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return aiModel{}, fmt.Errorf("ai comparison: %s: %w", settingsFile, err)
	}

	for _, m := range doc.AI.Models {
		if m.ID == doc.AI.Model {
			return aiModel{ID: m.ID, Display: m.Display, Effort: doc.AI.Effort, PricePerM: m.PricePerM}, nil
		}
	}

	return aiModel{}, errors.New("ai comparison: ai.model is not in ai.models")
}

// measureAI scores the recording of the settings' model. It returns nil and the reason when there is none to use (no
// folder, another model or effort, an incomplete one): the comparison is then left out, never guessed.
func (rs rankingSet) measureAI(data fs.FS, dirs aiDirs) (*AIRanking, string, error) {
	m, err := loadAIModel(data)
	if err != nil {
		return nil, "", err
	}

	personas := make([]string, len(rs.set.Personas))
	for i, p := range rs.set.Personas {
		personas[i] = p.ID
	}

	rec, err := recording.Load(dirs.frozen, m.ID, m.Effort, personas, 0)
	if reason := recording.AbsentReason(err); reason != "" {
		return nil, reason, nil
	}

	if err == nil {
		err = checkFixtures(rec, dirs.frozen, fixturesFrozen)
	}

	if err != nil {
		return nil, "", err
	}

	out, err := rs.score(m, rec)
	if err != nil {
		return nil, "", err
	}

	out.USDPerRanking, out.CostSource, err = costPerRanking(m, personas, dirs.realsize, rec)
	if err != nil {
		return nil, "", err
	}

	return out, "", nil
}

// score replays every recorded run through the service's own sequence and scores what a person would have seen.
func (rs rankingSet) score(m aiModel, rec recording.Loaded) (*AIRanking, error) {
	out := &AIRanking{
		Model: m.ID, ModelDisplay: m.Display, Recorded: rec.Manifest.Recorded, Effort: m.Effort,
		RunsPerPersona: max(rec.Manifest.Repeats, 1), RulesPoolCurrent: true, Personas: map[string]AIPersona{},
	}

	for _, per := range rs.set.Personas {
		prof, err := per.MatchProfile(rs.v)
		if err != nil {
			return nil, err
		}

		runs := rec.Runs[per.ID]
		now := rankset.PoolIDs(rs.ranker.RulesPool(prof))
		out.RulesPoolCurrent = out.RulesPoolCurrent && slices.Equal(now, runs[0].JobIDs)
		out.Personas[per.ID] = rs.scorePersona(runs, rs.set.RelevantSet(per.ID))
	}

	return out, nil
}

func (rs rankingSet) scorePersona(runs []recording.Run, rel map[string]bool) AIPersona {
	var p AIPersona

	for _, r := range runs {
		ranked, failed := rs.replay(r)
		if failed {
			p.FailedRuns++
		}

		p.P10 += rankset.PrecisionAt(ranked, rel)
		p.NDCG10 += rankset.NDCGAt(ranked, rel)
	}

	n := float64(len(runs))
	p.P10 /= n
	p.NDCG10 /= n

	return p
}

// replay is the order a person would see for one recorded run: the AI's when an attempt gave a valid ranking, else the
// rules order of the pool (the order it was sent in), which is what stays on screen when an AI run fails.
func (rs rankingSet) replay(r recording.Run) (ranked []string, failed bool) {
	ids := make([]uuid.UUID, len(r.JobIDs))
	byUUID := make(map[string]string, len(r.JobIDs))

	for i, id := range r.JobIDs {
		ids[i] = rankset.ItemID(id)
		byUUID[ids[i].String()] = id
	}

	out := recording.Sequence(recording.NewReplay(r.Attempts).Next, rs.v, ids)
	if out.Failed() {
		return r.JobIDs, true
	}

	var stored rankout.Output
	if json.Unmarshal(out.Stored, &stored) != nil {
		return r.JobIDs, true
	}

	for _, it := range stored.Items {
		ranked = append(ranked, byUUID[it.JobID])
	}

	return ranked, false
}

// costPerRanking is the mean cost of one ranking, retries included: from the real-size recording when there is one,
// else from the frozen set's recording. Only a missing folder (or none for this model) falls back; one that exists and
// cannot be loaded, or is not of the real-size set, is an error, as a damaged frozen recording is.
func costPerRanking(m aiModel, personas []string, realsize string, frozen recording.Loaded) (float64, string, error) {
	if realsize == "" {
		return meanCost(m, frozen), costTestSet, nil
	}

	rec, err := recording.Load(realsize, m.ID, m.Effort, personas, 0)
	if recording.AbsentReason(err) == recording.ReasonNone {
		return meanCost(m, frozen), costTestSet, nil
	}

	if err == nil {
		err = checkFixtures(rec, realsize, fixturesRealSize)
	}

	if err != nil {
		return 0, "", fmt.Errorf("ai comparison: real-size recording %s: %w", realsize, err)
	}

	return meanCost(m, rec), costRealSize, nil
}

// checkFixtures refuses a recording made on another fixture set than the one it is committed for.
func checkFixtures(rec recording.Loaded, dir, want string) error {
	if got := rec.Manifest.Fixtures; got != want {
		return fmt.Errorf("ai comparison: recording %s is of fixtures %q, want %q", dir, got, want)
	}

	return nil
}

func meanCost(m aiModel, rec recording.Loaded) float64 {
	total, runs := 0.0, 0

	for _, p := range slices.Sorted(maps.Keys(rec.Runs)) {
		for _, r := range rec.Runs[p] {
			for _, a := range r.Attempts {
				total += m.price(a.Usage)
			}

			runs++
		}
	}

	if runs == 0 {
		return 0
	}

	return total / float64(runs)
}

// price is a call's cost as recorded, or from the model's declared price per million tokens when the provider reported
// tokens but no cost (as the service prices it for the budget).
func (m aiModel) price(u recording.Usage) float64 {
	if u.CostUSD > 0 || (u.InputTokens == 0 && u.OutputTokens == 0) {
		return u.CostUSD
	}

	return (float64(u.InputTokens)*m.PricePerM.Input + float64(u.OutputTokens)*m.PricePerM.Output) / 1e6
}
