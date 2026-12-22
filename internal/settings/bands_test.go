package settings_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// sampleEdit is /data-sample with one replacement in its global file.
func sampleEdit(t *testing.T, from, to string) fstest.MapFS {
	t.Helper()
	m := baseFS(t)
	raw, err := os.ReadFile(sampleDir + "/" + globalRel)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), from) {
		t.Fatalf("sample global has no %q", from)
	}
	m[globalRel] = &fstest.MapFile{Data: []byte(strings.Replace(string(raw), from, to, 1))}
	sample := os.DirFS(sampleDir)
	err = fs.WalkDir(sample, "settings", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == globalRel {
			return err
		}
		b, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: b}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLoad_SampleSeniorityBands(t *testing.T) {
	bands := mustLoad(t, sampleEdit(t, "min_jobs: 20", "min_jobs: 20")).Global.CountryPages.SeniorityBands
	if len(bands) != 4 || bands[3].Key != "lead" || bands[3].Labels.Pt != "Lead / Staff" ||
		len(bands[3].Seniority) != 3 {
		t.Fatalf("sample bands = %+v", bands)
	}
}

// A band key is unique, and a seniority value is in at most one band: the load fails naming the entry (by position),
// never the value.
func TestLoad_SeniorityBandsCrossEntryRules(t *testing.T) {
	cases := map[string]struct{ from, to, path, rule string }{
		"two bands share a key": {
			"key: mid", "key: junior",
			"country_pages.seniority_bands[1].key", "not unique",
		},
		"a value in two bands": {
			"seniority: [mid]", "seniority: [mid, junior]",
			"country_pages.seniority_bands[1].seniority", "more than one band",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ps := problems(t, sampleEdit(t, c.from, c.to))
			if !has(ps, globalRel, c.path, c.rule) {
				t.Fatalf("want %s: %s, got %+v", c.path, c.rule, ps)
			}
		})
	}
}
