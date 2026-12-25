// Package quality reads the committed release eval files (evals/<x.y.z>.json) and renders the README section from
// them. The eval command writes the files and the README block; the gate command reads the same code to compare.
package quality

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var versionFile = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)\.json$`)

// Metrics maps a dotted path (features.salary.accuracy, regions.LATAM.recall, ranking.<persona>.p_at_10,
// ai_ranking.<persona>.p_at_10) to its value. A JSON null and a key that is not there both read as nil, so older
// files without a field still load.
type Metrics map[string]*float64

// Release is one evals/<Version>.json file. AI is nil, and AIAbsent says why when the file does, when it has no AI
// comparison (an older file, or a recording that could not be used).
type Release struct {
	Version  string
	Metrics  Metrics
	AI       *AIInfo
	AIAbsent string
}

// AIInfo is what the README says about the AI comparison besides its gated figures.
type AIInfo struct {
	Model            string  `json:"model"`
	ModelDisplay     string  `json:"model_display"`
	Recorded         string  `json:"recorded"`
	USDPerRanking    float64 `json:"usd_per_ranking"`
	CostSource       string  `json:"cost_source"`
	RulesPoolCurrent bool    `json:"rules_pool_current"`
}

// ParseAI reads the AI comparison's description out of one release file; nil when the file has none.
func ParseAI(raw []byte) (info *AIInfo, absent string, err error) {
	var doc struct {
		AI     *AIInfo `json:"ai_ranking"`
		Absent string  `json:"ai_ranking_absent"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "", fmt.Errorf("decode report: %w", err)
	}
	return doc.AI, doc.Absent, nil
}

// Flatten reads the gated numbers out of one report: counts, top10 lists, speed and notes are ignored.
func Flatten(raw []byte) (Metrics, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode report: %w", err)
	}
	m := Metrics{}
	m.put("country_accuracy", doc["country_accuracy"])
	for _, group := range []string{"features", "requirements"} {
		for name, v := range asMap(doc[group]) {
			f := asMap(v)
			m.put(group+"."+name+".accuracy", f["accuracy"])
			m.put(group+"."+name+".unknown_share", f["unknown_share"])
		}
	}
	for _, r := range asSlice(doc["regions"]) {
		region := asMap(r)
		name, _ := region["name"].(string)
		m.put("regions."+name+".precision", region["precision"])
		m.put("regions."+name+".recall", region["recall"])
	}
	for persona, v := range asMap(doc["ranking"]) {
		p := asMap(v)
		m.put("ranking."+persona+".p_at_10", p["p_at_10"])
		m.put("ranking."+persona+".ndcg_at_10", p["ndcg_at_10"])
	}
	for persona, v := range asMap(asMap(doc["ai_ranking"])["personas"]) {
		p := asMap(v)
		m.put("ai_ranking."+persona+".p_at_10", p["p_at_10"])
		m.put("ai_ranking."+persona+".ndcg_at_10", p["ndcg_at_10"])
	}
	return m, nil
}

func (m Metrics) put(path string, v any) {
	f, ok := v.(float64)
	if !ok {
		m[path] = nil
		return
	}
	m[path] = &f
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// Load reads every evals/<x.y.z>.json in dir, oldest first by semantic version. Other files (tolerances.yaml) are
// not releases and are skipped; a .json file whose name is not a version is an error.
func Load(dir string) ([]Release, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var out []Release
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		if !versionFile.MatchString(e.Name()) {
			return nil, fmt.Errorf("%s: file name is not <major>.<minor>.<patch>.json", e.Name())
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name())) // #nosec G304 -- dir is a flag of this developer tool
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		m, err := Flatten(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		ai, absent, err := ParseAI(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, Release{Version: strings.TrimSuffix(e.Name(), ".json"), Metrics: m, AI: ai, AIAbsent: absent})
	}
	slices.SortFunc(out, func(a, b Release) int { return compareVersions(a.Version, b.Version) })
	return out, nil
}

// compareVersions orders x.y.z strings numerically, so 1.10.0 is after 1.9.0.
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range pa {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x - y
		}
	}
	return 0
}
