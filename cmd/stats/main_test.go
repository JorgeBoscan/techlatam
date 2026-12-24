package main

import (
	"bytes"
	"context"
	"testing"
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
