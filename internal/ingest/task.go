// Package ingest: this file (task.go, WP09 T051) turns curated data and
// configured limits into the units of work the run executes, before any
// connection is opened. A Task is deliberately a thin, pure value --
// building it never makes a request, so a configuration mistake (an
// unconfigured source, a duplicate curated pair) fails before any source
// is touched.
package ingest

import (
	"fmt"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// firstBoardPage is the target ListPage is called with to begin walking a
// board-kind source. A board's further pages are not pre-built as tasks:
// they are not known until the first page answers, and WP05's ListPage
// walks them one at a time, strictly in order, inside the task that runs
// it (run.go's walkBoard) -- never as separate pool-scheduled tasks, which
// would let two pages of the same board be requested concurrently.
const firstBoardPage = source.FirstPage

// Task is one unit of work: a curated company to fetch (an "ats" kind
// source) or a board-kind source's walk, starting at its first page. It
// carries enough identity -- its source key, its target, and (for a
// curated company) the Company itself -- for an error message naming the
// task, and for run.go to derive the company id Upsert needs without a
// second lookup.
type Task struct {
	// Source is the adapter's key (source.Source.Name()) and the key of the
	// job-site entry of the settings set this task's target belongs to.
	Source string

	// Target is what List or ListPage is called with: a curated company's
	// board identifier for an "ats" kind source, or firstBoardPage for a
	// "board" kind source.
	Target string

	// Company is the curated company this task fetches, for an "ats" kind
	// task. It is the zero value for a "board" kind task, which has no
	// known company before the walk runs -- a board posting's employer is
	// discovered from the reply itself (RecordBoardEmployer), never known
	// in advance.
	Company Company
}

// taskErrors accumulates every problem BuildTasks finds instead of
// stopping at the first, mirroring internal/source's limitsValidator and
// this package's own companyErrors.
type taskErrors struct {
	errs []string
}

// String names task for an error message: docs/source-adapter-contract.md and
// this work package's own "name it" obligation (T051 step 1) both assume
// a task's identity is always printable, never just a bare source key.
func (t Task) String() string {
	if t.Company.ID.Valid {
		return fmt.Sprintf("%s company %q (board %q)", t.Source, t.Company.Name, t.Company.Board)
	}
	return fmt.Sprintf("%s board, starting at page %q", t.Source, t.Target)
}

// isCuratedCompany reports whether t fetches a curated, "ats" kind
// company (eligible for Promote once its fetch succeeds) as opposed to a
// board-kind task, which has no curated company at all.
func (t Task) isCuratedCompany() bool {
	return t.Company.ID.Valid
}

// trustTarget names t's target for the per-target trust verdict run.go
// returns to WP10: a curated company's board identifier for an "ats"
// task, or the empty string for a "board" kind task, which has exactly
// one target -- the whole board -- regardless of how many pages it took
// to walk it (T053 step 6; finding A1).
func (t Task) trustTarget() string {
	if t.Company.ID.Valid {
		return t.Company.Board
	}
	return ""
}

func (e *taskErrors) add(format string, args ...any) {
	e.errs = append(e.errs, fmt.Sprintf(format, args...))
}

// BuildTasks converts companies (already built by
// CompaniesFrom) and lim into the day's full candidate task list: one task per
// company in companies, plus one task per enabled "board" kind source in
// lim, in lim's own (key) order. It makes no request and opens no
// connection -- resume (run.go) decides, per source, which of these tasks
// actually run.
//
// companies is defensively re-checked for a duplicate source+board pair
// here too (T051 step 4): a valid settings set never repeats a site and id,
// but BuildTasks is also called directly by this package's own
// tests against a hand-built list, so the guard belongs here as well,
// not only in the set.
func BuildTasks(companies []Company, lim source.Limits) ([]Task, error) {
	e := &taskErrors{}
	tasks := buildCompanyTasks(companies, e)
	tasks = append(tasks, buildBoardTasks(lim)...)

	if len(e.errs) > 0 {
		return nil, fmt.Errorf("ingest: build tasks: %s", strings.Join(e.errs, "; "))
	}
	return tasks, nil
}

// buildCompanyTasks builds one Task per curated company, reporting a
// duplicate source+board pair once, naming it, rather than silently
// collecting the same company twice (T051 step 4).
func buildCompanyTasks(companies []Company, e *taskErrors) []Task {
	seen := make(map[string]bool, len(companies))
	tasks := make([]Task, 0, len(companies))
	for _, c := range companies {
		key := c.Source + "\x00" + c.Board
		if seen[key] {
			e.add("duplicate source+board pair (%s, %s)", c.Source, c.Board)
			continue
		}
		seen[key] = true
		tasks = append(tasks, Task{Source: c.Source, Target: c.Board, Company: c})
	}
	return tasks
}

// buildBoardTasks builds one task per enabled "board" kind source, each
// starting at firstBoardPage -- never for a disabled source (T051 step 3)
// and never more than one per board, since its further pages are walked
// inside that one task (run.go's walkBoard), not pre-built here.
func buildBoardTasks(lim source.Limits) []Task {
	var tasks []Task
	for _, s := range lim.Sources() {
		if s.Enabled && s.Kind == "board" {
			tasks = append(tasks, Task{Source: s.Key, Target: firstBoardPage})
		}
	}
	return tasks
}
