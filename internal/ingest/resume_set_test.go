package ingest_test

// A new settings set ends the same-day resume skip (v1-13): a source that finished before the active set was loaded is
// read again, so a rule change reaches stored jobs the same day. A source that finished after it stays skipped.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	resumeInsensitive = "golang: Go\n"
	resumeSensitive   = "Go: {skill: Go, case_sensitive: true}\ngolang: Go\n"
)

// resumeParsing is the parsing for a skills vocabulary with one alias file; the case-sensitive form of the alias is
// the rule change under test.
func resumeParsing(t *testing.T, aliases string) ingest.Parsing {
	t.Helper()
	dir := parsingData(t, nil)
	files := map[string]string{"taxonomy/skills.yaml": "- Go\n- Kubernetes\n", "taxonomy/skill_aliases.yaml": aliases}
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return parsingFrom(t, dir, geo.Evaluator{})
}

func resumeSkills(t *testing.T, features []byte) []string {
	t.Helper()
	var f struct {
		Skills struct{ Required, NiceToHave []struct{ Value string } } `json:"skills"`
	}
	if err := json.Unmarshal(features, &f); err != nil {
		t.Fatalf("decode features: %v", err)
	}
	out := make([]string, 0, len(f.Skills.Required)+len(f.Skills.NiceToHave))
	for _, s := range append(f.Skills.Required, f.Skills.NiceToHave...) {
		out = append(out, s.Value)
	}
	return out
}

// runLoaded is a daily run (as parsingEnv.run) with a settings set that became active at loadedAt; the zero time is a
// set not read from the store. The set has no id, so Upsert reads nothing from it: only the resume check does.
func (e *parsingEnv) runLoaded(parsing ingest.Parsing, loadedAt time.Time) (ingest.RunResult, error) {
	e.t.Helper()
	set := *e.set
	set.LoadedAt = loadedAt
	curated, err := ingest.CompaniesFrom(e.ctx, store.New(e.pool), e.set, e.lim)
	if err != nil {
		e.t.Fatalf("CompaniesFrom: %v", err)
	}
	tasks, err := ingest.BuildTasks(curated, e.lim)
	if err != nil {
		e.t.Fatalf("BuildTasks: %v", err)
	}
	deps := runDeps(e.t, e.lim, e.pool, e.clock.Now)
	deps.Parser, deps.Gazetteer, deps.Evaluator = parsing.Parser, parsing.Gazetteer, parsing.Evaluator
	deps.Vocabulary = parsing.Vocabulary
	deps.Settings = &set
	return ingest.RunIngestion(e.ctx, tasks, deps)
}

// resumeWorld runs the first run (09:00) under the case-insensitive alias with a set loaded at 08:00, then moves the
// clock to 10:00 on the same UTC day. It returns the environment, the job's url and its stored row.
func resumeWorld(t *testing.T) (*parsingEnv, string, parsingRow) {
	t.Helper()
	e := newParsingEnv(t)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Engineer", "<p>You will go deep on distributed systems.</p>", nil)))
	url := ghURL(1)
	if _, err := e.runLoaded(resumeParsing(t, resumeInsensitive), e.clock.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first := e.row(url)
	if !slices.Contains(resumeSkills(t, first.Features), "Go") {
		t.Fatalf("control: skills = %v, want Go from the case-insensitive alias", resumeSkills(t, first.Features))
	}
	e.clock.Advance(time.Hour)
	return e, url, first
}

// FR-001: the source finished at 09:00; a set loaded at 09:30 is newer, so the same-day run reads the job again.
func TestResume_NewSetSameDayRereadsAndReparses(t *testing.T) {
	e, url, first := resumeWorld(t)
	res, err := e.runLoaded(resumeParsing(t, resumeSensitive), e.clock.Now().Add(-30*time.Minute))
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(res.Sources) == 0 {
		t.Fatal("the source was skipped; a set loaded after it finished must make the run read it again")
	}
	second := e.row(url)
	if slices.Contains(resumeSkills(t, second.Features), "Go") {
		t.Errorf("skills = %v after the case-sensitive alias, still Go", resumeSkills(t, second.Features))
	}
	if second.Version == first.Version {
		t.Errorf("rules version unchanged: %s", second.Version.String)
	}
}

// FR-002 and the zero value: a set loaded before the source finished, and a set not read from the store, keep today's
// same-day skip.
func TestResume_SourceFinishedAfterTheSetOrNoSetStaysSkipped(t *testing.T) {
	cases := []struct {
		name     string
		loadedAt func(now time.Time) time.Time
	}{
		{"same set, loaded before the run finished", func(now time.Time) time.Time { return now.Add(-2 * time.Hour) }},
		{"zero loaded time (no settings from the store)", func(time.Time) time.Time { return time.Time{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, url, first := resumeWorld(t)
			res, err := e.runLoaded(resumeParsing(t, resumeSensitive), tc.loadedAt(e.clock.Now()))
			if err != nil || len(res.Sources) != 0 {
				t.Fatalf("second run: %d source(s), err %v, want none", len(res.Sources), err)
			}
			if second := e.row(url); second.Version != first.Version {
				t.Errorf(
					"rules version %v -> %v: a skipped source must leave the job alone",
					first.Version,
					second.Version,
				)
			}
		})
	}
}

// A set loaded at the very moment the source finished is not "after" it: the run reads the source again.
func TestResume_SetLoadedAtTheFinishMomentRereads(t *testing.T) {
	e, _, _ := resumeWorld(t)
	finished := e.clock.Now().Add(-time.Hour)
	res, err := e.runLoaded(resumeParsing(t, resumeInsensitive), finished)
	if err != nil || len(res.Sources) == 0 {
		t.Fatalf("second run: %d source(s), err %v, want the source read again", len(res.Sources), err)
	}
}
