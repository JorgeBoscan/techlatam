package main

import "testing"

// TestSpeed is NFR-002: under 10 ms per job on average for a 20 KB text and 200 rules. It skips under -race, which
// is several times slower: run it with `go test ./internal/eval -run TestSpeed`.
func TestSpeed(t *testing.T) {
	if raceOn {
		t.Skip("timing is meaningless under -race")
	}
	s, err := measureSpeed(sampleData, 50)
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
	s, err := measureSpeed(sampleData, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.Jobs != 2 || s.AvgMS <= 0 || s.LimitMS != speedLimitMS || s.ExtraPhrases != speedPhrases {
		t.Errorf("unexpected speed result: %+v", s)
	}
}

func TestSpeed_BadDataIsAnError(t *testing.T) {
	if _, err := measureSpeed(t.TempDir(), 1); err == nil {
		t.Error("an empty data folder was accepted")
	}
}
