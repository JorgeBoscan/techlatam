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

// withAIBlock is the sample set whose ai block (the last block of settings/global.yaml) is replaced by yaml.
func withAIBlock(t *testing.T, yaml string) fstest.MapFS {
	t.Helper()

	m := withGlobalExtra(t, "")
	raw := string(m["settings/global.yaml"].Data)

	i := strings.Index(raw, "\nai:")
	if i < 0 {
		t.Fatal("the sample has no ai block")
	}

	m["settings/global.yaml"].Data = []byte(raw[:i] + "\n" + yaml)

	return m
}

func TestAI_SampleHasTheFourCandidatesAndTheActiveOneIsLuna(t *testing.T) {
	ai := mustLoad(t, os.DirFS(sampleDir)).Global.AI

	if len(ai.Models) != 4 {
		t.Fatalf("%d models in the sample, want the four candidates", len(ai.Models))
	}

	m, ok := ai.ActiveModel()
	if !ok || m.ID != "openai/gpt-6-luna" || m.Maker != "OpenAI" || len(m.Hosts) != 2 ||
		m.Hosts[0].Slug != "openai" || m.Hosts[0].Name != "OpenAI" || m.Hosts[1].Slug != "azure" ||
		m.Hosts[1].Name != "Microsoft Azure" || m.ConsentTextVersion != "2026-12-ai-2" {
		t.Fatalf("active model = %+v, %v", m, ok)
	}

	if m.RetentionCopy != "zdr" {
		t.Errorf("retention copy = %q, want the zdr default", m.RetentionCopy)
	}
}

func TestAI_AbsentBlockMeansNoModel(t *testing.T) {
	m := withAIBlock(t, "")
	if _, ok := mustLoad(t, m).Global.AI.ActiveModel(); ok {
		t.Error("a set with no ai block has an active model")
	}
}

func TestAI_TheLoadRefusesWhatBreaksTheRules(t *testing.T) {
	entry := func(id, in, out, hosts string) string {
		return "    - id: " + id + "\n      maker: M\n      display: D\n      hosts: " + hosts +
			"\n      price_per_m: {input: " + in + ", output: " + out + "}\n      consent_text_version: v1\n"
	}
	ok := "[{slug: a, name: A}]"
	head := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n"

	cases := []struct{ name, yaml, wantPath string }{
		{"a model that is not in models", head + "  model: x/missing\n  models:\n" + entry("x/y", "0.1", "0.5", ok),
			"ai.model"},
		{"an input price above the ceiling", head + "  model: x/y\n  models:\n" + entry("x/y", "0.11", "0.5", ok),
			"ai.models[0].price_per_m"},
		{"an output price above the ceiling", head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.51", ok),
			"ai.models[0].price_per_m"},
		{
			"one entry above the ceiling among good ones",
			head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", ok) +
				entry("x/z", "1", "5", ok),
			"ai.models[1].price_per_m",
		},
		{"an entry with no hosts", head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", "[]"), "hosts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := load(t, withAIBlock(t, tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.wantPath) {
				t.Fatalf("load() = %v, want a problem at %q", err, tc.wantPath)
			}
		})
	}

	good := head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", ok)
	if _, err := load(t, withAIBlock(t, good)); err != nil {
		t.Fatalf("a valid ai block was refused: %v", err)
	}
}
