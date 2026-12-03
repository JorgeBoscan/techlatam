package ingest

import (
	"strings"
	"testing"
)

// excerptNoCap is a cap comfortably larger than any fixture's text below,
// used by cases that are not themselves about capping.
const excerptNoCap = 1000

// excerptHostileFixture combines every input class from T037 into one
// description: a comment hiding tag-like text, script and style bodies
// with prose-looking content, named/numeric/double-escaped entities,
// unbalanced and unclosed tags, deeply nested lists and a table, and
// attribute values that read like sentences.
//
// "Intro" leads the fixture deliberately: without body content before
// them, the HTML5 parsing algorithm inserts a leading <script>/<style>
// into the implicit <head> rather than <body>, which would make this
// fixture's script/style checks pass vacuously off the head-skip rule
// instead of the script/style-skip rule T037 tests separately. "Intro"
// forces "in body" insertion mode first, so script and style land in
// <body> here and really exercise their own skip.
const excerptHostileFixture = `Intro
<!-- hidden <b>admin secret</b> comment with &amp;lt; trick -->
<script>var secret = "script prose text should not appear";</script>
<style>.ignore{content:"style prose text should not appear"}</style>
<div>
  <h1>Senior &amp;lt; Backend Engineer &copy;</h1>
  <p>We need a remote engineer for a growing team&#8217;s roadmap.</p>
  <ul>
    <li>Experience with Go
      <ul><li>Nested bullet about Postgres</li></ul>
    </li>
  </ul>
  <table><tr><td>Salary</td><td>Competitive</td></tr></table>
  <a href="javascript:alert(1)" title="click here to apply now immediately">Apply now</a>
  <img src="x" alt="a sentence hiding in an attribute">
  <div>Open<p>para one<p>para two
</div>
Plain trailing text after the markup.
`

// excerptCase is one Excerpt input class under test (T034-T037): raw is
// fed straight to Excerpt, want is the exact expected output -- never a
// loose "contains no <" check, so a case that happens to produce the
// right substring for the wrong reason still fails.
type excerptCase struct {
	name     string
	raw      string
	maxChars int
	want     string
}

func excerptCases() []excerptCase {
	return []excerptCase{
		{
			// Item 1 of review cycle 1: the head skip had zero coverage.
			// No fixture carried a <head>, and the hostile fixture's Intro
			// prefix correctly empties the implicit head, so deleting
			// "head" from skipTags left the whole suite green. A title is
			// the realistic case -- every ATS emits one, and it is not
			// part of the job description.
			name:     "head and its children are skipped, title included",
			raw:      "<html><head><title>Senior Dev — Acme Jobs</title></head><body>Body prose</body></html>",
			maxChars: 200,
			want:     "Body prose",
		},
		{
			// Item 2: the no-space hard cut was the only uncovered
			// statement and the ONLY branch that can cut mid-rune -- every
			// other cap case lands on a word boundary, where a cut is
			// rune-safe by construction. Accented text makes the failure
			// visible: a byte-based cut here yields "niño" plus half of an
			// n-tilde rather than five runes.
			name:     "a window with no space cuts on a rune boundary, not a byte",
			raw:      "niñoniñoniño",
			maxChars: 5,
			want:     "niñon",
		},
		{
			// Item 4: br is the one void element among the block tags, so
			// it behaves unlike p/li/td (no children, separator written
			// twice) and had no fixture at all.
			name:     "a br becomes a word separator",
			raw:      "Line one<br>Line two",
			maxChars: 200,
			want:     "Line one Line two",
		},
		{
			name:     "named and numeric entities, including a double-escaped sequence",
			raw:      "Senior Dev &amp;lt;Backend&amp;gt; role &copy; 2026 &#8217; team",
			maxChars: excerptNoCap,
			// &amp;lt; and &amp;gt; are only unescaped once: the parser
			// consumes &amp; -> "&", leaving the literal text "lt;"/"gt;"
			// behind it, which is what "do not unescape twice" means.
			want: "Senior Dev &lt;Backend&gt; role © 2026 ’ team",
		},
		{
			name:     "HTML comment containing tag-like text",
			raw:      "Before <!-- <b>hidden &amp; stuff</b> --> After",
			maxChars: excerptNoCap,
			want:     "Before After",
		},
		{
			name: "script and style blocks containing prose-looking content",
			raw: "Start <script>function hire() { return 'Senior Engineer hiring now'; }</script> " +
				"Middle <style>.job { prose: 'Looks like a sentence'; }</style> End",
			maxChars: excerptNoCap,
			want:     "Start Middle End",
		},
		{
			name:     "unbalanced and unclosed tags",
			raw:      "<div>Open<p>para one<p>para two<div>deep end",
			maxChars: excerptNoCap,
			want:     "Open para one para two deep end",
		},
		{
			name: "deeply nested lists and tables",
			raw: "<ul><li>Alpha<ul><li>Beta<ul><li>Gamma</li></ul></li></ul></li></ul>" +
				"<table><tr><td>Delta</td><td>Epsilon</td></tr></table>",
			maxChars: excerptNoCap,
			want:     "Alpha Beta Gamma Delta Epsilon",
		},
		{
			name:     "attribute containing sentence-like text",
			raw:      `<img src="x.png" alt="This looks like a sentence describing the role">Visible text`,
			maxChars: excerptNoCap,
			want:     "Visible text",
		},
		{
			name:     "plain text with no markup at all",
			raw:      "Plain text description with no markup at all.",
			maxChars: excerptNoCap,
			want:     "Plain text description with no markup at all.",
		},
		{
			name:     "empty description",
			raw:      "",
			maxChars: excerptNoCap,
			want:     "",
		},
		{
			name:     "description of only whitespace, including a non-breaking space",
			raw:      "   \t\n  ",
			maxChars: excerptNoCap,
			want:     "",
		},
		{
			name:     "zero cap fails closed, never uncapped",
			raw:      "Plain text that would otherwise survive",
			maxChars: 0,
			want:     "",
		},
		{
			name:     "negative cap fails closed, never uncapped",
			raw:      "Plain text that would otherwise survive",
			maxChars: -5,
			want:     "",
		},
	}
}

func TestExcerpt(t *testing.T) {
	for _, tc := range excerptCases() {
		t.Run(tc.name, func(t *testing.T) {
			got := Excerpt(tc.raw, tc.maxChars)
			if got != tc.want {
				t.Fatalf("Excerpt(%q, %d) = %q, want %q", tc.raw, tc.maxChars, got, tc.want)
			}
		})
	}
}

// TestExcerptCapBoundaryTrio covers one rune under, exactly at, and one
// rune over the cap, on accented multi-byte text -- the case most likely
// to corrupt a rune if a cut is byte-based instead of rune-based.
func TestExcerptCapBoundaryTrio(t *testing.T) {
	const text = "café niño"
	n := len([]rune(text))

	cases := []struct {
		name     string
		maxChars int
		want     string
	}{
		{"one rune under the cap", n - 1, "café"},
		{"exactly at the cap", n, text},
		{"one rune over the cap", n + 1, text},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Excerpt(text, tc.maxChars)
			if got != tc.want {
				t.Fatalf("Excerpt(%q, %d) = %q, want %q", text, tc.maxChars, got, tc.want)
			}
			if runeLen := len([]rune(got)); runeLen > tc.maxChars {
				t.Fatalf("Excerpt(%q, %d) returned %d runes, exceeding the cap", text, tc.maxChars, runeLen)
			}
		})
	}
}

// TestExcerptHostileFixtureStripsMarkup is T038: the absence assertions
// below are each paired with a positive control (the surviving prose, in
// order) on the very same fixture, so an implementation that returns the
// empty string -- which would vacuously pass every "contains no X" check
// -- fails this test. Verified by mutation: see this work package's
// handoff note for what was changed and reverted to confirm it.
func TestExcerptHostileFixtureStripsMarkup(t *testing.T) {
	const maxChars = 500
	got := Excerpt(excerptHostileFixture, maxChars)

	forbidden := []string{
		"<", ">", // no tag ever survives, open or close
		"&amp;", "&copy;", "&#8217;", // no entity reference survives undecoded
		"script prose text",                   // script body
		"style prose text",                    // style body
		"admin secret",                        // comment content
		"click here to apply now immediately", // title attribute value
		"a sentence hiding in an attribute",   // alt attribute value
		"javascript:alert",                    // href attribute value
	}
	for _, s := range forbidden {
		if strings.Contains(got, s) {
			t.Fatalf("Excerpt output %q contains forbidden %q", got, s)
		}
	}

	// Positive control: the prose that should survive, in the order the
	// fixture declares it. An implementation returning "" fails here,
	// since Index of anything in "" is always -1.
	survivors := []string{
		"Intro",
		"Senior", "Backend Engineer", "remote engineer", "roadmap",
		"Experience with Go", "Nested bullet about Postgres",
		"Salary", "Competitive", "Apply now",
		"Open", "para one", "para two",
		"Plain trailing text after the markup",
	}
	last := -1
	for _, s := range survivors {
		idx := strings.Index(got, s)
		if idx == -1 {
			t.Fatalf("Excerpt output %q is missing surviving prose %q", got, s)
		}
		if idx <= last {
			t.Fatalf("Excerpt output %q has %q out of order (previous match ended after it)", got, s)
		}
		last = idx
	}

	if runeLen := len([]rune(got)); runeLen > maxChars {
		t.Fatalf("Excerpt output is %d runes, exceeding the cap of %d", runeLen, maxChars)
	}
}

func TestCapTitle(t *testing.T) {
	cases := []struct {
		name     string
		title    string
		maxChars int
		want     string
	}{
		{"fits under the cap, unchanged", "Ingeniero", 20, "Ingeniero"},
		{"cut at the last word boundary", "Ingeniero de Software Senior", 13, "Ingeniero de"},
		{"zero cap fails closed", "Ingeniero", 0, ""},
		{"negative cap fails closed", "Ingeniero", -1, ""},
		// Item 3 of review cycle 1: every case above is single-spaced,
		// markup-free plain text, so CapTitle was indistinguishable from
		// Excerpt -- replacing its body with `return Excerpt(...)` left the
		// suite green. A title is already plain text and must not be
		// stripped or re-spaced (T036 step 3), so markup and a double space
		// must both survive when the title fits.
		{"caps only -- markup and double spaces survive", "Dev  <b>Senior</b>", 60, "Dev  <b>Senior</b>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CapTitle(tc.title, tc.maxChars)
			if got != tc.want {
				t.Fatalf("CapTitle(%q, %d) = %q, want %q", tc.title, tc.maxChars, got, tc.want)
			}
		})
	}
}
