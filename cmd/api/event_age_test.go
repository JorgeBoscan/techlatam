package main

import (
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// NFR-004: the default of INGEST_MAX_EVENT_AGE_SECONDS is the queue's real limit. The ingest function's
// maximum_event_age_in_seconds is read from the Terraform file as text; a change there (or of the default) fails here
// until the other follows.
func TestMaxEventAge_DefaultMatchesTheInfrastructure(t *testing.T) {
	raw, err := os.ReadFile("../../infra/modules/ingest/main.tf")
	if err != nil {
		t.Fatalf("reading the ingest module: %v", err)
	}

	m := regexp.MustCompile(`maximum_event_age_in_seconds\s*=\s*(\d+)`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("infra/modules/ingest/main.tf has no maximum_event_age_in_seconds = N; this pin would pass on nothing")
	}

	tf, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}

	if tf != defaultMaxEventAgeSeconds {
		t.Errorf("maximum_event_age_in_seconds = %d in infra, but the default INGEST_MAX_EVENT_AGE_SECONDS is %d: "+
			"change them together", tf, defaultMaxEventAgeSeconds)
	}

	got, err := maxEventAge(func(string) string { return "" })
	if err != nil || got != time.Duration(tf)*time.Second {
		t.Errorf("maxEventAge(unset) = %v, %v, want %ds", got, err, tf)
	}
}

func TestMaxEventAge_ReadsTheVariableAndRefusesBadValues(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }

	if got, err := maxEventAge(env("1800")); err != nil || got != 30*time.Minute {
		t.Errorf("maxEventAge(1800) = %v, %v, want 30m", got, err)
	}

	for _, bad := range []string{"0", "-5", "abc", "1.5"} {
		if _, err := maxEventAge(env(bad)); err == nil {
			t.Errorf("maxEventAge(%q) = nil error, want a startup error", bad)
		}
	}
}
