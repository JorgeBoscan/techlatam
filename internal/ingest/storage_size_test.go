// Package ingest: this file (storage_size_test.go, WP15 T079) is the
// mission's only evidence for NFR-006's first half -- "stored content
// averages at most 2 KB per posting" (spec.md:205, SC-007). The second
// half (no full description is ever stored, at any size) is WP13's own
// TestBoundary_NoFullDescriptionOrTitleStored in boundary_test.go; this
// file never repeats that scan, it only measures the average.
//
// The maintainer deliberately chose a committed, re-runnable test over
// another one-off measurement: NFR-001's 10.01s figure came from
// cmd/ingest/zz_bench_test.go, which was deleted after the run, so that
// number cannot be reproduced from this repository today. A number
// nobody can re-derive is not evidence; this test is the number's
// permanent home.
//
// It drives the same real Load -> BuildTasks -> RunIngestion pipeline
// run_test.go and boundary_test.go already exercise, reusing their
// shared setup helpers (runFreshSchema, runServer, runDialRoutes,
// runFixtureSet, runDeps, runGreenhouseOnlyLimitsYAML) rather than
// building a parallel one. The only thing it adds is a handler whose
// description length it controls (every shared handler in run_test.go
// and boundary_test.go fixes its content to either a two-byte stub or
// one single posting), and the pg_column_size sum below.
package ingest_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// storageSizeCapBytes is NFR-006's own number (spec.md:205, SC-007).
const storageSizeCapBytes = 2048

// storageSizePostingCount is how many distinct postings this test
// stores before averaging -- large enough that one unusually small or
// large row cannot swing the mean on its own, small enough that the run
// stays fast. One posting is not an average; this is T079's own
// requirement.
const storageSizePostingCount = 25

// storageSizeWideJobs is how many of the filled-in rows list 249 countries
// (storageSizeWideCountries), the widest list the data can give a job.
const (
	storageSizeWideJobs      = 5
	storageSizeWideCountries = 249
)

// storageSizeDescription is a realistic-length HTML job description
// (comparable to a real Greenhouse posting's body), used as every
// company's fixture content below. It is well under
// runGreenhouseOnlyLimitsYAML's excerpt_max_chars (1200 runes), so
// Excerpt never truncates it here -- the measured average below is a
// real reading of ordinary content, not an artifact of the cap biting.
const storageSizeDescription = `<p>We are looking for a Backend Engineer to join our distributed team.</p>` +
	`<p>Responsibilities include designing APIs, reviewing pull requests, and mentoring other engineers` +
	` on the team.</p>` +
	`<p>You should have experience with Go or a similar statically typed language, PostgreSQL,` +
	` and cloud infrastructure.</p>` +
	`<p>We offer a fully remote position, flexible hours, and a competitive salary paid in your local currency.</p>`

// storageSizeGreenhouseHandler answers Greenhouse's endpoint shape for
// any board, deriving the one posting's URL from the request path (the
// same technique run_test.go's own runGreenhouseHandler uses) so that N
// companies produce N distinct stored rows, each carrying
// storageSizeDescription as its body -- unlike runGreenhouseHandler
// (fixed at "<p>d</p>", two bytes of content, too small to size
// anything meaningfully) or boundaryGreenhouseJobHandler (one single
// posting, not N), neither of which this test's measurement can reuse
// as-is.
func storageSizeGreenhouseHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/boards/"), "/jobs")
		body := fmt.Sprintf(
			`{"jobs":[{"id":1,"title":"Backend Engineer","absolute_url":"https://boards.greenhouse.io/%s/jobs/1",`+
				`"content":%q,"first_published":"2026-10-01T09:00:00Z"}],"meta":{"total":1}}`,
			slug, storageSizeDescription,
		)
		_, _ = w.Write([]byte(body)) //nolint:gosec // test fixture body (JSON), not user-facing HTML; no XSS surface
	}
}

// storageSizeCompaniesYAML builds n curated companies, one per board, so
// BuildTasks produces n tasks and the run stores n distinct postings.
func storageSizeCompaniesYAML(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "- name: Storage %02d\n  source: greenhouse\n  board: storage-%02d\n", i, i)
	}
	return b.String()
}

// storageSizeMeasure sums, over every posting this test stored,
// pg_column_size on exactly the columns this mission's write path
// (upsert.go) puts a posting's own stored content into -- never
// pg_total_relation_size, which would add index and padding bytes no
// posting's content accounts for.
//
// The column set, and why it is the right reading of "stored content
// per posting" (NFR-006's own phrase, spec.md:205):
//
//   - jobs.source, external_id, url, title, summary, content_hash: the
//     fields upsert.go's writeChanged call writes for every posting
//     (UpsertJobByURLParams), i.e. everything derived from a single
//     reply that ends up on the jobs row ARCHITECTURE §15 describes.
//     content_hash is explicitly named in ARCHITECTURE §231's own
//     "~2 KB per job" estimate ("parsed fields + short summary + content
//     hash"), so it is part of the number that estimate is standing in
//     for, not an unrelated bookkeeping column.
//   - job_features.features_json, eligibility_json, sources_json,
//     rules_version: the job_features row UpsertJobFeatures writes
//     alongside it in the same transaction (writeChanged again) --
//     sources_json is NOT NULL for every posting (it carries the
//     mandatory attribution object, ARCHITECTURE §4/§11), while
//     features_json/eligibility_json/rules_version are NULL for every
//     posting this mission's own write path produces (FR-027,
//     TestBoundary_NothingInterpretedNoCurrencyConverted) but are
//     included anyway: NULL columns cost pg_column_size nothing, and a
//     future mission that starts writing them must not silently fall
//     outside this reading of "stored content."
//
// Excluded on purpose: jobs.id, company_id, status, posted_at,
// first_seen_at, last_seen_at, missed_runs, closed_at, and
// job_features.parsed_at -- every one of these is run bookkeeping (an
// identifier, a foreign key, a fixed-width timestamp or counter, or a
// three-letter status enum) rather than content carried IN from a
// posting's own reply; none of them is in upsert.go's content-bearing
// field list above, and none of them would grow if a source's reply
// grew.
func storageSizeMeasure(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (totalBytes int64, postings int64) {
	t.Helper()
	const query = `
		SELECT
			COALESCE(SUM(
				pg_column_size(j.source) +
				COALESCE(pg_column_size(j.external_id), 0) +
				pg_column_size(j.url) +
				COALESCE(pg_column_size(j.title), 0) +
				COALESCE(pg_column_size(j.summary), 0) +
				COALESCE(pg_column_size(j.content_hash), 0) +
				COALESCE(pg_column_size(f.features_json), 0) +
				COALESCE(pg_column_size(f.eligibility_json), 0) +
				pg_column_size(f.sources_json) +
				COALESCE(pg_column_size(f.rules_version), 0)
			), 0),
			COUNT(*)
		FROM jobs j
		JOIN job_features f ON f.job_id = j.id
	`
	if err := pool.QueryRow(ctx, query).Scan(&totalBytes, &postings); err != nil {
		t.Fatalf("measure stored bytes per posting: %v", err)
	}
	return totalBytes, postings
}

// TestStorageSize_AveragePerPostingAtMost2KB is T079 (NFR-006, C-006): a
// real ingestion run over storageSizePostingCount distinct postings must
// average at most storageSizeCapBytes stored bytes per posting, measured
// with pg_column_size over the columns storageSizeMeasure's own comment
// names.
func TestStorageSize_AveragePerPostingAtMost2KB(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	srv := runServer(t, storageSizeGreenhouseHandler())
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	companiesYAML := storageSizeCompaniesYAML(storageSizePostingCount)
	set, lim := runFixtureSet(t, companiesYAML, runGreenhouseOnlyLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	if len(tasks) != storageSizePostingCount {
		t.Fatalf("BuildTasks() returned %d tasks, want %d", len(tasks), storageSizePostingCount)
	}

	deps := runDeps(t, lim, pool, func() time.Time { return time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC) })
	result, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}

	// Positive control: the run actually stored storageSizePostingCount
	// NEW postings -- an average computed over zero or a handful of rows
	// would not be the average this requirement means, and a query bug
	// that silently measured nothing would otherwise pass vacuously.
	if len(result.Sources) != 1 || result.Sources[0].Stored != storageSizePostingCount {
		t.Fatalf("control failed: run stored %+v, want exactly one source with Stored = %d",
			result.Sources, storageSizePostingCount)
	}

	totalBytes, postings := storageSizeMeasure(ctx, t, pool)
	if postings != storageSizePostingCount {
		t.Fatalf("control failed: measured %d posting row(s) in jobs/job_features, want %d",
			postings, storageSizePostingCount)
	}

	average := float64(totalBytes) / float64(postings)
	headroom := float64(storageSizeCapBytes) - average
	t.Logf(
		"storage size (NFR-006): %d postings, %d total stored bytes, average %.1f bytes/posting "+
			"(%.1f bytes of headroom under the %d-byte cap)",
		postings, totalBytes, average, headroom, storageSizeCapBytes,
	)

	if average > float64(storageSizeCapBytes) {
		t.Errorf("average stored bytes per posting = %.1f over %d posting(s), want <= %d (NFR-006)",
			average, postings, storageSizeCapBytes)
	}
}

// storageSizeRandomHex is unique and cannot be compressed, so a title built
// from it cannot make the measurement look smaller than a real one.
func storageSizeRandomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("crypto/rand: %v", err)
	}
	return hex.EncodeToString(b)
}

// storageSizeWideEvaluator lists 249 countries for a job placed in "Wide"
// and nothing for the others.
func storageSizeWideEvaluator() geo.Evaluator {
	return evaluatorFunc("wide/1", func(in geo.Input) geo.Result {
		if len(in.Locations) == 0 || in.Locations[0] != "Wide" {
			return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown}}
		}
		countries := make([]string, 0, storageSizeWideCountries)
		for i := range storageSizeWideCountries {
			countries = append(countries, string([]byte{byte('A' + i/26), byte('A' + i%26)}))
		}
		return geo.Result{Eligibility: geo.Eligibility{
			Countries: countries, Status: geo.StatusEligible, Reasons: []string{"place"},
		}}
	})
}

// storageSizeLeverJobs builds storageSizePostingCount Lever postings, each
// with a salary and a unique incompressible title, the first
// storageSizeWideJobs placed in "Wide".
func storageSizeLeverJobs(t *testing.T) []map[string]any {
	t.Helper()
	jobs := make([]map[string]any, 0, storageSizePostingCount)
	for i := range storageSizePostingCount {
		place := "Santiago, Chile"
		if i < storageSizeWideJobs {
			place = "Wide"
		}
		jobs = append(
			jobs,
			leverJob(storageSizeRandomHex(t, 12), storageSizeRandomHex(t, 40), storageSizeDescription,
				map[string]any{
					"country":       "CL",
					"categories":    map[string]any{"location": place},
					"workplaceType": "remote",
					"salaryRange": map[string]any{
						"min":      90000,
						"max":      120000,
						"currency": "USD",
						"interval": "per-year-salary",
					},
				}),
		)
	}
	return jobs
}

// TestStorageSize_FilledInRowsAtMost2KB is NFR-001 with features and
// eligibility filled in: a Lever fixture of 25 jobs, every one with a salary,
// five with a 249-country list. The rows are checked before they are
// measured, because a measurement over empty feature columns would pass
// whatever the real rows weigh.
func TestStorageSize_FilledInRowsAtMost2KB(t *testing.T) {
	e := newParsingEnv(t)
	e.serve("lever/acme", leverBody(t, storageSizeLeverJobs(t)...))
	p := parsingFrom(t, parsingData(t, nil), storageSizeWideEvaluator())
	res, err := e.run(p)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if lv := parsingOutcome(t, res, "lever"); lv.Stored != storageSizePostingCount {
		t.Fatalf("control failed: lever stored %d, want %d", lv.Stored, storageSizePostingCount)
	}

	var withSalary, wide int
	if err := e.pool.QueryRow(e.ctx, `
		SELECT count(*) FILTER (WHERE features_json -> 'salary' ->> 'max' IS NOT NULL),
		       count(*) FILTER (WHERE jsonb_array_length(eligibility_json -> 'countries') = $1)
		FROM job_features`, storageSizeWideCountries).Scan(&withSalary, &wide); err != nil {
		t.Fatalf("check rows: %v", err)
	}
	if withSalary != storageSizePostingCount || wide != storageSizeWideJobs {
		t.Fatalf("rows are not filled in: %d with a salary (want %d), %d with %d countries (want %d)",
			withSalary, storageSizePostingCount, wide, storageSizeWideCountries, storageSizeWideJobs)
	}

	total, rows := storageSizeMeasure(e.ctx, t, e.pool)
	if rows != storageSizePostingCount {
		t.Fatalf("measured %d rows, want %d", rows, storageSizePostingCount)
	}
	average := float64(total) / float64(rows)
	t.Logf(
		"filled-in rows: %d bytes over %d rows, average %.1f bytes (cap %d)",
		total,
		rows,
		average,
		storageSizeCapBytes,
	)
	if average > float64(storageSizeCapBytes) {
		t.Errorf("average stored bytes per job = %.1f, want <= %d (NFR-001)", average, storageSizeCapBytes)
	}
}
