// Package ingest: this file (sanitize.go, mission v0-03 WP06) holds the
// small helpers that make a third-party string safe to store and to log.
package ingest

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// maxPlaceChars is the longest unresolved place that is recorded (FR-016).
const maxPlaceChars = 200

// What a log line may say about a link or an id of a posting (T017). A value
// that does not fit is replaced by a fixed word.
const (
	maxLoggedLinkChars = 200
	maxLoggedIDChars   = 128
	unloggedLink       = "link-not-logged"
	unloggedID         = "id-not-logged"
	maxLocationChars   = 200 // the contract's cap on Job.location
	idChars            = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
)

// cleanString makes s storable: Postgres rejects a NUL character in text
// and in jsonb, and rejects bytes that are not valid UTF-8, so a job whose
// location or title carried either would otherwise be lost whole.
func cleanString(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	return strings.ToValidUTF8(s, "�")
}

// cleanLine is cleanString for a single-line field (title, names, places):
// every C0/C1 control character (ESC included) and every bidi control (the
// overrides and isolates U+202A-202E, U+2066-2069, and the marks U+200E,
// U+200F, U+061C) is removed, so no field can disguise "exe.png" as
// "gnp.exe" or carry a terminal escape. A line break or tab becomes a space,
// so two words never glue together. Trimmed afterwards.
func cleanLine(s string) string {
	return strings.TrimSpace(stripHidden(cleanString(s), func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return -1
	}))
}

// cleanMultiline is cleanLine for a multi-line field (a description): newlines
// and tabs are kept, every other control and bidi character is removed.
func cleanMultiline(s string) string {
	return strings.TrimSpace(stripHidden(cleanString(s), func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		return -1
	}))
}

// stripHidden maps every control and bidi control character of s through
// keep (-1 drops it) and leaves every other character as it is.
func stripHidden(s string, keep func(rune) rune) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return keep(r)
		}
		return r
	}, s)
}

// cutChars keeps the first n characters of s, never half of one.
func cutChars(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// locationText is the places the source gave, cleaned, without empties or
// duplicates, joined with "; " and capped; empty when there are none.
func locationText(places []string) string {
	var kept []string
	seen := map[string]bool{}
	for _, p := range places {
		p = cleanLine(p)
		if p != "" && !seen[p] {
			seen[p] = true
			kept = append(kept, p)
		}
	}
	// A cut can leave a separator or half a place at the end: drop the separator.
	return strings.TrimRight(cutChars(strings.Join(kept, "; "), maxLocationChars), "; ")
}

// sanitizeRaw cleans every string of raw that reaches the database, for every
// source (links only by cleanString: a link holding a hidden character must
// fail validation, not be repaired into a valid one): the description keeps its newlines and tabs
// (cleanMultiline), every other field is one line (cleanLine). Places are cleaned where they are
// recorded (locationText, cleanPlaces); the length caps apply after cleaning,
// which only ever shortens a value.
func sanitizeRaw(raw source.RawJob) source.RawJob {
	// The source key and the posting id identify a stored job; they are never
	// shown, and trimming them could split one posting into two rows.
	raw.SourceKey = cleanString(raw.SourceKey)
	raw.ExternalID = cleanString(raw.ExternalID)
	raw.URL = cleanString(raw.URL) // a link with a hidden character is rejected later, not repaired
	raw.Title = cleanLine(raw.Title)
	raw.RawDescription = cleanMultiline(raw.RawDescription)
	raw.EmployerName = cleanLine(raw.EmployerName)
	raw.EmployerID = cleanLine(raw.EmployerID)
	raw.Facts.WorkMode = cleanLine(raw.Facts.WorkMode)
	raw.Facts.Department = cleanLine(raw.Facts.Department)
	raw.Facts.EmploymentType = cleanLine(raw.Facts.EmploymentType)
	raw.Facts.Tags = slices.Clone(raw.Facts.Tags)
	for i, t := range raw.Facts.Tags {
		raw.Facts.Tags[i] = cleanLine(t)
	}
	raw.Facts.Language = cleanLine(raw.Facts.Language)
	raw.Attribution.Name = cleanLine(raw.Attribution.Name)
	raw.Attribution.Type = cleanLine(raw.Attribution.Type)
	raw.Attribution.URL = cleanString(raw.Attribution.URL)
	raw.Attribution.Credit = cleanLine(raw.Attribution.Credit)
	return raw
}

// cleanPlaces prepares unresolved places for counting: cleaned, cut to
// maxPlaceChars, without empty ones or repeats, and sorted. The sort is what
// keeps two jobs that count the same places at the same time from locking
// them in opposite orders (store.CountUnresolvedPlaces).
func cleanPlaces(places []string) []string {
	out := make([]string, 0, len(places))
	for _, place := range places {
		if place = cutChars(cleanLine(place), maxPlaceChars); place != "" {
			out = append(out, place)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// logLink is the only form in which a posting's link is logged: an https link
// with a host and no user info, query or fragment, cut to maxLoggedLinkChars;
// anything else (free text, another scheme, a link with a secret in it) is the
// fixed word unloggedLink. Every real link of the four sources fits, except one
// with a query (a Greenhouse employer's own site, "?gh_jid=...").
// Known limit: the path of an https link can still carry words; T017 allows links.
func logLink(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(link, "?#") || !isPlainASCII(link) {
		return unloggedLink
	}
	return cutChars(link, maxLoggedLinkChars)
}

// logPath is a request path safe to log: its query dropped, plain ASCII, cut
// to the logged-link length, else the unlogged marker.
func logPath(path string) string {
	path, _, _ = strings.Cut(path, "?")
	if !isPlainASCII(path) {
		return unloggedLink
	}
	return cutChars(path, maxLoggedLinkChars)
}

// isPlainASCII reports whether every byte of s is a visible ASCII character: no
// space, no control character, no newline.
func isPlainASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// logID is the only form in which a posting's id is logged: short, and made of
// letters, digits, "-" and "_" (numbers, UUIDs and slugs, which are all the
// four sources use); anything else is the fixed word unloggedID.
func logID(id string) string {
	if len(id) > maxLoggedIDChars || strings.Trim(id, idChars) != "" {
		return unloggedID
	}
	return id
}

// errType names the type of err's innermost error. It is all a log or a run
// record may say about a failed job: a database error's text can quote the
// value that broke it, and that value is job text.
func errType(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}

// errKind names which of our own fixed error kinds err is: fixed words, and a
// status code, never any of the error's text.
func errKind(err error) string {
	kind, status := errKindStatus(err)
	if status != 0 {
		return fmt.Sprintf("%s %d", kind, status)
	}
	return kind
}

// errKindStatus is errKind in two parts: the fixed kind word, and the HTTP status for kind "http_status" (zero for
// every other kind). The admin failure list stores them apart.
func errKindStatus(err error) (kind string, status int) {
	var statusErr *source.StatusError
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	var xmlSyntax *xml.SyntaxError
	switch {
	case errors.Is(err, source.ErrChallenge):
		return "bot_challenge", 0
	case errors.Is(err, source.ErrTooLarge):
		return "cap", 0
	case errors.As(err, &statusErr):
		return "http_status", statusErr.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", 0
	case errors.As(err, &syntax), errors.As(err, &typ), errors.As(err, &xmlSyntax):
		return "bad_shape", 0
	}
	return "other", 0
}
