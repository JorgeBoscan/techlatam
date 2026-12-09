package ingest_test

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// questionsBoard is a Greenhouse board with two jobs: job 1 publishes questions, job 2's questions page is a 404.
// It records every request it gets.
type questionsBoard struct {
	mu    sync.Mutex
	title string
	jobs  int      // how many jobs the list has, from id 1 (0 means 2)
	hang  bool     // every questions request is never answered (until the client gives up)
	reqs  []string // "METHOD request-URI"
}

func (b *questionsBoard) setTitle(title string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.title = title
}

// takeNonList returns the requests that were not the board list, sorted, and resets the log.
func (b *questionsBoard) takeNonList() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var other []string
	for _, r := range b.reqs {
		if !strings.HasSuffix(r, "/v1/boards/acme/jobs?content=true") {
			other = append(other, r)
		}
	}
	b.reqs = nil
	slices.Sort(other)
	return other
}

func (b *questionsBoard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.reqs = append(b.reqs, r.Method+" "+r.URL.RequestURI())
	title, n, hang := b.title, cmp.Or(b.jobs, 2), b.hang
	b.mu.Unlock()

	switch {
	case r.URL.Path == "/v1/boards/acme/jobs":
		list := make([]string, 0, n)
		for i := 1; i <= n; i++ {
			list = append(list, fmt.Sprintf(
				`{"id":%d,"title":%q,"content":"<p>d</p>",`+
					`"absolute_url":"https://boards.greenhouse.io/acme/jobs/%[1]d"}`,
				i,
				map[bool]string{true: title, false: "Other"}[i == 1],
			))
		}
		_, _ = w.Write([]byte(`{"jobs":[` + strings.Join(list, ",") + `]}`))
	case hang && r.URL.Query().Get("questions") == "true":
		select {
		case <-r.Context().Done():
		case <-time.After(30 * time.Second):
		}
	case r.URL.Path == "/v1/boards/acme/jobs/1":
		_, _ = w.Write([]byte(`{"questions":[{"label":"Why us?<br>Be brief &amp; clear","required":true},` +
			`{"label":"Portfolio","required":false}]}`))
	default:
		http.NotFound(w, r)
	}
}

func questionsRun(ctx context.Context, t *testing.T, pool *pgxpool.Pool, clock *runClock) ingest.SourceOutcome {
	t.Helper()
	return questionsRunWith(ctx, t, pool, clock, nil)
}

func questionsRunWith(
	ctx context.Context, t *testing.T, pool *pgxpool.Pool, clock *runClock, excludeIDs []string,
) ingest.SourceOutcome {
	t.Helper()
	set, lim := runFixtureSet(t, "- {name: Acme, source: greenhouse, board: acme}\n", runGreenhouseOnlyLimitsYAML)
	curated, err := ingest.CompaniesFrom(ctx, store.New(pool), set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v", err)
	}
	deps := runDeps(t, lim, pool, clock.Now)
	if excludeIDs != nil {
		set.Global.Defaults.ExcludeJobIDs = &excludeIDs
		deps.Settings, deps.SettingsSetID = set, pgtype.UUID{Bytes: uuid.New(), Valid: true}
		if _, err = pool.Exec(ctx, `INSERT INTO settings_sets (id, origin, files, loaded_by, content_hash)
			VALUES ($1, 'local:test', '{}', 'cli:test', 'h')`, deps.SettingsSetID); err != nil {
			t.Fatalf("insert settings set: %v", err)
		}
	}
	result, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("RunIngestion() = %v, want nil: a fetch failure must not fail the run", err)
	}
	return runSourceOutcome(t, result, "greenhouse")
}

func questionsOf(ctx context.Context, t *testing.T, pool *pgxpool.Pool, jobURL string) *string {
	t.Helper()
	var got *string
	err := pool.QueryRow(ctx, "SELECT application_questions_json::text FROM jobs WHERE url = $1", jobURL).Scan(&got)
	if err != nil {
		t.Fatalf("read questions of %s: %v", jobURL, err)
	}
	return got
}

func TestRunIngestion_QuestionsFetchedOnlyForNewJobs(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	board := &questionsBoard{title: "Role"}
	srv := runServer(t, board.ServeHTTP)
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})
	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))

	// Run 1: both jobs are new. One questions request each, both GET; job 2's 404 does not fail the run.
	out := questionsRun(ctx, t, pool, clock)
	if out.Stored != 2 || out.Updated != 0 {
		t.Errorf(
			"run 1 stored/updated = %d/%d, want 2/0: a fetch error must leave the job stored and counted",
			out.Stored,
			out.Updated,
		)
	}
	want := []string{"GET /v1/boards/acme/jobs/1?questions=true", "GET /v1/boards/acme/jobs/2?questions=true"}
	if other := board.takeNonList(); !slices.Equal(other, want) {
		t.Errorf("run 1 non-list requests = %v, want exactly %v", other, want)
	}
	got := questionsOf(ctx, t, pool, "https://boards.greenhouse.io/acme/jobs/1")
	if got == nil ||
		*got != `[{"label": "Why us? Be brief & clear", "required": true}, {"label": "Portfolio", "required": false}]` {
		t.Errorf("job 1 questions = %v", got)
	}
	if got := questionsOf(ctx, t, pool, "https://boards.greenhouse.io/acme/jobs/2"); got != nil {
		t.Errorf("job 2 questions = %q, want NULL after a failed fetch", *got)
	}

	// Run 2 the next day: job 1 changed (updated), job 2 unchanged. Neither may cause a questions request.
	clock.Advance(24 * time.Hour)
	board.setTitle("Role, changed")
	out = questionsRun(ctx, t, pool, clock)
	if out.Updated != 1 || out.Stored != 0 {
		t.Fatalf("run 2 stored/updated = %d/%d, want 0/1 (the test needs an updated job)", out.Stored, out.Updated)
	}
	if other := board.takeNonList(); len(other) != 0 {
		t.Errorf("run 2 made questions requests for stored jobs: %v", other)
	}
	if got := questionsOf(ctx, t, pool, "https://boards.greenhouse.io/acme/jobs/2"); got != nil {
		t.Errorf("job 2 questions = %q after run 2, want still NULL (never retried)", *got)
	}

	// Run 3: job 2 had been closed and is published again (reopened). Still no questions request.
	if _, err := pool.Exec(ctx, "UPDATE jobs SET status = 'closed', closed_at = now() WHERE url = $1",
		"https://boards.greenhouse.io/acme/jobs/2"); err != nil {
		t.Fatalf("close job 2: %v", err)
	}
	clock.Advance(24 * time.Hour)
	out = questionsRun(ctx, t, pool, clock)
	if out.Stored != 0 || out.Updated < 1 {
		t.Fatalf(
			"run 3 stored/updated = %d/%d, want 0 stored and the reopened job counted updated",
			out.Stored,
			out.Updated,
		)
	}
	if other := board.takeNonList(); len(other) != 0 {
		t.Errorf("run 3 (reopened job) made questions requests: %v", other)
	}
}

// A questions endpoint that never answers (or a large new board) may use up the task's time, but only the
// questions pay for it: every job is stored and counted, the run succeeds and the questions stay NULL.
func TestRunIngestion_HangingQuestionsEndpointCostsOnlyQuestions(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	board := &questionsBoard{title: "Role", jobs: 4, hang: true}
	srv := runServer(t, board.ServeHTTP)
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})
	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))

	out := questionsRun(ctx, t, pool, clock) // fails the test if RunIngestion returns an error
	if out.Stored != 4 {
		t.Errorf("stored = %d, want 4: a slow questions endpoint must not cost jobs", out.Stored)
	}
	if got := runCountJobs(ctx, t, pool); got != 4 {
		t.Errorf("job rows = %d, want 4", got)
	}
	for i := 1; i <= 4; i++ {
		if got := questionsOf(ctx, t, pool, fmt.Sprintf("https://boards.greenhouse.io/acme/jobs/%d", i)); got != nil {
			t.Errorf("job %d questions = %q, want NULL", i, *got)
		}
	}
}

// A new job a setting hides still gets its questions on first sight: it is never fetched again, so a later
// setting change that shows it would otherwise leave it without questions for good.
func TestRunIngestion_QuestionsFetchedForNewHiddenJobs(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	board := &questionsBoard{title: "Role"}
	srv := runServer(t, board.ServeHTTP)
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})
	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))

	questionsRunWith(ctx, t, pool, clock, []string{"1"})

	var skipped bool
	if err := pool.QueryRow(ctx, "SELECT skip_reason IS NOT NULL FROM jobs WHERE url = $1",
		"https://boards.greenhouse.io/acme/jobs/1").Scan(&skipped); err != nil || !skipped {
		t.Fatalf("job 1 hidden = %v (%v), want hidden by its setting", skipped, err)
	}

	if got := questionsOf(ctx, t, pool, "https://boards.greenhouse.io/acme/jobs/1"); got == nil {
		t.Error("hidden new job 1 has no questions, want them fetched on first sight")
	}
}
