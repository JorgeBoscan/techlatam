package ingest_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// FR-010, FR-011, SC-002: a real run (RunIngestion, not a direct Upsert) judges
// every job by the run's settings set: a job the set skips is stored with its
// reason and hidden, and the other jobs are untouched.
func TestRun_StoresSkippedJobsWithTheirReasonAndHidesThem(t *testing.T) {
	e := newSkipEnv(t, "- name: Acme\n  match:\n    - { site: greenhouse, id: acme }\n",
		skipLimits("    exclude_title_keywords: [intern]\n", ""))
	body := ghBody(t, ghJob(1, "Summer Intern", "An invented posting.", nil),
		ghJob(2, "Engineer", "An invented posting.", nil))
	srv := runServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	curated, err := ingest.CompaniesFrom(e.ctx, e.q, e.set, e.lim)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := ingest.BuildTasks(curated, e.lim)
	if err != nil {
		t.Fatal(err)
	}
	tasks = slices.DeleteFunc(tasks, func(task ingest.Task) bool { return task.Source != "greenhouse" })
	clock := newRunClock(time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC))
	deps := runDeps(t, e.lim, e.pool, clock.Now)
	deps.Parser, deps.Gazetteer, deps.Evaluator = e.parsing.Parser, e.parsing.Gazetteer, e.parsing.Evaluator
	deps.Settings, deps.SettingsSetID = e.set, e.setID
	if _, err := ingest.RunIngestion(e.ctx, tasks, deps); err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}

	e.wantSkipped(ghURL(1), "exclude_title_keywords", settings.LayerSite)
	e.wantKept(ghURL(2))
}
