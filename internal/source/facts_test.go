package source_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

// jsonStrings renders n copies of s as a JSON array of strings.
func jsonStrings(n int, s string) json.RawMessage {
	b, _ := json.Marshal(slicesRepeat(s, n))
	return b
}

func slicesRepeat(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func jsonString(s string) json.RawMessage { b, _ := json.Marshal(s); return b }

func TestPlaces_KeepsValuesAsSentAndCodesApart(t *testing.T) {
	var p source.Places
	p.Location(raw(`{"location":"Remote, Canada; Remote, United States"}`), "location")
	p.LocationList(raw(`{"all":["Brazil","remote_local"]}`), "all")
	p.Code(raw(`"BR"`))
	locs, codes := p.Result()
	if want := []string{
		"Remote, Canada; Remote, United States",
		"Brazil",
		"remote_local",
	}; !reflect.DeepEqual(
		locs,
		want,
	) {
		t.Errorf("Locations = %q, want %q", locs, want)
	}
	if want := []string{"BR"}; !reflect.DeepEqual(codes, want) {
		t.Errorf("CountryCodes = %q, want %q", codes, want)
	}
}

func TestPlaces_NotSentIsSkippedAndKeepsTheRest(t *testing.T) {
	var p source.Places
	p.Location(nil, "location")                                 // field missing
	p.Location(raw(`{"location":null}`), "location")            // null
	p.Location(raw(`null`), "location")                         // whole object null
	p.LocationList(raw(`{"all":["Peru",null,"Chile"]}`), "all") // null item
	p.LocationList(raw(`{"all":null}`), "all")                  // null list
	p.Code(raw(`null`))                                         // null code
	locs, codes := p.Result()
	if want := []string{"Peru", "Chile"}; !reflect.DeepEqual(locs, want) {
		t.Errorf("Locations = %q, want %q", locs, want)
	}
	if len(codes) != 0 {
		t.Errorf("CountryCodes = %q, want none", codes)
	}
}

func TestPlaces_WronglyTypedLeavesBothEmpty(t *testing.T) {
	cases := map[string]func(p *source.Places){
		"location is a number":  func(p *source.Places) { p.Location(raw(`{"location":5}`), "location") },
		"location is an object": func(p *source.Places) { p.Location(raw(`{"location":{}}`), "location") },
		"container is a string": func(p *source.Places) { p.Location(raw(`"x"`), "location") },
		"list is a string":      func(p *source.Places) { p.LocationList(raw(`{"all":"Peru"}`), "all") },
		"list item is a number": func(p *source.Places) { p.LocationList(raw(`{"all":["Peru",7]}`), "all") },
		"code is a number":      func(p *source.Places) { p.Code(raw(`44`)) },
		"explicitly marked bad": func(p *source.Places) { p.Bad() },
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			var p source.Places
			p.Location(raw(`"Mexico"`))
			p.Code(raw(`"MX"`))
			bad(&p)
			locs, codes := p.Result()
			if len(locs) != 0 || len(codes) != 0 {
				t.Errorf("Result() = %q, %q, want both empty", locs, codes)
			}
		})
	}
}

// TestPlaces_Limits checks each limit on its own: a value at the limit is
// kept, one past it empties BOTH lists (it is never cut).
func TestPlaces_Limits(t *testing.T) {
	cases := []struct {
		name    string
		atLimit func(p *source.Places)
		over    func(p *source.Places)
	}{
		// Each case starts with one valid place and one valid code, so
		// "at the limit" is the limit minus that one.
		{"number of locations",
			func(p *source.Places) { p.LocationList(jsonStrings(49, "x")) },
			func(p *source.Places) { p.LocationList(jsonStrings(50, "x")) }},
		{"number of country codes",
			func(p *source.Places) {
				for range 49 {
					p.Code(raw(`"BR"`))
				}
			},
			func(p *source.Places) {
				for range 50 {
					p.Code(raw(`"BR"`))
				}
			}},
		{"location length (characters, not bytes)",
			func(p *source.Places) { p.Location(jsonString(strings.Repeat("é", 300))) },
			func(p *source.Places) { p.Location(jsonString(strings.Repeat("é", 301))) }},
		{"country code length",
			func(p *source.Places) { p.Code(jsonString(strings.Repeat("c", 10))) },
			func(p *source.Places) { p.Code(jsonString(strings.Repeat("c", 11))) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var ok source.Places
			ok.Location(raw(`"Peru"`))
			ok.Code(raw(`"PE"`))
			c.atLimit(&ok)
			if locs, codes := ok.Result(); len(locs) == 0 || len(codes) == 0 {
				t.Errorf("at the limit: Result() = %d locations, %d codes, want both kept", len(locs), len(codes))
			}

			var bad source.Places
			bad.Location(raw(`"Peru"`))
			bad.Code(raw(`"PE"`))
			c.over(&bad)
			if locs, codes := bad.Result(); len(locs) != 0 || len(codes) != 0 {
				t.Errorf("past the limit: Result() = %d locations, %d codes, want both empty", len(locs), len(codes))
			}
		})
	}
}

func TestWorkMode(t *testing.T) {
	cases := []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{"as sent, not mapped", raw(`"remote_local"`), "remote_local"},
		{"missing", nil, ""},
		{"null", raw(`null`), ""},
		{"wrong type", raw(`true`), ""},
		{
			"at the limit",
			jsonString(strings.Repeat("m", 50)),
			strings.Repeat("m", 50),
		},
		{"past the limit", jsonString(strings.Repeat("m", 51)), ""},
		{"limit counts characters, not bytes", jsonString(strings.Repeat("é", 50)),
			strings.Repeat("é", 50)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := source.WorkMode(c.in); got != c.want {
				t.Errorf("WorkMode() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestNewSalary_ValuesAsSent(t *testing.T) {
	s := source.NewSalary(raw(`1200.5`), raw(`1800`), raw(`"usd"`), raw(`"per-year-salary"`))
	if s == nil || s.Min == nil || s.Max == nil {
		t.Fatalf("NewSalary() = %+v, want both bounds", s)
	}
	if *s.Min != 1200.5 || *s.Max != 1800 || s.Currency != "usd" || s.Interval != "per-year-salary" {
		t.Errorf("NewSalary() = %v %v %q %q, want values unchanged", *s.Min, *s.Max, s.Currency, s.Interval)
	}
}

func TestNewSalary_MissingIsNotZero(t *testing.T) {
	for name, in := range map[string]json.RawMessage{"absent": nil, "null": raw(`null`)} {
		s := source.NewSalary(in, raw(`900`), nil, nil)
		if s == nil || s.Min != nil {
			t.Errorf("%s min: Min = %v, want nil (not sent is not zero)", name, s)
		}
		s = source.NewSalary(raw(`900`), in, nil, nil)
		if s == nil || s.Max != nil {
			t.Errorf("%s max: Max = %v, want nil (not sent is not zero)", name, s)
		}
	}
	if s := source.NewSalary(nil, nil, nil, nil); s != nil {
		t.Errorf("NewSalary(nothing sent) = %+v, want nil", s)
	}
}

func TestNewSalary_BadFactLeavesOnlyThatFactEmpty(t *testing.T) {
	s := source.NewSalary(raw(`"lots"`), raw(`2000`), raw(`"usd"`), raw(`"year"`))
	if s == nil || s.Min != nil || s.Max == nil || *s.Max != 2000 || s.Currency != "usd" || s.Interval != "year" {
		t.Errorf("bad min: %+v, want only Min empty", s)
	}
	s = source.NewSalary(raw(`1000`), raw(`{}`), raw(`"usd"`), raw(`"year"`))
	if s == nil || s.Max != nil || s.Min == nil || *s.Min != 1000 || s.Currency != "usd" || s.Interval != "year" {
		t.Errorf("bad max: %+v, want only Max empty", s)
	}
	s = source.NewSalary(raw(`1000`), raw(`2000`), raw(`7`), raw(`"year"`))
	if s == nil || s.Currency != "" || s.Min == nil || s.Max == nil || s.Interval != "year" {
		t.Errorf("bad currency: %+v, want only Currency empty", s)
	}
	s = source.NewSalary(raw(`1000`), raw(`2000`), raw(`"usd"`), raw(`[]`))
	if s == nil || s.Interval != "" || s.Min == nil || s.Max == nil || s.Currency != "usd" {
		t.Errorf("bad interval: %+v, want only Interval empty", s)
	}
}

func TestNewSalary_TextLimitsEachOnTheirOwn(t *testing.T) {
	long := func(n int) json.RawMessage { return jsonString(strings.Repeat("c", n)) }
	s := source.NewSalary(raw(`1`), raw(`2`), long(50), long(50))
	if s.Currency == "" || s.Interval == "" {
		t.Errorf("at the limit: %+v, want both kept", s)
	}
	s = source.NewSalary(raw(`1`), raw(`2`), long(51), raw(`"year"`))
	if s.Currency != "" || s.Interval != "year" || s.Min == nil || s.Max == nil {
		t.Errorf("long currency: %+v, want only Currency empty", s)
	}
	s = source.NewSalary(raw(`1`), raw(`2`), raw(`"usd"`), long(51))
	if s.Interval != "" || s.Currency != "usd" || s.Min == nil || s.Max == nil {
		t.Errorf("long interval: %+v, want only Interval empty", s)
	}
}

func TestExtraText_CutAtTotalLimitNotAtPieceCount(t *testing.T) {
	got := source.ExtraText([]string{
		strings.Repeat("a", 60000), strings.Repeat("b", 60000), "never", "never either",
	})
	if len(got) != 2 || len([]rune(got[0]))+len([]rune(got[1])) != 100000 {
		t.Fatalf("ExtraText() = %d pieces, want 2 pieces totalling %d characters", len(got), 100000)
	}
	if got[1] != strings.Repeat("b", 40000) {
		t.Errorf("second piece was not cut to the room left")
	}

	// Characters, not bytes.
	multi := source.ExtraText([]string{strings.Repeat("é", 100005)})
	if len(multi) != 1 || len([]rune(multi[0])) != 100000 {
		t.Errorf("multibyte piece not cut at %d characters", 100000)
	}
}

func TestExtraText_NoLimitOnNumberOfPieces(t *testing.T) {
	const n = 5000
	if got := source.ExtraText(slicesRepeat("x", n)); len(got) != n {
		t.Errorf("ExtraText() kept %d of %d small pieces, want all", len(got), n)
	}
	if got := source.ExtraText([]string{"", "kept", ""}); len(got) != 1 || got[0] != "kept" {
		t.Errorf("ExtraText() = %q, want empty pieces skipped", got)
	}
}

// TestFacts_KeptAsSentWithoutTrimming: values are never cleaned, so a
// source's own leading and trailing spaces stay.
func TestFacts_KeptAsSentWithoutTrimming(t *testing.T) {
	const padded = "  Lima, Peru \t"
	var p source.Places
	p.Location(jsonString(padded))
	p.LocationList(raw(`{"all":`+string(jsonStrings(1, padded))+`}`), "all")
	p.Code(jsonString(" PE "))
	locs, codes := p.Result()
	if want := []string{padded, padded}; !reflect.DeepEqual(locs, want) {
		t.Errorf("Locations = %q, want %q", locs, want)
	}
	if want := []string{" PE "}; !reflect.DeepEqual(codes, want) {
		t.Errorf("CountryCodes = %q, want %q", codes, want)
	}
	if got := source.WorkMode(jsonString(" remote ")); got != " remote " {
		t.Errorf("WorkMode() = %q, want %q", got, " remote ")
	}
	s := source.NewSalary(raw(`1`), raw(`2`), jsonString(" usd "), jsonString(" year "))
	if s == nil || s.Currency != " usd " || s.Interval != " year " {
		t.Errorf("NewSalary() = %+v, want currency and interval as sent", s)
	}
	if got := source.ExtraText([]string{"  a ", "b  "}); !reflect.DeepEqual(got, []string{"  a ", "b  "}) {
		t.Errorf("ExtraText() = %q, want pieces as sent", got)
	}
	if got := source.Text(jsonString(" x ")); got != " x " {
		t.Errorf("Text() = %q, want as sent", got)
	}
}

func TestDepartment_TrimmedAndCappedAtTheRune(t *testing.T) {
	const max = source.MaxDepartmentChars
	if max != 200 {
		t.Fatalf("MaxDepartmentChars = %d, want 200", max)
	}
	for _, c := range []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{"as sent", raw(`"Engineering"`), "Engineering"},
		{"trimmed", raw(`"  Customer Support \t"`), "Customer Support"},
		{"missing", nil, ""},
		{"null", raw(`null`), ""},
		{"blank", raw(`"   "`), ""},
		{"a number", raw(`56`), ""},
		{"a list", raw(`["Sales"]`), ""},
		{"an object", raw(`{"name": "Sales"}`), ""},
		{"exactly the cap", jsonString(strings.Repeat("d", max)), strings.Repeat("d", max)},
		{"past the cap is cut", jsonString(strings.Repeat("d", max+50)), strings.Repeat("d", max)},
		{"cut on a character, not a byte", jsonString(strings.Repeat("é", max+1)), strings.Repeat("é", max)},
		{"trimmed before it is cut", jsonString("  " + strings.Repeat("d", max)), strings.Repeat("d", max)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := source.Department(c.in); got != c.want {
				t.Errorf("Department(%s) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestLanguage_OnlyATwoLetterCode(t *testing.T) {
	for _, c := range []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{"es", raw(`"es"`), "es"},
		{"upper case is lowered", raw(`"EN"`), "en"},
		{"mixed case", raw(`"Pt"`), "pt"},
		{"trimmed", raw(`" en "`), "en"},
		{"a regional tag is not a code", raw(`"EN-us"`), ""},
		{"a name is not a code", raw(`"english"`), ""},
		{"the source's own unknown marker", raw(`"lang_not_specified"`), ""},
		{"one letter", raw(`"e"`), ""},
		{"two digits", raw(`"12"`), ""},
		{"two non-ASCII letters", raw(`"éé"`), ""},
		{"empty", raw(`""`), ""},
		{"missing", nil, ""},
		{"null", raw(`null`), ""},
		{"a number", raw(`56`), ""},
		{"a list", raw(`["es"]`), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := source.Language(c.in); got != c.want {
				t.Errorf("Language(%s) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestEmploymentTypeAndTags(t *testing.T) {
	if got := source.EmploymentType(raw(`"  Full-time "`)); got != "Full-time" {
		t.Errorf("EmploymentType = %q", got)
	}
	if got := source.EmploymentType(raw(`3`)); got != "" {
		t.Errorf("wrongly typed EmploymentType = %q, want empty", got)
	}
	long := strings.Repeat("é", source.MaxTagChars+5)
	tags := source.Tags(raw(`[" Go ", "", null, 7, "` + long + `"]`))
	if len(tags) != 2 || tags[0] != "Go" || len([]rune(tags[1])) != source.MaxTagChars {
		t.Errorf("Tags = %q", tags)
	}
	if got := source.Tags(jsonStrings(source.MaxTags+10, "x")); len(got) != source.MaxTags {
		t.Errorf("Tags kept %d, want %d", len(got), source.MaxTags)
	}
	for _, in := range []string{``, `null`, `"go"`, `{}`} {
		if got := source.Tags(raw(in)); got != nil {
			t.Errorf("Tags(%s) = %q, want nil", in, got)
		}
	}
}
