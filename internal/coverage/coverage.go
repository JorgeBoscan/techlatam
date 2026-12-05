// Package coverage computes the public coverage aggregate (PRD F9): open-job
// counts per enabled job board and per active company, and a total. It reads
// only the shared jobs and companies tables, never added_jobs (F18), and its
// output has no field for a title, link, id or anything about a user (F19):
// the file is validated against schema coverage.v1 before it is written.
package coverage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// SchemaName is the schema every written file must satisfy.
const SchemaName = "coverage.v1"

// Board is one enabled job board with its open-job count.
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

// Build counts what the page shows. today names the day computed.
func Build(ctx context.Context, q *store.Queries, set *settings.Set, today time.Time) (File, error) {
	keys := BoardKeys(set)
	f := File{Version: 1, Generated: today.UTC().Format(time.DateOnly), Boards: []Board{}, Companies: []Company{}}

	total, err := q.CountCoverageTotal(ctx, keys)
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting the total: %w", err)
	}
	f.TotalOpenJobs = int(total)

	boards, err := q.CountCoverageByBoard(ctx, keys)
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting boards: %w", err)
	}
	for _, b := range boards {
		f.Boards = append(f.Boards, Board{Key: b.Source, OpenJobs: int(b.OpenJobs)})
	}

	companies, err := q.CountCoverageByCompany(ctx)
	if err != nil {
		return File{}, fmt.Errorf("coverage: counting companies: %w", err)
	}
	for _, c := range companies {
		f.Companies = append(f.Companies, Company{Name: c.Name, OpenJobs: int(c.OpenJobs)})
	}
	return f, nil
}

// Write validates f against coverage.v1 and only then writes it to path. An
// invalid file is an error and nothing is written.
func Write(path string, f File, v *schema.Validator) error {
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("coverage: encoding: %w", err)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("coverage: decoding for validation: %w", err)
	}
	if err := v.Validate(SchemaName, payload); err != nil {
		return fmt.Errorf("coverage: refusing to write an invalid file: %w", err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("coverage: writing %s: %w", path, err)
	}
	return nil
}
