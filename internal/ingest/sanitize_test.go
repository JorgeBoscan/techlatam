package ingest

import (
	"strings"
	"testing"
	"unicode"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// hasHidden reports a control character or a bidi control in s, other than
// the ones in keep.
func hasHidden(s, keep string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return !strings.ContainsRune(keep, r) && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r))
	})
}

// TestSanitizeRaw_StripsControlAndBidiCharacters: third-party text can carry a
// right-to-left override that disguises "exe.png" as "gnp.exe", or a terminal
// escape sequence. Neither survives ingest, in any stored field.
func TestSanitizeRaw_StripsControlAndBidiCharacters(t *testing.T) {
	const hidden = "\u202e\u202a\u202b\u202c\u202d\u2066\u2067\u2068\u2069\u200e\u200f\u061c\x1b\x7f\u0085\u009b\r\v\f"
	raw := sanitizeRaw(source.RawJob{
		Title:          " \u202egnp.exe Engineer\x1b[31m \n",
		EmployerName:   "Acme\u2066 Labs\u2069",
		RawDescription: "Line one\n\tLine two\x1b\u202e" + hidden,
		Facts:          source.Facts{Department: "Eng\u200fineering", Language: "e\x00n\u202d", WorkMode: "remote\x07"},
		Attribution: source.Attribution{ //nolint:gosec // G101 false positive: display string
			Name:   "Green\u202ahouse",
			Credit: "via\u2067 board",
		},
	})

	if raw.Title != "gnp.exe Engineer[31m" {
		t.Errorf("Title = %q, want %q", raw.Title, "gnp.exe Engineer[31m")
	}
	if raw.EmployerName != "Acme Labs" {
		t.Errorf("EmployerName = %q, want %q", raw.EmployerName, "Acme Labs")
	}
	if raw.RawDescription != "Line one\n\tLine two" {
		t.Errorf("RawDescription = %q, want the newline and tab kept and nothing else hidden", raw.RawDescription)
	}
	for name, v := range map[string]string{
		"Department": raw.Facts.Department, "Language": raw.Facts.Language, "WorkMode": raw.Facts.WorkMode,
		"Attribution.Name": raw.Attribution.Name, "Attribution.Credit": raw.Attribution.Credit,
	} {
		if hasHidden(v, "") {
			t.Errorf("%s = %q still holds a control or bidi character", name, v)
		}
	}
}

// TestSanitizeLine_NewlinesBecomeSpaces: a single-line field keeps no control
// character, but a line break between two words must not glue them together.
func TestSanitizeLine_NewlinesBecomeSpaces(t *testing.T) {
	if got := cleanLine("Senior\nBackend\tEngineer"); got != "Senior Backend Engineer" {
		t.Errorf("cleanLine = %q, want %q", got, "Senior Backend Engineer")
	}
}

// TestLocationAndPlaces_StripHidden: places are cleaned where they are stored.
func TestLocationAndPlaces_StripHidden(t *testing.T) {
	if got := locationText([]string{"\u202eSão Paulo\x1b", "Remote\u2066"}); got != "São Paulo; Remote" {
		t.Errorf("locationText = %q, want %q", got, "São Paulo; Remote")
	}
	for _, p := range cleanPlaces([]string{"Bogot\u200fá\x1b"}) {
		if p != "Bogotá" {
			t.Errorf("cleanPlaces = %q, want %q", p, "Bogotá")
		}
	}
}

func TestSanitizeRaw_CleansEmploymentTypeAndTagsWithoutTouchingTheCaller(t *testing.T) {
	rtl := string(rune(0x202e))
	in := source.RawJob{Facts: source.Facts{EmploymentType: "Full" + rtl + "-time\n", Tags: []string{"G" + rtl + "o"}}}
	got := sanitizeRaw(in)
	if got.Facts.EmploymentType != "Full-time" || got.Facts.Tags[0] != "Go" {
		t.Errorf("got %q %q", got.Facts.EmploymentType, got.Facts.Tags)
	}
	if in.Facts.Tags[0] != "G"+rtl+"o" {
		t.Error("sanitizeRaw changed the caller's tags slice")
	}
}
