// facts.go holds the limits and the lenient readers every adapter passes a
// source's places, work mode, salary and extra text through. A reply is
// untrusted: one missing, null or wrongly typed optional fact leaves that
// fact empty and never rejects the job or the reply, which is why adapters
// hold these fields as json.RawMessage and read them here instead of
// decoding them into typed struct fields (a wrong type would fail the whole
// decode).

package source

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Limits on the facts a RawJob carries (contracts/interfaces.md). Replies are
// untrusted, so a fact past its limit is dropped, never stored. The one
// exception is Department, which is cut to MaxDepartmentChars instead.
// Lengths count characters, not bytes.
const (
	// MaxLocations and MaxCountryCodes bound each list. MaxLocationChars and
	// MaxCountryCodeChars bound each item. Past any of the four, both lists
	// are empty: a clipped place would read as a different place.
	MaxLocations        = 50
	MaxCountryCodes     = 50
	MaxLocationChars    = 300
	MaxCountryCodeChars = 10

	// MaxWorkModeChars, MaxCurrencyChars and MaxIntervalChars bound one text
	// fact each; a longer one is empty.
	MaxWorkModeChars = 50
	MaxCurrencyChars = 50
	MaxIntervalChars = 50

	// MaxDepartmentChars caps a department; a longer one is cut to it.
	MaxDepartmentChars = 200

	// MaxTags bounds the tag list (the first ones are kept) and MaxTagChars
	// each tag (a longer one is cut), like MaxDepartmentChars.
	MaxTags     = MaxLocations
	MaxTagChars = MaxDepartmentChars

	// MaxExtraTextChars bounds all extra text together. There is no limit on
	// the number of pieces.
	MaxExtraTextChars = 100_000
)

// Places collects a posting's places and country codes. Not sent (missing or
// null, including a null list item) is skipped. Anything wrongly typed, or
// any limit exceeded, leaves both lists empty in Result, so the job stays
// unknown rather than half-known. The zero value is ready to use.
type Places struct {
	locations []string
	codes     []string
	bad       bool
}

func isNull(raw json.RawMessage) bool {
	s := bytes.TrimSpace(raw)
	return len(s) == 0 || string(s) == "null"
}

// Sent reports whether raw was sent: not missing and not null.
func Sent(raw json.RawMessage) bool { return !isNull(raw) }

// text reads raw as a string: "" and no error when not sent (missing or
// null), an error when it is sent with another type.
func text(raw json.RawMessage) (string, error) {
	if isNull(raw) {
		return "", nil
	}
	var s string
	err := json.Unmarshal(raw, &s)
	return s, err
}

// number reads raw as a JSON number; nil when not sent or not a number.
func number(raw json.RawMessage) *float64 {
	var f float64
	if isNull(raw) || json.Unmarshal(raw, &f) != nil {
		return nil
	}
	return &f
}

// Int returns raw as a whole number, or 0 when it is missing, null, not a number or not whole. Use it for a date
// sent as a count, where only that piece is lost.
func Int(raw json.RawMessage) int64 {
	var n int64
	if isNull(raw) || json.Unmarshal(raw, &n) != nil {
		return 0
	}
	return n
}

// Text returns raw as a string, or "" when it is missing, null or not a
// string. Use it for extra text, where only that piece is lost.
func Text(raw json.RawMessage) string {
	s, _ := text(raw)
	return s
}

// shortText is Text, but empty past maxChars.
func shortText(raw json.RawMessage, maxChars int) string {
	if s := Text(raw); utf8.RuneCountInString(s) <= maxChars {
		return s
	}
	return ""
}

// WorkMode returns the work mode as sent, or "" when it is missing, null,
// wrongly typed or longer than MaxWorkModeChars.
func WorkMode(raw json.RawMessage) string { return shortText(raw, MaxWorkModeChars) }

// Department returns raw as a department: trimmed and cut to
// MaxDepartmentChars characters, or "" when it is missing, null or not a
// string.
func Department(raw json.RawMessage) string {
	return string(truncate([]rune(strings.TrimSpace(Text(raw))), MaxDepartmentChars))
}

// EmploymentType returns raw as an employment type, read like Department.
func EmploymentType(raw json.RawMessage) string { return Department(raw) }

// Tags returns the strings in raw as tags: each trimmed and cut to
// MaxTagChars, empty and wrongly typed items skipped, at most MaxTags kept.
// nil when raw is missing, null or not a list.
func Tags(raw json.RawMessage) []string {
	items, err := Items(raw)
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if t := strings.TrimSpace(Text(it)); t != "" && len(out) < MaxTags {
			out = append(out, string(truncate([]rune(t), MaxTagChars)))
		}
	}
	return out
}

func truncate(r []rune, maxChars int) []rune {
	if len(r) > maxChars {
		return r[:maxChars]
	}
	return r
}

// Language returns raw as an ISO 639-1 code in lower case, or "" (unknown)
// when it is missing, null, not a string, or not two ASCII letters once
// trimmed and lowered: "english", "EN-us" and a source's own "not specified"
// marker are all unknown.
func Language(raw json.RawMessage) string {
	s := strings.ToLower(strings.TrimSpace(Text(raw)))
	if len(s) == 2 && isLower(s[0]) && isLower(s[1]) {
		return s
	}
	return ""
}

func isLower(b byte) bool { return b >= 'a' && b <= 'z' }

// dig returns the value at keys inside the JSON object raw. A missing key or
// a null on the way is not sent (nil, nil); a non-object on the way is an
// error. With no keys it returns raw.
func dig(raw json.RawMessage, keys ...string) (json.RawMessage, error) {
	for _, k := range keys {
		if isNull(raw) {
			return nil, nil
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		raw = m[k]
	}
	return raw, nil
}

// Field is dig where a value of the wrong shape counts as not sent.
func Field(raw json.RawMessage, keys ...string) json.RawMessage {
	v, _ := dig(raw, keys...)
	return v
}

// Items splits the JSON array raw. Null or missing is no items; a
// non-array is an error.
func Items(raw json.RawMessage) ([]json.RawMessage, error) {
	if isNull(raw) {
		return nil, nil
	}
	var items []json.RawMessage
	err := json.Unmarshal(raw, &items)
	return items, err
}

// Bad marks the places unusable, for a wrongly typed value the caller met
// itself.
func (p *Places) Bad() { p.bad = true }

// Location adds the string at keys inside raw as a place name.
func (p *Places) Location(raw json.RawMessage, keys ...string) { p.add(&p.locations, raw, keys) }

// Code adds the string at keys inside raw as a country code.
func (p *Places) Code(raw json.RawMessage, keys ...string) { p.add(&p.codes, raw, keys) }

// LocationList adds each string of the array at keys inside raw as a place
// name.
func (p *Places) LocationList(raw json.RawMessage, keys ...string) {
	v, err := dig(raw, keys...)
	if err != nil {
		p.bad = true
		return
	}
	items, err := Items(v)
	if err != nil {
		p.bad = true
		return
	}
	for _, item := range items {
		p.add(&p.locations, item, nil)
	}
}

func (p *Places) add(dst *[]string, raw json.RawMessage, keys []string) {
	v, err := dig(raw, keys...)
	if err != nil {
		p.bad = true
		return
	}
	s, err := text(v)
	if err != nil {
		p.bad = true
		return
	}
	if s != "" {
		*dst = append(*dst, s)
	}
}

// Result returns the places and the country codes, both empty when anything
// was wrongly typed or past a limit.
func (p *Places) Result() (locations, countryCodes []string) {
	if p.bad || len(p.locations) > MaxLocations || len(p.codes) > MaxCountryCodes ||
		tooLong(p.locations, MaxLocationChars) || tooLong(p.codes, MaxCountryCodeChars) {
		return nil, nil
	}
	return p.locations, p.codes
}

func tooLong(items []string, maxChars int) bool {
	for _, s := range items {
		if utf8.RuneCountInString(s) > maxChars {
			return true
		}
	}
	return false
}

// NewSalary builds the salary from the four values a source sent, as they
// are: no conversion, no default. A bound that is missing, null or not a
// number is nil, never 0; a currency or interval that is not a string within
// its limit is empty. It returns nil when nothing was sent.
func NewSalary(minimum, maximum, currency, interval json.RawMessage) *Salary {
	s := &Salary{
		Min:      number(minimum),
		Max:      number(maximum),
		Currency: shortText(currency, MaxCurrencyChars),
		Interval: shortText(interval, MaxIntervalChars),
	}
	if s.Min == nil && s.Max == nil && s.Currency == "" && s.Interval == "" {
		return nil
	}
	return s
}

// ExtraText keeps the non-empty pieces in order, cutting at MaxExtraTextChars
// characters in total: the piece that crosses the limit is cut and the rest
// are dropped. The number of pieces is not limited.
func ExtraText(pieces []string) []string {
	room := MaxExtraTextChars
	var out []string
	for _, piece := range pieces {
		if piece == "" || room <= 0 {
			continue
		}
		if r := []rune(piece); len(r) > room {
			piece = string(r[:room])
		}
		room -= utf8.RuneCountInString(piece)
		out = append(out, piece)
	}
	return out
}
