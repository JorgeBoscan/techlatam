package datafile_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
)

// The settings files hold private data too (admin emails, alias and region names,
// work-mode words). Their errors name the file, a path and a rule, and never a
// value or a map key. Every case puts markers into one attribute, breaks it, and
// checks the message still names the file but holds no marker.

// settingsLayers place one break in each settings file that takes attributes.
var settingsLayers = map[string]func(t *testing.T, m fstest.MapFS, line string) string{
	"site": func(t *testing.T, m fstest.MapFS, line string) string {
		appendTo(t, m, leverRel, line+"\n")
		return leverRel
	},
	"company": func(t *testing.T, m fstest.MapFS, line string) string {
		appendTo(t, m, companyRel, "  "+strings.ReplaceAll(line, "\n", "\n  ")+"\n")
		return companyRel
	},
	"global defaults": func(t *testing.T, m fstest.MapFS, line string) string {
		edit(t, m, globalRel, "defaults:\n", "defaults:\n  "+strings.ReplaceAll(line, "\n", "\n  ")+"\n")
		return globalRel
	},
}

// settingsBreaks are attribute lines (one line each) that break a rule while
// carrying a marker as a value, a map key, or a field name.
func settingsBreaks() map[string]string {
	long := marker + strings.Repeat("a", 250)
	return map[string]string{
		"aliases bad value":              "aliases: {" + marker + "KEY: 7}",
		"aliases empty value":            "aliases: {" + marker + "KEY: \"\"}",
		"aliases long key":               "aliases: {" + long + ": CO}",
		"aliases long value":             "aliases: {A: " + long + "}",
		"aliases not an object":          "aliases: " + marker,
		"aliases duplicate key":          "aliases: {" + marker + "KEY: a, " + marker + "KEY: b}",
		"add_aliases bad value":          "add_aliases: {" + marker + "KEY: 7}",
		"add_aliases long key":           "add_aliases: {" + long + ": CO}",
		"regions bad country":            "regions: {" + marker + "KEY: [co]}",
		"regions empty list":             "regions: {" + marker + "KEY: []}",
		"regions not a list":             "regions: {" + marker + "KEY: " + marker + "}",
		"regions long key":               "regions: {" + long + ": [CO]}",
		"add_regions bad country":        "add_regions: {" + marker + "KEY: [co]}",
		"add_regions empty list":         "add_regions: {" + marker + "KEY: []}",
		"work_mode_map bad mode":         "work_mode_map: {" + marker + "KEY: everywhere}",
		"work_mode_map mode is marker":   "work_mode_map: {" + marker + "KEY: " + marker + "}",
		"work_mode_map long key":         "work_mode_map: {" + long + ": remote}",
		"work_mode_map empty key":        "work_mode_map: {\"\": " + marker + "}",
		"add_work_mode_map bad mode":     "add_work_mode_map: {" + marker + "KEY: everywhere}",
		"add_work_mode_map long key":     "add_work_mode_map: {" + long + ": remote}",
		"keyword twice":                  "include_title_keywords: [" + marker + ", " + marker + "]",
		"keyword too long":               "exclude_description_keywords: [" + long + "]",
		"job id twice":                   "exclude_job_ids: [" + marker + ", " + marker + "]",
		"language is a marker":           "languages: [" + marker + "]",
		"work mode is a marker":          "allowed_work_modes: [" + marker + "]",
		"region name too long":           "remote_region: " + long,
		"red flag bad language":          "add_red_flags: [{phrase: " + marker + ", lang: xx, reason: r}]",
		"red flag unknown field":         "add_red_flags: [{phrase: p, lang: en, reason: r, " + marker + ": 1}]",
		"unknown attribute is a marker":  marker + ": 1",
		"unknown attribute is an email":  marker + "@example.test: 1",
		"unknown attribute with a value": "exclude_title_keyword: [" + marker + "]",
		"unknown anchor":                 "include_title_keywords: [*" + marker + "]",
		"broken yaml":                    "include_title_keywords: [" + marker,
		"duplicate attribute":            "max_age_days: 5\nmax_age_days: 6\n" + marker + ": 1",
	}
}

func TestSettings_ErrorsKeepFileContentsPrivate(t *testing.T) {
	v := newValidator(t)
	for layer, place := range settingsLayers {
		for name, line := range settingsBreaks() {
			t.Run(layer+"/"+name, func(t *testing.T) {
				m := sampleMapFS(t)
				rel := place(t, m, line)
				err := datafile.Validate(m, v)
				if err == nil {
					t.Fatal("Validate() = nil, want an error")
				}
				if got := messagesFor(err, rel); len(got) == 0 {
					t.Fatalf("no message names %s: %q", rel, err)
				}
				if strings.Contains(strings.ToUpper(err.Error()), marker) {
					t.Errorf("error shows file contents: %q", err)
				}
			})
		}
	}
}

// TestSettings_ErrorsKeepGlobalAndFileLevelValuesPrivate covers what only
// global.yaml or a whole file can break.
func TestSettings_ErrorsKeepGlobalAndFileLevelValuesPrivate(t *testing.T) {
	long := marker + strings.Repeat("a", 250)
	cases := []struct {
		name   string
		rel    string
		change func(t *testing.T, m fstest.MapFS)
	}{
		{"admin email is a marker", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", marker)
		}},
		{"admin email twice", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "[dev-admin@example.test]", "["+marker+"@example.test, "+marker+"@example.test]")
		}},
		{"admin email with a capital", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", marker+"@example.test")
		}},
		{"admin email too long", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", long+"@example.test")
		}},
		{"admin emails not a list", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "[dev-admin@example.test]", marker+"@example.test")
		}},
		{"word is empty beside a marker", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "en: [or, and]", "en: [\"\", "+marker+"]")
		}},
		{"word too long", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "en: [or, and]", "en: ["+long+"]")
		}},
		{"unknown language in words", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "  separators:\n", "  separators:\n    "+marker+": [x]\n")
		}},
		{"unknown top-level field", globalRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, globalRel, marker+": 1\n")
		}},
		{"user agent contact is a number", globalRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "user_agent_contact: hola@techlatam.dev", "user_agent_contact: ["+marker+"]")
		}},
		{"host with a marker", leverRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, leverRel, "host: api.lever.co", "host: https://"+marker+"/x")
		}},
		{"attribution is a list", boardRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, boardRel, "attribution: Get on Board", "attribution: ["+marker+"]")
		}},
		{"company id is long", companyRel, func(t *testing.T, m fstest.MapFS) {
			edit(t, m, companyRel, "id: northwind-software", "id: "+long)
		}},
		{"company entry is a marker", companyRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, "- "+marker+"\n")
		}},
		{"company note is long", companyRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, "  note: "+strings.Repeat(marker, 100)+"\n")
		}},
		{"company file is a map", companyRel, func(t *testing.T, m fstest.MapFS) {
			m[companyRel] = &fstest.MapFile{Data: []byte(marker + ": " + marker + "\n")}
		}},
		{"site file is a list", leverRel, func(t *testing.T, m fstest.MapFS) {
			m[leverRel] = &fstest.MapFile{Data: []byte("- " + marker + "\n")}
		}},
		{"site file with a duplicate key", leverRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "key: "+marker+"\n")
		}},
		{"global file with a null key", globalRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, globalRel, "~: "+marker+"\n")
		}},
		{"global file with a nan value", globalRel, func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, globalRel, marker+": .nan\n")
		}},
	}
	v := newValidator(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := sampleMapFS(t)
			c.change(t, m)
			err := datafile.Validate(m, v)
			if err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
			if len(messagesFor(err, c.rel)) == 0 {
				t.Fatalf("no message names %s: %q", c.rel, err)
			}
			if strings.Contains(strings.ToUpper(err.Error()), marker) {
				t.Errorf("error shows file contents: %q", err)
			}
		})
	}
}

// TestSettings_ErrorsStillPointAtTheProblem keeps the redaction from turning the
// messages into noise: whole messages for the map attributes.
func TestSettings_ErrorsStillPointAtTheProblem(t *testing.T) {
	cases := []struct{ name, line, want string }{
		{"alias value", "aliases: {Bogota: 7}", leverRel + ": aliases.<key>: wrong type: want string"},
		{"region country", "add_regions: {Andes: [co]}",
			leverRel + ": add_regions.<key>.0: value does not match the required pattern ^[A-Z]{2}$"},
		{"work mode", "work_mode_map: {Telecommute: everywhere}",
			leverRel + ": work_mode_map.<key>: value is not one of the schema's allowed options"},
		{"broken yaml", "languages: [en", leverRel + ": invalid YAML"},
		{"duplicate key", "max_age_days: 5\nmax_age_days: 6", leverRel + ": invalid YAML"},
		{"a typo that is not a name", "Typo@Example.test: 1", leverRel + ": <key>: unknown field"},
	}
	v := newValidator(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := sampleMapFS(t)
			appendTo(t, m, leverRel, c.line+"\n")
			err := datafile.Validate(m, v)
			if err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
			if got := messagesFor(err, leverRel); len(got) != 1 || got[0] != c.want {
				t.Errorf("messages = %q, want [%q]", got, c.want)
			}
		})
	}
}

// TestSettings_UnknownKeysAreNeverPrinted covers keys that look like field names:
// a mis-indented map entry is private data in lowercase, so no unknown key is
// printed, not even one a single edit from a declared field. A near miss only
// gets the schema's own field name as a suggestion.
func TestSettings_UnknownKeysAreNeverPrinted(t *testing.T) {
	const (
		far  = "acme_secret_client"
		near = "max_age_dayz" // one edit from the declared max_age_days
	)
	cases := []struct{ name, rel, line, want string }{
		{
			"far key mis-indented under aliases",
			leverRel,
			"aliases:\n" + far + ": CO",
			leverRel + ": <key>: unknown field",
		},
		{
			"far key mis-indented under regions",
			leverRel,
			"regions:\n" + far + ": [CO]",
			leverRel + ": <key>: unknown field",
		},
		{"far key mis-indented under work_mode_map", leverRel, "work_mode_map:\n" + far + ": remote",
			leverRel + ": <key>: unknown field"},
		{"far key at the top level", leverRel, far + ": 1", leverRel + ": <key>: unknown field"},
		{"near key at the top level", leverRel, near + ": 1",
			leverRel + ": <key>: unknown field (did you mean 'max_age_days'?)"},
	}
	v := newValidator(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := sampleMapFS(t)
			appendTo(t, m, c.rel, c.line+"\n")
			err := datafile.Validate(m, v)
			if err == nil {
				t.Fatal("Validate() = nil, want an error")
			}
			got := messagesFor(err, c.rel)
			if len(got) == 0 {
				t.Fatalf("no message names %s: %q", c.rel, err)
			}
			for _, key := range []string{far, near} {
				if strings.Contains(err.Error(), key) {
					t.Errorf("error prints the key %q: %q", key, err)
				}
			}
			if !strings.Contains(strings.Join(got, "\n"), c.want) {
				t.Errorf("messages = %q, want one containing %q", got, c.want)
			}
		})
	}
}
