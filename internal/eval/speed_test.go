package main

import (
	"os"
	"testing"
	"testing/fstest"
)

// TestSpeed is NFR-002: under 10 ms per job on average for a 20 KB text and 200 rules. It skips under -race, which
// is several times slower: run it with `go test ./internal/eval -run TestSpeed`.
func TestSpeed(t *testing.T) {
	if raceOn {
		t.Skip("timing is meaningless under -race")
	}
	s, err := measureSpeed(os.DirFS(sampleData), 50)
	if err != nil {
		t.Fatal(err)
	}
	if s.TextBytes < 20*1024-200 || s.ExtraRules < 200 {
		t.Fatalf("the measured job is too small: %+v", s)
	}
	if s.AvgMS >= speedLimitMS {
		t.Errorf("average %.2f ms per job, limit %d ms", s.AvgMS, speedLimitMS)
	}
}

// The measuring itself runs under -race too, so the generated data keeps loading.
func TestSpeed_MeasuresWithGeneratedRules(t *testing.T) {
	s, err := measureSpeed(os.DirFS(sampleData), 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.Jobs != 2 || s.AvgMS <= 0 || s.LimitMS != speedLimitMS || s.ExtraPhrases != speedPhrases {
		t.Errorf("unexpected speed result: %+v", s)
	}
}

func TestSpeed_BadDataIsAnError(t *testing.T) {
	if _, err := measureSpeed(os.DirFS(t.TempDir()), 1); err == nil {
		t.Error("an empty data folder was accepted")
	}
}

// The data comes from an fs.FS and nothing is written to disk: an in-memory set (a settings set's files) measures too.
func TestSpeed_ReadsAnInMemoryFS(t *testing.T) {
	m := fstest.MapFS{}
	files := []string{"geo/aliases.yaml", "geo/regions.yaml", "parsing/rules.yaml", "parsing/red_flags.yaml"}
	for _, rel := range files {
		//nolint:gosec // a fixed sample path
		raw, err := os.ReadFile(sampleData + "/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		m[rel] = &fstest.MapFile{Data: raw}
	}
	s, err := measureSpeed(m, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.Jobs != 2 || s.AvgMS <= 0 {
		t.Errorf("unexpected speed result: %+v", s)
	}
}
