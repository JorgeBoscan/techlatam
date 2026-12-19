package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

// A replacement whose bytes are not at the position it names is refused, and nothing is returned to write.
func TestSplice_RefusesAReplacementWhoseBytesDoNotMatch(t *testing.T) {
	body := []byte("name: x\nenabled: true # on\n")

	for name, ed := range map[string]edit{
		"a token that is not there":  {line: 2, col: 10, old: "false", text: "true"},
		"a column past the token":    {line: 2, col: 11, old: "true", text: "false"},
		"a column before the token":  {line: 2, col: 9, old: "true", text: "false"},
		"a column past the line end": {line: 2, col: 99, old: "true", text: "false"},
		"another line":               {line: 1, col: 10, old: "true", text: "false"},
		"a line the file lacks":      {line: 9, col: 10, old: "true", text: "false"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := splice(body, []edit{ed})
			if err == nil || got != nil {
				t.Errorf("got %q, %v; want an error and no body", got, err)
			}
		})
	}

	got, err := splice(body, []edit{{line: 2, col: 10, old: "true", text: "false"}})
	if err != nil || string(got) != "name: x\nenabled: false # on\n" {
		t.Errorf("got %q, %v", got, err)
	}
}

// Edits run bottom-up and insertions at one line keep the order they were recorded in.
func TestSplice_AppliesSeveralEditsAtTheirOriginalLines(t *testing.T) {
	got, err := splice([]byte("a\nb\nc d\n"), []edit{
		{line: 3, col: 3, old: "d", text: "D"},
		{line: 1, text: "x\n"},
		{line: 3, col: 1, old: "c", text: "C"},
		{line: 1, text: "y\n"},
		{line: 3, text: "z\n"},
	})
	if want := "a\nx\ny\nb\nC D\nz\n"; err != nil || string(got) != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestSplice_KeepsAMissingFinalNewlineMissing(t *testing.T) {
	got, err := splice([]byte("a: 1\nb: 2"), []edit{{line: 2, text: "c: 3\n"}})
	if want := "a: 1\nb: 2\nc: 3"; err != nil || string(got) != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestSplice_CountsColumnsInCharactersNotBytes(t *testing.T) {
	got, err := splice([]byte("é: true\n"), []edit{{line: 1, col: 4, old: "true", text: "false"}})
	if want := "é: false\n"; err != nil || string(got) != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

func TestSplice_RefusesCRLF(t *testing.T) {
	if _, err := splice([]byte("a: 1\r\n"), []edit{{line: 1, text: "b: 2\n"}}); err == nil ||
		!strings.Contains(err.Error(), "CRLF") {
		t.Errorf("err = %v, want a CRLF refusal", err)
	}
}

func TestSameDocument_RefusesABodyThatDiffersFromTheDescribedOne(t *testing.T) {
	want := []byte("- name: a\n  enabled: false\n")

	if err := sameDocument([]byte("-   name: a\n    enabled: false # kept\n"), want); err != nil {
		t.Errorf("a layout difference only: %v", err)
	}

	for name, body := range map[string]string{
		"another value": "- name: a\n  enabled: true\n",
		"a lost key":    "- name: a\n",
		"not YAML":      "- name: a\n enabled: [\n",
	} {
		if err := sameDocument([]byte(body), want); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The check that the spliced file parses to what the nodes describe is the only guard against an edit that yields valid
// but different YAML (here a key the nodes do not hold): the body is refused, naming the file's entry.
func TestEditorBody_RefusesASplicedFileThatDiffersFromTheNodes(t *testing.T) {
	const path = "settings/companies/x.yaml"

	e := newEditor(fstest.MapFS{path: {Data: []byte("- name: a\n  match: []\n")}})
	if _, err := e.doc(path); err != nil {
		t.Fatal(err)
	}

	e.dirty[path] = true
	e.edits[path] = []edit{{line: 2, text: "  extra: 1\n", what: `"a"`}}

	body, err := e.body(path)
	if err == nil || body != nil || !strings.Contains(err.Error(), `"a"`) {
		t.Errorf("got %q, %v; want an error naming the entry and no body", body, err)
	}
}
