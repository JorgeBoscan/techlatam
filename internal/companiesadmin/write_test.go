package companiesadmin_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

// refused asserts that an action was refused with want and left no override and no audit row behind.
func refused(t *testing.T, r *rig, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}

	if n := r.overrides(t); n != 0 {
		t.Errorf("a refused action stored %d overrides", n)
	}

	if n := r.audits(t); n != 0 {
		t.Errorf("a refused action wrote %d audit rows", n)
	}
}

func TestAdd_StoresOneOverrideAndOneAuditRow(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	got, err := r.svc.Add(context.Background(), r.admin, "  New Co  ", "lever", "new-co")
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "New Co" || got.Origin != "added" || got.Status != "active" || !got.Pending {
		t.Errorf("row = %+v, want a pending active added company called New Co", got)
	}

	if n := r.count(
		t,
		`SELECT count(*) FROM company_overrides
		WHERE source = 'lever' AND board = 'new-co' AND enabled AND name = 'New Co'`,
	); n != 1 {
		t.Errorf("overrides = %d, want the one add", n)
	}

	if n := r.auditsOf(t, "company.add"); n != 1 || r.audits(t) != 1 {
		t.Errorf("audit rows = %d of %d, want exactly the one company.add", n, r.audits(t))
	}

	if n := r.count(
		t,
		"SELECT count(*) FROM admin_audit WHERE target_type = 'company' AND target_id = 'lever/new-co'",
	); n != 1 {
		t.Errorf("the audit row does not name the target lever/new-co")
	}
}

func TestAdd_RefusalsWriteNothing(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "lever", "known-co", "Known Co", "apply_link", nil, 0)
	ctx := context.Background()
	long := strings.Repeat("x", 201)

	cases := []struct {
		name, site, board, field string
		want                     error
	}{
		{"", "lever", "a", "name", nil},
		{"   ", "lever", "a", "name", nil},
		{long, "lever", "a", "name", nil},
		{"Bad\x07Name", "lever", "a", "name", nil},
		{"Co", "nonsense", "a", "source", nil},
		{"Co", "remoteok", "a", "source", nil}, // a board is not an ATS
		{"Co", "lever", "has space", "board", nil},
		{"Co", "lever", "../x", "board", nil},
		{"Co", "lever", "a/b", "board", nil},
		{"Co", "gem", "has.dot", "board", nil},                        // gem's pattern has no dot
		{"Co", "lever", "quetzal-labs", "", companiesadmin.ErrExists}, // the data holds it
		{"Co", "lever", "known-co", "", companiesadmin.ErrExists},     // a companies row
		{"Co", "greenhouse", "northwind-software", "", companiesadmin.ErrExists},
	}

	for _, c := range cases {
		_, err := r.svc.Add(ctx, r.admin, c.name, c.site, c.board)

		if c.want != nil {
			refused(t, r, err, c.want)

			continue
		}

		var inv *companiesadmin.InvalidError
		if !errors.As(err, &inv) || inv.Field != c.field {
			t.Errorf("Add(%q, %s, %s) error = %v, want invalid %s", c.name, c.site, c.board, err, c.field)
		}

		refused(t, r, err, err)
	}
}

// The host rule: no admin action may add a host to the fetch allowlist, so adding to a site whose company ids are hosts
// is refused, and nothing is stored or audited.
func TestAdd_TeamtailorAndWorkdayAreRefusedAsHostSites(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	for _, c := range [][2]string{
		{"teamtailor", "careers.evil.example"},
		{"workday", "evil.wd5.myworkdayjobs.com/Careers"},
		{"teamtailor", "careers"},
	} {
		_, err := r.svc.Add(context.Background(), r.admin, "Evil Co", c[0], c[1])
		refused(t, r, err, companiesadmin.ErrHostSite)
	}
}

func TestActivate_ADiscoveredCompanyBecomesActive(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "greenhouse", "found-co", "Found Co", "apply_link", nil, 0)

	got, err := r.svc.Activate(context.Background(), r.admin, "greenhouse", "found-co")
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "active" || got.Origin != "added" || !got.Pending || got.Name != "Found Co" {
		t.Errorf("row = %+v, want a pending active company named from its row", got)
	}

	if r.auditsOf(t, "company.activate") != 1 || r.audits(t) != 1 {
		t.Errorf("want exactly one company.activate audit row, have %d rows", r.audits(t))
	}
}

func TestActivate_Refusals(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	ctx := context.Background()

	_, err := r.svc.Activate(ctx, r.admin, "greenhouse", "no-such-co")
	refused(t, r, err, companiesadmin.ErrNotFound)

	// A discovered company on a site whose ids are hosts, and a curated one the data disabled there: host_site.
	r.company(t, "teamtailor", "careers.found.example", "Found", "apply_link", nil, 0)
	_, err = r.svc.Activate(ctx, r.admin, "teamtailor", "careers.found.example")
	refused(t, r, err, companiesadmin.ErrHostSite)

	r2 := newRig(t, loadSample(t, func(m fstest.MapFS) {
		p := "settings/companies/career-sites.yaml"
		m[p] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[p].Data),
			"match: [{ site: workday, id: arrayan.wd5.myworkdayjobs.com/Careers }]",
			"match: [{ site: workday, id: arrayan.wd5.myworkdayjobs.com/Careers }]\n  enabled: false", 1))}
	}))
	r2.company(t, "workday", "arrayan.wd5.myworkdayjobs.com/Careers", "Arrayan Systems", "manual", nil, 0)

	_, err = r2.svc.Activate(ctx, r2.admin, "workday", "arrayan.wd5.myworkdayjobs.com/Careers")
	refused(t, r2, err, companiesadmin.ErrHostSite)
}

func TestActivate_ABoardIdThatCannotBeAddedIsInvalid(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "gem", "has.dot", "Dotted", "apply_link", nil, 0)

	_, err := r.svc.Activate(context.Background(), r.admin, "gem", "has.dot")

	var inv *companiesadmin.InvalidError
	if !errors.As(err, &inv) || inv.Field != "board" {
		t.Errorf("error = %v, want invalid board", err)
	}

	if r.overrides(t) != 0 || r.audits(t) != 0 {
		t.Error("a refused activation wrote something")
	}
}

func TestDisable_ThenActivateSettlesTheOverride(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	yesterday := fixedNow.Add(-24 * time.Hour)
	r.company(t, "greenhouse", "northwind-software", "Northwind Software", "manual", &yesterday, 0)
	ctx := context.Background()

	got, err := r.svc.Disable(ctx, r.admin, "greenhouse", "northwind-software")
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "disabled" || !got.Pending || r.overrides(t) != 1 {
		t.Errorf("after Disable: %+v with %d overrides, want a pending disabled row", got, r.overrides(t))
	}

	got, err = r.svc.Activate(ctx, r.admin, "greenhouse", "northwind-software")
	if err != nil {
		t.Fatal(err)
	}

	if got.Status != "active" || got.Pending {
		t.Errorf("after Activate: %+v, want active and not pending", got)
	}

	if r.overrides(t) != 0 {
		t.Error("an override equal to the data was kept instead of deleted")
	}

	if r.auditsOf(t, "company.disable") != 1 || r.auditsOf(t, "company.activate") != 1 || r.audits(t) != 2 {
		t.Errorf("audit rows = %d, want one disable and one activate", r.audits(t))
	}
}

func TestDisable_WorksForAHostSiteAndRefusesUnknownTargets(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	ctx := context.Background()
	r.company(t, "workday", "arrayan.wd5.myworkdayjobs.com/Careers", "Arrayan Systems", "manual", nil, 0)

	got, err := r.svc.Disable(ctx, r.admin, "workday", "arrayan.wd5.myworkdayjobs.com/Careers")
	if err != nil || got.Status != "disabled" || !got.Pending {
		t.Fatalf("Disable of a Workday company = %+v, %v; want a pending disabled row", got, err)
	}

	r2 := newRig(t, loadSample(t, nil))
	_, err = r2.svc.Disable(ctx, r2.admin, "lever", "no-such-co")
	refused(t, r2, err, companiesadmin.ErrNotFound)
}

func TestDisable_ADiscoveredCompanyShowsDisabled(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "greenhouse", "found-co", "Found Co", "apply_link", nil, 0)

	got, err := r.svc.Disable(context.Background(), r.admin, "greenhouse", "found-co")
	if err != nil || got.Status != "disabled" || got.Pending {
		t.Errorf(
			"Disable of a discovered company = %+v, %v; want disabled and not pending (the data never held it)",
			got,
			err,
		)
	}
}

func TestSetSourceEnabled_SwitchesOffAndBackOn(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	ctx := context.Background()

	got, err := r.svc.SetSourceEnabled(ctx, r.admin, "lever", false)
	if err != nil || got.Enabled || got.Source != "lever" {
		t.Fatalf("switch off = %+v, %v", got, err)
	}

	if r.count(t, "SELECT count(*) FROM source_overrides WHERE source = 'lever' AND NOT enabled") != 1 {
		t.Error("the switch-off was not stored")
	}

	got, err = r.svc.SetSourceEnabled(ctx, r.admin, "lever", true)
	if err != nil || !got.Enabled {
		t.Fatalf("switch on = %+v, %v", got, err)
	}

	if r.overrides(t) != 0 {
		t.Error("a switch equal to the data was kept instead of deleted")
	}

	if r.auditsOf(t, "source.disable") != 1 || r.auditsOf(t, "source.enable") != 1 || r.audits(t) != 2 {
		t.Errorf("audit rows = %d, want one source.disable and one source.enable", r.audits(t))
	}
}

func TestSetSourceEnabled_UnknownSourceWritesNothing(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	_, err := r.svc.SetSourceEnabled(context.Background(), r.admin, "nonsense", true)
	refused(t, r, err, companiesadmin.ErrNotFound)
}

// The host rule for the source switch: the overlay ignores an enable of a site the data disables when its ids are
// hosts, and the API says so instead of pretending.
func TestSetSourceEnabled_AHostSiteTheDataDisablesCannotBeSwitchedOn(t *testing.T) {
	r := newRig(t, loadSample(t, func(m fstest.MapFS) {
		siteDisabled("workday")(m)
		siteDisabled("teamtailor")(m)
	}))

	for _, site := range []string{"workday", "teamtailor"} {
		_, err := r.svc.SetSourceEnabled(context.Background(), r.admin, site, true)
		refused(t, r, err, companiesadmin.ErrHostSite)
	}

	// Switching one off, and a site without host ids on, still work.
	if _, err := r.svc.SetSourceEnabled(context.Background(), r.admin, "gem", false); err != nil {
		t.Errorf("switching off a source: %v", err)
	}
}

func TestSetSourceEnabled_AFixedHostSiteTheDataDisablesCanBeSwitchedOn(t *testing.T) {
	r := newRig(t, loadSample(t, siteDisabled("lever")))

	got, err := r.svc.SetSourceEnabled(context.Background(), r.admin, "lever", true)
	if err != nil || !got.Enabled {
		t.Errorf("switch on = %+v, %v", got, err)
	}
}

// Example Labs is one data-repo entry with two matches (settings.Match has no enabled of its own), so a change to one
// of them could never settle there: refused up front, nothing written.
func TestDisableAndActivate_ACompanyWithSeveralMatchesIsRefused(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "lever", "examplelabs", "Example Labs", "manual", nil, 0)

	_, err := r.svc.Disable(context.Background(), r.admin, "lever", "examplelabs")
	refused(t, r, err, companiesadmin.ErrMultiMatch)

	_, err = r.svc.Activate(context.Background(), r.admin, "lever", "examplelabs")
	refused(t, r, err, companiesadmin.ErrMultiMatch)
}

// A curated company that has no companies row yet is answered with its real name and origin, not as an add.
func TestDisable_ACuratedCompanyWithoutARowKeepsItsNameAndOrigin(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	got, err := r.svc.Disable(context.Background(), r.admin, "lever", "quetzal-labs")
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Quetzal Labs" || got.Origin != companiesadmin.OriginCurated || got.Status != "disabled" {
		t.Errorf("row = %+v, want Quetzal Labs, curated, disabled", got)
	}
}
