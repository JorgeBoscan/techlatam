package getonbrd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// reasonMarker stands for reply text (a Location header, a body, an error
// message) that must never reach a Rejection, which ingestion logs.
const reasonMarker = "LEAK-MARKER-7f3a"

// markerErr is an error whose message and wrapped error both hold the marker.
type markerErr struct{ inner error }

func (e *markerErr) Error() string { return "marker error: " + reasonMarker + ": " + e.inner.Error() }
func (e *markerErr) Unwrap() error { return e.inner }

// rejectFor runs one posting with company id 42 through translateOne, with
// a.companyNames seeded for it when seeded is non-nil.
func rejectFor(t *testing.T, ctx context.Context, a *Adapter, seeded error) *source.Rejection {
	t.Helper()
	if seeded != nil {
		a.companyNamesMu.Lock()
		a.companyNames[42] = companyLookup{err: seeded}
		a.companyNamesMu.Unlock()
	}
	var j job
	j.ID = "job-1"
	j.Links.PublicURL = ownPagePrefix + "some-posting"
	j.Attributes.Company.Data.ID = 42
	rj, rej := a.translateOne(ctx, j, time.Time{})
	if rj != nil || rej == nil {
		t.Fatalf("translateOne = (%v, %v), want a rejection and no job", rj, rej)
	}
	return rej
}

func assertSafeReason(t *testing.T, rej *source.Rejection, wantType string) {
	t.Helper()
	for name, v := range map[string]string{"ExternalID": rej.ExternalID, "URL": rej.URL, "Reason": rej.Reason} {
		if strings.Contains(v, reasonMarker) {
			t.Errorf("Rejection.%s = %q holds reply text", name, v)
		}
	}
	if !strings.Contains(rej.Reason, "company 42") {
		t.Errorf("Reason = %q, want it to name company 42", rej.Reason)
	}
	if wantType != "" && !strings.Contains(rej.Reason, wantType) {
		t.Errorf("Reason = %q, want it to name the error type %q", rej.Reason, wantType)
	}
}

func TestResolveEmployer_SeededErrorsLeakNothing(t *testing.T) {
	redirect := fmt.Errorf("fetch: %w", &url.Error{
		Op: "Get", URL: "https://www.getonbrd.com/api/v0/companies/42",
		Err: fmt.Errorf("redirect from a to https://evil.example/%s: leaves the allowed host", reasonMarker),
	})
	status := fmt.Errorf("fetch: source %q: exhausted after 3 attempt(s), last status 500: %w", "getonbrd",
		fmt.Errorf("status 500 %s", reasonMarker))
	custom := fmt.Errorf("fetch: %w", &markerErr{inner: errors.New("inner " + reasonMarker)})

	cases := []struct {
		name     string
		err      error
		wantType string
	}{
		{"redirect with marker in Location", redirect, "*url.Error"},
		{"status error with marker", status, "*fmt.wrapError"},
		{"custom error with marked message and wrapped error", custom, "*getonbrd.markerErr"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, _, cleanup := sourcetest.NewClientForBody(t, sourceKey, []byte("{}"))
			defer cleanup()
			assertSafeReason(t, rejectFor(t, t.Context(), New(client, "Get on Board"), c.err), c.wantType)
		})
	}
}

func TestResolveEmployer_CancelledContextIsNamed(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForBody(t, sourceKey, []byte("{}"))
	defer cleanup()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := fmt.Errorf("fetch: %w", &markerErr{inner: context.Canceled})
	rej := rejectFor(t, ctx, New(client, "Get on Board"), err)
	assertSafeReason(t, rej, "*getonbrd.markerErr")
	if !strings.Contains(rej.Reason, context.Canceled.Error()) {
		t.Errorf("Reason = %q, want it to say the context ended (%v)", rej.Reason, context.Canceled)
	}
}

func TestResolveEmployer_ReplyBodiesLeakNothing(t *testing.T) {
	bodies := map[string]string{
		"bad reply":  `{"data": ` + reasonMarker,
		"no data":    `{"errors":[{"detail":"` + reasonMarker + `"}]}`,
		"empty name": `{"data":{"attributes":{"name":"  ","note":"` + reasonMarker + `"}}}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			client, _, cleanup := sourcetest.NewClientForBody(t, sourceKey, []byte(body))
			defer cleanup()
			assertSafeReason(t, rejectFor(t, t.Context(), New(client, "Get on Board"), nil), "")
		})
	}
}
