package main

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

func TestRun_RefusesUnknownCommandsAndAMissingOut(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{nil, 1},
		{[]string{"bogus"}, 1},
		{[]string{"countries"}, 2},
		{[]string{"coverage"}, 2},
		{[]string{"coverage", "-bogus"}, 2},
	} {
		var stderr bytes.Buffer
		if got := run(context.Background(), tc.args, &stderr); got != tc.code {
			t.Errorf("run(%v) = %d, want %d (stderr %q)", tc.args, got, tc.code, stderr.String())
		}
	}
}

// A database with no active settings set yet (a fresh environment) has no enabled board, so the deploy ships
// the Coverage page's empty state instead of failing; any other error still fails.
func TestActiveSet_NoActiveSetMeansNoBoards(t *testing.T) {
	set, err := activeSet(nil, settings.ErrNoActiveSet)
	if err != nil || set == nil || len(set.EnabledSites()) != 0 {
		t.Fatalf("activeSet(nil, ErrNoActiveSet) = %v, %v; want an empty set and no error", set, err)
	}
	boom := errors.New("boom")
	if _, err := activeSet(nil, boom); !errors.Is(err, boom) {
		t.Fatalf("activeSet(nil, boom) error = %v; want boom", err)
	}
}
