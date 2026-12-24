// Package countrystats computes the public country-page aggregates (PRD F19,
// ARCHITECTURE §12.2): per country, the open jobs it is eligible for, split by
// work mode, the companies hiring most, the share publishing a salary with
// typical monthly ranges, the share requiring English, and employee against
// contractor. It counts the jobs the Coverage page counts (visible, open, from
// an active company or an enabled board), never added_jobs (F18), and its
// output has no field for a title, link or anything about a user (F19): the
// file is validated against countries.v1 before it is written.
package countrystats

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// SchemaName is the schema every written file must satisfy.
	SchemaName = "countries.v1"
	// CountriesFile lists the countries that get a page, with their names and slugs.
	CountriesFile = "geo/countries.yaml"

	// The thresholds PRD F19 gives as examples, used when settings/global.yaml has no country_pages block.
	defaultMinJobs         = 20
	defaultMinSalariedJobs = 10
	topCompanies           = 5   // as many as the page lists
	maxCompanyName         = 200 // countries.v1's limit, in characters
	weeksPerMonth          = 52.0 / 12
)

// Localized is one string per site language.
type Localized struct {
	En string `json:"en" yaml:"en"`
	Es string `json:"es" yaml:"es"`
	Pt string `json:"pt" yaml:"pt"`
}

// Place is one entry of geo/countries.yaml.
type Place struct {
	ISO2  string    `json:"iso2"`
	Names Localized `json:"names"`
	Slugs Localized `json:"slugs"`
}

// Config is the thresholds applied, echoed in the file so the build can check them.
type Config struct {
	MinJobs         int `json:"min_jobs"`
	MinSalariedJobs int `json:"min_salaried_jobs"`
}

// WorkModes counts eligible jobs per known work mode.
type WorkModes struct {
	Remote int `json:"remote"`
	Hybrid int `json:"hybrid"`
	Onsite int `json:"onsite"`
}

// Company is one of the companies hiring most in a country.
type Company struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// SalaryRanges are the 25th, 50th and 75th percentiles of monthly salaries in one currency.
type SalaryRanges struct {
	Currency string `json:"currency"`
	P25      int    `json:"p25"`
	P50      int    `json:"p50"`
	P75      int    `json:"p75"`
}

// EmploymentSplit counts employees and contractors; jobs that do not say are in neither.
type EmploymentSplit struct {
	Employee   int `json:"employee"`
	Contractor int `json:"contractor"`
}

// Figures are the numbers one set of jobs shows: a whole country, or one job type in a country.
type Figures struct {
	EligibleJobs         int             `json:"eligible_jobs"`
	ByWorkMode           WorkModes       `json:"by_work_mode"`
	TopCompanies         []Company       `json:"top_companies"`
	SalariedJobs         int             `json:"salaried_jobs"`
	EnglishRequiredShare float64         `json:"english_required_share"`
	EmploymentSplit      EmploymentSplit `json:"employment_split"`
}

// Country is one country's aggregates.
type Country struct {
	Figures
	ISO2         string         `json:"iso2"`
	Names        Localized      `json:"names"`
	Slugs        Localized      `json:"slugs"`
	Updated      string         `json:"updated"`
	ByRoleFamily map[string]int `json:"by_role_family"` // known taxonomy keys only
	// SalaryRanges are the country's, in its most common currency; Roles hold the US$ ones per job type.
	SalaryRanges *SalaryRanges   `json:"salary_ranges,omitempty"`
	Roles        map[string]Role `json:"roles"` // one entry per taxonomy key, zeros when no jobs
}

// File is countries.json (schema countries.v1).
type File struct {
	Version        int          `json:"version"`
	Generated      string       `json:"generated"`
	Config         Config       `json:"config"`
	RoleFamilies   []RoleFamily `json:"role_families"`
	SeniorityBands []Band       `json:"seniority_bands"`
	Countries      []Country    `json:"countries"`
}

// Job is what the aggregates read from one eligible job.
type Job struct {
	Company     string
	Eligibility Eligibility
	Features    Features
}

// Eligibility is the part of eligibility.v1 the aggregates read.
type Eligibility struct {
	Countries []string `json:"countries"`
	WorkMode  string   `json:"work_mode"`
}

// Language is one language a job asks for.
type Language struct {
	Lang     string `json:"lang"`
	Required bool   `json:"required"`
}

// Features is the part of job_features.v1 the aggregates read.
type Features struct {
	Salary *struct {
		Min      *float64 `json:"min"`
		Max      *float64 `json:"max"`
		Currency string   `json:"currency"`
		Period   string   `json:"period"`
	} `json:"salary"`
	Languages []Language `json:"languages"`
	Seniority *struct {
		Value string `json:"value"`
	} `json:"seniority"`
	RoleFamily *struct {
		Value string `json:"value"`
	} `json:"role_family"`
	HiringModel *struct {
		Engagement string `json:"engagement"`
	} `json:"hiring_model"`
}

// ActiveSets reads the active settings set. *settings.Store implements it.
type ActiveSets interface {
	Active(ctx context.Context) (*settings.Set, pgtype.UUID, error)
}

// ConfigOf reads the thresholds from the settings, with PRD F19's examples for any not set.
func ConfigOf(set *settings.Set) Config {
	c := Config{MinJobs: defaultMinJobs, MinSalariedJobs: defaultMinSalariedJobs}
	if set == nil {
		return c
	}
	if n := set.Global.CountryPages.MinJobs; n > 0 {
		c.MinJobs = n
	}
	if n := set.Global.CountryPages.MinSalariedJobs; n > 0 {
		c.MinSalariedJobs = n
	}
	return c
}

// Places reads geo/countries.yaml from the set; none when the data has no such file.
func Places(set *settings.Set) ([]Place, error) {
	raw, ok := set.Files[CountriesFile]
	if !ok {
		return nil, nil
	}
	var places []Place
	if err := json.Unmarshal(raw, &places); err != nil {
		return nil, fmt.Errorf("countrystats: reading %s: %w", CountriesFile, err)
	}
	return places, nil
}

// Empty is the file for an environment with no active settings: no countries, default thresholds.
func Empty(today time.Time) File {
	return Aggregate(nil, nil, ConfigOf(nil), Taxonomy{Bands: DefaultBands()}, today)
}

// Build reads the eligible jobs and aggregates them for the countries the settings list.
func Build(ctx context.Context, q *store.Queries, set *settings.Set, today time.Time) (File, error) {
	places, err := Places(set)
	if err != nil {
		return File{}, err
	}
	tax, err := TaxonomyOf(set)
	if err != nil {
		return File{}, err
	}
	sc, err := coverage.PublicScope(ctx, q, set)
	if err != nil {
		return File{}, err
	}
	rows, err := q.ListCountryStatsJobs(ctx, store.ListCountryStatsJobsParams(sc))
	if err != nil {
		return File{}, fmt.Errorf("countrystats: reading jobs: %w", err)
	}
	jobs := make([]Job, 0, len(rows))
	for _, r := range rows {
		j := Job{Company: r.Company.String}
		// Both columns passed their schemas when stored; a field that does not decode stays empty, so unknown.
		_ = json.Unmarshal(r.EligibilityJson, &j.Eligibility)
		if len(r.FeaturesJson) > 0 {
			_ = json.Unmarshal(r.FeaturesJson, &j.Features)
		}
		jobs = append(jobs, j)
	}
	return Aggregate(places, jobs, ConfigOf(set), tax, today), nil
}

// Aggregate computes the file: one entry per place, in the data file's order.
func Aggregate(places []Place, jobs []Job, cfg Config, tax Taxonomy, today time.Time) File {
	day := today.UTC().Format(time.DateOnly)
	f := File{
		Version: 1, Generated: day, Config: cfg, Countries: []Country{},
		RoleFamilies: append([]RoleFamily{}, tax.Families...), SeniorityBands: bandsOf(tax.Bands),
	}
	for _, p := range places {
		var mine []Job
		for _, j := range jobs {
			if slices.Contains(j.Eligibility.Countries, p.ISO2) {
				mine = append(mine, j)
			}
		}
		c := aggregateCountry(mine, cfg, tax)
		c.ISO2, c.Names, c.Slugs, c.Updated = p.ISO2, p.Names, p.Slugs, day
		f.Countries = append(f.Countries, c)
	}
	return f
}

// aggregateCountry counts a country's jobs once as a whole and once per job type, with the same rules.
func aggregateCountry(jobs []Job, cfg Config, tax Taxonomy) Country {
	c := Country{Figures: figuresOf(jobs), ByRoleFamily: map[string]int{}, Roles: map[string]Role{}}
	c.SalaryRanges = salaryRanges(jobs, cfg.MinSalariedJobs)
	byType := map[string][]Job{}
	for _, j := range jobs {
		if key, ok := roleFamilyKey(j.Features); ok {
			byType[key] = append(byType[key], j)
		}
	}
	for _, fam := range tax.Families {
		c.Roles[fam.Key] = roleOf(byType[fam.Key], cfg.MinSalariedJobs, tax.Bands)
		if n := len(byType[fam.Key]); n > 0 {
			c.ByRoleFamily[fam.Key] = n
		}
	}
	return c
}

// figuresOf is every number a country or a job type shows, from the jobs it counts.
func figuresOf(jobs []Job) Figures {
	c := Figures{EligibleJobs: len(jobs)}
	companies := map[string]int{}
	english := 0
	for _, j := range jobs {
		countWorkMode(&c.ByWorkMode, j.Eligibility.WorkMode)
		if j.Company != "" {
			companies[truncate(j.Company, maxCompanyName)]++
		}
		if publishesSalary(j.Features) {
			c.SalariedJobs++
		}
		if requiresEnglish(j.Features) {
			english++
		}
		if j.Features.HiringModel != nil {
			switch j.Features.HiringModel.Engagement {
			case "employee":
				c.EmploymentSplit.Employee++
			case "contractor":
				c.EmploymentSplit.Contractor++
			}
		}
	}
	c.TopCompanies = top(companies, topCompanies)
	if len(jobs) > 0 {
		c.EnglishRequiredShare = math.Round(float64(english)/float64(len(jobs))*100) / 100
	}
	return c
}

// roleFamilyKey is the job's known role family key. Unknown, none and an empty value are not counted; a key that is
// not in the taxonomy is left out by the caller.
func roleFamilyKey(f Features) (string, bool) {
	if f.RoleFamily == nil || f.RoleFamily.Value == "" || f.RoleFamily.Value == "unknown" {
		return "", false
	}
	return f.RoleFamily.Value, true
}

func countWorkMode(w *WorkModes, mode string) {
	switch mode {
	case "remote":
		w.Remote++
	case "hybrid":
		w.Hybrid++
	case "onsite":
		w.Onsite++
	}
}

func publishesSalary(f Features) bool {
	return f.Salary != nil && (f.Salary.Min != nil || f.Salary.Max != nil)
}

func requiresEnglish(f Features) bool {
	return slices.ContainsFunc(f.Languages, func(l Language) bool { return l.Lang == "en" && l.Required })
}

// top lists the companies with the most jobs, then by name, at most n.
func top(counts map[string]int, n int) []Company {
	out := make([]Company, 0, len(counts))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, Company{Name: name, Count: counts[name]})
	}
	slices.SortStableFunc(out, func(a, b Company) int { return cmp.Compare(b.Count, a.Count) })
	return out[:min(n, len(out))]
}

// monthly is a job's salary per month: the midpoint of what it states, from a yearly, monthly or weekly figure.
// ok is false when the job states no amount, no currency, or another period (a day or an hour needs the hours worked).
func monthly(f Features) (currency string, amount float64, ok bool) {
	s := f.Salary
	if !publishesSalary(f) || s.Currency == "" || s.Currency == "unknown" {
		return "", 0, false
	}
	var sum, n float64
	for _, v := range []*float64{s.Min, s.Max} {
		if v != nil {
			sum, n = sum+*v, n+1
		}
	}
	mid := sum / n
	switch s.Period {
	case "year":
		return s.Currency, mid / 12, true
	case "month":
		return s.Currency, mid, true
	case "week":
		return s.Currency, mid * weeksPerMonth, true
	}
	return "", 0, false
}

// salaryRanges are the percentiles of the monthly salaries in the country's most common currency, or nil when
// fewer than minSalaried jobs give one.
func salaryRanges(jobs []Job, minSalaried int) *SalaryRanges {
	byCurrency := map[string][]float64{}
	for _, j := range jobs {
		if cur, amount, ok := monthly(j.Features); ok {
			byCurrency[cur] = append(byCurrency[cur], amount)
		}
	}
	best := ""
	for _, cur := range slices.Sorted(maps.Keys(byCurrency)) {
		if len(byCurrency[cur]) > len(byCurrency[best]) {
			best = cur
		}
	}
	amounts := byCurrency[best]
	if len(amounts) < minSalaried {
		return nil
	}
	slices.Sort(amounts)
	return &SalaryRanges{
		Currency: best,
		P25:      percentile(amounts, 25),
		P50:      percentile(amounts, 50),
		P75:      percentile(amounts, 75),
	}
}

// percentile is the nearest-rank percentile of sorted, rounded to a whole amount.
func percentile(sorted []float64, p int) int {
	rank := int(math.Ceil(float64(p) / 100 * float64(len(sorted))))
	return int(math.Round(sorted[max(rank, 1)-1]))
}

func truncate(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

// Current builds the countries file the public pages show, for both the deploy's `cmd/stats countries` and the API's
// GET /v1/public/countries, so they cannot differ. It reads the active settings set, or an empty one when none has been
// loaded yet (a fresh environment: the empty states ship), and dates the file by the UTC day the last ingest run that
// went well finished, or by now when there has never been one (maintainer, 2026-12-24).
func Current(ctx context.Context, q *store.Queries, active ActiveSets, now time.Time) (File, error) {
	set, _, err := active.Active(ctx)
	if errors.Is(err, settings.ErrNoActiveSet) {
		set, err = &settings.Set{}, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("countrystats: reading the active settings set: %w", err)
	}
	day := now
	last, err := q.LastJobsRefresh(ctx)
	if err != nil {
		return File{}, fmt.Errorf("countrystats: reading the last ingest run: %w", err)
	}
	if last.Valid {
		day = last.Time
	}
	return Build(ctx, q, set, day)
}

// Marshal validates f against countries.v1 and returns the exact bytes Write puts in the file. An invalid file is an
// error and nothing is returned.
func Marshal(f File, v *schema.Validator) ([]byte, error) {
	raw, err := v.Encode(SchemaName, f)
	if err != nil {
		return nil, fmt.Errorf("countrystats: %w", err)
	}
	return raw, nil
}

// Write validates f against countries.v1 and only then writes it to path. An invalid file is an error and nothing is
// written.
func Write(path string, f File, v *schema.Validator) error {
	raw, err := Marshal(f, v)
	if err != nil {
		return err
	}
	if err = os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("countrystats: writing %s: %w", path, err)
	}
	return nil
}
