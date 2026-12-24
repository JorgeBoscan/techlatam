// Package settings turns a validated settings folder (an fs.FS) into a Set and
// answers "what settings apply to this job?" (Resolve). It is pure: no
// database, no network. Storing a Set is store.go; fetching one is github/.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing/fstest"
	"time"
)

// defaultSourceRerunCooldown is the wait between two manual re-runs of one source when the file sets none: the
// restrictive direction, so a missing key never opens the re-run up.
const defaultSourceRerunCooldown = 6 * time.Hour

// defaultOnboardingCVReads is the onboarding CV read cap per rolling 24 hours when the file sets none.
const defaultOnboardingCVReads = 3

// defaultReportsPerDay is the daily cap on job reports per user when the file sets none.
const defaultReportsPerDay = 20

// siteKindATS is the kind of a job site whose companies are fetched one by one (a board is searched instead).
const siteKindATS = "ats"

// defaultRetentionCopy is the retention copy key of a model entry that names none: zero data retention.
const defaultRetentionCopy = "zdr"

const (
	LayerGlobal  Layer = "global"
	LayerSite    Layer = "job site"
	LayerCompany Layer = "company"
)

// defaultMinGroup is the smallest cohort cell shown when the file sets none.
const defaultMinGroup = 5

// MinCVStatisticsGroup is the floor of cv_statistics_min_group: a file can raise the threshold, never lower it.
const MinCVStatisticsGroup = 20

// MaxCVStatisticsPersonShare is the ceiling of cv_statistics_max_person_share, in percent, and its default: a file can
// tighten the share, never loosen it.
const MaxCVStatisticsPersonShare = 50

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
	MinJobs         int             `yaml:"min_jobs"`
	MinSalariedJobs int             `yaml:"min_salaried_jobs"`
	SeniorityBands  []SeniorityBand `yaml:"seniority_bands"`
}

// SeniorityBand is one band of the country by job type pages' salary ranges: it groups parser seniority values.
type SeniorityBand struct {
	Key       string     `yaml:"key"`
	Labels    BandLabels `yaml:"labels"`
	Seniority []string   `yaml:"seniority"`
}

// BandLabels is a band's name in each site language.
type BandLabels struct {
	En string `yaml:"en"`
	Es string `yaml:"es"`
	Pt string `yaml:"pt"`
}

// Step is one apply-checklist step in the three languages of the website and the assistants.
type Step struct {
	EN string `yaml:"en"`
	ES string `yaml:"es"`
	PT string `yaml:"pt"`
}

// AIPrice is a price in US dollars per million tokens, input and output.
type AIPrice struct {
	Input  float64 `yaml:"input"`
	Output float64 `yaml:"output"`
}

// AIHost is one provider OpenRouter may route a model's requests to: its OpenRouter slug (sent as provider.only) and
// the name the consent card shows.
type AIHost struct {
	Slug string `yaml:"slug"`
	Name string `yaml:"name"`
}

// AIModel is one model the monthly AI run may use (FR-002): its OpenRouter id, who made it, the hosts it is allowed
// on, its price, the retention copy key the website translates, and the consent text version (a new one asks every
// user again).
type AIModel struct {
	ID                 string   `yaml:"id"`
	Maker              string   `yaml:"maker"`
	Display            string   `yaml:"display"`
	Hosts              []AIHost `yaml:"hosts"`
	PricePerM          AIPrice  `yaml:"price_per_m"`
	RetentionCopy      string   `yaml:"retention_copy"`
	ConsentTextVersion string   `yaml:"consent_text_version"`
	// TailoringConsentTextVersion is the CV tailoring (F22) consent text version; empty (the field is optional) means
	// tailoring is unavailable.
	TailoringConsentTextVersion string `yaml:"tailoring_consent_text_version"`
}

// AIEligibility is who may start an AI run: an account at least MinAccountDays old, with onboarding done, active on at
// least MinActiveDays different UTC days. The load refuses a negative number.
type AIEligibility struct {
	MinAccountDays int `yaml:"min_account_days"`
	MinActiveDays  int `yaml:"min_active_days"`
}

// AINewAccounts is the daily cap on runs by new accounts: every account younger than AgeDays together may start
// DailyRuns runs a UTC day. The load refuses a negative AgeDays and a DailyRuns under 1.
type AINewAccounts struct {
	AgeDays   int `yaml:"age_days"`
	DailyRuns int `yaml:"daily_runs"`
}

// Admin is the admin overview's block (optional). SignupBurstPerDay is the number of accounts created in one UTC day at
// which the overview warns; 0, or no block, means no warning. SourceRerunCooldownHours is the minimum wait between two
// manual re-runs of one source (the admin Sources tab); nil means the default (SourceRerunCooldown), 0 means no wait.
// ServerErrorRatePercent (0 to 100) is the share of API and MCP requests that may be server errors (5xx) before the
// Usage page shows the rate in red; 0, or no block, means no warning.
type Admin struct {
	SignupBurstPerDay        int     `yaml:"signup_burst_per_day"`
	SourceRerunCooldownHours *int    `yaml:"source_rerun_cooldown_hours"`
	ServerErrorRatePercent   float64 `yaml:"server_error_rate_percent"`
}

// AI is the monthly AI run's block (optional: absent means the AI run is unavailable). Model names the entry of
// Models in use; PriceCeilingPerM is the most any entry may cost, which the load enforces. Eligibility and
// NewAccounts are optional because a set stored by an earlier release has an ai block without them; nil means the AI
// run is unavailable (fail closed: the guard refuses with the unavailable reason). There is no default in code.
// CVReadReasoningEffort and RankReasoningEffort are the reasoning effort the CV read and the ranking ask for; empty
// leaves the model's own default.
type AI struct {
	Model                 string         `yaml:"model"`
	CVReadReasoningEffort string         `yaml:"cv_read_reasoning_effort"`
	RankReasoningEffort   string         `yaml:"rank_reasoning_effort"`
	PriceCeilingPerM      AIPrice        `yaml:"price_ceiling_per_m"`
	Eligibility           *AIEligibility `yaml:"eligibility"`
	NewAccounts           *AINewAccounts `yaml:"new_accounts"`
	// OnboardingCVReadsPerDay is the most successful CV reads one person may make in a rolling 24 hours before the
	// account is eligible for the AI run (onboarding); nil means the default (defaultOnboardingCVReads).
	OnboardingCVReadsPerDay *int      `yaml:"onboarding_cv_reads_per_day"`
	Models                  []AIModel `yaml:"models"`
}

// Global is the run-wide block and the lowest layer of attributes.
type Global struct {
	Run          Run          `yaml:"run"`
	Words        Words        `yaml:"words"`
	Defaults     Attrs        `yaml:"defaults"`
	CountryPages CountryPages `yaml:"country_pages"`
	// ApplyChecklist is the Apply kit's short list of steps (optional, at most 8); ReportsPerDay is the most job
	// reports one user may file in a day (optional, default 20).
	ApplyChecklist []Step `yaml:"apply_checklist"`
	ReportsPerDay  int    `yaml:"reports_per_day"`
	// AI is the monthly AI run's model and the models it may use.
	AI AI `yaml:"ai"`
	// Admin is the admin overview's settings (optional).
	Admin Admin `yaml:"admin"`
	// CVStatisticsConsentTextVersion is the CV statistics consent text's version; empty makes that consent unavailable.
	CVStatisticsConsentTextVersion string `yaml:"cv_statistics_consent_text_version"`
	// CVStatisticsMinGroup is the fewest people a CV statistics group may show; read it through CVStatisticsMinGroup.
	CVStatisticsMinGroup int `yaml:"cv_statistics_min_group"`
	// CVStatisticsMaxPersonShare is the most one person may make up of a group's applications, in percent; read it
	// through CVStatisticsMaxPersonShare.
	CVStatisticsMaxPersonShare int `yaml:"cv_statistics_max_person_share"`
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
	Concurrency int `yaml:"concurrency"`
	// MaxPages, when set, makes a board's walk a window of its newest pages,
	// treated as the whole board.
	MaxPages int `yaml:"max_pages"`
	// Note is plain text shown to admins when the site is disabled (why).
	Note  string `yaml:"note"`
	Attrs Attrs  `yaml:",inline"`
	File  string `yaml:"-"`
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

// SiteState is what the admin views show of one job site: whether it is enabled and, when it is not, the data's note
// on why (Site.Note).
type SiteState struct {
	Enabled bool
	Note    string
}

// Set is one loaded settings set. Files holds every data file as parsed JSON
// (what the store keeps); the rest is decoded from it. Never edit a Set after
// Load.
type Set struct {
	Files     map[string]json.RawMessage
	Global    Global
	Sites     map[string]Site
	Companies []Company // sorted by file, then entry
	// LoadedAt is when the set became active. Zero for a set not read from the store, which keeps the same-day
	// resume skip as before.
	LoadedAt time.Time

	adminEmails    []string // private: never exported, never logged
	excludedEmails []string // private: the test accounts of metrics_excluded_emails
	minGroup       *int
	maxActiveUsers *int
	paused         bool
	byMatch        map[match]int // (site, id) -> index in Companies
	// switched is the admin overlay's enabled state per target (WithOverlay); nil in a set read from the data.
	switched map[match]bool
}

type match struct{ site, id string }

// OnboardingCVReads is the onboarding CV read cap per rolling 24 hours: the configured value, or 3 when absent.
func (a AI) OnboardingCVReads() int {
	if a.OnboardingCVReadsPerDay == nil {
		return defaultOnboardingCVReads
	}

	return *a.OnboardingCVReadsPerDay
}

// ActiveModel is the entry of ai.models that ai.model names. false when there is no ai block (the load refuses a
// model that is not in the list, so a loaded set with a model always finds it).
func (a AI) ActiveModel() (AIModel, bool) {
	for _, m := range a.Models {
		if m.ID == a.Model && a.Model != "" {
			if m.RetentionCopy == "" {
				m.RetentionCopy = defaultRetentionCopy
			}

			return m, true
		}
	}

	return AIModel{}, false
}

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

// SiteStates gives the state of every job site by key. The note is kept only for a disabled site: an enabled one
// shows none.
func (s *Set) SiteStates() map[string]SiteState {
	out := make(map[string]SiteState, len(s.Sites))
	for k, site := range s.Sites {
		e, err := s.Resolve(k, "")
		enabled := err == nil && e.IsEnabled()
		st := SiteState{Enabled: enabled}
		if !enabled {
			st.Note = site.Note
		}
		out[k] = st
	}
	return out
}

// CompanyFor returns the company entry that matches id on site.
func (s *Set) CompanyFor(site, id string) (Company, bool) {
	i, ok := s.byMatch[match{site, id}]
	if !ok {
		return Company{}, false
	}
	c := s.Companies[i]
	if on, ok := s.switched[match{site, id}]; ok {
		c.Attrs.Enabled = &on
	}
	return c, true
}

// Targets lists the enabled company entries to fetch on an ATS site, each with
// its id there, in file order. A board site has none: it is searched, not
// fetched per company (FR-004). A match on a disabled site is skipped (the kill
// switch wins), so a company whose every match is on disabled sites yields none.
func (s *Set) Targets(site string) []Target {
	if st, ok := s.Sites[site]; !ok || st.Kind != siteKindATS {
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

// ExcludedEmails is every account the usage figures leave out: admin_emails and metrics_excluded_emails, lower-cased
// and without duplicates. The list is never logged.
func (s *Set) ExcludedEmails() []string {
	out := make([]string, 0, len(s.adminEmails)+len(s.excludedEmails))

	for _, e := range slices.Concat(s.adminEmails, s.excludedEmails) {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}

	return out
}

// MinGroup is the fewest people a funnel or retention cell may show (metrics_min_group); 5 when the file sets none.
func (s *Set) MinGroup() int {
	if s.minGroup == nil {
		return defaultMinGroup
	}

	return *s.minGroup
}

// CVStatisticsConsentTextVersion is the CV statistics consent text's version; empty when the file sets none.
func (s *Set) CVStatisticsConsentTextVersion() string { return s.Global.CVStatisticsConsentTextVersion }

// CVStatisticsMinGroup is the fewest people a CV statistics group may show: cv_statistics_min_group, never below 20.
func (s *Set) CVStatisticsMinGroup() int {
	return max(s.Global.CVStatisticsMinGroup, MinCVStatisticsGroup)
}

// CVStatisticsMaxPersonShare is the most one person may make up of a group's applications before its job figures are
// hidden, in percent: cv_statistics_max_person_share, 50 when absent, and never above 50 or below 1.
func (s *Set) CVStatisticsMaxPersonShare() int {
	share := s.Global.CVStatisticsMaxPersonShare
	if share == 0 {
		return MaxCVStatisticsPersonShare
	}

	return min(max(share, 1), MaxCVStatisticsPersonShare)
}

// Checklist returns the apply steps in a language (en, es or pt); a missing translation or any other language
// gives the English step.
func (g Global) Checklist(lang string) []string {
	out := make([]string, 0, len(g.ApplyChecklist))

	for _, st := range g.ApplyChecklist {
		text := map[string]string{"es": st.ES, "pt": st.PT}[lang]
		if text == "" {
			text = st.EN
		}

		out = append(out, text)
	}

	return out
}

// ReportCap is the daily cap on job reports per user.
func (g Global) ReportCap() int {
	if g.ReportsPerDay > 0 {
		return g.ReportsPerDay
	}

	return defaultReportsPerDay
}

// ActiveSet is the active settings set, from the same cache as ActiveGlobal; ErrNoActiveSet when none has been loaded.
func (a *AuthSource) ActiveSet(ctx context.Context) (*Set, error) { return a.current(ctx) }

// ActiveGlobal is the global block of the active settings set; with no active set it is the zero Global, whose
// accessors give the defaults. It reads the same cache as IsAdmin and MaxActiveUsers.
func (a *AuthSource) ActiveGlobal(ctx context.Context) (Global, error) {
	set, err := a.current(ctx)
	if errors.Is(err, ErrNoActiveSet) {
		return Global{}, nil
	}

	if err != nil {
		return Global{}, fmt.Errorf("settings: reading the active set: %w", err)
	}

	return set.Global, nil
}

// SourceRerunCooldown is the minimum wait between two manual re-runs of one source: the configured hours, or 6 h when
// the block or the key is absent.
func (a Admin) SourceRerunCooldown() time.Duration {
	if a.SourceRerunCooldownHours == nil {
		return defaultSourceRerunCooldown
	}

	return time.Duration(*a.SourceRerunCooldownHours) * time.Hour
}
