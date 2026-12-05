package datafile_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
)

// notData is what a real data repository holds besides its data: tooling,
// agent notes, licence and documentation, and dot-folders. None of it is a data
// file, so none of it may fail validation, be read or be named in an error.
var notData = []string{
	".git/config", ".git/hooks/pre-commit.sample", ".claude/settings.json", ".claude/agents/x.yaml",
	".editorconfig", ".gitignore", ".github/workflows/ci.yaml", ".github/workflows/ci.yml",
	"AGENTS.md", "CLAUDE.md", "DECISIONS.md", "LICENSE", "SETUP.md", "README.md", "docs/README.md",
	"notes.txt", "scripts/run.sh", "geo/notes.md", "settings/.hidden.yaml", "settings/sites/.draft/x.yaml",
}

func TestIgnored(t *testing.T) {
	for _, p := range notData {
		if !datafile.Ignored(p) {
			t.Errorf("Ignored(%q) = false, want true", p)
		}
	}
	for _, p := range []string{
		"foo.yaml", "geo/aliases.yaml", "settings/global.yaml", "settings/sites/acme.yaml", "settings/companies/a.yaml",
	} {
		if datafile.Ignored(p) {
			t.Errorf("Ignored(%q) = true, want false", p)
		}
	}
}

// sampleWith is the committed sample plus extra files, in memory.
func sampleWith(t *testing.T, extra map[string]string) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS(sampleDir)
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: b}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	for p, c := range extra {
		m[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return m
}

// A tree with every kind of non-data file validates, even when the files hold
// something that would fail any schema.
func TestValidate_IgnoresEverythingThatIsNotAYAMLDataFile(t *testing.T) {
	extra := map[string]string{}
	for _, p := range notData {
		extra[p] = "not: [valid yaml\n\t\x00 and not a schema either\n"
	}
	if err := datafile.Validate(sampleWith(t, extra), newValidator(t)); err != nil {
		t.Fatalf("Validate with ignored files = %v, want nil", err)
	}
}

// A misnamed YAML file outside a dot-folder fails, naming only its path and
// asking for .yaml: silently dropping a settings file is worse than failing.
func TestValidate_AYMLFileFailsAndAsksForYAML(t *testing.T) {
	const marker = "secret-marker-in-content"
	for _, p := range []string{"settings/sites/lever.yml", "geo/aliases.YAML", "settings/global.Yaml", "x.YML"} {
		if datafile.Ignored(p) {
			t.Errorf("Ignored(%q) = true, want false", p)
		}
		err := datafile.Validate(sampleWith(t, map[string]string{p: "name: " + marker + "\n"}), newValidator(t))
		if err == nil || !strings.Contains(err.Error(), p+": use .yaml") {
			t.Errorf("Validate with %s = %v, want an error naming it and asking for .yaml", p, err)
			continue
		}
		if strings.Contains(err.Error(), marker) {
			t.Errorf("Validate with %s echoed the file's content", p)
		}
	}
}

// An unmapped .yaml file stays an error, at the root and below it.
func TestValidate_AnUnmappedYAMLFileStillFails(t *testing.T) {
	for _, p := range []string{"foo.yaml", "companies/extra.yaml", "settings/other/x.yaml"} {
		err := datafile.Validate(sampleWith(t, map[string]string{p: "foo: bar\n"}), newValidator(t))
		if err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("Validate with unmapped %s = %v, want an error naming it", p, err)
		}
	}
}

// What an ignored file holds, and what it is called, never reach an error.
func TestValidate_NeverEchoesAnIgnoredFile(t *testing.T) {
	const marker = "PRIVATE-MARKER-4821"
	extra := map[string]string{"foo.yaml": "foo: bar\n"} // makes Validate fail
	hidden := []string{"CLAUDE.md", ".secret-notes/" + marker + ".yaml", "LICENSE-" + marker, "docs/" + marker + ".txt"}
	for _, p := range hidden {
		extra[p] = marker
	}
	err := datafile.Validate(sampleWith(t, extra), newValidator(t))
	if err == nil {
		t.Fatal("Validate = nil, want the unmapped foo.yaml reported")
	}
	for _, leak := range []string{marker, "CLAUDE", ".secret-notes", "LICENSE"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("the error mentions %q: %v", leak, err)
		}
	}
}
