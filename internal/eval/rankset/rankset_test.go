package rankset

import (
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	sampleData  = "../../../data-sample"
	frozenSet   = "../testdata/ranking"
	backendProf = "Backend Engineer"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func config(t *testing.T) (*match.Config, *schema.Validator) {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := match.Load(os.DirFS(sampleData), v)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, v
}

// ranker builds a Ranker over n jobs whose features need no pipeline: title decides the score, discarded jobs are
// filtered.
func ranker(t *testing.T, titles []string, discarded map[int]bool) *Ranker {
	t.Helper()
	cfg, _ := config(t)
	r := &Ranker{cfg: cfg}
	for i, title := range titles {
		r.jobs = append(r.jobs, Job{ID: "j" + strconv.Itoa(i+1), Title: title})
		r.pool = append(r.pool, match.Job{Title: title, Discarded: discarded[i]})
		r.elig = append(r.elig, "eligible")
	}
	return r
}

func backend() match.Profile {
	return match.Profile{RoleFamilies: []string{"engineering"}, TargetTitles: []string{backendProf}}
}

func TestPrecisionAt(t *testing.T) {
	rel := map[string]bool{"a": true, "b": true}
	if got := PrecisionAt([]string{"a", "b", "x"}, rel); !near(got, 2.0/3) {
		t.Errorf("P@10 of a 3-job list with 2 hits = %v, want 2/3 (denominator min(10, jobs))", got)
	}
	ten := []string{"a", "x", "x", "x", "x", "x", "x", "x", "x", "x", "b"}
	if got := PrecisionAt(ten, rel); !near(got, 0.1) {
		t.Errorf("P@10 = %v, want 0.1 (the hit at rank 11 does not count)", got)
	}
}

func TestNDCGAt(t *testing.T) {
	rel := map[string]bool{"a": true, "b": true}
	if got := NDCGAt([]string{"a", "b", "x"}, rel); !near(got, 1) {
		t.Errorf("a perfect ranking gives NDCG %v, want 1", got)
	}
	one := map[string]bool{"a": true}
	if got, want := NDCGAt([]string{"x", "a", "y"}, one), 1/math.Log2(3); !near(got, want) {
		t.Errorf("one relevant job at rank 2 gives NDCG %v, want 1/log2(3) = %v", got, want)
	}
	if got := NDCGAt([]string{"x", "y"}, one); got != 0 {
		t.Errorf("no relevant job in the list gives NDCG %v, want 0", got)
	}
}

func TestLoad_FrozenSet(t *testing.T) {
	set, err := Load(os.DirFS(frozenSet))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Personas) != 4 || len(set.Jobs) < 80 {
		t.Fatalf("%d personas, %d jobs", len(set.Personas), len(set.Jobs))
	}
}

func TestLoad_LabelForUnknownJobIsRefused(t *testing.T) {
	set, err := Load(os.DirFS(frozenSet))
	if err != nil {
		t.Fatal(err)
	}
	set.Relevant["engineer_cl"] = append([]string{"j999"}, set.Relevant["engineer_cl"]...)
	if set.Check() == nil {
		t.Error("a label for a job that does not exist was accepted")
	}
}

func TestLoad_JobWithExpectIsRefused(t *testing.T) {
	if err := refuseExpect([]byte("- id: j1\n  title: x\n  expect: {work_mode: remote}\n")); err == nil {
		t.Error("a ranking job with an expect field was accepted")
	}
	if err := refuseExpect([]byte("- id: j1\n  title: x\n")); err != nil {
		t.Errorf("a ranking job without expect was refused: %v", err)
	}
	fsys := fstest.MapFS{
		"personas.yaml": {Data: []byte("[]")}, "labels.yaml": {Data: []byte("{}")},
		"jobs.yaml": {Data: []byte("- id: j1\n  title: x\n  expect: {work_mode: remote}\n")},
	}
	if _, err := Load(fsys); err == nil {
		t.Error("Load accepted a job with an expect field")
	}
}

// A persona the real profile.v1 validator refuses stops the run; nothing is fixed silently.
func TestPersona_OutsideSchemaIsRefused(t *testing.T) {
	_, v := config(t)
	set, err := Load(os.DirFS(frozenSet))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range set.Personas {
		if _, err := p.MatchProfile(v); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
	bad := Persona{ID: "bad", Profile: map[string]any{"schema": "profile.v1", "email": "x@example.com"}}
	if _, err := bad.MatchProfile(v); err == nil {
		t.Error("an invalid profile was accepted")
	}
}

// Two jobs with the same score rank by id, ascending, whatever order they were supplied in.
func TestRank_TieBreaksByIDAscending(t *testing.T) {
	cfg, _ := config(t)
	same := match.Job{Title: backendProf}
	got := IDs(rankJobs(cfg, backend(), []match.Job{same, same, same}, []string{"j3", "j2", "j1"}))
	if want := []string{"j1", "j2", "j3"}; !slices.Equal(got, want) {
		t.Errorf("tied jobs ranked %v, want %v", got, want)
	}
}

// F12's candidate list leaves out every job the filters exclude, as jobs.List does.
func TestRulesPool_LeavesOutExcludedJobs(t *testing.T) {
	r := ranker(t, []string{backendProf, backendProf, backendProf}, map[int]bool{1: true})
	for _, p := range r.RulesPool(backend()) {
		if p.Job.ID == "j2" {
			t.Error("the discarded job j2 is in the pool")
		}
	}
	if got := len(r.RulesPool(backend())); got != 2 {
		t.Errorf("pool holds %d jobs, want the 2 regular ones", got)
	}
}

// Ties are ordered by the job's UUID string (as the service orders its list), not by the fixture id.
func TestRulesPool_TiesFollowTheUUIDString(t *testing.T) {
	titles := make([]string, 9)
	ids := make([]string, 9)
	for i := range titles {
		titles[i], ids[i] = backendProf, "j"+strconv.Itoa(i+1)
	}
	byUUID := slices.Clone(ids)
	slices.SortFunc(byUUID, func(a, b string) int { return strings.Compare(ItemID(a).String(), ItemID(b).String()) })
	if slices.Equal(byUUID, ids) {
		t.Fatal("the test ids sort the same by UUID string and by id: pick others")
	}
	got := PoolIDs(ranker(t, titles, nil).RulesPool(backend()))
	if !slices.Equal(got, byUUID) {
		t.Errorf("tied jobs are in %v, want UUID string order %v", got, byUUID)
	}
}

func TestRulesPool_ScoreFirstAndAtMostPoolSize(t *testing.T) {
	titles := make([]string, 1, 41)
	titles[0] = "Gardener"
	for range 40 {
		titles = append(titles, backendProf)
	}
	r := ranker(t, titles, nil)
	pool := r.RulesPool(backend())
	// 30 is airun/rank.TopMatches; internal/evallive pins PoolSize to it.
	if len(pool) != 30 {
		t.Fatalf("pool holds %d jobs, want 30", len(pool))
	}
	for _, p := range pool {
		if p.Job.ID == "j1" {
			t.Error("the lowest-scoring job made the pool while 40 better ones were left out")
		}
	}
	for i := 1; i < len(pool); i++ {
		if pool[i].Analysis.Score > pool[i-1].Analysis.Score {
			t.Fatalf("pool is not best first at %d", i)
		}
	}
}
