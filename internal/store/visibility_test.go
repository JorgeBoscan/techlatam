// The visibility scan (WP07 T031, FR-011): a job a setting skipped must never
// reach a reader, so every query that reads jobs carries `skip_reason IS NULL`,
// unless it is on the allowlist below with the reason it may see skipped jobs.
// Aggregate queries are not on it: coverage, country pages and public metrics
// exclude skipped jobs too.
package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// skippedAllowed names the queries that may read jobs without the predicate,
// each with the reason. Adding a user-facing query here is a bug, not a fix.
var skippedAllowed = map[string]string{
	"UpsertJobByURL":          "ingest upkeep: reads the prior row of the same url, whatever its verdict",
	"GetJobByURL":             "ingest upkeep: the existing row decides new, unchanged or changed",
	"GetJobForUpsertByURL":    "ingest upkeep: GetJobByURL with the columns the decision reads (v1-76)",
	"ListOpenJobURLsBySource": "closure upkeep: a skipped job that vanishes from its site must still close",
	"ListSkippedJobs":         "admin: lists skipped jobs on purpose",
	"CountSkippedJobs":        "admin: counts skipped jobs on purpose",
	"ListOpenJobsForRecheck":  "re-check reads skipped and unskipped jobs to judge them again",
	"ListStoredExternalIDs":   "re-check: whether a stored job has an excluded id, whatever its verdict",
	"ListReportGroups":        "admin: shows the job a report names as it is now, skipped or not",
}

var (
	readsJobs  = regexp.MustCompile(`(?i)\b(?:from|join)\s+jobs\b`)
	namePrefix = regexp.MustCompile(`(?m)^--\s*name:\s*(\w+)`)
)

// unguarded returns the names of the statements in sql that read jobs without
// the predicate and are not allowed. Statements start at their "-- name:" line.
func unguarded(sql string, allowed map[string]string) []string {
	var bad []string
	idx := namePrefix.FindAllStringSubmatchIndex(sql, -1)
	for i, m := range idx {
		end := len(sql)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		name, body := sql[m[2]:m[3]], sql[m[1]:end]
		if readsJobs.MatchString(body) && !strings.Contains(body, "skip_reason IS NULL") {
			if _, ok := allowed[name]; !ok {
				bad = append(bad, name)
			}
		}
	}
	return bad
}

func TestVisibility_EveryJobsQueryHasThePredicateOrIsAllowed(t *testing.T) {
	files, err := filepath.Glob("queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no query files found: %v", err)
	}
	var bad []string
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // a fixed path under queries/
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range unguarded(string(raw), skippedAllowed) {
			bad = append(bad, f+": "+name)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf(
			"queries read jobs without `skip_reason IS NULL` and are not allowlisted:\n%s",
			strings.Join(bad, "\n"),
		)
	}
}

func TestVisibility_EveryAllowlistedQueryExists(t *testing.T) {
	files, _ := filepath.Glob("queries/*.sql")
	var all strings.Builder
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // a fixed path under queries/
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	for name, why := range skippedAllowed {
		if strings.TrimSpace(why) == "" {
			t.Errorf("allowlist entry %s has no reason", name)
		}
		if !regexp.MustCompile(`(?m)^--\s*name:\s*` + name + `\b`).MatchString(all.String()) {
			t.Errorf("allowlist entry %s names no query: remove it", name)
		}
	}
}

// The scan catches a new query without the predicate, and a guarded or
// allowlisted one passes (the negative and positive controls of the scan).
func TestVisibility_ScanCatchesAnUnguardedQuery(t *testing.T) {
	const sql = `
-- name: ListJobsForUsers :many
SELECT id FROM jobs WHERE status = 'open' AND missed_runs = 0;

-- name: ListJobsGuarded :many
SELECT id FROM jobs WHERE status = 'open' AND missed_runs = 0 AND skip_reason IS NULL;

-- name: CountByCompany :many
SELECT c.id FROM companies c JOIN jobs j ON j.company_id = c.id GROUP BY c.id;

-- name: ListSkippedJobs :many
SELECT id FROM jobs WHERE skip_reason IS NOT NULL;

-- name: TouchCompany :exec
UPDATE companies SET name = name;
`
	got := unguarded(sql, map[string]string{"ListSkippedJobs": "admin"})
	want := []string{"ListJobsForUsers", "CountByCompany"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("unguarded = %v, want %v", got, want)
	}
}
