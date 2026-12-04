package parse_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const privateMarker = "ZZQMARKERQZZ"

// exported and unexported places a Parser can end up in another package's values.
type holder struct {
	P    parse.Parser
	Ptr  *parse.Parser
	List []parse.Parser
	PtrL []*parse.Parser
	Map  map[string]parse.Parser
}

type privateHolder struct {
	p   parse.Parser
	ptr *parse.Parser
}

// markerParser holds the marker in a rule pattern, an output and a red-flag phrase.
func markerParser(t *testing.T) *parse.Parser {
	t.Helper()
	rules := `
- {kind: work_mode, lang: en, pattern: "(?i)` + privateMarker + `wm", output: remote}
- {kind: seniority, lang: en, pattern: "(?i)` + privateMarker + `sen", output: ` + privateMarker + `}
`
	flags := `- {phrase: "must live ` + privateMarker + `", lang: en, reason: ` + privateMarker + `}` + "\n"
	return load(t, rules, flags)
}

func TestParserPrintsOnlyItsVersion(t *testing.T) {
	p := markerParser(t)
	version := p.Version()
	h := holder{
		P:    *p,
		Ptr:  p,
		List: []parse.Parser{*p},
		PtrL: []*parse.Parser{p},
		Map:  map[string]parse.Parser{"k": *p},
	}
	// Where fmt can call a method it prints the version. In an unexported
	// field it cannot, so only the absence of the private text is promised.
	withMethod := map[string]any{
		"value": *p, "pointer": p, "holder": h, "holder pointer": &h,
		"slice": []parse.Parser{*p}, "pointer slice": []*parse.Parser{p},
	}
	noMethod := map[string]any{"unexported fields": privateHolder{*p, p}, "unexported pointer": &privateHolder{*p, p}}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		for name, v := range withMethod {
			got := fmt.Sprintf(verb, v)
			if strings.Contains(got, privateMarker) {
				t.Errorf("%s of %s shows private text: %s", verb, name, got)
			}
			if !strings.Contains(got, version) && verb != "%x" {
				t.Errorf("%s of %s lacks the version: %s", verb, name, got)
			}
		}
		for name, v := range noMethod {
			if got := fmt.Sprintf(verb, v); strings.Contains(got, privateMarker) {
				t.Errorf("%s of %s shows private text: %s", verb, name, got)
			}
		}
	}
	if got := fmt.Sprint(*p); !strings.Contains(got, version) || strings.Count(got, "(?i)") != 0 {
		t.Errorf("Sprint = %s", got)
	}
}

func TestParserInJSONAndLogs(t *testing.T) {
	p := markerParser(t)
	h := holder{P: *p, Ptr: p, List: []parse.Parser{*p}}
	out := make([]string, 0, 7)
	for _, v := range []any{*p, p, h, []*parse.Parser{p}, privateHolder{*p, p}} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(raw))
	}
	for name, newHandler := range map[string]func(*bytes.Buffer) slog.Handler{
		"json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		var buf bytes.Buffer
		l := slog.New(newHandler(&buf))
		l.Info(
			"loaded",
			"parser",
			p,
			"value",
			*p,
			"holder",
			h,
			"private",
			privateHolder{*p, p},
			slog.Any("list", []*parse.Parser{p}),
		)
		out = append(out, name+": "+buf.String())
	}
	for _, s := range out {
		if strings.Contains(s, privateMarker) {
			t.Errorf("private text in %s", s)
		}
	}
	if raw, _ := json.Marshal(p); !strings.Contains(string(raw), p.Version()) {
		t.Errorf("JSON lacks the version: %s", raw)
	}
}

// Format is on the value, so a Parser copied by value prints as a pointer to it
// does: only the version, whatever the verb.
func TestParserFormatWorksByValueAndByPointer(t *testing.T) {
	p := markerParser(t)
	want := "parse.Parser{version:" + p.Version() + "}"
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		if got := fmt.Sprintf(verb, *p); got != want {
			t.Errorf("%s of a value = %s, want %s", verb, got, want)
		}
		if got := fmt.Sprintf(verb, p); got != want {
			t.Errorf("%s of a pointer = %s, want %s", verb, got, want)
		}
	}
}

// A Parser that was never loaded knows no rules: it finds nothing, and does
// not panic.
func TestZeroAndNilParserFindNothing(t *testing.T) {
	in := parse.Input{Title: "Senior hybrid developer", Text: "must live in the US"}
	for name, p := range map[string]*parse.Parser{"zero": {}, "nil": nil} {
		got := p.Parse(in)
		if got.WorkMode.Value != "unknown" || got.Seniority.Value != "unknown" || len(got.RedFlags) != 0 {
			t.Errorf("%s parser found %+v", name, got)
		}
		if got.RedFlags == nil {
			t.Errorf("%s parser: red_flags is null, want []", name)
		}
		if v := p.Version(); v != "" {
			t.Errorf("%s parser version = %q, want empty", name, v)
		}
	}
}
