// Package ingest turns the curated data this mission reads
// (companies/seed.yaml, sources/limits.yaml) and the postings adapters
// return into stored rows: company records, job rows and their
// attribution, the per-source run record, and the miss ladder that
// closes a posting absent for two consecutive runs (docs/ARCHITECTURE.md
// §6.2).
//
// This file (company.go) owns the company side only:
//
//   - Load reads companies/seed.yaml and upserts one company record per
//     entry, idempotently (FR-001).
//   - Promote records a curated company's first successful fetch,
//     advancing it to "active" (FR-001).
//   - RecordBoardEmployer records a job-board posting's employer as a
//     company we know of but never fetch (FR-008, C-004).
//
// WP06, WP08, WP09 and WP10 add the excerpt, upsert/attribution, run
// orchestration and miss-ladder files to this package in their own
// lanes.
package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// companiesRelPath is companies/seed.yaml's path relative to DATA_DIR
// (data-model.md "companies").
const companiesRelPath = "companies/seed.yaml"

// companiesSchemaName is this file's entry in internal/schema's registry,
// matching internal/datafile.SchemaByPath's "companies/seed.yaml"
// mapping.
const companiesSchemaName = "data/companies/seed"

// DiscoveredViaManual is discovered_via's value for every curated
// company: it entered the companies table because the maintainer put it
// in companies/seed.yaml, never because a run discovered it
// (data-model.md "companies").
const DiscoveredViaManual = "manual"

// Status values a row in the companies table may hold. This package
// never writes a "disabled" status: that is an operator action (an admin
// command), never something a run decides (T040).
const (
	StatusDiscovered = "discovered"
	StatusActive     = "active"
)

// Company is one row the curated list or a board posting's employer
// produces, in the shape this package's callers need it: WP09's task
// builder (which company to fetch) and WP08's job upsert (which company
// a posting belongs to).
type Company struct {
	ID            pgtype.UUID
	Name          string
	Source        string
	Board         string
	Status        string
	DiscoveredVia string
}

// rawCompany is companies/seed.yaml's per-entry shape, decoded before
// validation. The file's own discovered_via and note fields, and any
// further snapshot field such as latam_jobs, are informational only
// (ARCHITECTURE §15, §19; schemas/data/companies/seed.json's own
// description) and are deliberately absent from this struct: this loader
// reads nothing from them, so a future reader must not "fix" the
// omission by adding a field for one.
type rawCompany struct {
	Name   string `yaml:"name"`
	Source string `yaml:"source"`
	Board  string `yaml:"board"`
}

// companyErrors accumulates every problem Load finds in
// companies/seed.yaml instead of stopping at the first, mirroring
// internal/config's validator and internal/source's limitsValidator.
type companyErrors struct {
	errs []string
}

func (e *companyErrors) add(format string, args ...any) {
	e.errs = append(e.errs, fmt.Sprintf(format, args...))
}

// Load reads <dataDir>/companies/seed.yaml, validates it against
// schemas/data/companies/seed.json, and upserts one company record per
// valid entry via WP01's UpsertCompany, in file order. It returns the
// companies it upserted, for a caller (WP09's task builder) to build
// fetch tasks from.
//
// An entry whose source lim does not configure at all is a named
// validation error (T039 step 4). An entry whose source IS configured
// but currently disabled in sources/limits.yaml is skipped, with a
// logged warning naming the entry and the source, so that "enabled:
// false" works as a one-flag kill switch: an operator turning a source
// off must not also have to edit companies/seed.yaml to remove its
// curated entries (docs/DECISIONS.md, 2026-11-30). A missing file, an
// empty file, a file that decodes to zero entries, or a file where
// every remaining entry's source is disabled, is always an error naming
// the path and why — a successful load of zero companies would read
// downstream as "nothing to collect today" (T039 step 5).
func Load(ctx context.Context, q *store.Queries, dataDir string, lim source.Limits) ([]Company, error) {
	path := filepath.Join(dataDir, companiesRelPath)
	raw, readErr := readCompaniesFile(path)
	if readErr != nil {
		return nil, readErr
	}
	if schemaErr := validateCompaniesSchema(path, raw); schemaErr != nil {
		return nil, schemaErr
	}

	var entries []rawCompany
	if unmarshalErr := yaml.Unmarshal(raw, &entries); unmarshalErr != nil {
		return nil, fmt.Errorf("companies %s: parse yaml: %w", path, unmarshalErr)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("companies %s: list is empty", path)
	}

	companies, buildErr := buildCompanies(path, entries, lim)
	if buildErr != nil {
		return nil, buildErr
	}
	if storeErr := storeCompanies(ctx, q, path, companies); storeErr != nil {
		return nil, storeErr
	}
	return companies, nil
}

// readCompaniesFile reads path, failing with a message naming it when it
// is missing or empty rather than returning zero bytes that would decode
// into an empty, falsely "successful" list (mirrors internal/source's
// LoadLimits for sources/limits.yaml).
func readCompaniesFile(path string) ([]byte, error) {
	// path is built from a caller-controlled DATA_DIR (a local directory or
	// CI checkout), never from untrusted user input.
	raw, err := os.ReadFile(path) //nolint:gosec // path is built from DATA_DIR, not user input
	if err != nil {
		return nil, fmt.Errorf("companies %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("companies %s: file is empty", path)
	}
	return raw, nil
}

// validateCompaniesSchema round-trips raw's YAML through JSON (yaml.v3
// decodes integers as Go int, but internal/schema expects
// encoding/json.Unmarshal's conventions) and validates the result
// against companiesSchemaName — the same conversion WP02's limits loader
// performs for sources/limits.yaml.
func validateCompaniesSchema(path string, raw []byte) error {
	var yamlValue any
	if err := yaml.Unmarshal(raw, &yamlValue); err != nil {
		return fmt.Errorf("companies %s: parse yaml: %w", path, err)
	}
	jsonBytes, err := json.Marshal(yamlValue)
	if err != nil {
		return fmt.Errorf("companies %s: convert to json: %w", path, err)
	}
	var payload any
	if decodeErr := json.Unmarshal(jsonBytes, &payload); decodeErr != nil {
		return fmt.Errorf("companies %s: decode json: %w", path, decodeErr)
	}

	v, newErr := schema.New()
	if newErr != nil {
		return fmt.Errorf("companies %s: load schemas: %w", path, newErr)
	}
	if validateErr := v.Validate(companiesSchemaName, payload); validateErr != nil {
		return fmt.Errorf("companies %s: %w", path, validateErr)
	}
	return nil
}

// buildCompanies converts entries into Company values in file order,
// reporting every named problem it finds rather than stopping at the
// first: an entry whose source is not configured in lim at all, and a
// duplicate source+board pair. An entry whose source IS configured but
// currently disabled is skipped instead — logged, never named as an
// error — so that disabling a source in sources/limits.yaml needs no
// matching edit to companies/seed.yaml (maintainer decision,
// docs/DECISIONS.md 2026-11-30). If every entry is skipped that way,
// zero companies survive filtering with no named error above it: the
// caller (Load) still turns that into an error naming the file, because
// T039 step 5 forbids a *successful* load of zero companies, whatever
// the reason.
func buildCompanies(path string, entries []rawCompany, lim source.Limits) ([]Company, error) {
	e := &companyErrors{}
	seen := make(map[string]bool, len(entries))
	companies := make([]Company, 0, len(entries))

	for _, raw := range entries {
		limit, found := lim.Lookup(raw.Source)
		if !found {
			e.add("entry %q: source %q is not configured in sources/limits.yaml", raw.Name, raw.Source)
			continue
		}
		if !limit.Enabled {
			slog.Warn("companies seed.yaml: entry skipped, source disabled in sources/limits.yaml",
				"path", path, "entry", raw.Name, "source", raw.Source, "board", raw.Board)
			continue
		}

		key := raw.Source + "\x00" + raw.Board
		if seen[key] {
			e.add("entry %q: duplicate source+board pair (%s, %s)", raw.Name, raw.Source, raw.Board)
			continue
		}
		seen[key] = true

		companies = append(companies, Company{
			ID:            CompanyID(raw.Source, raw.Board),
			Name:          raw.Name,
			Source:        raw.Source,
			Board:         raw.Board,
			Status:        StatusDiscovered,
			DiscoveredVia: DiscoveredViaManual,
		})
	}

	if len(e.errs) > 0 {
		return nil, fmt.Errorf("companies %s: %s", path, strings.Join(e.errs, "; "))
	}
	if len(companies) == 0 {
		return nil, fmt.Errorf(
			"companies %s: every entry's source is disabled in sources/limits.yaml, nothing to load", path)
	}
	return companies, nil
}

// storeCompanies upserts every company via WP01's UpsertCompany, in the
// order companies appears. A write failure names which company it was
// upserting.
func storeCompanies(ctx context.Context, q *store.Queries, path string, companies []Company) error {
	for _, c := range companies {
		err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
			ID:            c.ID,
			Name:          c.Name,
			Source:        c.Source,
			Board:         c.Board,
			Status:        c.Status,
			DiscoveredVia: pgtype.Text{String: c.DiscoveredVia, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("companies %s: upsert %s/%s: %w", path, c.Source, c.Board, err)
		}
	}
	return nil
}

// CompanyID derives a stable identifier for a company from its identity
// — source and board, the same pair companies' unique index enforces —
// so that the SAME id is produced every time Load or RecordBoardEmployer
// upserts the same company. This is required because WP01's
// UpsertCompany does not return the row's id, and on a conflict keeps
// the existing row's id rather than whichever one the caller just
// supplied: without a deterministic id, nothing downstream (WP08's job
// upsert, WP09's task builder) could learn a company's id without a
// read query that internal/store does not provide and this package may
// not add.
//
// Built from crypto/sha256 rather than github.com/google/uuid on
// purpose: that module is an indirect dependency, and importing it here
// would promote it to direct on the next `go mod tidy` — editing go.mod,
// which WP03 owns as the mission's single writer of that file (the same
// reasoning internal/store/jobs_ingest_test.go documents for its own
// newUUID helper). The version/variant bits are set only so a tool
// displaying the value sees something UUID-shaped; nothing depends on
// it.
func CompanyID(companySource, board string) pgtype.UUID {
	sum := sha256.Sum256([]byte(companySource + "\x00" + board))
	var id [16]byte
	copy(id[:], sum[:16])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return pgtype.UUID{Bytes: id, Valid: true}
}

// Promote records that a curated company's fetch succeeded: it advances
// last_ok_at and sets status to active via WP01's MarkCompanyOK.
// "active" must mean "we have fetched this", never "it is in the
// curated file" (T040) — call this only after a fetch actually succeeds;
// there is nothing to undo for a failure, because nothing here is ever
// called for one.
//
// It refuses — doing nothing, returning an error — a company whose
// DiscoveredVia does not name DiscoveredViaManual: a board-derived
// employer must never be promoted from "known of" to "fetched" (C-004),
// guarded here in code rather than trusted to the caller.
func Promote(ctx context.Context, q *store.Queries, c Company, now time.Time) error {
	if c.DiscoveredVia != DiscoveredViaManual {
		return fmt.Errorf("ingest: refusing to promote %s/%s: discovered via %q, not curated (C-004)",
			c.Source, c.Board, c.DiscoveredVia)
	}
	return q.MarkCompanyOK(ctx, store.MarkCompanyOKParams{
		Source:   c.Source,
		Board:    c.Board,
		LastOkAt: pgtype.Timestamptz{Time: now, Valid: true},
	})
}

// RecordBoardEmployer upserts the company a board posting's employer
// name identifies: known of, never fetched (FR-008). boardSource is the
// board's own source key (e.g. "getonbrd"), a "board" kind source, never
// an "ats" one, so the result can never be mistaken for an ATS fetch
// target by anything that routes on source kind; board carries
// employerName exactly as published, never canonicalised, because
// matching on anything else is deduplication, the maintainer's work
// (C-011). Re-running with the same (boardSource, employerName) pair
// upserts the same row — CompanyID is deterministic on that pair — so a
// repeated run never creates a second record for the same employer.
//
// This function takes nothing but a name: it never makes a request and
// never reads an apply link, so there is nothing here that could derive
// an ATS board identifier even by accident (C-004).
func RecordBoardEmployer(ctx context.Context, q *store.Queries, boardSource, employerName string) (Company, error) {
	if strings.TrimSpace(employerName) == "" {
		return Company{}, fmt.Errorf("ingest: board %q posting has an empty employer name", boardSource)
	}

	c := Company{
		ID:            CompanyID(boardSource, employerName),
		Name:          employerName,
		Source:        boardSource,
		Board:         employerName,
		Status:        StatusDiscovered,
		DiscoveredVia: boardSource,
	}
	err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
		ID:            c.ID,
		Name:          c.Name,
		Source:        c.Source,
		Board:         c.Board,
		Status:        c.Status,
		DiscoveredVia: pgtype.Text{String: c.DiscoveredVia, Valid: true},
	})
	if err != nil {
		return Company{}, fmt.Errorf("ingest: record board employer %q/%q: %w", boardSource, employerName, err)
	}
	return c, nil
}
