// Package ingest turns the settings set this mission reads (its company
// entries and job-site limits) and the postings adapters return into stored
// rows: company records, job rows and their attribution, the per-source run
// record, and the miss ladder that closes a posting absent for two consecutive
// runs (docs/ARCHITECTURE.md §6.2).
//
// This file (company.go) owns the company side only:
//
//   - CompaniesFrom turns the set's enabled company entries into one company
//     record per (entry, ATS site match), upserted idempotently (FR-001, FR-004).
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
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// DiscoveredViaManual is discovered_via's value for every curated
// company: it entered the companies table because the maintainer put it
// in the settings set, never because a run discovered it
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
	// TaskTimeout is the company's own task bound from its settings entry;
	// zero means the run's task_timeout.
	TaskTimeout time.Duration
}

// CompaniesFrom turns the set's company entries into the companies this run
// fetches and upserts one record for each, via WP01's UpsertCompany, in order:
// one Company per enabled entry and per match on an ATS job site that is
// enabled (the sites of lim, in key order, each in file order of its entries;
// FR-004). A job board is searched, not fetched per company, so a match on one
// makes no company here and the board keeps discovering its own employers
// (FR-005). An entry with enabled: false, or on a disabled site, makes none.
//
// A set with no company entries is not an error: a board still has work to do.
// Whether there is anything to collect at all is for the caller to check once it
// has the tasks. A nil set is an error, never read as "nothing to collect".
func CompaniesFrom(ctx context.Context, q *store.Queries, set *settings.Set, lim source.Limits) ([]Company, error) {
	if set == nil {
		return nil, errors.New("ingest: companies: no settings set")
	}
	var companies []Company
	for _, site := range lim.Sources() {
		for _, t := range set.Targets(site.Key) {
			companies = append(companies, Company{
				ID:            CompanyID(site.Key, t.ID),
				Name:          t.Company.Name,
				Source:        site.Key,
				Board:         t.ID,
				Status:        StatusDiscovered,
				DiscoveredVia: DiscoveredViaManual,
				TaskTimeout:   t.Company.TaskTimeout,
			})
		}
	}
	if err := storeCompanies(ctx, q, companies); err != nil {
		return nil, err
	}
	return companies, nil
}

// storeCompanies upserts every company via WP01's UpsertCompany, in the
// order companies appears. A write failure names which company it was
// upserting.
func storeCompanies(ctx context.Context, q *store.Queries, companies []Company) error {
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
			return fmt.Errorf("companies: upsert %s/%s: %w", c.Source, c.Board, err)
		}
	}
	return nil
}

// CompanyID derives a stable identifier for a company from its identity
// — source and board, the same pair companies' unique index enforces —
// so that the SAME id is produced every time CompaniesFrom or RecordBoardEmployer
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
