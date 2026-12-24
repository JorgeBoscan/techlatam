// Package coverage computes the public coverage aggregate (PRD F9): open-job
// counts per source (ATS site or enabled job board) and per active company, and a total. It reads
// only the shared jobs and companies tables, never added_jobs (F18), and its
// output has no field for a title, link, id or anything about a user (F19):
// the file is validated against schema coverage.v1 before it is written.
package coverage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// SchemaName is the schema every written file must satisfy.
const SchemaName = "coverage.v1"

// Board is one source (an ATS site or an enabled job board) with its open-job
// count. The JSON field keeps the name "boards" (coverage.v1).
type Board struct {
	Key      string `json:"key"`
	OpenJobs int    `json:"open_jobs"`
}

// Company is one active company with its open-job count.
type Company struct {
	Name     string `json:"name"`
	OpenJobs int    `json:"open_jobs"`
}

// File is coverage.json (schema coverage.v1).
type File struct {
	Version       int       `json:"version"`
	Generated     string    `json:"generated"`
	TotalOpenJobs int       `json:"total_open_jobs"`
	Boards        []Board   `json:"boards"`
	Companies     []Company `json:"companies"`
}

// Scope is what the public aggregates count (v1-41, F2): the enabled job boards, and what an admin switched off or
// disabled that the data repo does not hold yet. Every public count reads it, so the change takes effect at once.
type Scope struct {
	BoardKeys    []string
	OffSources   []string // sources switched off
	OffCompanies []string // "source/board" of companies disabled
}

// ActiveSets reads the active settings set. *settings.Store implements it. (countrystats has the same interface;
// it imports this package, so this one cannot import it.)
type ActiveSets interface {
	Active(ctx context.Context) (*settings.Set, pgtype.UUID, error)
}

// BoardKeys lists the enabled sites of kind board: the only sources whose
// postings are counted by source rather than by company.
func BoardKeys(set *settings.Set) []string {
	keys := []string{}
	for _, key := range set.EnabledSites() {
		if site, ok := set.Site(key); ok && site.Kind == "board" {
			keys = append(keys, key)
		}
	}
	return keys
}

// PublicScope is BoardKeys of set with the admin's pending changes applied, plus what those changes switch off.
// A data-disabled site or company stays handled by the set itself, as before.
func PublicScope(ctx context.Context, q *store.Queries, set *settings.Set) (Scope, error) {
	overlay, err := settings.LoadOverlay(ctx, q)
	if err != nil {
		return Scope{}, fmt.Errorf("coverage: reading the pending changes: %w", err)
	}
	sc := Scope{
		BoardKeys:    BoardKeys(set.WithOverlay(overlay, set.AddRule())),
		OffSources:   []string{},
		OffCompanies: []string{},
	}
	for _, so := range overlay.Sources {
		if !so.Enabled {
			sc.OffSources = append(sc.OffSources, so.Site)
		}
	}
	for _, co := range overlay.Companies {
		if !co.Enabled {
			sc.OffCompanies = append(sc.OffCompanies, co.Site+"/"+co.ID)
		}
	}
	return sc, nil
}

// Build counts what the page shows. today names the day computed.
func Build(ctx context.Context, q *store.Queries, set *settings.Set, today time.Time) (File, error) {
	sc, err := PublicScope(ctx, q, set)
	if err != nil {
		return File{}, err
	}
	f := File{Version: 1, Generated: today.UTC().Format(time.DateOnly), Boards: []Board{}, Companies: []Company{}}

	total, err := q.CountCoverageTotal(ctx, store.CountCoverageTotalParams(sc))
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting the total: %w", err)
	}
	f.TotalOpenJobs = int(total)

	boards, err := q.CountCoverageBySource(ctx, store.CountCoverageBySourceParams(sc))
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting sources: %w", err)
	}
	for _, b := range boards {
		f.Boards = append(f.Boards, Board{Key: b.Source, OpenJobs: int(b.OpenJobs)})
	}

	companies, err := q.CountCoverageByCompany(ctx, store.CountCoverageByCompanyParams{
		OffSources: sc.OffSources, OffCompanies: sc.OffCompanies,
	})
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting companies: %w", err)
	}
	for _, c := range companies {
		f.Companies = append(f.Companies, Company{Name: c.Name, OpenJobs: int(c.OpenJobs)})
	}
	return f, nil
}

// Current builds the coverage file the public page shows, for both the deploy's `cmd/stats coverage` and the API's
// GET /v1/public/coverage, so they cannot differ. It reads the active settings set, or an empty one when none has been
// loaded yet (a fresh environment: the empty state ships), and dates the file by the UTC day the last ingest run that
// went well finished, or by now when there has never been one (maintainer, 2026-12-24).
func Current(ctx context.Context, q *store.Queries, active ActiveSets, now time.Time) (File, error) {
	set, _, err := active.Active(ctx)
	if errors.Is(err, settings.ErrNoActiveSet) {
		set, err = &settings.Set{}, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("coverage: reading the active settings set: %w", err)
	}
	day := now
	last, err := q.LastJobsRefresh(ctx)
	if err != nil {
		return File{}, fmt.Errorf("coverage: reading the last ingest run: %w", err)
	}
	if last.Valid {
		day = last.Time
	}
	return Build(ctx, q, set, day)
}

// Marshal validates f against coverage.v1 and returns the exact bytes Write puts in the file. An invalid file is an
// error and nothing is returned.
func Marshal(f File, v *schema.Validator) ([]byte, error) {
	raw, err := v.Encode(SchemaName, f)
	if err != nil {
		return nil, fmt.Errorf("coverage: %w", err)
	}
	return raw, nil
}

// Write validates f against coverage.v1 and only then writes it to path. An invalid file is an error and nothing is
// written.
func Write(path string, f File, v *schema.Validator) error {
	raw, err := Marshal(f, v)
	if err != nil {
		return err
	}
	if err = os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("coverage: writing %s: %w", path, err)
	}
	return nil
}
