package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/evallive/recording"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const lunaModel = "openai/gpt-6-luna"

type erroring struct{ calls *int }

// sentJobs is the part of the user message the pool tests read: the jobs, in the order sent.
type sentJobs struct {
	Jobs []struct {
		JobID       string `json:"job_id"`
		Eligibility string `json:"eligibility"`
	} `json:"jobs"`
}

// expectedPools is F12's candidate list per persona, computed straight from the rules.
func expectedPools(t *testing.T, fixtures string) map[string][]rankset.PoolJob {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	set, err := rankset.Load(os.DirFS(fixtures))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := match.Load(os.DirFS(dataDir), v)
	if err != nil {
		t.Fatal(err)
	}
	p, err := parse.Load(os.DirFS(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	g, err := geo.Load(os.DirFS(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	ranker := rankset.NewRanker(set, cfg, p, g)
	out := map[string][]rankset.PoolJob{}
	for _, per := range set.Personas {
		prof, err := per.MatchProfile(v)
		if err != nil {
			t.Fatal(err)
		}
		out[per.ID] = ranker.RulesPool(prof)
	}
	return out
}

// -pool rules sends each persona F12's own list: the rules' best 30 regular matches in rules order, each with its real
// eligibility, behind the system prompt in the person's language (not the English one).
func TestRulesPool_FirstRequestsFollowF12(t *testing.T) {
	for _, fixtures := range []string{fixturesDir, realsizeDir} {
		o, err := options(dataDir, fixtures, lunaModel, recording.PoolRules)
		if err != nil {
			t.Fatal(err)
		}
		log := &requestLog{fx: o.Fixtures}
		o.NewLLM, o.Budget = log.factory, 1
		if _, err = Run(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		want := expectedPools(t, fixtures)
		for i, fx := range o.Fixtures {
			var sent sentJobs
			if err = json.Unmarshal([]byte(log.reqs[i].User), &sent); err != nil {
				t.Fatal(err)
			}
			pool := want[fx.ID]
			if len(sent.Jobs) != len(pool) || len(pool) == 0 || len(pool) > rankset.PoolSize {
				t.Fatalf("%s: %d jobs sent, rules pool holds %d", fx.ID, len(sent.Jobs), len(pool))
			}
			for k, j := range sent.Jobs {
				if j.JobID != pool[k].UUID.String() || j.Eligibility != pool[k].Eligibility {
					t.Fatalf(
						"%s: job %d is %s/%s, want %s/%s",
						fx.ID,
						k,
						j.JobID,
						j.Eligibility,
						pool[k].UUID,
						pool[k].Eligibility,
					)
				}
			}
			if req := log.reqs[i]; req.System != rank.SystemPromptFor(fx.Language) {
				t.Errorf("%s: system prompt is not the %q one", fx.ID, fx.Language)
			}
		}
	}
}

// withoutCountry is the frozen set with no country on any persona, so jobs whose eligibility is not "eligible" stay in
// the rules pool (a person with a country is never shown a job closed to it).
func withoutCountry(t *testing.T) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, name := range []string{"personas.yaml", "jobs.yaml", "labels.yaml"} {
		raw, err := os.ReadFile(filepath.Join(fixturesDir, name)) //nolint:gosec // a committed test file
		if err != nil {
			t.Fatal(err)
		}
		if name == "personas.yaml" {
			raw = regexp.MustCompile(`(?m)^\s+location:.*\n`).ReplaceAll(raw, nil)
		}
		fsys[name] = &fstest.MapFile{Data: raw}
	}
	return fsys
}

// The pool item carries the eligibility the pipeline decided, whatever it is (the labelled pool says "eligible").
func TestRulesPool_ItemsCarryTheRealEligibility(t *testing.T) {
	fsys := withoutCountry(t)
	parser, err := parse.Load(os.DirFS(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	fx, err := loadFixtures(fsys, parser)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := schema.New()
	if err = choosePool(recording.PoolRules, fx, fsys, os.DirFS(dataDir), parser, v); err != nil {
		t.Fatal(err)
	}
	other, total := 0, 0
	for _, f := range fx {
		for _, it := range f.Items {
			total++
			if it.Eligibility != "eligible" {
				other++
			}
		}
	}
	if total == 0 || other == 0 {
		t.Errorf("%d of %d pool items are not eligible: the pool says \"eligible\" for every job", other, total)
	}
}

func TestRulesPool_TheLocalizedPromptDiffersFromTheEnglishOne(t *testing.T) {
	if rank.SystemPromptFor("pt") == rank.SystemPrompt() || rank.SystemPromptFor("es") == rank.SystemPrompt() {
		t.Fatal("the test needs a language whose prompt is not the English one")
	}
	o, err := options(dataDir, fixturesDir, lunaModel, recording.PoolRules)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(o.Fixtures, func(f fixture) bool { return f.Language != "en" }) {
		t.Error("no frozen persona writes in another language than English")
	}
}

// The AI ranks what the service sends: pool size is the service's TopMatches, never a copied number.
func TestRulesPool_SizeIsTheServicesTopMatches(t *testing.T) {
	if rankset.PoolSize != rank.TopMatches {
		t.Errorf("pool size %d, the service ranks %d", rankset.PoolSize, rank.TopMatches)
	}
}

func TestOptions_ARefusedPoolName(t *testing.T) {
	if _, err := options(dataDir, fixturesDir, lunaModel, "hashed"); err == nil {
		t.Error("an unknown -pool was accepted")
	}
}

// What a recording holds: the ids sent, in order, and the model's answers. Never the request, a key or a header. The
// provider here is a test server that checks the key and the headers it receives, so they really are in play.
func TestRecord_HoldsNoRequestKeyOrHeader(t *testing.T) {
	const (
		key    = "TEST-SENTINEL-NOT-A-KEY"
		header = "X-SENTINEL-HEADER"
	)
	var (
		mu    sync.Mutex
		saw   int
		heads http.Header
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		saw++
		heads = r.Header.Clone()
		mu.Unlock()
		w.Header().Set(header, "SENTINEL-RESPONSE-HEADER")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"items\":[]}"}}],"usage":{"cost":0.0001}}`))
	}))
	defer srv.Close()
	prev := providerBaseURL
	providerBaseURL = srv.URL
	t.Cleanup(func() { providerBaseURL = prev })

	record := t.TempDir()
	args := []string{
		"-data", dataDir, "-fixtures", fixturesDir, "-models", lunaModel, "-budget", "1", "-pool", "rules",
		"-effort", "none", "-repeats", "2", "-out", t.TempDir(), "-record", record,
	}
	env := func(k string) string { return map[string]string{"AI_PROVIDER_API_KEY": key}[k] }
	if err := run(context.Background(), args, &bytes.Buffer{}, env); err != nil {
		t.Fatal(err)
	}
	if saw == 0 || !strings.Contains(strings.Join(heads.Values("Authorization"), ""), key) {
		t.Fatalf(
			"the provider saw %d calls and Authorization %q: the key is not in play",
			saw,
			heads.Values("Authorization"),
		)
	}

	needles := make([]string, 0, 16)
	needles = append(needles,
		key,
		"Bearer",
		"Authorization",
		"Content-Type",
		header,
		"SENTINEL-RESPONSE-HEADER",
		"api_key",
		"http://",
		"127.0.0.1",
		"You rank job postings",
		"Everything inside",
		"Empresa ",
		"\"profile\"",
		"\"summary\"",
	)
	fx := loadAll(t)
	needles = append(needles, fx[0].Items[0].Title, fx[0].Doc.TargetTitles[0])
	files := 0
	err := filepath.WalkDir(record, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		raw, err := os.ReadFile(path) //nolint:gosec // this test's own temporary folder
		for _, n := range needles {
			if strings.Contains(string(raw), n) {
				t.Errorf("%s holds %q", path, n)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := 1 + 4*2; files != want { // the manifest and 4 personas x 2 repeats
		t.Errorf("%d files recorded, want %d", files, want)
	}
}

// The manifest and every run file describe the run: model, date, effort, repeats, pool, and the ids sent in order.
func TestRecord_WritesTheManifestAndTheIDsSent(t *testing.T) {
	record := t.TempDir()
	o, err := options(dataDir, fixturesDir, lunaModel, recording.PoolRules)
	if err != nil {
		t.Fatal(err)
	}
	log := &requestLog{fx: o.Fixtures}
	o.NewLLM, o.Budget, o.RecordDir, o.Effort, o.Repeats = log.factory, 1, record, "none", 2
	if _, err = Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	m, err := recording.ReadManifest(record, lunaModel)
	if err != nil {
		t.Fatal(err)
	}
	want := recording.Manifest{
		Model: lunaModel, Recorded: o.Now().UTC().Format("2006-01-02"), Effort: "none", Repeats: 2,
		Pool: "rules", Fixtures: "frozen",
	}
	if m != want {
		t.Errorf("manifest = %+v, want %+v", m, want)
	}
	pools := expectedPools(t, fixturesDir)
	for id, pool := range pools {
		for n := 1; n <= 2; n++ {
			run, err := recording.ReadRun(record, lunaModel, recording.RunName(id, n))
			if err != nil || !slices.Equal(run.JobIDs, rankset.PoolIDs(pool)) || len(run.Attempts) != 1 {
				t.Errorf("%s run %d: %v, %v", id, n, err, run.JobIDs)
			}
		}
	}
}

// A provider error or timeout ends a ranking as failed with no second call, as the service does; only an answer that
// is not a valid ranking is retried.
func TestRun_AProviderErrorIsNotRetried(t *testing.T) {
	var calls int
	o := testOptions(t, nil, 1, "m/one")
	o.NewLLM = func(string, string) airun.LLM { return erroring{&calls} }
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if m := rep.Models[0]; calls != 4 || m.Failures != 4 || m.Retries != 0 {
		t.Errorf("%d calls, %+v: a provider error was retried or not counted", calls, m)
	}
}

func (e erroring) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	*e.calls++
	return airun.CompletionResult{}, errors.New("openrouter: the call timed out")
}

// Every committed recording replays with the pool, repeats and fixtures its manifest declares, and so does the fake v2
// recording kept for tests (the real ones are WP02's).
func TestReplay_CommittedRecordingsFollowTheirManifests(t *testing.T) {
	roots, _ := filepath.Glob("testdata/recorded*")
	roots = append(roots, "../eval/testdata/airecorded")
	for _, root := range roots {
		dirs, _ := filepath.Glob(filepath.Join(root, "*"))
		for _, d := range dirs {
			if st, err := os.Stat(d); err != nil || !st.IsDir() {
				continue
			}
			model := strings.ReplaceAll(filepath.Base(d), "__", "/")
			m, err := recording.ReadManifest(root, model)
			if err != nil {
				t.Fatalf("%s: %v", d, err)
			}
			fixtures := fixturesDir
			if m.Fixtures != "frozen" {
				fixtures = filepath.Join("testdata", m.Fixtures)
			}
			o, err := options(dataDir, fixtures, model, m.Pool)
			if err != nil {
				t.Fatal(err)
			}
			o.NewLLM, o.Budget, o.Repeats, o.Effort = ReplayFactory(root), 1e9, m.Repeats, m.Effort
			rep, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			if r := rep.Models[0]; r.Runs != len(o.Fixtures)*max(m.Repeats, 1) || r.Failures == r.Runs {
				t.Errorf("%s: %+v", d, r)
			}
		}
	}
}
