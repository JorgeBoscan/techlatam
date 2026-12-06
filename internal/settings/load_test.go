package settings_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const (
	globalRel  = "settings/global.yaml"
	leverRel   = "settings/sites/lever.yaml"
	companyRel = "settings/companies/sample.yaml"
	secret     = "zzsecretvalue"
)

func TestLoad_SampleLoads(t *testing.T) {
	s := mustLoad(t, os.DirFS("../../data-sample"))
	if _, ok := s.Site("lever"); !ok {
		t.Fatal("sample must have lever")
	}
}

// On Get on Board a bare "Remote" means all of Latin America (maintainer, 2026-12-05); a per-company ATS that
// names no place stays unknown.
func TestLoad_SampleRemoteWithoutPlacePerSite(t *testing.T) {
	s := mustLoad(t, os.DirFS("../../data-sample"))
	gob, err := s.Resolve("getonbrd", "")
	if err != nil {
		t.Fatal(err)
	}
	if gob.RemoteWithoutPlace.Value != "region" || gob.RemoteRegion.Value != "LATAM" {
		t.Errorf("getonbrd: remote_without_place %q, remote_region %q; want region, LATAM",
			gob.RemoteWithoutPlace.Value, gob.RemoteRegion.Value)
	}
	lever, err := s.Resolve("lever", "")
	if err != nil {
		t.Fatal(err)
	}
	if v := lever.RemoteWithoutPlace.Value; v != "" && v != "unknown" {
		t.Errorf("lever: remote_without_place %q; want unset or unknown", v)
	}
}

// problems loads fsys and returns the problems of the ValidationError it must fail with.
func problems(t *testing.T, fsys fstest.MapFS) []settings.Problem {
	t.Helper()
	_, err := load(t, fsys)
	var ve *settings.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *ValidationError, got %v", err)
	}
	if strings.Contains(ve.Error(), secret) {
		t.Fatalf("the message shows a value from the file: %s", ve.Error())
	}
	return ve.Problems
}

func has(ps []settings.Problem, file, path, rule string) bool {
	for _, p := range ps {
		if p.File == file && strings.Contains(p.Path, path) && strings.Contains(p.Rule, rule) {
			return true
		}
	}
	return false
}

func edit(t *testing.T, rel, from, to string) fstest.MapFS {
	t.Helper()
	m := layeringFS(t)
	old := string(m[rel].Data)
	if !strings.Contains(old, from) {
		t.Fatalf("%s has no %q", rel, from)
	}
	m[rel].Data = []byte(strings.Replace(old, from, to, 1))
	return m
}

func TestLoad_CrossFileRules(t *testing.T) {
	cases := []struct {
		name         string
		fsys         func(t *testing.T) fstest.MapFS
		file         string
		path, rule   string
		mustNotPrint string
	}{
		{"match site has no entry", func(t *testing.T) fstest.MapFS {
			return edit(t, companyRel, "site: greenhouse, id: northwind", "site: ashby, id: "+secret)
		}, companyRel, "entry 5: match[0].site", "no job-site entry", secret},
		{"same (site, id) in two entries", func(t *testing.T) fstest.MapFS {
			return edit(t, companyRel, "id: cedro-data", "id: examplelabs")
		}, companyRel, "entry 2: match[0]", "entry 1", "examplelabs"},
		{"task_timeout below request_timeout", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  task_timeout: 10s",
			)
		}, companyRel, "entry 2: task_timeout", "run.request_timeout", ""},
		{"X and add_X", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  add_exclude_title_keywords: ["+secret+"]",
			)
		}, companyRel, "entry 2: exclude_title_keywords", "add_exclude_title_keywords", secret},
		{"X and add_X in global defaults", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				globalRel,
				"exclude_title_keywords: [spam]",
				"exclude_title_keywords: [spam]\n  add_exclude_title_keywords: [x]",
			)
		}, globalRel, "defaults.exclude_title_keywords", "add_exclude_title_keywords", ""},
		{"X and add_X in a site", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				leverRel,
				"add_exclude_title_keywords",
				"exclude_title_keywords: [a]\nadd_exclude_title_keywords",
			)
		}, leverRel, "exclude_title_keywords", "add_exclude_title_keywords", ""},
		{"region needs remote_region", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nremote_without_place: region")
		}, leverRel, "remote_without_place", "remote_region", ""},
		{"remote_region must exist after layering", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nremote_without_place: region\nremote_region: "+secret)
		}, leverRel, "remote_region", "does not exist", secret},
		{"company region needs remote_region", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  remote_without_place: region",
			)
		}, companyRel, "entry 2: remote_without_place", "remote_region", ""},
		{"unknown country", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nsupported_countries: [ZZ]")
		}, leverRel, "supported_countries", "unknown country", "ZZ"},
		{"remote_region must exist without remote_without_place", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nremote_region: "+secret)
		}, leverRel, "remote_region", "does not exist", secret},
		{"remote_region must exist in global defaults", func(t *testing.T) fstest.MapFS {
			return edit(t, globalRel, "max_age_days: 90", "max_age_days: 90\n  remote_region: "+secret)
		}, globalRel, "defaults.remote_region", "does not exist", secret},
		{"remote_region must exist in a company", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  remote_region: "+secret,
			)
		}, companyRel, "entry 2: remote_region", "does not exist", secret},
		{"regions names an unknown country", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nregions:\n  "+secret+": [ZZ]")
		}, leverRel, "regions", "unknown country", secret},
		{"add_regions names an unknown country", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nadd_regions:\n  Mine: [ZZ]")
		}, leverRel, "add_regions", "unknown country", "ZZ"},
		{"default_country is unknown in global defaults", func(t *testing.T) fstest.MapFS {
			return edit(t, globalRel, "max_age_days: 90", "max_age_days: 90\n  default_country: ZZ")
		}, globalRel, "defaults.default_country", "unknown country", "ZZ"},
		{"default_country is unknown in a company", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  default_country: ZZ",
			)
		}, companyRel, "entry 2: default_country", "unknown country", "ZZ"},
		{"add_supported_countries needs a lower supported_countries (site)", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nadd_supported_countries: [MX]")
		}, leverRel, "add_supported_countries", "write supported_countries instead", "MX"},
		{"add_supported_countries needs a lower supported_countries (global)", func(t *testing.T) fstest.MapFS {
			return edit(t, globalRel, "max_age_days: 90", "max_age_days: 90\n  add_supported_countries: [MX]")
		}, globalRel, "defaults.add_supported_countries", "needs supported_countries in a lower layer", "MX"},
		{"add_supported_countries needs a lower supported_countries (company)", func(t *testing.T) fstest.MapFS {
			return edit(
				t,
				companyRel,
				"exclude_title_keywords: [sales]",
				"exclude_title_keywords: [sales]\n  add_supported_countries: [MX]",
			)
		}, companyRel, "entry 2: add_supported_countries", "needs supported_countries in a lower layer", "MX"},
		{"site key matches file name", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "key: lever", "key: ashby")
		}, leverRel, "key", "file name", ""},
		{"schema failure comes through with its file", func(t *testing.T) fstest.MapFS {
			return edit(t, leverRel, "kind: ats", "kind: ats\nexclude_title_keyword: ["+secret+"]")
		}, leverRel, "", "unknown field", secret},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ps := problems(t, c.fsys(t))
			if !has(ps, c.file, c.path, c.rule) {
				t.Fatalf("want a problem in %s at %q about %q, got %+v", c.file, c.path, c.rule, ps)
			}
			if c.mustNotPrint != "" {
				for _, p := range ps {
					if strings.Contains(p.File+p.Path+p.Rule, c.mustNotPrint) {
						t.Fatalf("problem prints a value from the file: %+v", p)
					}
				}
			}
		})
	}
}

// A region defined in the same entry (or a lower layer) counts as existing.
func TestLoad_RegionFromLayersOrEntryIsFine(t *testing.T) {
	m := edit(t, leverRel, "kind: ats", "kind: ats\nremote_without_place: region\nremote_region: Andes")
	mustLoad(t, m)
	m = edit(
		t,
		leverRel,
		"kind: ats",
		"kind: ats\nremote_without_place: region\nremote_region: Mine\nadd_regions:\n  Mine: [CO]",
	)
	mustLoad(t, m)
	m = edit(t, leverRel, "kind: ats", "kind: ats\nremote_without_place: region\nremote_region: LATAM")
	mustLoad(t, m) // from geo/regions.yaml
}

func TestLoad_CollectsEveryProblem(t *testing.T) {
	m := edit(t, leverRel, "key: lever", "key: ashby")
	m[companyRel].Data = []byte(strings.Replace(string(m[companyRel].Data), "id: cedro-data", "id: examplelabs", 1))
	if ps := problems(t, m); len(ps) < 2 {
		t.Fatalf("want every problem at once, got %+v", ps)
	}
}

func TestValidationError_CapsAtFiftyLines(t *testing.T) {
	ve := &settings.ValidationError{}
	for i := 0; i < 60; i++ {
		ve.Problems = append(ve.Problems, settings.Problem{File: "f.yaml", Path: fmt.Sprintf("p%d", i), Rule: "bad"})
	}
	lines := strings.Split(ve.Error(), "\n")
	if len(lines) != 51 || lines[0] != "f.yaml: p0: bad" || lines[50] != "and 10 more" {
		t.Fatalf("got %d lines, first %q, last %q", len(lines), lines[0], lines[len(lines)-1])
	}
	one := &settings.ValidationError{Problems: []settings.Problem{{File: "a.yaml", Rule: "size"}}}
	if one.Error() != "a.yaml: size" {
		t.Fatalf("empty parts are skipped: %q", one.Error())
	}
}

func TestLoad_SizeGateBeforeParsing(t *testing.T) {
	m := layeringFS(t)
	for i := 0; i <= settings.MaxFiles; i++ {
		m[fmt.Sprintf("extra/f%03d.yaml", i)] = &fstest.MapFile{Data: []byte(": [not yaml")}
	}
	ps := problems(t, m)
	if len(ps) != 1 || !strings.Contains(ps[0].Rule, "files") {
		t.Fatalf("too many files: want only the size problem, got %+v", ps)
	}

	m = layeringFS(t)
	m["geo/big.yaml"] = &fstest.MapFile{Data: []byte(strings.Repeat("#", settings.MaxBytes+1))}
	ps = problems(t, m)
	if len(ps) != 1 || !strings.Contains(ps[0].Rule, "MiB") {
		t.Fatalf("too many bytes: want only the size problem, got %+v", ps)
	}
}

// A site whose key says another site's name must not hide that site: both
// files are checked, and the wrong one is reported at its own file.
func TestLoad_SiteKeyMismatchWithBothFilesPresent(t *testing.T) {
	m := layeringFS(t)
	m["settings/sites/ashby.yaml"] = &fstest.MapFile{
		Data: []byte("key: lever\nkind: ats\nhost: api.ashbyhq.com\nrate: { requests: 10, per: 1s }\n"),
	}
	ps := problems(t, m)
	if !has(ps, "settings/sites/ashby.yaml", "key", "must match the file name") {
		t.Fatalf("want the mismatch at ashby.yaml, got %+v", ps)
	}
	if len(ps) != 1 {
		t.Fatalf("want only that problem, got %+v", ps)
	}
}

// A remote_region that names an existing region is fine without remote_without_place.
func TestLoad_RemoteRegionExistsWithoutRemoteWithoutPlace(t *testing.T) {
	mustLoad(t, edit(t, leverRel, "kind: ats", "kind: ats\nremote_region: LATAM"))
	mustLoad(t, edit(t, leverRel, "kind: ats", "kind: ats\nremote_region: Andes"))
}

// add_supported_countries has something to add to only when a lower layer sets supported_countries.
func TestLoad_AddSupportedCountriesWithLowerLayer(t *testing.T) {
	m := edit(t, globalRel, "max_age_days: 90", "max_age_days: 90\n  supported_countries: [CO]")
	m[leverRel].Data = append(m[leverRel].Data, []byte("add_supported_countries: [MX]\n")...)
	mustLoad(t, m)

	m = edit(t, leverRel, "kind: ats", "kind: ats\nsupported_countries: [CO]")
	m[companyRel].Data = []byte(strings.Replace(string(m[companyRel].Data),
		"exclude_title_keywords: [sales]", "exclude_title_keywords: [sales]\n  add_supported_countries: [MX]", 1))
	mustLoad(t, m)
}

// The message names the file and the rule, and echoes no value.
func TestLoad_AddSupportedCountriesMessage(t *testing.T) {
	_, err := load(t, edit(t, leverRel, "kind: ats", "kind: ats\nadd_supported_countries: [MX]"))
	want := leverRel + ": add_supported_countries: needs supported_countries in a lower layer; " +
		"write supported_countries instead"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

// A company matched to a job site that exists but is disabled is skipped, not
// refused: the site's kill switch wins (DECISIONS 2026-11-30).
func TestLoad_CompanyOnDisabledSiteLoads(t *testing.T) {
	// Northwind matches lever as well as greenhouse; only lever is disabled.
	fsys := edit(t, leverRel, "kind: ats", "kind: ats\nenabled: false")
	old := string(fsys[companyRel].Data)
	const from = "match: [{ site: greenhouse, id: northwind }]"
	if !strings.Contains(old, from) {
		t.Fatalf("%s has no %q", companyRel, from)
	}
	fsys[companyRel].Data = []byte(strings.Replace(old, from,
		"match: [{ site: lever, id: northwind-lever }, { site: greenhouse, id: northwind }]", 1))
	s := mustLoad(t, fsys)
	for _, tg := range s.Targets("lever") {
		t.Errorf("disabled lever still yields target %s/%s", tg.Company.Name, tg.ID)
	}
	if _, ok := s.CompanyFor("lever", "examplelabs"); !ok {
		t.Error("the company entry must still be in the set")
	}
	e, err := s.Resolve("lever", "examplelabs")
	if err != nil {
		t.Fatalf("Resolve on a disabled site: %v", err)
	}
	if e.IsEnabled() || e.CompanyName != "Example Labs" {
		t.Errorf("Resolve = enabled %v, company %q; want disabled, Example Labs", e.IsEnabled(), e.CompanyName)
	}
	// The same company's match on an enabled site is still fetched.
	var found bool
	for _, tg := range s.Targets("greenhouse") {
		found = found || (tg.Company.Name == "Northwind" && tg.ID == "northwind")
	}
	if !found {
		t.Error("the company's enabled-site target must be unaffected")
	}
}

// paused is the manual cost pause (ARCHITECTURE §16): the sample is not paused, a file can pause, and anything but a
// boolean is a validation problem.
func TestLoad_PausedFlag(t *testing.T) {
	if mustLoad(t, os.DirFS("../../data-sample")).Paused() {
		t.Error("the sample must not be paused")
	}
	if !mustLoad(t, edit(t, globalRel, "max_active_users", "paused: true\nmax_active_users")).Paused() {
		t.Error("paused: true must load as paused")
	}
	if !has(
		problems(t, edit(t, globalRel, "max_active_users", "paused: \"yes\"\nmax_active_users")),
		globalRel,
		"",
		"paused: wrong type",
	) {
		t.Error("a non-boolean paused must be a validation problem")
	}
}

// host may be left out only when the site reads its companies' hosts.
func TestLoad_SiteHostOptionalOnlyWithCompanyHosts(t *testing.T) {
	mustLoad(t, edit(t, leverRel, "host: api.lever.co\n", "company_hosts: true\n"))

	ps := problems(t, edit(t, leverRel, "host: api.lever.co\n", ""))
	if len(ps) == 0 || ps[0].File != leverRel {
		t.Fatalf("no host and no company_hosts: want a problem at %s, got %+v", leverRel, ps)
	}
	ps = problems(t, edit(t, leverRel, "host: api.lever.co\n", "company_hosts: false\n"))
	if len(ps) == 0 || ps[0].File != leverRel {
		t.Fatalf("no host and company_hosts false: want a problem at %s, got %+v", leverRel, ps)
	}
}
