package parse_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/golden.json from the current parser")

// TestGolden parses every eval fixture job, and the 20 KB realistic text, with data-sample and with the realistic
// set, and compares the features with testdata/golden.json, written by the parser before any speed work. A speed
// change must leave every output byte-identical; regenerate the file only for a change that means to alter results.
func TestGolden(t *testing.T) {
	sample, err := parse.Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatal(err)
	}
	realistic, err := parse.Load(realisticSet(t))
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	enc := json.NewEncoder(&got)
	for _, in := range goldenInputs(t) {
		for _, p := range []*parse.Parser{sample, realistic} {
			if encErr := enc.Encode(p.Parse(in)); encErr != nil {
				t.Fatal(encErr)
			}
		}
	}
	const path = "testdata/golden.json"
	if *updateGolden {
		if writeErr := os.WriteFile(path, got.Bytes(), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		gl, wl := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
		for i := range min(len(gl), len(wl)) {
			if gl[i] != wl[i] {
				t.Fatalf("output %d changed:\n got %s\nwant %s", i, gl[i], wl[i])
			}
		}
		t.Fatalf("%d outputs, want %d", len(gl), len(wl))
	}
}

// goldenInputs are the eval fixture jobs as `make eval` reads them, each also with its text repeated to about 20 KB
// (whitespace collapsed, as ingestion sends it), plus the realistic text.
func goldenInputs(t *testing.T) []parse.Input {
	t.Helper()
	raw, err := os.ReadFile("../eval/testdata/jobs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []struct {
		Title, Text, Department string
		WorkMode                string `yaml:"work_mode"`
		Locations               []string
	}
	if err := yaml.Unmarshal(raw, &jobs); err != nil {
		t.Fatal(err)
	}
	var out []parse.Input
	for _, j := range jobs {
		in := parse.Input{
			Title: j.Title, Text: j.Text, WorkMode: j.WorkMode, Locations: j.Locations, Department: j.Department,
		}
		long := in
		long.Text = strings.Repeat(j.Text+" ", 20*1024/(len(j.Text)+1)+1)
		out = append(out, in, long)
	}
	text := realisticText(t)
	return append(out,
		parse.Input{Title: "Senior Backend Engineer", Locations: []string{"Remote - LATAM"}, Text: text},
		parse.Input{Title: "Engineer", Text: strings.Join(strings.Fields(text), " ")},
	)
}
