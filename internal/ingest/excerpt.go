// Package ingest turns adapter output into the fields the store persists.
// This file (excerpt.go, WP06) owns one narrow slice of that: turning a raw
// HTML (or plain-text) job description into a capped, markup-free excerpt,
// and capping a title the same way. WP07, WP08, WP09 and WP10 add the rest
// of this package (company normalisation, dedup, upsert, the run loop) from
// their own lanes.
//
// This is the mission's untrusted-input boundary: every byte Excerpt sees
// was written by a stranger and published by a third party. It is returned
// only as capped, sanitized data -- never as anything instruction-shaped --
// and the cap (PRD §8.2, C-006: no full description is ever kept) is
// applied here, before the value leaves this package, not afterwards by a
// caller that might forget.
package ingest

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// bullet starts a list item in the summary.
const bullet = "• "

// skipTags are elements whose entire subtree is never description text:
// script and style bodies are code, not prose, comments are never
// rendered, and head (so title) describes the document, not the posting.
var skipTags = map[string]bool{
	"script": true,
	"style":  true,
	"head":   true,
}

// breakTags are elements whose boundary becomes a line break, so text from adjacent elements -- a list item
// followed by another -- never runs together. The value is how many newlines the boundary guarantees: 2 (a blank
// line) between paragraph-like blocks, 1 between lines.
var breakTags = map[string]int{
	"p": 2, "h1": 2, "h2": 2, "h3": 2, "h4": 2, "h5": 2, "h6": 2, "table": 2, "blockquote": 2,
	"div": 1, "li": 1, "ul": 1, "ol": 1, "tr": 1, "section": 1, "article": 1,
}

// cellTags separate their text with a space: adjacent table cells stay on one line.
var cellTags = map[string]bool{"td": true, "th": true}

// markupLeft finds escaped markup that survived the first parse: a closing tag ("</" and a letter). An opening
// tag alone is not enough: prose such as "a <b and 3 < 4" must keep every word.
var markupLeft = regexp.MustCompile(`</[A-Za-z]`)

// textWriter collects text nodes; bullets says whether a list item starts with a bullet.
type textWriter struct {
	b       strings.Builder
	bullets bool
}

// Excerpt turns raw (HTML, or plain text with no markup at all) into
// whitespace-normalised plain text capped at maxChars runes. maxChars is
// the caller's run.excerpt_max_chars (internal/source.RunLimits); this
// package holds no default of its own. A zero or negative maxChars is a
// caller's programming error, not a "no limit": it returns empty rather
// than an uncapped string, so a misconfiguration fails closed instead of
// silently keeping a full description (C-006).
func Excerpt(raw string, maxChars int) string {
	return capAtWordBoundary(normalizeLines(extractText(raw, true)), maxChars)
}

// cleanText is Excerpt without the cap, the line breaks or the bullets: markup removed and all whitespace
// collapsed to single spaces. Parsing reads the whole text through it (fullText in interpret.go), one
// piece at a time, so a tag left open in one piece cannot swallow the next.
func cleanText(raw string) string {
	return normalizeWhitespace(extractText(raw, false))
}

// CapTitle length-limits a job title the same way Excerpt caps its text:
// cut on a rune boundary, at the last word boundary at or before maxChars
// when one exists. Unlike Excerpt it caps only -- a title is already plain
// text, never HTML, so there is nothing here to parse or strip, and no
// whitespace normalisation to apply.
func CapTitle(title string, maxChars int) string {
	return capAtWordBoundary(title, maxChars)
}

// extractText parses raw as HTML and walks the resulting tree, collecting
// only text node contents in document order. html.Parse never fails on
// arbitrary input (it is built to recover from malformed markup per the
// HTML5 parsing algorithm) and plain text with no markup at all parses into
// a single text node under <body>, which this walk collects unchanged --
// the Lever plain-text case.
//
// Some boards (Greenhouse) send their HTML entity-escaped, so one parse leaves literal tags in the text. When it
// does, the text is parsed once more -- never a third time, so input escaped many times cannot loop.
func extractText(raw string, bullets bool) string {
	text := walkHTML(raw, bullets)
	if markupLeft.MatchString(text) {
		text = walkHTML(text, bullets)
	}

	return text
}

func walkHTML(raw string, bullets bool) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return ""
	}

	w := &textWriter{bullets: bullets}
	w.collect(doc)

	return w.b.String()
}

// lineBreak makes the text end with at least n newlines (none at its start).
func (w *textWriter) lineBreak(n int) {
	if w.b.Len() == 0 {
		return
	}

	cur := w.b.String()
	have := min(len(cur)-len(strings.TrimRight(cur, "\n")), n)

	w.b.WriteString(strings.Repeat("\n", n-have))
}

// collect walks n and its children in document order, writing every text
// node's already-unescaped content. It skips script, style, head and comment
// nodes -- and everything inside them -- entirely, and never collects an
// attribute value.
func (w *textWriter) collect(n *html.Node) {
	switch n.Type {
	case html.CommentNode:
		return
	case html.TextNode:
		w.b.WriteString(n.Data)
	case html.ElementNode:
		w.element(n)
	default:
		w.children(n)
	}
}

// element drops script/style/head (and their children) outright, and
// otherwise separates a block element's contents from its neighbours.
func (w *textWriter) element(n *html.Node) {
	if skipTags[n.Data] {
		return
	}

	switch {
	case n.Data == "br":
		w.b.WriteByte('\n')
	case cellTags[n.Data]:
		w.b.WriteByte(' ')
	case breakTags[n.Data] > 0:
		w.lineBreak(breakTags[n.Data])

		if n.Data == "li" && w.bullets {
			w.b.WriteString(bullet)
		}
	}

	w.children(n)

	if k := breakTags[n.Data]; k > 0 {
		w.lineBreak(k)
	} else if cellTags[n.Data] {
		w.b.WriteByte(' ')
	}
}

func (w *textWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.collect(c)
	}
}

// normalizeLines collapses the spaces inside every line (Unicode whitespace such as a non-breaking space
// included), trims each line, and keeps at most one blank line in a row, none at the ends. It is the line-keeping
// counterpart of normalizeWhitespace and equally deterministic: the ingest fingerprint reads its output.
func normalizeLines(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))

	for _, l := range lines {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}

		out = append(out, l)
	}

	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// normalizeWhitespace collapses every run of whitespace -- including
// Unicode whitespace such as a non-breaking space, common in pasted job
// descriptions -- to one ASCII space, and trims the ends. It is
// deterministic by construction (a pure function of its input only), which
// is what WP08's fingerprint, computed over stored fields, depends on: the
// same input always normalises to the same output. It never lowercases,
// strips accents or otherwise canonicalises -- that is normalisation for
// matching, the maintainer's deduplication work (C-011), not this.
func normalizeWhitespace(s string) string {
	var b strings.Builder
	inSpace := true // treat the start as already-space, so leading runs trim
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
			}
			inSpace = true
			continue
		}
		b.WriteRune(r)
		inSpace = false
	}
	return strings.TrimRight(b.String(), " ")
}

// capAtWordBoundary returns s capped at maxChars runes, never cutting
// mid-rune, and never exceeding maxChars to find a word boundary: if s
// already fits, it is returned unchanged; otherwise the cut prefers the
// last space within the first maxChars runes (dropping it, so the result
// ends with a whole word) and falls back to a hard cut at exactly maxChars
// only when no such space exists. No ellipsis or other marker is ever
// appended, and maxChars <= 0 returns empty rather than uncapped text.
func capAtWordBoundary(s string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	window := runes[:maxChars]
	for i := len(window) - 1; i >= 0; i-- {
		if unicode.IsSpace(window[i]) {
			return strings.TrimRightFunc(string(window[:i]), unicode.IsSpace)
		}
	}
	return string(window)
}
