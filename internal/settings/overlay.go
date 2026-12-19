package settings

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// overlayFile is the File of a company an admin added, for messages.
const overlayFile = "admin-overlay"

// maxOverlayNameLen is the longest name an added company may have (company_overrides.name).
const maxOverlayNameLen = 200

// boardIDPatterns are the ids an admin may add for a fixed-host ATS (v1-41): a board id is one path segment of the
// adapter's endpoint on its own fixed host, so it can never name another host. Gem's is the narrower one the company
// schema holds its vanity path to (no dot).
var boardIDPatterns = map[string]*regexp.Regexp{
	"greenhouse": regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`),
	"lever":      regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`),
	"ashby":      regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`),
	"gem":        regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`),
}

// CompanyOverride is a pending admin change to one company target (v1-41). Name is only read for a target the set
// does not hold (an add).
type CompanyOverride struct {
	Site, ID, Name string
	Enabled        bool
}

// SourceOverride is a pending admin change to one job site.
type SourceOverride struct {
	Site    string
	Enabled bool
}

// Overlay is the admin's pending changes, applied on top of a settings set by WithOverlay until the data repo holds
// them (Pending).
type Overlay struct {
	Companies []CompanyOverride
	Sources   []SourceOverride
}

// BoardIDPattern is the pattern a board id must match on site, and false for a site that has none (a board, or an ATS
// whose ids are hosts).
func BoardIDPattern(site string) (*regexp.Regexp, bool) {
	re, ok := boardIDPatterns[site]
	return re, ok
}

// Addable says whether an admin may add or enable a company on site that the set does not hold: the site is of kind
// ats, does not name hosts in its company ids (company_hosts), and has a board id pattern. Anything else could put a
// host on the fetch allowlist.
func (s *Set) Addable(site string) bool {
	_, known := BoardIDPattern(site)

	return known && s.fixedHostATS(site)
}

// fixedHostATS says whether site is a configured ats site whose company ids are not hosts.
func (s *Set) fixedHostATS(site string) bool {
	st, ok := s.Sites[site]

	return ok && st.Kind == siteKindATS && !st.CompanyHosts
}

// AddRule is the predicate WithOverlay takes: id is a valid board id on an addable site of s.
func (s *Set) AddRule() func(site, id string) bool {
	return func(site, id string) bool {
		re, ok := BoardIDPattern(site)
		return ok && s.fixedHostATS(site) && re.MatchString(id)
	}
}

// LoadOverlay reads both override tables.
func LoadOverlay(ctx context.Context, q *store.Queries) (Overlay, error) {
	var o Overlay

	companies, err := q.ListCompanyOverrides(ctx)
	if err != nil {
		return Overlay{}, fmt.Errorf("settings: reading the company overrides: %w", err)
	}

	for _, c := range companies {
		o.Companies = append(
			o.Companies,
			CompanyOverride{Site: c.Source, ID: c.Board, Name: c.Name.String, Enabled: c.Enabled},
		)
	}

	sources, err := q.ListSourceOverrides(ctx)
	if err != nil {
		return Overlay{}, fmt.Errorf("settings: reading the source overrides: %w", err)
	}

	for _, s := range sources {
		o.Sources = append(o.Sources, SourceOverride{Site: s.Source, Enabled: s.Enabled})
	}

	return o, nil
}

// applies says whether the override may change st. Switching on a company_hosts site the data disables is refused:
// its company ids are hosts, so that would put those hosts back on the fetch allowlist. A switch off always applies.
func (so SourceOverride) applies(st Site) bool {
	return !so.Enabled || !st.CompanyHosts || st.enabled()
}

// WithOverlay returns a copy of s with the overlay applied; s itself is never changed (AuthSource shares it across
// requests). The rules that keep an admin from widening what the service fetches:
//   - a source override changes a configured site only; an unknown site is ignored; switching on a company_hosts site
//     the data disables is ignored too (a switch off always works);
//   - a company override changes a configured target and wins over the data's own enabled for it, but never over a
//     disabled site (the kill switch wins);
//   - a target on a company_hosts site can only be switched off: its id is a host, so enabling one would put that
//     host on the fetch allowlist;
//   - a target the set does not hold is added only when it is enabled, has a name, sits on an ats site without
//     company_hosts, and mayAdd accepts its id (source.AddRule: the adapter's board id pattern). A nil mayAdd adds
//     nothing.
func (s *Set) WithOverlay(o Overlay, mayAdd func(site, id string) bool) *Set {
	c := *s
	c.Sites = maps.Clone(s.Sites)
	c.Companies = slices.Clone(s.Companies)
	c.byMatch = maps.Clone(s.byMatch)
	c.switched = maps.Clone(s.switched)

	if c.switched == nil {
		c.switched = map[match]bool{}
	}

	for _, so := range o.Sources {
		if st, ok := c.Sites[so.Site]; ok && so.applies(st) {
			on := so.Enabled
			st.Attrs.Enabled = &on // a new pointer: the shared set's own is never written through
			c.Sites[so.Site] = st
		}
	}

	for _, co := range o.Companies {
		c.applyCompany(co, mayAdd)
	}

	return &c
}

// applyCompany applies one company override to the copy c.
func (s *Set) applyCompany(co CompanyOverride, mayAdd func(site, id string) bool) {
	site, ok := s.Sites[co.Site]
	if !ok {
		return
	}

	m := match{co.Site, co.ID}
	if _, held := s.byMatch[m]; held {
		if !co.Enabled || !site.CompanyHosts {
			s.switched[m] = co.Enabled
		}

		return
	}

	if !addable(site, co, mayAdd) {
		return
	}

	s.byMatch[m] = len(s.Companies)
	s.Companies = append(s.Companies, Company{
		Name: co.Name, Match: []Match{{Site: co.Site, ID: co.ID}}, File: overlayFile,
	})
}

// addable says whether co may be added as a new target on site: enabled, named, on an ats site without company_hosts,
// with an id mayAdd accepts. Without these, an add could put a host on the fetch allowlist.
func addable(site Site, co CompanyOverride, mayAdd func(site, id string) bool) bool {
	named := co.Name != "" && utf8.RuneCountInString(co.Name) <= maxOverlayNameLen

	return co.Enabled && named && site.Kind == siteKindATS && !site.CompanyHosts && mayAdd != nil &&
		mayAdd(co.Site, co.ID)
}

// Pending returns the overrides that still change something against base, the set without the overlay: an add while
// the target is not in the set, and an enabled change while the data's own state differs. An override that cannot
// apply (an unknown site, an enable on a company_hosts site, a disable of a target the set does not hold) is not
// pending. Settled overrides are deleted when a set is activated.
func (o Overlay) Pending(base *Set) Overlay {
	var out Overlay

	for _, so := range o.Sources {
		if st, ok := base.Sites[so.Site]; ok && so.applies(st) && st.enabled() != so.Enabled {
			out.Sources = append(out.Sources, so)
		}
	}

	for _, co := range o.Companies {
		if co.pending(base) {
			out.Companies = append(out.Companies, co)
		}
	}

	return out
}

func (co CompanyOverride) pending(base *Set) bool {
	site, ok := base.Sites[co.Site]
	if !ok {
		return false
	}

	c, held := base.CompanyFor(co.Site, co.ID)
	if !held {
		return addable(site, co, base.AddRule()) // an add that could not apply is settled
	}

	if co.Enabled && site.CompanyHosts {
		return false
	}

	return (c.Attrs.Enabled == nil || *c.Attrs.Enabled) != co.Enabled
}

// enabled is the site entry's own enabled attribute (true when absent).
func (st Site) enabled() bool { return st.Attrs.Enabled == nil || *st.Attrs.Enabled }

// deleteSettledOverrides deletes every stored override that set already matches (not Pending against it). It runs in
// the activation's own transaction, so there is no moment when a settled override could undo the new data.
func deleteSettledOverrides(ctx context.Context, q *store.Queries, set *Set) error {
	o, err := LoadOverlay(ctx, q)
	if err != nil {
		return err
	}

	pending := o.Pending(set)

	for _, c := range o.Companies {
		if slices.ContainsFunc(
			pending.Companies,
			func(p CompanyOverride) bool { return p.Site == c.Site && p.ID == c.ID },
		) {
			continue
		}

		if err = q.DeleteCompanyOverride(
			ctx,
			store.DeleteCompanyOverrideParams{Source: c.Site, Board: c.ID},
		); err != nil {
			return fmt.Errorf("settings: deleting a settled company override: %w", err)
		}
	}

	return deleteSettledSources(ctx, q, o.Sources, pending.Sources)
}

func deleteSettledSources(ctx context.Context, q *store.Queries, all, pending []SourceOverride) error {
	for _, s := range all {
		if slices.ContainsFunc(pending, func(p SourceOverride) bool { return p.Site == s.Site }) {
			continue
		}

		if err := q.DeleteSourceOverride(ctx, s.Site); err != nil {
			return fmt.Errorf("settings: deleting a settled source override: %w", err)
		}
	}

	return nil
}
