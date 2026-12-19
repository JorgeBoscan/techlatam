package companiesadmin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// maxNameLen is the longest company name (company_overrides.name, schemas/admin_export.v1.json).
const maxNameLen = 200

// SourceState is a source after a switch: whether the next run reads it, and the data's note on why it is off.
type SourceState struct {
	Source  string
	Enabled bool
	Note    string
}

// known is what the page knows of one target: its companies row, its stored override, whether the settings hold it.
type known struct {
	row    *store.AdminCompanyByTargetRow
	ov     *settings.CompanyOverride
	inSet  bool
	inBase bool
	// baseName and baseMatches are the data repo's entry for the target, when it holds one.
	baseName    string
	baseMatches int
}

// Add adds a company as a pending change: a name, a fixed-host ATS and a board id. A site whose company ids are hosts
// (Teamtailor, Workday) is refused: no admin action may add a host to the fetch allowlist.
func (s *Service) Add(ctx context.Context, admin uuid.UUID, name, site, board string) (Company, error) {
	name = strings.TrimSpace(name)

	st, err := s.load(ctx)
	if err != nil {
		return Company{}, err
	}

	if err = s.checkAdd(ctx, st, name, site, board); err != nil {
		return Company{}, err
	}

	co := settings.CompanyOverride{Site: site, ID: board, Name: name, Enabled: true}

	if err = s.change(ctx, admin, actionAdd, st, co); err != nil {
		return Company{}, err
	}

	return s.rowOf(ctx, fallbackRow(Company{Name: name, Source: site, Board: board}, known{}, StatusDisabled))
}

// checkAdd refuses an add that is invalid, names hosts, or exists already, in that order.
func (s *Service) checkAdd(ctx context.Context, st state, name, site, board string) error {
	if sd, ok := st.base.Sites[site]; !ok || sd.Kind != siteKindATS {
		return &InvalidError{Field: "source"}
	}

	if !validName(name) {
		return &InvalidError{Field: "name"}
	}

	if !st.base.Addable(site) {
		return ErrHostSite
	}

	if re, ok := settings.BoardIDPattern(site); !ok || !re.MatchString(board) {
		return &InvalidError{Field: "board"}
	}

	if _, held := st.set.CompanyFor(site, board); held {
		return ErrExists
	}

	_, err := store.New(s.cfg.Pool).
		AdminCompanyByTarget(ctx, store.AdminCompanyByTargetParams{Source: site, Board: board})
	if err == nil {
		return ErrExists
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("companiesadmin: reading the company: %w", err)
	}

	return nil
}

// validName is 1 to 200 characters of plain text: no control characters.
func validName(name string) bool {
	n := utf8.RuneCountInString(name)

	return n >= 1 && n <= maxNameLen && !strings.ContainsFunc(name, unicode.IsControl)
}

// lookup reads what is known of a target.
func (s *Service) lookup(ctx context.Context, st state, site, board string) (known, error) {
	var k known

	_, k.inSet = st.set.CompanyFor(site, board)
	base, held := st.base.CompanyFor(site, board)
	k.inBase, k.baseName, k.baseMatches = held, base.Name, len(base.Match)

	for i, o := range st.overlay.Companies {
		if o.Site == site && o.ID == board {
			k.ov = &st.overlay.Companies[i]
		}
	}

	row, err := store.New(s.cfg.Pool).
		AdminCompanyByTarget(ctx, store.AdminCompanyByTargetParams{Source: site, Board: board})

	switch {
	case err == nil:
		k.row = &row
	case !errors.Is(err, pgx.ErrNoRows):
		return known{}, fmt.Errorf("companiesadmin: reading the company: %w", err)
	}

	return k, nil
}

func (k known) exists() bool { return k.row != nil || k.ov != nil || k.inSet }

// name is the name a company that the set does not hold is added under: its companies row's, else its pending add's.
func (k known) name() string {
	switch {
	case k.row != nil:
		return k.row.Name
	case k.ov != nil:
		return k.ov.Name
	}

	return k.baseName
}

// Activate makes a known company active as a pending change. A target the data does not enable on a site whose
// company ids are hosts is refused: that would put a host back on the fetch allowlist.
func (s *Service) Activate(ctx context.Context, admin uuid.UUID, site, board string) (Company, error) {
	st, err := s.load(ctx)
	if err != nil {
		return Company{}, err
	}

	k, err := s.lookup(ctx, st, site, board)
	if err != nil {
		return Company{}, err
	}

	if !k.exists() {
		return Company{}, ErrNotFound
	}

	if k.baseMatches > 1 {
		return Company{}, ErrMultiMatch
	}

	co, err := activation(st, k, site, board)
	if err != nil {
		return Company{}, err
	}

	if err = s.change(ctx, admin, actionActivate, st, co); err != nil {
		return Company{}, err
	}

	return s.rowOf(ctx, fallbackRow(Company{Name: co.Name, Source: site, Board: board}, k, StatusActive))
}

// activation is the override that activates the target, or the reason it cannot be: a target the data does not
// enable needs a site that may be added to, and (when the set does not hold it) a name and a valid board id.
func activation(st state, k known, site, board string) (settings.CompanyOverride, error) {
	co := settings.CompanyOverride{Site: site, ID: board, Enabled: true}

	if c, held := st.base.CompanyFor(site, board); held && (c.Attrs.Enabled == nil || *c.Attrs.Enabled) {
		return co, nil // the data already enables it: the override only undoes a pending disable
	}

	if !st.base.Addable(site) {
		return co, ErrHostSite
	}

	if k.inBase {
		return co, nil // the data holds it, disabled: enabling it needs no name
	}

	co.Name = k.name()
	if !validName(co.Name) {
		return co, ErrNotFound
	}

	if !st.base.AddRule()(site, board) {
		return co, &InvalidError{Field: "board"}
	}

	return co, nil
}

// Disable switches a known company off as a pending change; it works for every ATS.
func (s *Service) Disable(ctx context.Context, admin uuid.UUID, site, board string) (Company, error) {
	st, err := s.load(ctx)
	if err != nil {
		return Company{}, err
	}

	k, err := s.lookup(ctx, st, site, board)
	if err != nil {
		return Company{}, err
	}

	if !k.exists() {
		return Company{}, ErrNotFound
	}

	if k.baseMatches > 1 {
		return Company{}, ErrMultiMatch
	}

	if err = s.change(ctx, admin, actionDisable, st, settings.CompanyOverride{Site: site, ID: board}); err != nil {
		return Company{}, err
	}

	return s.rowOf(ctx, fallbackRow(Company{Name: k.name(), Source: site, Board: board}, k, StatusDisabled))
}

// change stores one company override, or deletes it when it equals what the data repo holds, and writes the audit
// row, in one transaction.
func (s *Service) change(
	ctx context.Context,
	admin uuid.UUID,
	action string,
	st state,
	co settings.CompanyOverride,
) error {
	entry := auditEntry(admin, action, targetCompany, targetID(co.Site, co.ID), reasonChange)

	_, err := s.inTx(ctx, entry, func(q *store.Queries) error {
		_, held := st.base.CompanyFor(co.Site, co.ID)
		if held && len(settings.Overlay{Companies: []settings.CompanyOverride{co}}.Pending(st.base).Companies) == 0 {
			return q.DeleteCompanyOverride(ctx, store.DeleteCompanyOverrideParams{Source: co.Site, Board: co.ID})
		}

		return q.UpsertCompanyOverride(ctx, store.UpsertCompanyOverrideParams{
			Source: co.Site, Board: co.ID, Enabled: co.Enabled, UpdatedBy: pgtype.UUID{Bytes: admin, Valid: true},
			Name: pgtype.Text{String: co.Name, Valid: co.Name != ""},
		})
	})

	return err
}

// rowOf is the page's row for one target after a change; a target the page does not list (an add switched off again,
// a curated company with no companies row yet) is answered as fallback.
func (s *Service) rowOf(ctx context.Context, fallback Company) (Company, error) {
	page, err := s.snapshot(ctx)
	if err != nil {
		return Company{}, err
	}

	for _, c := range page.Companies {
		if c.Source == fallback.Source && c.Board == fallback.Board {
			return c, nil
		}
	}

	return fallback, nil
}

// fallbackRow completes c with its status and its origin: curated when the data repo holds the target, else added.
func fallbackRow(c Company, k known, status string) Company {
	c.Status, c.Origin = status, OriginAdded

	if k.inBase {
		c.Origin = OriginCurated
	}

	return c
}

// SetSourceEnabled switches a configured source on or off as a pending change. Switching on a site whose company ids
// are hosts that the data disables is refused (host_site): the overlay ignores it, and the admin is told here.
func (s *Service) SetSourceEnabled(
	ctx context.Context, admin uuid.UUID, site string, enabled bool,
) (SourceState, error) {
	st, err := s.load(ctx)
	if err != nil {
		return SourceState{}, err
	}

	if err = checkSwitch(st.base, site, enabled); err != nil {
		return SourceState{}, err
	}

	action := actionSrcOff
	if enabled {
		action = actionSrcOn
	}

	so := settings.SourceOverride{Site: site, Enabled: enabled}
	entry := auditEntry(admin, action, targetSource, site, reasonChange)

	if _, err = s.inTx(
		ctx,
		entry,
		func(q *store.Queries) error { return storeSource(ctx, q, st.base, so, admin) },
	); err != nil {
		return SourceState{}, err
	}

	after, err := s.load(ctx)
	if err != nil {
		return SourceState{}, err
	}

	state := after.set.SiteStates()[site]

	return SourceState{Source: site, Enabled: state.Enabled, Note: state.Note}, nil
}

// checkSwitch refuses a site that is not configured, and a switch-on of a site whose ids are hosts that the data
// disables.
func checkSwitch(base *settings.Set, site string, enabled bool) error {
	sd, ok := base.Sites[site]

	switch {
	case !ok:
		return ErrNotFound
	case enabled && sd.CompanyHosts && sd.Attrs.Enabled != nil && !*sd.Attrs.Enabled:
		return ErrHostSite
	}

	return nil
}

// storeSource stores a source override, or deletes it when it equals what the data repo holds.
func storeSource(
	ctx context.Context, q *store.Queries, base *settings.Set, so settings.SourceOverride, admin uuid.UUID,
) error {
	if len(settings.Overlay{Sources: []settings.SourceOverride{so}}.Pending(base).Sources) == 0 {
		return q.DeleteSourceOverride(ctx, so.Site)
	}

	return q.UpsertSourceOverride(ctx, store.UpsertSourceOverrideParams{
		Source: so.Site, Enabled: so.Enabled, UpdatedBy: pgtype.UUID{Bytes: admin, Valid: true},
	})
}
