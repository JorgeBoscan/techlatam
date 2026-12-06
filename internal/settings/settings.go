// Package settings turns a validated settings folder (an fs.FS) into a Set and
// answers "what settings apply to this job?" (Resolve). It is pure: no
// database, no network. Storing a Set is store.go; fetching one is github/.
package settings

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"
	"time"
)

const (
	LayerGlobal  Layer = "global"
	LayerSite    Layer = "job site"
	LayerCompany Layer = "company"
)

// Layer says where a value came from. The strings are the spec's wording and
// are stored in skip_reason.layer.
type Layer string

// RedFlag is one item of add_red_flags (same shape as parsing/red_flags.yaml).
type RedFlag struct {
	Phrase string `yaml:"phrase"`
	Lang   string `yaml:"lang"`
	Reason string `yaml:"reason"`
}

// Attrs are the attributes any layer may set. Every field is a pointer so that
// "absent" (nil, inherit) differs from "present and empty" (non-nil, a real
// value). Tags are the file's key names; the Add* fields are the add_X forms.
type Attrs struct {
	Enabled                    *bool                `yaml:"enabled"`
	SupportedCountries         *[]string            `yaml:"supported_countries"`
	ExcludedCountries          *[]string            `yaml:"excluded_countries"`
	DefaultCountry             *string              `yaml:"default_country"`
	RemoteWithoutPlace         *string              `yaml:"remote_without_place"`
	LocationCountry            *string              `yaml:"location_country"`
	RemoteRegion               *string              `yaml:"remote_region"`
	UseSourceCountryCodes      *bool                `yaml:"use_source_country_codes"`
	Aliases                    *map[string]string   `yaml:"aliases"`
	Regions                    *map[string][]string `yaml:"regions"`
	ExclusionWords             *[]string            `yaml:"exclusion_words"`
	WorkModeMap                *map[string]string   `yaml:"work_mode_map"`
	DefaultWorkMode            *string              `yaml:"default_work_mode"`
	AllowedWorkModes           *[]string            `yaml:"allowed_work_modes"`
	IncludeTitleKeywords       *[]string            `yaml:"include_title_keywords"`
	ExcludeTitleKeywords       *[]string            `yaml:"exclude_title_keywords"`
	ExcludeDescriptionKeywords *[]string            `yaml:"exclude_description_keywords"`
	ExcludeJobIDs              *[]string            `yaml:"exclude_job_ids"`
	ExcludeDepartments         *[]string            `yaml:"exclude_departments"`
	Languages                  *[]string            `yaml:"languages"`
	MaxAgeDays                 *int                 `yaml:"max_age_days"`
	AddRedFlags                *[]RedFlag           `yaml:"add_red_flags"`

	AddSupportedCountries         *[]string            `yaml:"add_supported_countries"`
	AddExcludedCountries          *[]string            `yaml:"add_excluded_countries"`
	AddAliases                    *map[string]string   `yaml:"add_aliases"`
	AddRegions                    *map[string][]string `yaml:"add_regions"`
	AddExclusionWords             *[]string            `yaml:"add_exclusion_words"`
	AddWorkModeMap                *map[string]string   `yaml:"add_work_mode_map"`
	AddAllowedWorkModes           *[]string            `yaml:"add_allowed_work_modes"`
	AddIncludeTitleKeywords       *[]string            `yaml:"add_include_title_keywords"`
	AddExcludeTitleKeywords       *[]string            `yaml:"add_exclude_title_keywords"`
	AddExcludeDescriptionKeywords *[]string            `yaml:"add_exclude_description_keywords"`
	AddExcludeJobIDs              *[]string            `yaml:"add_exclude_job_ids"`
	AddExcludeDepartments         *[]string            `yaml:"add_exclude_departments"`
	AddLanguages                  *[]string            `yaml:"add_languages"`
}

// Run is today's run-wide limits (the fields of source.RunLimits), with
// durations parsed.
type Run struct {
	GlobalConcurrency  int           `yaml:"global_concurrency"`
	PerHostConcurrency int           `yaml:"per_host_concurrency"`
	RequestTimeout     time.Duration `yaml:"request_timeout"`
	TaskTimeout        time.Duration `yaml:"task_timeout"`
	MaxAttempts        int           `yaml:"max_attempts"`
	ExcerptMaxChars    int           `yaml:"excerpt_max_chars"`
	UserAgentContact   string        `yaml:"user_agent_contact"`
}

// Words are the base words per language ("en", "es", "pt"): the ones that mean
// remote and the ones that separate places in a list.
type Words struct {
	Remote     map[string][]string `yaml:"remote"`
	Separators map[string][]string `yaml:"separators"`
}

// CountryPages are the public country pages' thresholds (PRD F19); a zero field is absent from the file.
type CountryPages struct {
	MinJobs         int `yaml:"min_jobs"`
	MinSalariedJobs int `yaml:"min_salaried_jobs"`
}

// Global is the run-wide block and the lowest layer of attributes.
type Global struct {
	Run          Run          `yaml:"run"`
	Words        Words        `yaml:"words"`
	Defaults     Attrs        `yaml:"defaults"`
	CountryPages CountryPages `yaml:"country_pages"`
}

// Rate is a job site's request budget: Requests per Per.
type Rate struct {
	Requests int           `yaml:"requests"`
	Per      time.Duration `yaml:"per"`
}

// Site is one job-site entry (settings/sites/<key>.yaml).
type Site struct {
	Key         string `yaml:"key"`
	Kind        string `yaml:"kind"`
	Host        string `yaml:"host"`
	Rate        Rate   `yaml:"rate"`
	Attribution string `yaml:"attribution"`
	// CompanyHosts: each company's id is the host its jobs are fetched from.
	CompanyHosts bool `yaml:"company_hosts"`
	// Concurrency, when set, caps requests in flight to each of the site's
	// hosts below run.per_host_concurrency.
	Concurrency int    `yaml:"concurrency"`
	Attrs       Attrs  `yaml:",inline"`
	File        string `yaml:"-"`
}

// Match is one place a company is found: the job site and its id there (the
// board name for an ATS, the company id for Get on Board).
type Match struct {
	Site string `yaml:"site"`
	ID   string `yaml:"id"`
}

// Company is one company entry. File and Entry (1-based) say where it was
// written, for messages.
type Company struct {
	Name  string  `yaml:"name"`
	Match []Match `yaml:"match"`
	Note  string  `yaml:"note"`
	// TaskTimeout replaces Run.TaskTimeout for this company's tasks; zero
	// when absent. The schema caps it at 10m, inside the ingest run's own
	// 900s.
	TaskTimeout time.Duration `yaml:"task_timeout"`
	Attrs       Attrs         `yaml:",inline"`
	File        string        `yaml:"-"`
	Entry       int           `yaml:"-"`
}

// Target is an enabled company and its id on one ATS site.
type Target struct {
	Company Company
	ID      string
}

// Set is one loaded settings set. Files holds every data file as parsed JSON
// (what the store keeps); the rest is decoded from it. Never edit a Set after
// Load.
type Set struct {
	Files     map[string]json.RawMessage
	Global    Global
	Sites     map[string]Site
	Companies []Company // sorted by file, then entry

	adminEmails    []string // private: never exported, never logged
	maxActiveUsers *int
	paused         bool
	byMatch        map[match]int // (site, id) -> index in Companies
}

type match struct{ site, id string }

// FS returns the set's files as an fs.FS for the loaders of geo, parsing,
// taxonomy and scoring. The content is JSON; YAML is a superset of JSON, so a
// YAML reader accepts it as is.
func (s *Set) FS() fs.FS {
	m := fstest.MapFS{} // ponytail: an in-memory FS from the stdlib; a bespoke one only if the copy ever matters
	for p, raw := range s.Files {
		m[p] = &fstest.MapFile{Data: raw}
	}
	return m
}

// Site returns the job-site entry for key.
func (s *Set) Site(key string) (Site, bool) {
	site, ok := s.Sites[key]
	return site, ok
}

// EnabledSites lists the keys of the job sites that are enabled, sorted.
func (s *Set) EnabledSites() []string {
	var keys []string
	for k := range s.Sites {
		if e, err := s.Resolve(k, ""); err == nil && e.IsEnabled() {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

// CompanyFor returns the company entry that matches id on site.
func (s *Set) CompanyFor(site, id string) (Company, bool) {
	i, ok := s.byMatch[match{site, id}]
	if !ok {
		return Company{}, false
	}
	return s.Companies[i], true
}

// Targets lists the enabled company entries to fetch on an ATS site, each with
// its id there, in file order. A board site has none: it is searched, not
// fetched per company (FR-004). A match on a disabled site is skipped (the kill
// switch wins), so a company whose every match is on disabled sites yields none.
func (s *Set) Targets(site string) []Target {
	if st, ok := s.Sites[site]; !ok || st.Kind != "ats" {
		return nil
	}
	var out []Target
	for _, c := range s.Companies {
		for _, m := range c.Match {
			if m.Site != site {
				continue
			}
			if e, err := s.Resolve(site, m.ID); err == nil && e.IsEnabled() {
				out = append(out, Target{Company: c, ID: m.ID})
			}
		}
	}
	return out
}

// MaxActiveUsers is the user cap (FR-023). capped is false when the field is absent.
func (s *Set) MaxActiveUsers() (n int, capped bool) {
	if s.maxActiveUsers == nil {
		return 0, false
	}
	return *s.maxActiveUsers, true
}

// Paused is the manual cost pause (ARCHITECTURE §16): true only when global.yaml says `paused: true`.
func (s *Set) Paused() bool { return s.paused }

// IsAdminEmail says whether email is one of admin_emails (FR-024), ignoring
// case and surrounding space. Absent or empty means false. The list is never
// exported, and neither it nor email is logged.
func (s *Set) IsAdminEmail(email string) bool {
	return slices.Contains(s.adminEmails, strings.ToLower(strings.TrimSpace(email)))
}
