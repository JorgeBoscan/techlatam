package settings_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// withEdit returns a copy of m with old replaced by repl in one file; the edit must match.
func withEdit(t *testing.T, m fstest.MapFS, file, old, repl string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = v
	}
	raw := string(m[file].Data)
	if !strings.Contains(raw, old) {
		t.Fatalf("%s has no %q", file, old)
	}
	out[file] = &fstest.MapFile{Data: []byte(strings.Replace(raw, old, repl, 1))}
	return out
}

// sample is /data-sample as a loaded set.
func sample(t *testing.T) *settings.Set { return mustLoad(t, sampleFS(t)) }

func targetIDs(s *settings.Set, site string) []string {
	ids := make([]string, 0, len(s.Companies))
	for _, tg := range s.Targets(site) {
		ids = append(ids, tg.ID)
	}
	return ids
}

func TestWithOverlay_SourceOverrides(t *testing.T) {
	// lever is switched off in the data; greenhouse is on.
	base := mustLoad(t, withEdit(t, sampleFS(t), "settings/sites/lever.yaml", "kind: ats", "kind: ats\nenabled: false"))
	o := settings.Overlay{Sources: []settings.SourceOverride{
		{Site: "greenhouse", Enabled: false},
		{Site: "lever", Enabled: true},
		{Site: "nonesuch", Enabled: true},
	}}

	got := base.WithOverlay(o, source.AddRule(base))

	enabled := got.EnabledSites()
	if slices.Contains(enabled, "greenhouse") || !slices.Contains(enabled, "lever") {
		t.Errorf("EnabledSites = %v, want lever on and greenhouse off", enabled)
	}
	if _, ok := got.Site("nonesuch"); ok {
		t.Error("an unknown site was created by an override")
	}
	if !slices.Contains(base.EnabledSites(), "greenhouse") || slices.Contains(base.EnabledSites(), "lever") {
		t.Errorf("the base set changed: %v", base.EnabledSites())
	}
}

func TestWithOverlay_CompanyOverrides(t *testing.T) {
	base := sample(t)
	add := func(base *settings.Set, o settings.Overlay) *settings.Set {
		return base.WithOverlay(o, source.AddRule(base))
	}

	t.Run("disable a configured target", func(t *testing.T) {
		got := add(
			base,
			settings.Overlay{Companies: []settings.CompanyOverride{{Site: "greenhouse", ID: "northwind-software"}}},
		)
		if slices.Contains(targetIDs(got, "greenhouse"), "northwind-software") {
			t.Error("Northwind is still a target")
		}
		if e, _ := got.Resolve("greenhouse", "northwind-software"); e.IsEnabled() {
			t.Error("Resolve still says Northwind is enabled")
		}
	})
	t.Run("disable one match of a company keeps its other match", func(t *testing.T) {
		got := add(base, settings.Overlay{Companies: []settings.CompanyOverride{{Site: "lever", ID: "examplelabs"}}})
		if e, _ := got.Resolve("getonbrd", "1234"); !e.IsEnabled() {
			t.Error("disabling the lever match disabled the getonbrd match")
		}
		if slices.Contains(targetIDs(got, "lever"), "examplelabs") {
			t.Error("examplelabs on lever is still a target")
		}
	})
	t.Run("enable a target the data disables", func(t *testing.T) {
		if slices.Contains(targetIDs(base, "ashby"), "paused-co") {
			t.Fatal("control: Paused Co is a target without the overlay")
		}
		got := add(
			base,
			settings.Overlay{Companies: []settings.CompanyOverride{{Site: "ashby", ID: "paused-co", Enabled: true}}},
		)
		if !slices.Contains(targetIDs(got, "ashby"), "paused-co") {
			t.Error("Paused Co is not a target after its enable override")
		}
	})
	t.Run("an enable never beats a disabled site", func(t *testing.T) {
		o := settings.Overlay{
			Sources:   []settings.SourceOverride{{Site: "ashby", Enabled: false}},
			Companies: []settings.CompanyOverride{{Site: "ashby", ID: "paused-co", Enabled: true}},
		}
		if got := add(base, o); len(got.Targets("ashby")) != 0 {
			t.Errorf("a disabled site still has targets: %v", targetIDs(got, "ashby"))
		}
	})
	t.Run("an added Greenhouse target", func(t *testing.T) {
		got := add(base, settings.Overlay{Companies: []settings.CompanyOverride{
			{Site: "greenhouse", ID: "new-board", Name: "New Board Inc", Enabled: true},
		}})
		var found bool
		for _, tg := range got.Targets("greenhouse") {
			if tg.ID == "new-board" && tg.Company.Name == "New Board Inc" {
				found = true
			}
		}
		if !found {
			t.Fatalf("the added target is missing: %v", targetIDs(got, "greenhouse"))
		}
		if c, ok := got.CompanyFor("greenhouse", "new-board"); !ok || c.Name != "New Board Inc" {
			t.Errorf("CompanyFor = %+v, %v", c, ok)
		}
	})
}

// Every row here must change nothing: a site that is not an addable ATS, an id that is not a board id, no predicate.
func TestWithOverlay_RefusedAdds(t *testing.T) {
	base := sample(t)
	for name, c := range map[string]settings.CompanyOverride{
		"company_hosts site":  {Site: "teamtailor", ID: "evil.example", Name: "Evil", Enabled: true},
		"workday":             {Site: "workday", ID: "x.wd1.myworkdayjobs.com/S", Name: "X", Enabled: true},
		"board site":          {Site: "getonbrd", ID: "999", Name: "X", Enabled: true},
		"unknown site":        {Site: "nonesuch", ID: "x", Name: "X", Enabled: true},
		"slash in id":         {Site: "greenhouse", ID: "a/b", Name: "X", Enabled: true},
		"host in id":          {Site: "lever", ID: "evil.com/x", Name: "X", Enabled: true},
		"dot dot":             {Site: "ashby", ID: "..", Name: "X", Enabled: true},
		"a disable of unseen": {Site: "greenhouse", ID: "unseen", Name: "X"},
	} {
		t.Run(name, func(t *testing.T) {
			got := base.WithOverlay(settings.Overlay{Companies: []settings.CompanyOverride{c}}, source.AddRule(base))
			if len(got.Companies) != len(base.Companies) {
				t.Errorf("the overlay added %d companies", len(got.Companies)-len(base.Companies))
			}
			if _, ok := got.CompanyFor(c.Site, c.ID); ok {
				t.Error("the target is indexed")
			}
		})
	}
	t.Run("no predicate adds nothing", func(t *testing.T) {
		c := settings.CompanyOverride{Site: "greenhouse", ID: "new-board", Name: "X", Enabled: true}
		if got := base.WithOverlay(
			settings.Overlay{Companies: []settings.CompanyOverride{c}},
			nil,
		); len(
			got.Companies,
		) != len(
			base.Companies,
		) {
			t.Error("a nil predicate allowed an add")
		}
	})
}

// A company_hosts site's targets can only be switched off by an override.
func TestWithOverlay_CompanyHostsSitesOnlyDisable(t *testing.T) {
	data := withEdit(t, sampleFS(t), "settings/companies/career-sites.yaml",
		"match: [{ site: teamtailor, id: careers.ceiba-studio.example }]",
		"match: [{ site: teamtailor, id: careers.ceiba-studio.example }]\n  enabled: false")
	base := mustLoad(t, data)
	if len(base.Targets("teamtailor")) != 0 {
		t.Fatalf("control: Ceiba should be disabled: %v", targetIDs(base, "teamtailor"))
	}
	enable := settings.Overlay{Companies: []settings.CompanyOverride{
		{Site: "teamtailor", ID: "careers.ceiba-studio.example", Enabled: true},
	}}
	if got := base.WithOverlay(enable, source.AddRule(base)); len(got.Targets("teamtailor")) != 0 {
		t.Errorf("an enable override re-enabled a company_hosts target: %v", targetIDs(got, "teamtailor"))
	}

	open := sample(t)
	disable := settings.Overlay{
		Companies: []settings.CompanyOverride{{Site: "workday", ID: "arrayan.wd5.myworkdayjobs.com/Careers"}},
	}
	if got := open.WithOverlay(disable, source.AddRule(open)); len(got.Targets("workday")) != 0 {
		t.Errorf("a disable on a company_hosts site did not work: %v", targetIDs(got, "workday"))
	}
}

// The fetch allowlist (LimitsFrom's CompanyHosts) never grows from an override, on any path: the predicate here
// allows everything, so only the settings package's own rule can hold.
func TestWithOverlay_NeverChangesCompanyHosts(t *testing.T) {
	data := withEdit(t, sampleFS(t), "settings/companies/career-sites.yaml",
		"match: [{ site: teamtailor, id: careers.ceiba-studio.example }]",
		"match: [{ site: teamtailor, id: careers.ceiba-studio.example }]\n  enabled: false")
	// The data also switches workday off, and the overlay tries to switch it on.
	data = withEdit(
		t,
		data,
		"settings/sites/workday.yaml",
		"company_hosts: true",
		"company_hosts: true\nenabled: false",
	)
	base := mustLoad(t, data)
	o := settings.Overlay{
		Sources: []settings.SourceOverride{{Site: "workday", Enabled: true}},
		Companies: []settings.CompanyOverride{
			{Site: "teamtailor", ID: "evil.example", Name: "Evil", Enabled: true},
			{Site: "teamtailor", ID: "careers.ceiba-studio.example", Enabled: true},
			{Site: "workday", ID: "evil.wd1.myworkdayjobs.com/S", Name: "Evil", Enabled: true},
			{Site: "workday", ID: "another.example", Name: "Evil", Enabled: true},
		},
	}
	permissive := func(string, string) bool { return true }

	want, err := source.LimitsFrom(base)
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]*settings.Set{
		"permissive predicate": base.WithOverlay(o, permissive),
		"the real rule":        base.WithOverlay(o, source.AddRule(base)),
	} {
		lim, err := source.LimitsFrom(got)
		if err != nil {
			t.Fatal(err)
		}
		for _, site := range []string{"teamtailor", "workday"} {
			w, _ := want.Lookup(site)
			g, _ := lim.Lookup(site)
			if !slices.Equal(w.CompanyHosts, g.CompanyHosts) {
				t.Errorf("%s: %s CompanyHosts = %v, want %v", name, site, g.CompanyHosts, w.CompanyHosts)
			}
		}
	}
}

// A source switch off works on a company_hosts site; a switch on is refused only while the data disables the site.
func TestWithOverlay_SourceSwitchOnCompanyHostsSites(t *testing.T) {
	on := sample(t)
	off := settings.Overlay{Sources: []settings.SourceOverride{{Site: "workday", Enabled: false}}}
	if slices.Contains(on.WithOverlay(off, nil).EnabledSites(), "workday") {
		t.Error("a switch off did not work on a company_hosts site")
	}
	base := mustLoad(t, withEdit(t, sampleFS(t), "settings/sites/workday.yaml", "company_hosts: true",
		"company_hosts: true\nenabled: false"))
	enable := settings.Overlay{Sources: []settings.SourceOverride{{Site: "workday", Enabled: true}}}
	if slices.Contains(base.WithOverlay(enable, nil).EnabledSites(), "workday") {
		t.Error("a switch on re-enabled a company_hosts site the data disables")
	}
	if p := enable.Pending(base); len(p.Sources) != 0 {
		t.Errorf("the refused switch on is pending: %v", p.Sources)
	}
}

// AuthSource shares one cached set across requests: an overlay must leave it as it was.
func TestWithOverlay_NeverMutatesTheBaseSet(t *testing.T) {
	base := sample(t)
	companies, sites := len(base.Companies), base.EnabledSites()
	greenhouse := targetIDs(base, "greenhouse")
	o := settings.Overlay{
		Sources: []settings.SourceOverride{{Site: "greenhouse"}},
		Companies: []settings.CompanyOverride{
			{Site: "greenhouse", ID: "northwind-software"},
			{Site: "lever", ID: "new-board", Name: "N", Enabled: true},
			{Site: "ashby", ID: "paused-co", Enabled: true},
		},
	}

	_ = base.WithOverlay(o, source.AddRule(base))

	if len(base.Companies) != companies || !slices.Equal(base.EnabledSites(), sites) ||
		!slices.Equal(
			targetIDs(base, "greenhouse"),
			greenhouse,
		) || slices.Contains(targetIDs(base, "lever"), "new-board") ||
		slices.Contains(targetIDs(base, "ashby"), "paused-co") {
		t.Error("WithOverlay changed the set it was called on")
	}
}

func TestOverlay_Pending(t *testing.T) {
	base := sample(t)
	o := settings.Overlay{
		Sources: []settings.SourceOverride{
			{Site: "greenhouse", Enabled: false}, // differs: pending
			{Site: "lever", Enabled: true},       // already on: settled
			{Site: "nonesuch"},                   // unknown: nothing to apply
		},
		Companies: []settings.CompanyOverride{
			{Site: "greenhouse", ID: "northwind-software"},                     // disable an enabled target: pending
			{Site: "greenhouse", ID: "cedro-data", Enabled: true},              // already on: settled
			{Site: "ashby", ID: "paused-co", Enabled: true},                    // the data disables it: pending
			{Site: "ashby", ID: "paused-co-2", Name: "P", Enabled: true},       // not in the set: an add, pending
			{Site: "greenhouse", ID: "unseen"},                                 // disable of nothing: settled
			{Site: "teamtailor", ID: "evil.example", Name: "E", Enabled: true}, // cannot apply: not pending
			{Site: "greenhouse", ID: "a/b", Name: "E", Enabled: true},          // not a board id: cannot apply, settled
			{Site: "greenhouse", ID: "nameless", Enabled: true},                // no name: cannot apply, settled
		},
	}

	got := o.Pending(base)

	sites, companies := make([]string, 0, len(got.Sources)), make([]string, 0, len(got.Companies))
	for _, s := range got.Sources {
		sites = append(sites, s.Site)
	}
	for _, c := range got.Companies {
		companies = append(companies, c.Site+"/"+c.ID)
	}
	if !slices.Equal(sites, []string{"greenhouse"}) {
		t.Errorf("pending sources = %v, want [greenhouse]", sites)
	}
	want := []string{"greenhouse/northwind-software", "ashby/paused-co", "ashby/paused-co-2"}
	if !slices.Equal(companies, want) {
		t.Errorf("pending companies = %v, want %v", companies, want)
	}
}

// A new set that already holds an override's change settles it: the row is deleted in the activation, so it can never
// undo a later data change; one that still differs stays.
func TestActivate_DeletesSettledOverrides(t *testing.T) {
	st, pool := storeFor(t)
	ctx := context.Background()
	q := store.New(pool)
	admin := pgtype.UUID{Bytes: uuid.New(), Valid: true}

	if _, err := st.Activate(ctx, sampleFS(t), "local:a", "cli:test", "settings.load"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []store.UpsertCompanyOverrideParams{
		{Source: "greenhouse", Board: "northwind-software", Enabled: false, UpdatedBy: admin}, // settled below
		{Source: "lever", Board: "quetzal-labs", Enabled: false, UpdatedBy: admin},            // still differs
		{
			Source: "greenhouse", Board: "added-co", Enabled: true, UpdatedBy: admin,
			Name: pgtype.Text{String: "Added", Valid: true},
		},
	} {
		if err := q.UpsertCompanyOverride(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []store.UpsertSourceOverrideParams{
		{Source: "greenhouse", Enabled: true, UpdatedBy: admin}, // already on in the data: settled
		{Source: "lever", Enabled: false, UpdatedBy: admin},     // still differs
	} {
		if err := q.UpsertSourceOverride(ctx, s); err != nil {
			t.Fatal(err)
		}
	}

	next := withEdit(t, sampleFS(t), "settings/companies/sample.yaml",
		"match: [{ site: greenhouse, id: northwind-software }]",
		"match: [{ site: greenhouse, id: northwind-software }]\n  enabled: false")
	res, err := st.Activate(ctx, next, "local:b", "cli:test", "settings.refresh")
	if err != nil || res.Outcome != settings.OutcomeActivated {
		t.Fatalf("Activate = %+v, %v", res, err)
	}

	o, err := settings.LoadOverlay(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	companies := make([]string, 0, len(o.Companies))
	for _, c := range o.Companies {
		companies = append(companies, c.Site+"/"+c.ID)
	}
	sites := make([]string, 0, len(o.Sources))
	for _, s := range o.Sources {
		sites = append(sites, s.Site)
	}
	// Northwind is settled (the data now disables it); the add stays until the data holds it.
	if !slices.Equal(companies, []string{"greenhouse/added-co", "lever/quetzal-labs"}) ||
		!slices.Equal(sites, []string{"lever"}) {
		t.Errorf("overrides after activation: companies %v sources %v", companies, sites)
	}
}

// The deletion is part of the activation's transaction: an activation that fails after it (here the audit write)
// rolls it back, and the settled override is still there.
func TestActivate_AFailedActivationKeepsTheOverrides(t *testing.T) {
	st, pool := storeFor(t)
	ctx := context.Background()
	q := store.New(pool)
	if _, err := st.Activate(ctx, sampleFS(t), "local:a", "cli:test", "settings.load"); err != nil {
		t.Fatal(err)
	}
	err := q.UpsertCompanyOverride(ctx, store.UpsertCompanyOverrideParams{
		Source:    "greenhouse",
		Board:     "northwind-software",
		Enabled:   false,
		UpdatedBy: pgtype.UUID{Bytes: uuid.New(), Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `ALTER TABLE admin_audit RENAME COLUMN reason TO reason_gone`); err != nil {
		t.Fatal(err)
	}

	next := withEdit(t, sampleFS(t), "settings/companies/sample.yaml",
		"match: [{ site: greenhouse, id: northwind-software }]",
		"match: [{ site: greenhouse, id: northwind-software }]\n  enabled: false")
	if _, err = st.Activate(ctx, next, "local:b", "cli:test", "settings.refresh"); err == nil {
		t.Fatal("control: the activation succeeded although its audit row could not be written")
	}
	if n := count(t, pool, `SELECT count(*) FROM company_overrides`); n != 1 {
		t.Errorf("%d overrides after a failed activation, want 1 (the deletion must roll back with it)", n)
	}
}
