package companiesadmin

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// minFailStreak is how many fetches in a row must fail before a company is Failing.
const minFailStreak = 2

// Origins and statuses of a row.
const (
	OriginCurated    = "curated"
	OriginAdded      = "added"
	OriginDiscovered = "discovered"

	StatusActive     = "active"
	StatusDiscovered = "discovered"
	StatusFailing    = "failing"
	StatusDisabled   = "disabled"
)

// statusOrder is the order of the rows: failing first, disabled last.
var statusOrder = map[string]int{StatusFailing: 0, StatusActive: 1, StatusDiscovered: 2, StatusDisabled: 3}

// Company is one row of the page.
type Company struct {
	Name, Source, Board string
	Origin, Status      string
	// LastOKAt is when the company last answered; nil when it never has. JobsTotal and JobsLatam are nil with it.
	LastOKAt             *time.Time
	JobsTotal, JobsLatam *int
	// Pending is a change the data repo does not hold yet.
	Pending bool
	// Check is the state of the last accepted Check; nil when there is nothing to show.
	Check *Check
	// NextCheckAt is when the cooldown of a Check ends; nil when one is allowed now.
	NextCheckAt *time.Time
}

// Check is the state of the last accepted Check of one company, derived when read.
type Check struct {
	RequestedAt time.Time
	State       string
}

// Tiles are the page's three counts (and the ATS count of the first), counted from the rows.
type Tiles struct{ Active, ATSCount, Discovered, Failing int }

// Companies is the page.
type Companies struct {
	GeneratedAt   time.Time
	CooldownHours int
	Tiles         Tiles
	PendingCount  int
	Companies     []Company
}

// key is a company target.
type key struct{ site, board string }

// rowBuilder holds what every row of one listing reads.
type rowBuilder struct {
	st       state
	now      time.Time
	cooldown time.Duration
	maxAge   time.Duration
	counts   map[uuid.UUID]store.AdminCompanyJobCountsRow
	checks   map[string]time.Time
	override map[key]settings.CompanyOverride
	pending  map[key]bool
}

// List writes the audit row of this view, then reads every ATS company with its status and counts. The audit comes
// first and a failed audit refuses the view (ARCHITECTURE §16).
func (s *Service) List(ctx context.Context, admin uuid.UUID) (Companies, error) {
	entry := auditEntry(admin, actionView, targetCompanies, "", reasonView)
	if _, err := store.New(s.cfg.Pool).CreateAdminAuditEntry(ctx, entry); err != nil {
		return Companies{}, fmt.Errorf("companiesadmin: audit the view: %w", err)
	}

	return s.snapshot(ctx)
}

// snapshot reads the page without auditing it (the writes answer with a row of it).
func (s *Service) snapshot(ctx context.Context) (Companies, error) {
	st, err := s.load(ctx)
	if err != nil {
		return Companies{}, err
	}

	b, rows, err := s.newBuilder(ctx, st)
	if err != nil {
		return Companies{}, err
	}

	out := Companies{
		GeneratedAt: b.now.UTC(), CooldownHours: int(b.cooldown / time.Hour),
		PendingCount: len(st.pending.Companies) + len(st.pending.Sources),
		Companies:    make([]Company, 0, len(rows)),
	}

	seen := map[key]bool{}

	for _, r := range rows {
		out.Companies = append(out.Companies, b.row(r))
		seen[key{r.Source, r.Board}] = true
	}

	out.Companies = append(out.Companies, b.addedRows(seen)...)
	sortRows(out.Companies)
	out.Tiles = tilesOf(out.Companies)

	return out, nil
}

// newBuilder reads the companies and what the rows need besides the settings.
func (s *Service) newBuilder(ctx context.Context, st state) (*rowBuilder, []store.AdminCompaniesRow, error) {
	q := store.New(s.cfg.Pool)

	rows, err := q.AdminCompanies(ctx, atsKeys(st.base))
	if err != nil {
		return nil, nil, fmt.Errorf("companiesadmin: reading the companies: %w", err)
	}

	counts, err := q.AdminCompanyJobCounts(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("companiesadmin: counting the jobs: %w", err)
	}

	checks, err := q.LastCompanyChecks(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("companiesadmin: reading the last checks: %w", err)
	}

	b := &rowBuilder{
		st: st, now: s.cfg.Now(), cooldown: st.set.Global.Admin.SourceRerunCooldown(), maxAge: s.cfg.MaxEventAge,
		counts: map[uuid.UUID]store.AdminCompanyJobCountsRow{}, checks: map[string]time.Time{},
		override: map[key]settings.CompanyOverride{}, pending: map[key]bool{},
	}

	for _, c := range counts {
		b.counts[c.CompanyID.Bytes] = c
	}

	for _, c := range checks {
		b.checks[c.Target.String] = c.LastAt.Time
	}

	for _, o := range st.overlay.Companies {
		b.override[key{o.Site, o.ID}] = o
	}

	for _, o := range st.pending.Companies {
		b.pending[key{o.Site, o.ID}] = true
	}

	return b, rows, nil
}

// atsKeys are the configured sites whose companies the page lists.
func atsKeys(set *settings.Set) []string {
	keys := []string{}

	for k, site := range set.Sites {
		if site.Kind == siteKindATS {
			keys = append(keys, k)
		}
	}

	slices.Sort(keys)

	return keys
}

// row is one companies row with its status, origin, counts and Check.
func (b *rowBuilder) row(r store.AdminCompaniesRow) Company {
	k := key{r.Source, r.Board}
	last, checked := b.checks[targetID(r.Source, r.Board)]

	c := Company{
		Name: r.Name, Source: r.Source, Board: r.Board, Origin: b.origin(k), Status: b.status(k, r.FailStreak),
		Pending: b.pending[k],
	}

	if r.LastOkAt.Valid {
		at := r.LastOkAt.Time.UTC()
		c.LastOKAt = &at
		total, latam := 0, 0

		if n, ok := b.counts[r.ID.Bytes]; ok {
			total, latam = int(n.Total), int(n.Latam)
		}

		c.JobsTotal, c.JobsLatam = &total, &latam
	}

	if checked {
		c.Check = b.checkState(last, r.LastOkAt, r.LastFailedAt)
		c.NextCheckAt = cooldownEnd(last, b.cooldown, b.now)
	}

	return c
}

// origin: curated when the data repo holds the target, added while an add is pending, else discovered.
func (b *rowBuilder) origin(k key) string {
	if _, held := b.st.base.CompanyFor(k.site, k.board); held {
		return OriginCurated
	}

	if b.pending[k] {
		return OriginAdded
	}

	return OriginDiscovered
}

// status by precedence: disabled (the company or its source is off), failing, active (the next run reads it), then
// discovered.
func (b *rowBuilder) status(k key, streak int32) string {
	_, held := b.st.set.CompanyFor(k.site, k.board)

	switch {
	case !b.enabled(k):
		return StatusDisabled
	case !held && b.disabledByOverride(k):
		return StatusDisabled
	case streak >= minFailStreak:
		return StatusFailing
	case held:
		return StatusActive
	}

	return StatusDiscovered
}

// enabled says whether the settings layers leave the target on (its site included).
func (b *rowBuilder) enabled(k key) bool {
	e, err := b.st.set.Resolve(k.site, k.board)

	return err == nil && e.IsEnabled()
}

// disabledByOverride is a company the set does not hold that an admin switched off: it stays Disabled, not Discovered.
func (b *rowBuilder) disabledByOverride(k key) bool {
	o, ok := b.override[k]

	return ok && !o.Enabled
}

// checkState derives what the last accepted Check (at requested) is doing from the company's last fetches: once one
// is at or after the request there is nothing to show; until the ingest queue's maximum event age has passed the Check
// is starting, and dropped from then on. A Check writes no source run, so a queued one cannot be told from a running
// one (the contract's running state stays unused).
func (b *rowBuilder) checkState(requested time.Time, ok, failed pgtype.Timestamptz) *Check {
	if (ok.Valid && !ok.Time.Before(requested)) || (failed.Valid && !failed.Time.Before(requested)) {
		return nil
	}

	out := &Check{RequestedAt: requested.UTC(), State: CheckStarting}
	if !b.now.Before(requested.Add(b.maxAge)) {
		out.State = CheckDropped
	}

	return out
}

// addedRows are the pending changes to targets the next run reads that have no companies row yet (an add, or a change
// to a curated company the first run has not reached): named and sourced as the data repo or the add has them.
func (b *rowBuilder) addedRows(seen map[key]bool) []Company {
	var out []Company

	for _, o := range b.st.pending.Companies {
		k := key{o.Site, o.ID}
		if _, held := b.st.set.CompanyFor(o.Site, o.ID); seen[k] || !held {
			continue
		}

		name := o.Name
		if base, ok := b.st.base.CompanyFor(o.Site, o.ID); ok { // a curated company has the data repo's name
			name = base.Name
		}

		out = append(out, Company{
			Name: name, Source: o.Site, Board: o.ID, Origin: b.origin(k), Status: b.status(k, 0), Pending: true,
		})
	}

	return out
}

// sortRows orders by status (failing first, disabled last), then name, then target.
func sortRows(rows []Company) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if statusOrder[a.Status] != statusOrder[b.Status] {
			return statusOrder[a.Status] < statusOrder[b.Status]
		}

		if a.Name != b.Name {
			return a.Name < b.Name
		}

		return targetID(a.Source, a.Board) < targetID(b.Source, b.Board)
	})
}

// tilesOf counts the rows: active ones and the ATS they are on, discovered ones and failing ones.
func tilesOf(rows []Company) Tiles {
	var t Tiles

	sites := map[string]bool{}

	for _, r := range rows {
		switch r.Status {
		case StatusActive:
			t.Active++
			sites[r.Source] = true
		case StatusDiscovered:
			t.Discovered++
		case StatusFailing:
			t.Failing++
		}
	}

	t.ATSCount = len(sites)

	return t
}
