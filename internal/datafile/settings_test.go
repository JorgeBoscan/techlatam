package datafile_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
)

const (
	// titleTypo is the message for exclude_title_keyword, one letter short of a field.
	titleTypo = "<key>: unknown field (did you mean 'exclude_title_keywords'?)"

	globalRel  = "settings/global.yaml"
	leverRel   = "settings/sites/lever.yaml"
	ashbyRel   = "settings/sites/ashby.yaml"
	boardRel   = "settings/sites/getonbrd.yaml"
	companyRel = "settings/companies/sample.yaml"
)

// sampleMapFS reads /data-sample into memory so a test can change one file.
func sampleMapFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS(sampleDir)
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// edit replaces old with replacement in rel, failing when old is not there, so
// a changed sample cannot turn a test into a pass that checks nothing.
func edit(t *testing.T, m fstest.MapFS, rel, old, replacement string) {
	t.Helper()
	text := string(m[rel].Data)
	if !strings.Contains(text, old) {
		t.Fatalf("%s has no %q to replace", rel, old)
	}
	m[rel] = &fstest.MapFile{Data: []byte(strings.Replace(text, old, replacement, 1))}
}

func appendTo(t *testing.T, m fstest.MapFS, rel, extra string) {
	t.Helper()
	m[rel] = &fstest.MapFile{Data: append(m[rel].Data, []byte(extra)...)}
}

// TestSettings_BadFilesFail: each fixture breaks one rule, and the error names
// the file, the redacted path (dots, entry number for a company list) and the rule.
func TestSettings_BadFilesFail(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, m fstest.MapFS)
		file   string
		want   []string
	}{
		{"unknown site attribute", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "exclude_title_keyword: [x]\n")
		}, leverRel, []string{": " + titleTypo}},
		{"unknown company attribute", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, "  exclude_title_keyword: [x]\n")
		}, companyRel, []string{": entry 6: " + titleTypo}},
		{"unknown global default", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "defaults:\n", "defaults:\n  exclude_title_keyword: [x]\n")
		}, globalRel, []string{": defaults: " + titleTypo}},
		{"bad country", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "supported_countries: [col]\n")
		}, leverRel, []string{": supported_countries.0: value does not match the required pattern ^[A-Z]{2}$"}},
		{"country in lowercase", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "default_country: co\n")
		}, leverRel, []string{": default_country: value does not match the required pattern ^[A-Z]{2}$"}},
		{"country with three letters", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "excluded_countries: [COL]\n")
		}, leverRel, []string{": excluded_countries.0: value does not match the required pattern ^[A-Z]{2}$"}},
		{"bad remote_without_place", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "remote_without_place: everywhere\n")
		}, leverRel, []string{": remote_without_place: value is not one of the schema's allowed options"}},
		{"max_age_days zero", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "max_age_days: 0\n")
		}, leverRel, []string{": max_age_days: value below the schema's minimum of 1"}},
		{"max_age_days over a year", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "max_age_days: 366\n")
		}, leverRel, []string{": max_age_days: value above the schema's maximum of 365"}},
		{"empty keyword", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "include_title_keywords: [\"\"]\n")
		}, leverRel, []string{": include_title_keywords.0: string too short: want at least 1 character(s)"}},
		{"language with three letters", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "languages: [eng]\n")
		}, leverRel, []string{": languages.0: value does not match the required pattern ^[a-z]{2}$"}},
		{"language in capitals", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "add_languages: [EN]\n")
		}, leverRel, []string{": add_languages.0: value does not match the required pattern ^[a-z]{2}$"}},
		{"site without rate", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, ashbyRel, "rate: { requests: 10, per: 1s }\n", "")
		}, ashbyRel, []string{": missing required field(s): rate"}},
		{"board without attribution", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, boardRel, "attribution: Get on Board # the credit wording its terms require\n", "")
		}, boardRel, []string{": missing required field(s): attribution"}},
		{"site key not supported", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, ashbyRel, "key: ashby", "key: getonboard")
		}, ashbyRel, []string{": key: value is not one of the schema's allowed options"}},
		{"company with empty match", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, "- name: Nobody\n  match: []\n")
		}, companyRel, []string{": entry 7: match: too few items: want at least 1"}},
		{"company match names an unsupported site", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, companyRel, "site: ashby, id: paused-co", "site: breezy, id: paused-co")
		}, companyRel, []string{": entry 6: match.0.site: value is not one of the schema's allowed options"}},
		{"company task_timeout over the 10m cap", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, companyRel, "  enabled: false\n", "  enabled: false\n  task_timeout: 11m\n")
		}, companyRel, []string{": entry 6: task_timeout: value does not match the required pattern"}},
		{"admin email in capitals", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", "Dev-Admin@example.test")
		}, globalRel, []string{": admin_emails.0: value does not match the required pattern"}},
		{"admin email with a later capital", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", "dev-admin@Example.test")
		}, globalRel, []string{": admin_emails.0: value does not match the required pattern"}},
		{"admin email twice", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "[dev-admin@example.test]", "[dev-admin@example.test, dev-admin@example.test]")
		}, globalRel, []string{": admin_emails: ", "uniqueItems"}},
		{"admin email not an email", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "dev-admin@example.test", "not-an-email")
		}, globalRel, []string{": admin_emails.0: value is not a valid email"}},
		{"negative user cap", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "max_active_users: 500", "max_active_users: -1")
		}, globalRel, []string{": max_active_users: value below the schema's minimum of 0"}},
		{"user cap as a string", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "max_active_users: 500", `max_active_users: "10"`)
		}, globalRel, []string{": max_active_users: wrong type: want integer"}},
		{"run bound broken", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "max_attempts: 3", "max_attempts: 6")
		}, globalRel, []string{": run.max_attempts: value above the schema's maximum of 5"}},
		{"words without a language", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "    pt: [remoto, remota, home office]\n", "")
		}, globalRel, []string{": words.remote: missing required field(s): pt"}},
		{"global without words", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "\nwords:\n", "\nwordz:\n")
		}, globalRel, []string{": missing required field(s): words"}},
		{"global without run", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "run:", "runs:")
		}, globalRel, []string{": missing required field(s): run"}},
		{"unmapped extra file", func(t *testing.T, m fstest.MapFS) {
			m["settings/extra.yaml"] = &fstest.MapFile{Data: []byte("a: b\n")}
		}, "settings/extra.yaml", []string{"no schema mapped"}},
		{"site file in a subfolder", func(t *testing.T, m fstest.MapFS) {
			m["settings/sites/deep/x.yaml"] = &fstest.MapFile{Data: []byte("a: b\n")}
		}, "settings/sites/deep/x.yaml", []string{"no schema mapped"}},
		{"missing global", func(t *testing.T, m fstest.MapFS) {
			delete(m, globalRel)
		}, globalRel, []string{"expected at least 1 file(s), found 0"}},
		{"no site file", func(t *testing.T, m fstest.MapFS) {
			for rel := range m {
				if strings.HasPrefix(rel, "settings/sites/") {
					delete(m, rel)
				}
			}
		}, "settings/sites/*.yaml", []string{"expected at least 1 file(s), found 0"}},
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
			for _, want := range append([]string{c.file}, c.want...) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

// messagesFor returns the lines of err that are about rel.
func messagesFor(err error, rel string) []string {
	var out []string
	for line := range strings.SplitSeq(err.Error(), "\n") {
		if strings.HasPrefix(line, rel+":") {
			out = append(out, line)
		}
	}
	return out
}

// TestSettings_OneMessagePerBadAttribute (NFR-005): a bad attribute gives one
// message, whatever else the entry holds, and a typo's message names the field.
func TestSettings_OneMessagePerBadAttribute(t *testing.T) {
	const fine = "languages: [en]\ninclude_title_keywords: [engineer]\nuse_source_country_codes: true\n"
	indent := func(s string) string {
		return "  " + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n  ") + "\n"
	}
	cases := []struct {
		name   string
		change func(t *testing.T, m fstest.MapFS)
		rel    string
		want   []string
	}{
		{"site, one bad value", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, fine+"max_age_days: 0\n")
		}, leverRel, []string{leverRel + ": max_age_days: value below the schema's minimum of 1"}},
		{"site, two bad values", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, fine+"max_age_days: 0\nremote_without_place: everywhere\n")
		}, leverRel, []string{
			leverRel + ": max_age_days: value below the schema's minimum of 1",
			leverRel + ": remote_without_place: value is not one of the schema's allowed options",
		}},
		{"site, a typo", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, fine+"exclude_title_keyword: [x]\n")
		}, leverRel, []string{leverRel + ": " + titleTypo}},
		{"company, one bad value", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, indent(fine+"max_age_days: 0\n"))
		}, companyRel, []string{companyRel + ": entry 6: max_age_days: value below the schema's minimum of 1"}},
		{"company, a typo", func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, companyRel, indent(fine+"exclude_title_keyword: [x]\n"))
		}, companyRel, []string{companyRel + ": entry 6: " + titleTypo}},
		{"global defaults, one bad value", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "defaults:\n", "defaults:\n"+indent(fine))
			edit(t, m, globalRel, "max_age_days: 90", "max_age_days: 0")
		}, globalRel, []string{globalRel + ": defaults.max_age_days: value below the schema's minimum of 1"}},
		{"global defaults, a typo", func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "defaults:\n", "defaults:\n"+indent(fine+"exclude_title_keyword: [x]\n"))
		}, globalRel, []string{globalRel + ": defaults: " + titleTypo}},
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
			got := messagesFor(err, c.rel)
			if !slices.Equal(got, c.want) {
				t.Errorf("messages = %q, want %q", got, c.want)
			}
		})
	}
}

// TestSettings_SchemasListEveryAttribute: site, company and global defaults list
// each attribute by name (so a typo is rejected next to the attribute that is
// bad), and must not fall behind attributes.json.
func TestSettings_SchemasListEveryAttribute(t *testing.T) {
	read := func(name string) map[string]any {
		raw, err := fs.ReadFile(os.DirFS("../../schemas/data/settings"), name+".json")
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	props := func(doc any) map[string]any {
		p, _ := doc.(map[string]any)["properties"].(map[string]any)
		return p
	}
	defs, _ := read("attributes")["$defs"].(map[string]any)
	attrs := props(defs["attributes"])
	if len(attrs) == 0 {
		t.Fatal("attributes.json lists no attributes")
	}
	company := read("company")["items"]
	layers := map[string]any{
		"site":            read("site"),
		"company":         company,
		"global defaults": props(read("global"))["defaults"],
	}
	for name, layer := range layers {
		t.Run(name, func(t *testing.T) {
			listed := props(layer)
			for attr := range attrs {
				if listed[attr] == nil {
					t.Errorf("%s does not list attribute %q", name, attr)
				}
			}
			if obj, _ := layer.(map[string]any); obj["additionalProperties"] != false {
				t.Errorf("%s must set additionalProperties false", name)
			}
		})
	}
}

// TestSettings_ValidVariants: an empty list is "present and empty", and no
// company file is needed.
func TestSettings_ValidVariants(t *testing.T) {
	v := newValidator(t)
	cases := map[string]func(t *testing.T, m fstest.MapFS){
		"empty list": func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, "include_title_keywords: []\n")
		},
		"no admin emails": func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "admin_emails: [dev-admin@example.test]\n", "")
		},
		"no user cap": func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "max_active_users: 500\n", "")
		},
		"user cap zero": func(t *testing.T, m fstest.MapFS) {
			edit(t, m, globalRel, "max_active_users: 500", "max_active_users: 0")
		},
		"no company file": func(t *testing.T, m fstest.MapFS) {
			delete(m, companyRel)
		},
		"every attribute kind": func(t *testing.T, m fstest.MapFS) {
			appendTo(t, m, leverRel, `enabled: true
supported_countries: [CO, MX]
excluded_countries: [BR]
default_country: CO
remote_without_place: region
remote_region: LATAM
use_source_country_codes: true
add_aliases: {Bogota: CO}
add_regions: {Andes: [CO, PE]}
add_exclusion_words: [except brazil]
work_mode_map: {Telecommute: remote}
default_work_mode: hybrid
languages: [en, es]
exclude_job_ids: ["123"]
exclude_departments: [Sales]
exclude_description_keywords: [relocation]
include_title_keywords: [engineer]
add_red_flags: [{phrase: must live in Texas, lang: en, reason: US only}]
`)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			m := sampleMapFS(t)
			change(t, m)
			if err := datafile.Validate(m, v); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
		})
	}
}
