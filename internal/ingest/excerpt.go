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
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// skipTags are elements whose entire subtree is never description text:
// script and style bodies are code, not prose, comments are never
// rendered, and head (so title) describes the document, not the posting.
var skipTags = map[string]bool{
	"script": true,
	"style":  true,
	"head":   true,
}

// blockTags are elements whose boundary must become a word separator, so
// text from adjacent elements -- a list item followed by another, a table
// cell followed by the next -- never runs together into one word.
var blockTags = map[string]bool{
	"p": true, "div": true, "li": true, "br": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"tr": true, "td": true, "th": true,
	"ul": true, "ol": true, "table": true,
	"section": true, "article": true, "blockquote": true,
}

// Excerpt turns raw (HTML, or plain text with no markup at all) into
// whitespace-normalised plain text capped at maxChars runes. maxChars is
// the caller's run.excerpt_max_chars (internal/source.RunLimits); this
// package holds no default of its own. A zero or negative maxChars is a
// caller's programming error, not a "no limit": it returns empty rather
// than an uncapped string, so a misconfiguration fails closed instead of
// silently keeping a full description (C-006).
func Excerpt(raw string, maxChars int) string {
	return capAtWordBoundary(cleanText(raw), maxChars)
}

// cleanText is Excerpt without the cap: markup removed and whitespace
// collapsed. Parsing reads the whole text through it (fullText in interpret.go), one
// piece at a time, so a tag left open in one piece cannot swallow the next.
func cleanText(raw string) string {
	return normalizeWhitespace(extractText(raw))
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
func extractText(raw string) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return ""
	}
	var b strings.Builder
	collectText(doc, &b)
	return b.String()
}

// collectText walks n and its children in document order, writing every
// text node's already-unescaped content to b. It skips script, style,
// head and comment nodes -- and everything inside them -- entirely, never
// collects an attribute value, and surrounds a block element's contents
// with a separator so adjacent elements do not run their text together.
func collectText(n *html.Node, b *strings.Builder) {
	switch n.Type {
	case html.CommentNode:
		return
	case html.TextNode:
		b.WriteString(n.Data)
		return
	case html.ElementNode:
		collectElement(n, b)
		return
	default:
		collectChildren(n, b)
	}
}

// collectElement handles one html.ElementNode: it drops script/style/head
// (and their children) outright, and otherwise writes a separator before
// and after a block tag's children so e.g. two adjacent <li> contents
// never merge into one word.
func collectElement(n *html.Node, b *strings.Builder) {
	if skipTags[n.Data] {
		return
	}
	block := blockTags[n.Data]
	if block {
		b.WriteByte(' ')
	}
	collectChildren(n, b)
	if block {
		b.WriteByte(' ')
	}
}

// collectChildren recurses collectText over every direct child of n, in
// order.
func collectChildren(n *html.Node, b *strings.Builder) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectText(c, b)
	}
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
			return strings.TrimRight(string(window[:i]), " ")
		}
	}
	return string(window)
}
