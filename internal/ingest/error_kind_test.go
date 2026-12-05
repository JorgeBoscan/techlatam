package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// The log names which of our own fixed error kinds happened, never the
// error's text (which can quote a source's reply).
func TestSafeErrorText_NamesTheKind(t *testing.T) {
	syntaxErr := json.Unmarshal([]byte("{secret"), &struct{}{})
	cases := map[string]struct {
		err  error
		want string
	}{
		"challenge": {
			fmt.Errorf("source: x: %w", fmt.Errorf("status 429: %w", source.ErrChallenge)),
			"kind bot_challenge",
		},
		"status":    {fmt.Errorf("w: %w", &source.StatusError{Code: 503}), "kind http_status 503"},
		"timeout":   {fmt.Errorf("w: %w", context.DeadlineExceeded), "kind timeout"},
		"bad shape": {fmt.Errorf("decode reply: %w", syntaxErr), "kind bad_shape"},
		"cap":       {fmt.Errorf("w: %w", source.ErrTooLarge), "kind cap"},
		"other":     {fmt.Errorf("posting %q", "secret"), "kind other"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := safeErrorText(tc.err)
			if !strings.Contains(got, tc.want) || strings.Contains(got, "secret") {
				t.Errorf("safeErrorText = %q, want %q and no error text", got, tc.want)
			}
		})
	}
}
