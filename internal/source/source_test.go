// This file lives in package source_test (an external, black-box test
// package) rather than package source for a specific reason: T026 asserts
// a property across both the Greenhouse and Lever adapters, which live in
// their own packages that import package source. Package source
// importing them back would be a cycle; an external test package can
// import all three without one, since its import edge never becomes part
// of package source's own build.
package source_test

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/lever"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// atsCase is one adapter under T026's cross-adapter check.
type atsCase struct {
	name         string
	sourceKey    string
	target       string
	employerHost string
	// wrongLink is a fixture whose one posting must be rejected: Greenhouse
	// rewrites a foreign link (so its control has no link), Lever rejects it.
	wrongLink  string
	newAdapter func(c *source.Client) source.Source
}

func TestClipTitle_TrimsAndTruncatesOnRuneBoundary(t *testing.T) {
	// Positive control: a short title is returned untouched except for
	// surrounding whitespace.
	if got := source.ClipTitle("  Backend Engineer  "); got != "Backend Engineer" {
		t.Errorf("ClipTitle(short) = %q, want %q", got, "Backend Engineer")
	}

	// Negative case, same function: a multibyte title past MaxTitleChars
	// is truncated on a rune boundary, not a byte boundary. A single-byte
	// repeated character (e.g. "a") cannot catch a byte-sliced
	// implementation (s[:MaxTitleChars]), because every byte boundary is
	// also a rune boundary in that case. The leading ASCII "x" plus a
	// repeated 3-byte rune ("€") guarantees MaxTitleChars bytes never
	// lands on a rune boundary by coincidence: (MaxTitleChars-1) is not a
	// multiple of 3.
	long := "x" + strings.Repeat("€", source.MaxTitleChars+50)
	got := source.ClipTitle(long)
	if len([]rune(got)) != source.MaxTitleChars {
		t.Errorf("len(ClipTitle(long)) = %d, want %d", len([]rune(got)), source.MaxTitleChars)
	}
	if !utf8.ValidString(got) {
		t.Errorf("ClipTitle(long) = %q is not valid UTF-8: truncation split a multibyte rune", got)
	}
}

func atsCases() []atsCase {
	return []atsCase{
		{
			name: "greenhouse", sourceKey: "greenhouse", target: "invented-nebula",
			employerHost: "job-boards.greenhouse.io", wrongLink: "no_link.json",
			newAdapter: func(c *source.Client) source.Source { return greenhouse.New(c) },
		},
		{
			name: "lever", sourceKey: "lever", target: "invented-atlas",
			employerHost: "jobs.lever.co", wrongLink: "wrong_host.json",
			newAdapter: func(c *source.Client) source.Source { return lever.New(c) },
		},
	}
}

// TestATSAdapters_LinkIsEmployerOwnPage is T026: every RawJob from an ATS
// adapter links to the employer's own posting page, never a board,
// redirect or aggregator -- and the positive control proves the assertion
// discriminates, rather than accepting any URL: the same adapter, fed a
// fixture whose posting carries a board-shaped link, must reject it
// instead of returning it as a RawJob.
func TestATSAdapters_LinkIsEmployerOwnPage(t *testing.T) {
	for _, tc := range atsCases() {
		t.Run(tc.name, func(t *testing.T) {
			assertNormalLinksAreEmployerPages(t, tc)
			assertBoardShapedLinkRejected(t, tc)
		})
	}
}

func assertNormalLinksAreEmployerPages(t *testing.T, tc atsCase) {
	t.Helper()
	client, _, cleanup := sourcetest.NewClientForFixture(
		t,
		tc.sourceKey,
		filepath.Join(tc.name, "testdata", "normal.json"),
	)
	defer cleanup()

	jobs, _, err := tc.newAdapter(client).List(t.Context(), tc.target)
	if err != nil {
		t.Fatalf("List(normal fixture) = %v, want nil", err)
	}
	if len(jobs) == 0 {
		t.Fatal("List(normal fixture) returned no jobs")
	}
	for _, j := range jobs {
		if !strings.HasPrefix(j.URL, "https://"+tc.employerHost+"/") {
			t.Errorf("RawJob.URL = %q, want it on %q (the employer's own page)", j.URL, tc.employerHost)
		}
		if j.Attribution.Credit != "" {
			t.Errorf("Attribution.Credit = %q, want empty: an ATS posting owes no board credit", j.Attribution.Credit)
		}
	}
}

// assertBoardShapedLinkRejected is the control: wrong_host.json carries a
// posting whose link is shaped like a board's, not the employer's own
// page. An adapter that accepted any URL at all would pass
// assertNormalLinksAreEmployerPages' assertion vacuously if it also
// accepted this one, so this case must see a rejection, never a RawJob.
// It calls sourcetest.AssertWrongLinkRejected rather than re-implementing
// the same check source_test.go already duplicated once (T024's own
// obligation is one table every adapter -- WP05's included -- is run
// against; this file now only supplies the two-adapter table).
func assertBoardShapedLinkRejected(t *testing.T, tc atsCase) {
	t.Helper()
	sourcetest.AssertWrongLinkRejected(t, sourcetest.Case{
		SourceKey:        tc.sourceKey,
		NewAdapter:       tc.newAdapter,
		Target:           tc.target,
		FixtureDir:       filepath.Join(tc.name, "testdata"),
		WrongLinkFixture: tc.wrongLink,
	})
}
