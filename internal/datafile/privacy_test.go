package datafile_test

import (
	"strings"
	"testing"
)

// The four files below may hold private curated data. Their errors name the
// file and the entry number, never anything read from the
// file: not a pattern, an output, a field name, an alias name or value, and
// not a YAML anchor or key. Each case carries one marker; the error must
// still name the file (so the case is not vacuous) and must not hold the
// marker.
const marker = "ZQXMARKER"

type privacyCase struct {
	name string
	rel  string
	text string
}

func privacyCases() []privacyCase {
	longName := marker + strings.Repeat("a", 120)
	longValue := marker + strings.Repeat("b", 120)
	return []privacyCase{
		// rules.yaml
		{"rules pattern does not compile", rulesRel,
			"- {kind: work_mode, lang: en, pattern: \"(?i)(" + marker + "\", output: remote}\n"},
		{"rules output not allowed", rulesRel,
			"- {kind: work_mode, lang: en, pattern: \"x\", output: " + marker + "}\n"},
		{"rules unknown field name", rulesRel,
			"- {kind: work_mode, lang: en, pattern: \"x\", output: remote, " + marker + ": 1}\n"},
		{"rules bad value", rulesRel,
			"- {kind: work_mode, lang: " + marker + ", pattern: \"x\", output: remote}\n"},
		{"rules too long value", rulesRel,
			"- {kind: work_mode, lang: en, pattern: \"x\", output: " + longValue + strings.Repeat("c", 100) + "}\n"},
		{"rules missing field next to a marker", rulesRel,
			"- {kind: work_mode, lang: en, pattern: " + marker + "}\n"},
		{"rules unknown anchor", rulesRel,
			"- {kind: work_mode, lang: en, pattern: *" + marker + ", output: remote}\n"},
		{"rules duplicate key", rulesRel,
			"- kind: work_mode\n  " + marker + ": 1\n  " + marker + ": 2\n"},
		// red_flags.yaml
		{"red flag bad lang", flagsRel,
			"- {phrase: \"" + marker + "\", lang: " + marker + ", reason: r}\n"},
		{"red flag unknown field name", flagsRel,
			"- {phrase: p, lang: en, reason: r, " + marker + ": 1}\n"},
		{"red flag wrong type", flagsRel,
			"- {phrase: " + marker + ", lang: en, reason: [" + marker + "]}\n"},
		{"red flag unknown anchor", flagsRel,
			"- {phrase: *" + marker + ", lang: en, reason: r}\n"},
		{"red flag duplicate key", flagsRel,
			"- phrase: p\n  " + marker + ": 1\n  " + marker + ": 2\n"},
		// aliases.yaml
		{"alias name with a bad value", aliasesRel,
			marker + "ALIAS: {" + marker + "VALUE: 1}\n"},
		{"alias value too long", aliasesRel,
			marker + "ALIAS: " + longValue + strings.Repeat("c", 100) + "\n"},
		{"alias name too long", aliasesRel, longName + strings.Repeat("d", 100) + ": value\n"},
		{"alias number value", aliasesRel, marker + "ALIAS: 7\n"},
		{"alias unknown anchor", aliasesRel, "Georgia: *" + marker + "\n"},
		{"alias empty name beside a marker", aliasesRel, "\"\": " + marker + "\n"},
		{"alias null key beside a marker", aliasesRel, "~: " + marker + "\n"},
		{"alias nan value under a marker key", aliasesRel, marker + "ALIAS: .nan\n"},
		{"alias long name beside a marker value", aliasesRel,
			strings.Repeat("x", 101) + ": " + marker + "\n"},
		{"rule nan output beside a marker", rulesRel,
			"- {kind: work_mode, lang: en, pattern: " + marker + ", output: .nan}\n"},
		{"red flag inf beside a marker", flagsRel, "- {phrase: " + marker + ", lang: en, reason: .inf}\n"},
		{"region nan beside a marker", regionsRel, "- {name: .nan, countries: [" + marker + "]}\n"},
		{"alias broken yaml beside a marker", aliasesRel, marker + "ALIAS: [" + marker + "\n"},
		{"rules past the cap", rulesRel, strings.Repeat(
			"- {kind: work_mode, lang: "+marker+", pattern: x, output: remote}\n", 25)},
		{"region lacking countries beside a marker", regionsRel,
			"- {name: LATAM, countries: [MX]}\n- {name: worldwide, countries: [US]}\n" +
				"- {name: " + marker + ", countries: [US]}\n"},
		{"alias duplicate key", aliasesRel, marker + "ALIAS: a\n" + marker + "ALIAS: b\n"},
		// regions.yaml
		{"region unknown field name", regionsRel,
			"- {name: LATAM, countries: [MX], " + marker + ": 1}\n"},
		{"region name next to a missing field", regionsRel, "- {name: " + marker + "}\n"},
		{"region bad country code", regionsRel, "- {name: LATAM, countries: [" + marker + "]}\n"},
		{"region other names beside a missing LATAM", regionsRel,
			"- {name: " + marker + ", countries: [MX]}\n- {name: worldwide, countries: [MX]}\n"},
		{"region unknown anchor", regionsRel, "- {name: *" + marker + ", countries: [MX]}\n"},
		{"region duplicate key", regionsRel, "- name: LATAM\n  " + marker + ": 1\n  " + marker + ": 2\n"},
	}
}

func TestErrorsKeepFileContentsPrivate(t *testing.T) {
	for _, tc := range privacyCases() {
		t.Run(tc.name, func(t *testing.T) {
			msg := mustFail(t, validateRaw(t, tc.rel, tc.text), tc.rel)
			if strings.Contains(strings.ToUpper(msg), marker) {
				t.Errorf("error shows file contents: %q", msg)
			}
		})
	}
}

// TestErrorsStillPointAtTheProblem keeps the privacy rule from turning the
// messages into noise. Each case compares the whole message: the file, the
// entry number counted from 1 (list files only, never a line number), and the
// schema's own wording, so reporting a good entry as bad, or a repeat, fails.
func TestErrorsStillPointAtTheProblem(t *testing.T) {
	const (
		goodRule  = "- {kind: work_mode, lang: en, pattern: x, output: remote}\n"
		goodFlag  = "- {phrase: p, lang: en, reason: r}\n"
		goodArea  = "- {name: LATAM, countries: [MX]}\n"
		jsonEntry = ": contains a value that cannot be converted to JSON"
		jsonFile  = ": contains values that cannot be converted to JSON"
		notOption = "value is not one of the schema's allowed options"
	)
	cases := []struct{ name, rel, text, want string }{
		{"rule missing a field", rulesRel,
			goodRule + "- {kind: work_mode, lang: en, pattern: x}\n",
			rulesRel + ": entry 2: missing required field(s): output"},
		{"red flag bad enum", flagsRel,
			goodFlag + "- {phrase: p, lang: xx, reason: r}\n",
			flagsRel + ": entry 2: lang: " + notOption},
		{"region bad country code", regionsRel,
			goodArea + "- {name: LATAM, countries: [mx]}\n",
			regionsRel + ": entry 2: countries.0: value does not match the required pattern ^[A-Z]{2}$"},
		{"alias bad value gives the file only", aliasesRel, "Georgia: Atlanta\nBad: 7\n",
			aliasesRel + ": wrong type: want string"},
		{"broken yaml gives the file only", aliasesRel, "Georgia: Atlanta\nBad: [1\n",
			aliasesRel + ": invalid YAML"},
		{"duplicate key gives the file only", aliasesRel, "A: a\nB: b\nA: c\n",
			aliasesRel + ": invalid YAML"},
		{"alias null key gives the file only", aliasesRel, "A: a\n~: b\n", aliasesRel + jsonFile},
		{"alias value json cannot hold gives the file only", aliasesRel, "A: a\nB: .nan\n", aliasesRel + jsonFile},
		{"rule value json cannot hold", rulesRel,
			goodRule + "- {kind: work_mode, lang: en, pattern: x, output: .nan}\n", rulesRel + ": entry 2" + jsonEntry},
		{"red flag value json cannot hold", flagsRel,
			goodFlag + "- {phrase: .inf, lang: en, reason: r}\n", flagsRel + ": entry 2" + jsonEntry},
		{"region value json cannot hold", regionsRel,
			goodArea + "- {name: .nan, countries: [MX]}\n", regionsRel + ": entry 2" + jsonEntry},
		{"rule pattern that does not compile", rulesRel,
			goodRule + "- {kind: work_mode, lang: en, pattern: \"(\", output: remote}\n",
			rulesRel + ": entry 2: pattern does not compile"},
		{"rule output not allowed", rulesRel,
			goodRule + "- {kind: work_mode, lang: en, pattern: x, output: remot}\n",
			rulesRel + ": entry 2: a work_mode rule's output must be one of: remote, hybrid, onsite"},
		{"unknown field", flagsRel,
			goodFlag + "- {phrase: p, lang: en, reason: r, other: 1}\n",
			flagsRel + ": entry 2: unexpected field not allowed"},
		{
			"entry that is not an object",
			regionsRel,
			goodArea + "- 5\n",
			regionsRel + ": entry 2: wrong type: want object",
		},
		{"file that is not a list", rulesRel, "kind: work_mode\n", rulesRel + ": wrong type: want array"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustFail(t, validateRaw(t, tc.rel, tc.text), tc.rel); got != tc.want {
				t.Errorf("error = %q, want %q", got, tc.want)
			}
		})
	}
}
