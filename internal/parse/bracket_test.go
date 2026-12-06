package parse_test

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// bracketRules adds a plain "remote" rule, so that "(Remote)" has a word to match.
const bracketRules = testRules + `- {kind: work_mode, lang: en, pattern: "(?i)\\bremote\\b", output: remote}
`

func TestWorkModeInLocationBrackets(t *testing.T) {
	p := load(t, bracketRules, testFlags)
	hybridID := ruleID("work_mode", "en", "(?i)\\bhybrid\\b", "hybrid")
	remoteID := ruleID("work_mode", "en", "(?i)\\bremote\\b", "remote")
	onsiteID := ruleID("work_mode", "en", "(?i)on-?site", "onsite")
	tests := []struct {
		name         string
		mode         string
		locations    []string
		text         string
		want, origin string
	}{
		{"bracket gives the mode", "", []string{"Chile (Hybrid)"}, "", "hybrid", hybridID},
		{"remote in a remote place", "", []string{"Remote (Remote)"}, "", "remote", remoteID},
		{"bracket alone", "", []string{"(On-site)"}, "", "onsite", onsiteID},
		{"square bracket", "", []string{"Chile [Hybrid]"}, "", "hybrid", hybridID},
		{"unspecified source falls to the bracket", "unspecified", []string{"Chile (Hybrid)"}, "", "hybrid", hybridID},
		{"unrecognized source falls to the bracket", "somewhere", []string{"Chile (Hybrid)"}, "", "hybrid", hybridID},
		{"source remote beats the bracket", "remote", []string{"Chile (Hybrid)"}, "", "remote", "api"},
		{"source onsite beats the bracket", "onsite", []string{"Chile (Hybrid)"}, "", "onsite", "api"},
		{"source remote_local beats the bracket", "remote_local", []string{"Chile (On-site)"}, "", "remote", "api"},
		{"two different brackets are unknown", "", []string{"Chile (Hybrid)", "Peru (On-site)"}, "", "unknown", ""},
		{
			"two different words in one bracket are unknown",
			"",
			[]string{"Chile (Hybrid or On-site)"},
			"",
			"unknown",
			"",
		},
		{"two equal brackets agree", "", []string{"Chile (Hybrid)", "Peru (hybrid)"}, "", "hybrid", hybridID},
		{"an unmatched bracket is read as location text", "", []string{"Chile (Hybrid"}, "", "hybrid", hybridID},
		{"a bracket with no mode word is no mode", "", []string{"Chile (Santiago)"}, "", "unknown", ""},
		{
			"no mode in brackets falls to the text",
			"",
			[]string{"Chile (Santiago)"},
			"a hybrid role",
			"hybrid",
			hybridID,
		},
		{"the bracket comes before the text", "", []string{"Chile (Hybrid)"}, "fully remote", "hybrid", hybridID},
		{
			"brackets that conflict stay unknown despite the text",
			"",
			[]string{"A (Hybrid)", "B (On-site)"},
			"fully remote",
			"unknown",
			"",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text, WorkMode: tc.mode, Locations: tc.locations}).WorkMode
			if got.Value != tc.want || got.Origin != tc.origin {
				t.Errorf("work mode = %+v, want %s/%s", got, tc.want, tc.origin)
			}
		})
	}
}

// TestWorkModeInLocationText: the location strings are read with the same rules, after the brackets and together with
// the text (one step, so a disagreement is a conflict).
func TestWorkModeInLocationText(t *testing.T) {
	p := load(t, bracketRules+`- {kind: work_mode, lang: es, pattern: "(?i)\\bremoto\\b", output: remote}
`, testFlags)
	remoteID := ruleID("work_mode", "en", "(?i)\\bremote\\b", "remote")
	remotoID := ruleID("work_mode", "es", "(?i)\\bremoto\\b", "remote")
	hybridID := ruleID("work_mode", "en", "(?i)\\bhybrid\\b", "hybrid")
	tests := []struct {
		name         string
		mode         string
		locations    []string
		text         string
		want, origin string
	}{
		{"word then country", "", []string{"Remote, Chile"}, "", "remote", remoteID},
		{"word then region", "", []string{"Remote - LATAM"}, "", "remote", remoteID},
		{"spanish", "", []string{"Remoto - Am\u00e9rica Latina"}, "", "remote", remotoID},
		{"a word that only starts like it is no mode", "", []string{"Remoteville, Chile"}, "", "unknown", ""},
		{"two places that disagree are unknown", "", []string{"Remote, Chile", "Hybrid, Peru"}, "", "unknown", ""},
		{
			"a location and a text that disagree are unknown",
			"",
			[]string{"Remote, Chile"},
			"an on-site job",
			"unknown",
			"",
		},
		{
			"a location and a text with the same mode",
			"",
			[]string{"Remote, Chile"},
			"fully remote",
			"remote",
			ruleID("work_mode", "en", "(?i)fully remote", "remote"),
		},
		{"the bracket comes before the location", "", []string{"Remote, Chile (Hybrid)"}, "", "hybrid", hybridID},
		{"the source comes before the location", "onsite", []string{"Remote, Chile"}, "", "onsite", "api"},
		{"no mode in the location falls to the text", "", []string{"Chile"}, "a hybrid role", "hybrid", hybridID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text, WorkMode: tc.mode, Locations: tc.locations}).WorkMode
			if got.Value != tc.want || got.Origin != tc.origin {
				t.Errorf("work mode = %+v, want %s/%s", got, tc.want, tc.origin)
			}
		})
	}
}
