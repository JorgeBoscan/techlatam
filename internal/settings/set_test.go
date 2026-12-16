package settings_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

func TestSet_Sites(t *testing.T) {
	s := layering(t)
	if _, ok := s.Site("lever"); !ok {
		t.Fatal("lever must exist")
	}
	if _, ok := s.Site("nope"); ok {
		t.Fatal("nope must not exist")
	}
	got := s.EnabledSites()
	if !slices.Equal(got, []string{"getonbrd", "greenhouse", "lever"}) {
		t.Fatalf("EnabledSites = %v (sorted)", got)
	}
}

func TestSet_TargetsOnlyEnabledATSCompanies(t *testing.T) {
	s := layering(t)
	ids := map[string]string{}
	for _, tg := range s.Targets("lever") {
		ids[tg.Company.Name] = tg.ID
	}
	want := map[string]string{"Example Labs": "examplelabs", "Cedro Data": "cedro-data", "Empty Co": "empty-co"}
	if len(ids) != len(want) {
		t.Fatalf("lever targets = %v, want %v (Paused Co is disabled)", ids, want)
	}
	for k, v := range want {
		if ids[k] != v {
			t.Errorf("%s -> %q, want %q", k, ids[k], v)
		}
	}
	if len(s.Targets("getonbrd")) != 0 {
		t.Fatal("a board is searched, not fetched per company: no targets")
	}
	if len(s.Targets("nope")) != 0 {
		t.Fatal("unknown site has no targets")
	}
}

// The site's own enabled: false is a kill switch: a company entry with
// enabled: true does not turn that site back on for itself.
func TestSet_DisabledSiteBeatsCompanyEnabled(t *testing.T) {
	fsys := edit(t, leverRel, "kind: ats", "kind: ats\nenabled: false")
	old := string(fsys[companyRel].Data)
	const from = "- name: Cedro Data\n  match: [{ site: lever, id: cedro-data }]"
	if !strings.Contains(old, from) {
		t.Fatalf("%s has no %q", companyRel, from)
	}
	fsys[companyRel].Data = []byte(strings.Replace(old, from, from+"\n  enabled: true", 1))
	s := mustLoad(t, fsys)
	for _, tg := range s.Targets("lever") {
		t.Errorf("disabled lever still yields target %s/%s", tg.Company.Name, tg.ID)
	}
	e, err := s.Resolve("lever", "cedro-data")
	if err != nil {
		t.Fatal(err)
	}
	if e.IsEnabled() {
		t.Error("IsEnabled must be false when any layer set enabled: false")
	}
	if slices.Contains(s.EnabledSites(), "lever") {
		t.Error("lever must not be an enabled site")
	}
}

func TestSet_CompanyFor(t *testing.T) {
	s := layering(t)
	for _, c := range [][2]string{{"lever", "examplelabs"}, {"getonbrd", "1234"}} {
		got, ok := s.CompanyFor(c[0], c[1])
		if !ok || got.Name != "Example Labs" {
			t.Errorf("CompanyFor(%v) = %q, %v", c, got.Name, ok)
		}
	}
	if _, ok := s.CompanyFor("lever", "nobody"); ok {
		t.Fatal("no entry for nobody")
	}
}

func TestSet_MaxActiveUsers(t *testing.T) {
	n, capped := layering(t).MaxActiveUsers()
	if n != 500 || !capped {
		t.Fatalf("MaxActiveUsers = %d, %v", n, capped)
	}
	m := layeringFS(t)
	m["settings/global.yaml"].Data = []byte(
		strings.ReplaceAll(string(m["settings/global.yaml"].Data), "max_active_users: 500\n", ""),
	)
	if n, capped := mustLoad(t, m).MaxActiveUsers(); capped || n != 0 {
		t.Fatalf("absent: MaxActiveUsers = %d, %v, want 0, false", n, capped)
	}
	m["settings/global.yaml"].Data = append(m["settings/global.yaml"].Data, []byte("max_active_users: 0\n")...)
	if n, capped := mustLoad(t, m).MaxActiveUsers(); !capped || n != 0 {
		t.Fatalf("zero is a cap of zero: MaxActiveUsers = %d, %v", n, capped)
	}
}

func TestSet_IsAdminEmail(t *testing.T) {
	s := layering(t)
	for arg, want := range map[string]bool{
		"dev-admin@example.test":     true,
		"  Dev-Admin@Example.TEST  ": true,
		"other@example.test":         false,
		"":                           false,
	} {
		if got := s.IsAdminEmail(arg); got != want {
			t.Errorf("IsAdminEmail(%q) = %v, want %v", arg, got, want)
		}
	}
	for _, body := range []string{"", "admin_emails: []\n"} {
		m := layeringFS(t)
		g := strings.ReplaceAll(
			string(m["settings/global.yaml"].Data),
			"admin_emails: [dev-admin@example.test]\n",
			body,
		)
		m["settings/global.yaml"].Data = []byte(g)
		if mustLoad(t, m).IsAdminEmail("dev-admin@example.test") {
			t.Fatalf("absent or empty admin_emails (%q) means no admins", body)
		}
	}
}

// Set.Files is what WP03 stores and Set.FS is what the other loaders read.
func TestSet_FilesAndFS(t *testing.T) {
	s := layering(t)
	raw, ok := s.Files["settings/sites/lever.yaml"]
	if !ok || !strings.HasPrefix(string(raw), "{") {
		t.Fatalf("Files must hold parsed JSON, got %q", raw)
	}
	if _, ok := s.Files["README.md"]; ok {
		t.Fatal("only data files are kept")
	}
	got, err := fs.ReadFile(s.FS(), "geo/regions.yaml")
	if err != nil || len(got) == 0 {
		t.Fatalf("FS read: %v", err)
	}
}

// R-2: there is no settings cache and no poller. Services read the active set
// from the store at the start of each run and each refresh, so "within 60
// seconds" (FR-016, NFR-001) holds with nothing to expire. A future service
// that caches the active set breaks that promise: it must re-read within 60
// seconds or not cache at all. This package keeps no package-level state that
// outlives a Load, which the test below checks by loading twice and mutating
// one set's result.
func TestRule_CachedSettingsReReadWithin60s(t *testing.T) {
	a, b := layering(t), layering(t)
	a.Files["settings/global.yaml"] = nil
	a.Companies[0].Name = "changed"
	if b.Files["settings/global.yaml"] == nil || b.Companies[0].Name == "changed" {
		t.Fatal("two loads share state: this package must not cache")
	}
}

// enabled: false is final across layers (spec FR-002 exception): a global false
// is not turned back on by a site's or a company's enabled: true.
func TestSet_GlobalDisabledIsFinal(t *testing.T) {
	fsys := edit(t, globalRel, "defaults:\n", "defaults:\n  enabled: false\n")
	replace := func(rel, from, to string) {
		t.Helper()
		old := string(fsys[rel].Data)
		if !strings.Contains(old, from) {
			t.Fatalf("%s has no %q", rel, from)
		}
		fsys[rel].Data = []byte(strings.Replace(old, from, to, 1))
	}
	replace(leverRel, "kind: ats", "kind: ats\nenabled: true")
	replace(companyRel, "- name: Cedro Data\n  match: [{ site: lever, id: cedro-data }]",
		"- name: Cedro Data\n  match: [{ site: lever, id: cedro-data }]\n  enabled: true")
	s := mustLoad(t, fsys)

	site, err := s.Resolve("lever", "")
	if err != nil {
		t.Fatal(err)
	}
	if site.IsEnabled() || site.Enabled.Layer != "global" {
		t.Errorf("lever: enabled=%v layer=%q, want disabled by global", site.IsEnabled(), site.Enabled.Layer)
	}
	company, err := s.Resolve("lever", "cedro-data")
	if err != nil {
		t.Fatal(err)
	}
	if company.IsEnabled() || company.Enabled.Layer != "global" {
		t.Errorf("company: enabled=%v layer=%q, want disabled by global", company.IsEnabled(), company.Enabled.Layer)
	}
	if got := s.EnabledSites(); len(got) != 0 {
		t.Errorf("EnabledSites = %v, want none", got)
	}
	if got := s.Targets("lever"); len(got) != 0 {
		t.Errorf("Targets(lever) = %v, want none", got)
	}
}

// v1-25 FR-007: a site's note reaches the admin views only while the site is disabled.
func TestSet_SiteStatesKeepTheNoteOnlyForADisabledSite(t *testing.T) {
	on := mustLoad(t, edit(t, leverRel, "kind: ats", "kind: ats\nnote: why it was once off"))
	if st := on.SiteStates()["lever"]; !st.Enabled || st.Note != "" {
		t.Errorf("enabled lever = %+v, want enabled with no note", st)
	}

	off := mustLoad(
		t,
		edit(t, leverRel, "kind: ats", "kind: ats\nenabled: false\nnote: Paused while terms are reviewed"),
	)
	if st := off.SiteStates()["lever"]; st.Enabled || st.Note != "Paused while terms are reviewed" {
		t.Errorf("disabled lever = %+v, want disabled with its note", st)
	}

	if st := off.SiteStates()["greenhouse"]; !st.Enabled {
		t.Errorf("greenhouse = %+v, want enabled", st)
	}
}

// The schema holds the note to 1..200 plain characters.
func TestSet_SiteNoteIsHeldToTheSchema(t *testing.T) {
	for name, note := range map[string]string{"empty": `""`, "too long": strings.Repeat("a", 201)} {
		if _, err := load(t, edit(t, leverRel, "kind: ats", "kind: ats\nnote: "+note)); err == nil {
			t.Errorf("a %s note was accepted, want a schema error", name)
		}
	}

	if _, err := load(t, edit(t, leverRel, "kind: ats", "kind: ats\nnote: "+strings.Repeat("a", 200))); err != nil {
		t.Errorf("a 200-character note was refused: %v", err)
	}
}
