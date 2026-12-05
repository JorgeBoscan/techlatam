package source

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// company_hosts admits the hosts of the site's enabled companies only: not a
// disabled company's, and not another site's.
func TestLimitsFrom_CompanyHostsOnlyEnabledOnThatSite(t *testing.T) {
	set, err := sampleSet(t, func(m fstest.MapFS) {
		m["settings/companies/career-sites.yaml"] = &fstest.MapFile{Data: []byte(strings.Join([]string{
			"- name: On",
			"  match: [{ site: teamtailor, id: careers.on.example }]",
			"- name: Off",
			"  match: [{ site: teamtailor, id: careers.off.example }]",
			"  enabled: false",
			"- name: Elsewhere",
			"  match: [{ site: workday, id: other.wd1.myworkdayjobs.com/Jobs }]",
		}, "\n") + "\n")}
	})
	if err != nil {
		t.Fatal(err)
	}
	l, err := LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := l.Lookup("teamtailor")
	if !slices.Equal(tt.CompanyHosts, []string{"careers.on.example"}) {
		t.Errorf("teamtailor CompanyHosts = %q, want only the enabled company's host", tt.CompanyHosts)
	}
}

// An IP literal is never a company host: the settings refuse it at load.
func TestLoad_CompanyHostIPRefused(t *testing.T) {
	for _, id := range []string{"10.0.0.1", "169.254.169.254/Careers"} {
		_, err := sampleSet(t, func(m fstest.MapFS) {
			site := "teamtailor"
			if strings.Contains(id, "/") {
				site = "workday"
			}
			m["settings/companies/career-sites.yaml"] = &fstest.MapFile{
				Data: []byte("- name: IP\n  match: [{ site: " + site + ", id: \"" + id + "\" }]\n"),
			}
		})
		if err == nil {
			t.Errorf("company id %q loaded, want it refused", id)
		}
	}
}
