package settings_test

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// withGlobalExtra is the sample set with extra YAML appended to settings/global.yaml.
func withGlobalExtra(t *testing.T, extra string) fstest.MapFS {
	t.Helper()

	m := baseFS(t)
	sample := os.DirFS(sampleDir)

	err := fs.WalkDir(sample, "settings", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		raw, readErr := fs.ReadFile(sample, p)
		if p == "settings/global.yaml" {
			raw = append(raw, []byte("\n"+extra)...)
		}

		m[p] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// The sample carries the four apply steps in all three languages; the kit reads them in the request's language.
func TestGlobal_ApplyChecklistInTheRequestsLanguage(t *testing.T) {
	g := mustLoad(t, os.DirFS(sampleDir)).Global

	en := g.Checklist("en")
	if len(en) != 4 || en[0] != "Read the official posting" || en[3] != "Mark the job as applied" {
		t.Fatalf("en checklist = %q", en)
	}

	for _, lang := range []string{"es", "pt"} {
		got := g.Checklist(lang)
		if len(got) != 4 || slices.Equal(got, en) {
			t.Errorf("%s checklist = %q, want four translated steps", lang, got)
		}
	}

	if got := g.Checklist("fr"); !slices.Equal(got, en) {
		t.Errorf("an unknown language gave %q, want the English steps", got)
	}
}

// The key is optional: the private data repository stays valid without it.
func TestGlobal_ChecklistAndReportCapAreOptional(t *testing.T) {
	var g settings.Global

	if got := g.Checklist("en"); len(got) != 0 {
		t.Errorf("no checklist gave %q", got)
	}

	if got := g.ReportCap(); got != 20 {
		t.Errorf("default reports per day = %d, want 20", got)
	}

	g.ReportsPerDay = 3
	if got := g.ReportCap(); got != 3 {
		t.Errorf("configured reports per day = %d, want 3", got)
	}
}

func TestGlobal_ChecklistLimitsAreEnforcedByTheSchema(t *testing.T) {
	item := func(s string) string { return "  - {en: \"" + s + "\", es: \"" + s + "\", pt: \"" + s + "\"}\n" }

	tooMany := "apply_checklist:\n" + strings.Repeat(item("step"), 9)
	tooLong := "apply_checklist:\n" + item(strings.Repeat("x", 121))
	noPT := "apply_checklist:\n  - {en: a, es: b}\n"

	for name, extra := range map[string]string{"nine steps": tooMany, "a 121-character step": tooLong, "no pt": noPT} {
		if _, err := load(t, withGlobalExtra(t, extra)); err == nil {
			t.Errorf("%s: the set loaded, want it refused", name)
		}
	}

	if _, err := load(t, withGlobalExtra(t, "reports_per_day: 0\n")); err == nil {
		t.Error("reports_per_day 0 loaded, want it refused")
	}
}
