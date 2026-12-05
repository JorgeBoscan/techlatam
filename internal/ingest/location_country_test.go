package ingest

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// sampleSetWith loads data-sample's settings after replacing old with new in
// the file at path.
func sampleSetWith(t *testing.T, path, old, replacement string) *settings.Set {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS("../../data-sample")
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	f := m[path]
	if !strings.Contains(string(f.Data), old) {
		t.Fatalf("%s has no %q", path, old)
	}
	f.Data = []byte(strings.Replace(string(f.Data), old, replacement, 1))
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	set, err := settings.Load(m, v)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// location_country is read from the settings data per company, through the
// site and global layers: only a company (or its site) set to fallback gets it.
func TestCountryFallback_FromTheCompanySettings(t *testing.T) {
	const ceiba = "careers.ceiba-studio.example"
	plain := sampleSetWith(t, "settings/sites/teamtailor.yaml", "key: teamtailor", "key: teamtailor")
	if countryFallback(plain)(ceiba) {
		t.Error("no location_country set: want the default, the country listed with the name")
	}
	company := sampleSetWith(t, "settings/companies/career-sites.yaml",
		"id: "+ceiba+" }]", "id: "+ceiba+" }]\n  location_country: fallback")
	if !countryFallback(company)(ceiba) {
		t.Error("company location_country: fallback did not reach its target")
	}
	site := sampleSetWith(
		t,
		"settings/sites/teamtailor.yaml",
		"key: teamtailor",
		"key: teamtailor\nlocation_country: fallback",
	)
	if !countryFallback(site)(ceiba) {
		t.Error("site location_country: fallback did not reach its company")
	}
	if countryFallback(nil)(ceiba) {
		t.Error("a run with no settings: want the default")
	}
}
