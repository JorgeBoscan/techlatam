package settings_test

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// A present empty list is a value; an absent key is not (spec edge case).
func TestAttrs_PresentEmptyVersusAbsent(t *testing.T) {
	var a settings.Attrs
	if err := yaml.Unmarshal([]byte("exclude_title_keywords: []\nmax_age_days: 0\n"), &a); err != nil {
		t.Fatal(err)
	}
	if a.ExcludeTitleKeywords == nil || len(*a.ExcludeTitleKeywords) != 0 {
		t.Fatalf("present [] must decode to a non-nil empty list, got %v", a.ExcludeTitleKeywords)
	}
	if a.ExcludeDepartments != nil || a.Enabled != nil {
		t.Fatal("absent keys must stay nil")
	}
	if a.MaxAgeDays == nil || *a.MaxAgeDays != 0 {
		t.Fatal("a present zero must be a value, not absent")
	}
}

func values(l settings.List[string]) []string { return slices.Clone(l.Values()) }

func layersOf(l settings.List[string]) map[string]settings.Layer {
	out := map[string]settings.Layer{}
	for _, it := range l.Items {
		out[it.Value] = it.Layer
	}
	return out
}

func resolve(t *testing.T, s *settings.Set, site, id string) settings.Effective {
	t.Helper()
	e, err := s.Resolve(site, id)
	if err != nil {
		t.Fatalf("Resolve(%s, %s): %v", site, id, err)
	}
	return e
}

// US1 #1: a company with no entry gets the job site's value, layer job site.
func TestResolve_SiteOnlyWhenNoCompanyEntry(t *testing.T) {
	e := resolve(t, layering(t), "lever", "nobody")
	if got := values(e.AllowedWorkModes); !slices.Equal(got, []string{"remote"}) {
		t.Fatalf("allowed_work_modes = %v", got)
	}
	if e.AllowedWorkModes.Layer != settings.LayerSite {
		t.Fatalf("layer = %q, want %q", e.AllowedWorkModes.Layer, settings.LayerSite)
	}
}

// US1 #2: a company list replaces the job site's, layer company.
func TestResolve_CompanyReplacesSite(t *testing.T) {
	e := resolve(t, layering(t), "lever", "examplelabs")
	if got := values(e.AllowedWorkModes); !slices.Equal(got, []string{"remote", "hybrid"}) {
		t.Fatalf("allowed_work_modes = %v", got)
	}
	if e.AllowedWorkModes.Layer != settings.LayerCompany {
		t.Fatalf("layer = %q", e.AllowedWorkModes.Layer)
	}
}

// US1 #3: add_X appends; the layer is per item, so a skip on "manager" reports
// company and one on "intern" reports job site. Another company has no manager.
func TestResolve_AddAppendsWithPerItemLayer(t *testing.T) {
	s := layering(t)
	e := resolve(t, s, "lever", "examplelabs")
	if got := values(e.ExcludeTitleKeywords); !slices.Equal(got, []string{"spam", "intern", "manager"}) {
		t.Fatalf("exclude_title_keywords = %v (order is global, site, company)", got)
	}
	want := map[string]settings.Layer{
		"spam": settings.LayerGlobal, "intern": settings.LayerSite, "manager": settings.LayerCompany,
	}
	for k, l := range layersOf(e.ExcludeTitleKeywords) {
		if want[k] != l {
			t.Errorf("%q layer = %q, want %q", k, l, want[k])
		}
	}
	other := resolve(t, s, "lever", "nobody")
	if slices.Contains(values(other.ExcludeTitleKeywords), "manager") {
		t.Fatal("another company must not get manager")
	}
}

// Edge case: add_X on a job-site entry appends to the global list.
func TestResolve_SiteLevelAdd(t *testing.T) {
	e := resolve(t, layering(t), "lever", "nobody")
	if got := values(e.ExcludeDescriptionKeywords); !slices.Equal(got, []string{"scam", "pyramid"}) {
		t.Fatalf("exclude_description_keywords = %v", got)
	}
	l := layersOf(e.ExcludeDescriptionKeywords)
	if l["scam"] != settings.LayerGlobal || l["pyramid"] != settings.LayerSite {
		t.Fatalf("layers = %v", l)
	}
}

// US1 #4: X without add_ replaces the lower layers.
func TestResolve_ListWithoutAddReplaces(t *testing.T) {
	e := resolve(t, layering(t), "lever", "cedro-data")
	if got := values(e.ExcludeTitleKeywords); !slices.Equal(got, []string{"sales"}) {
		t.Fatalf("exclude_title_keywords = %v", got)
	}
	if e.ExcludeTitleKeywords.Layer != settings.LayerCompany {
		t.Fatalf("layer = %q", e.ExcludeTitleKeywords.Layer)
	}
}

// Edge case: an empty list is present (and replaces), absent inherits.
func TestResolve_EmptyListIsPresentAbsentInherits(t *testing.T) {
	s := layering(t)
	e := resolve(t, s, "lever", "empty-co")
	if !e.ExcludeTitleKeywords.Set || len(e.ExcludeTitleKeywords.Items) != 0 {
		t.Fatalf("empty-co: want present and empty, got %+v", e.ExcludeTitleKeywords)
	}
	if e.ExcludeTitleKeywords.Layer != settings.LayerCompany {
		t.Fatalf("layer = %q", e.ExcludeTitleKeywords.Layer)
	}
	n := resolve(t, s, "lever", "nobody")
	if n.ExcludeDepartments.Set {
		t.Fatal("an attribute nobody sets must be absent")
	}
}

// US1 #5: one company entry, matched on two job sites, gives the same company settings on both.
func TestResolve_SameCompanyOnTwoSites(t *testing.T) {
	s := layering(t)
	a := resolve(t, s, "lever", "examplelabs")
	b := resolve(t, s, "getonbrd", "1234")
	if a.CompanyName != "Example Labs" || b.CompanyName != "Example Labs" {
		t.Fatalf("company names: %q, %q", a.CompanyName, b.CompanyName)
	}
	if got := values(b.AllowedWorkModes); !slices.Equal(got, []string{"remote", "hybrid"}) {
		t.Fatalf("getonbrd allowed_work_modes = %v", got)
	}
	if !slices.Contains(values(b.ExcludeTitleKeywords), "manager") {
		t.Fatal("manager must apply on Get on Board too")
	}
}

// US1 #8: enabled: false on a company is its own layer value.
func TestResolve_CompanyDisabled(t *testing.T) {
	e := resolve(t, layering(t), "lever", "paused-co")
	if e.IsEnabled() || e.Enabled.Layer != settings.LayerCompany {
		t.Fatalf("enabled = %+v", e.Enabled)
	}
	if !resolve(t, layering(t), "lever", "nobody").IsEnabled() {
		t.Fatal("absent enabled means enabled")
	}
}

func TestResolve_GlobalScalarsMapsAndWords(t *testing.T) {
	e := resolve(t, layering(t), "lever", "nobody")
	if !e.MaxAgeDays.Set || e.MaxAgeDays.Value != 90 || e.MaxAgeDays.Layer != settings.LayerGlobal {
		t.Fatalf("max_age_days = %+v", e.MaxAgeDays)
	}
	if r := e.Regions.Items["Andes"]; !slices.Equal(r.Value, []string{"CO", "PE"}) || r.Layer != settings.LayerGlobal {
		t.Fatalf("regions = %+v", e.Regions)
	}
	if len(e.Words.Remote["es"]) == 0 {
		t.Fatal("words must reach Effective")
	}
}

func TestResolve_UnknownSiteIsAnError(t *testing.T) {
	if _, err := layering(t).Resolve("nosuchsite", ""); err == nil {
		t.Fatal("want an error for an unknown site")
	}
}

// The same item added in two layers keeps its first (lowest) layer, once.
func TestResolve_AddDedupes(t *testing.T) {
	m := layeringFS(t)
	m["settings/sites/lever.yaml"].Data = append(
		m["settings/sites/lever.yaml"].Data,
		[]byte("add_exclude_job_ids: [a, b]\n")...)
	m["settings/companies/sample.yaml"].Data = append(m["settings/companies/sample.yaml"].Data,
		[]byte("- name: Dup Co\n  match: [{ site: lever, id: dup-co }]\n  add_exclude_job_ids: [b, c]\n")...)
	e := resolve(t, mustLoad(t, m), "lever", "dup-co")
	if got := values(e.ExcludeJobIDs); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("exclude_job_ids = %v", got)
	}
	if layersOf(e.ExcludeJobIDs)["b"] != settings.LayerSite {
		t.Fatal("b must keep its first layer")
	}
}

// add_ on a map extends the inherited map: the lower key stays with its own
// layer, and the added key carries the adding layer.
func TestResolve_AddMapsExtendInheritedWithPerEntryLayer(t *testing.T) {
	m := edit(t, "settings/global.yaml", "  regions:\n    Andes: [CO, PE]",
		"  regions:\n    Andes: [CO, PE]\n  aliases:\n    Colombiana: CO\n  work_mode_map:\n    presencial: onsite")
	m["settings/sites/lever.yaml"].Data = append(m["settings/sites/lever.yaml"].Data, []byte(
		"add_regions:\n  Caribe: [CO]\nadd_aliases:\n  Peruana: PE\nadd_work_mode_map:\n  mixto: hybrid\n")...)
	e := resolve(t, mustLoad(t, m), "lever", "nobody")

	if r := e.Regions.Items["Andes"]; r.Layer != settings.LayerGlobal || !slices.Equal(r.Value, []string{"CO", "PE"}) {
		t.Fatalf("inherited region Andes = %+v", r)
	}
	if r := e.Regions.Items["Caribe"]; r.Layer != settings.LayerSite || !slices.Equal(r.Value, []string{"CO"}) {
		t.Fatalf("added region Caribe = %+v", r)
	}
	if a, b := e.Aliases.Items["Colombiana"], e.Aliases.Items["Peruana"]; a.Layer != settings.LayerGlobal ||
		b.Layer != settings.LayerSite || a.Value != "CO" || b.Value != "PE" {
		t.Fatalf("aliases = %+v", e.Aliases.Items)
	}
	if a, b := e.WorkModeMap.Items["presencial"], e.WorkModeMap.Items["mixto"]; a.Layer != settings.LayerGlobal ||
		b.Layer != settings.LayerSite || a.Value != "onsite" || b.Value != "hybrid" {
		t.Fatalf("work_mode_map = %+v", e.WorkModeMap.Items)
	}
}

// add_red_flags reaches Effective.RedFlags in layer order, each with its layer.
func TestResolve_AddRedFlagsWithLayers(t *testing.T) {
	m := layeringFS(t)
	m["settings/sites/lever.yaml"].Data = append(m["settings/sites/lever.yaml"].Data,
		[]byte("add_red_flags:\n  - { phrase: site flag, lang: en, reason: from the site }\n")...)
	m["settings/companies/sample.yaml"].Data = append(m["settings/companies/sample.yaml"].Data,
		[]byte("- name: Flag Co\n  match: [{ site: lever, id: flag-co }]\n"+
			"  add_red_flags:\n    - { phrase: company flag, lang: es, reason: from the company }\n")...)
	s := mustLoad(t, m)

	e := resolve(t, s, "lever", "flag-co")
	if !e.RedFlags.Set || len(e.RedFlags.Items) != 2 {
		t.Fatalf("red_flags = %+v", e.RedFlags)
	}
	if it := e.RedFlags.Items[0]; it.Value.Phrase != "site flag" || it.Layer != settings.LayerSite {
		t.Fatalf("first red flag = %+v", it)
	}
	if it := e.RedFlags.Items[1]; it.Value.Phrase != "company flag" || it.Value.Lang != "es" ||
		it.Layer != settings.LayerCompany {
		t.Fatalf("second red flag = %+v", it)
	}
	if n := resolve(t, s, "lever", "nobody"); len(n.RedFlags.Items) != 1 {
		t.Fatalf("another company gets only the site flag, got %+v", n.RedFlags)
	}
}

// Two layers adding the same map key: the higher, more specific layer wins and is reported.
func TestResolve_AddMapKeyHigherLayerWins(t *testing.T) {
	m := layeringFS(t)
	m["settings/sites/lever.yaml"].Data = append(m["settings/sites/lever.yaml"].Data, []byte(
		"add_aliases:\n  Foo: CO\nadd_regions:\n  Foo: [CO]\nadd_work_mode_map:\n  foo: remote\n")...)
	m["settings/companies/sample.yaml"].Data = append(m["settings/companies/sample.yaml"].Data, []byte(
		"- name: Map Co\n  match: [{ site: lever, id: map-co }]\n  add_aliases:\n    Foo: PE\n"+
			"  add_regions:\n    Foo: [PE]\n  add_work_mode_map:\n    foo: onsite\n")...)
	s := mustLoad(t, m)

	e := resolve(t, s, "lever", "map-co")
	if a := e.Aliases.Items["Foo"]; a.Value != "PE" || a.Layer != settings.LayerCompany {
		t.Fatalf("aliases Foo = %+v", a)
	}
	if r := e.Regions.Items["Foo"]; !slices.Equal(r.Value, []string{"PE"}) || r.Layer != settings.LayerCompany {
		t.Fatalf("regions Foo = %+v", r)
	}
	if w := e.WorkModeMap.Items["foo"]; w.Value != "onsite" || w.Layer != settings.LayerCompany {
		t.Fatalf("work_mode_map foo = %+v", w)
	}
	// Without the company's entry the site's value stands.
	n := resolve(t, s, "lever", "nobody")
	if a := n.Aliases.Items["Foo"]; a.Value != "CO" || a.Layer != settings.LayerSite {
		t.Fatalf("site-only aliases Foo = %+v", a)
	}
}
