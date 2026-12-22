package countrystats

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// RoleFamiliesFile lists the job types (role families), in the order the pages show them.
const RoleFamiliesFile = "taxonomy/role_families.yaml"

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// RoleFamily is one job type: its taxonomy key, its name and its URL slug in each site language.
type RoleFamily struct {
	Key    string    `json:"key"`
	Labels Localized `json:"labels"`
	Slugs  Localized `json:"slugs"`
}

// Band is a seniority band as the pages name it.
type Band struct {
	Key    string    `json:"key"`
	Labels Localized `json:"labels"`
}

// Taxonomy is what the figures are grouped by: the job types and the seniority bands.
type Taxonomy struct {
	Families []RoleFamily
	Bands    []settings.SeniorityBand
}

// Percentiles are the 25th, 50th and 75th percentiles of monthly US$ salaries.
type Percentiles struct {
	P25 int `json:"p25"`
	P50 int `json:"p50"`
	P75 int `json:"p75"`
}

// BandRange is the US$ range of one seniority band, with the jobs it rests on.
type BandRange struct {
	Jobs int `json:"jobs"`
	Percentiles
}

// Role is one job type's figures in one country, plus its US$ salary ranges.
type Role struct {
	Figures
	USDSalariedJobs int                  `json:"usd_salaried_jobs"` // US$ amounts usable monthly
	USDSalaryRange  *Percentiles         `json:"usd_salary_range,omitempty"`
	USDSalaryBands  map[string]BandRange `json:"usd_salary_bands,omitempty"`
}

// DefaultBands are the bands used when settings/global.yaml has no country_pages.seniority_bands; they mirror the
// sample data.
func DefaultBands() []settings.SeniorityBand {
	band := func(key, en, es, pt string, seniority ...string) settings.SeniorityBand {
		return settings.SeniorityBand{
			Key: key, Labels: settings.BandLabels{En: en, Es: es, Pt: pt}, Seniority: seniority,
		}
	}
	return []settings.SeniorityBand{
		band("junior", "Junior", "Junior", "Júnior", "junior"),
		band("mid", "Mid", "Semi senior", "Pleno", "mid"),
		band("senior", "Senior", "Senior", "Sênior", "senior"),
		band("lead", "Lead / Staff", "Lead / Staff", "Lead / Staff", "lead", "staff", "principal"),
	}
}

// TaxonomyOf reads the job types from the set's taxonomy and the bands from its settings (defaults when absent).
// Two job types whose names make the same URL slug in one language are an error.
func TaxonomyOf(set *settings.Set) (Taxonomy, error) {
	t := Taxonomy{Bands: DefaultBands()}
	if set == nil {
		return t, nil
	}
	if b := set.Global.CountryPages.SeniorityBands; len(b) > 0 {
		t.Bands = b
	}
	raw, ok := set.Files[RoleFamiliesFile]
	if !ok {
		return t, nil
	}
	var fams []struct {
		Key    string    `json:"key"`
		Labels Localized `json:"labels"`
	}
	if err := json.Unmarshal(raw, &fams); err != nil {
		return t, fmt.Errorf("countrystats: reading %s: %w", RoleFamiliesFile, err)
	}
	for _, f := range fams {
		t.Families = append(t.Families, RoleFamily{
			Key: f.Key, Labels: f.Labels,
			Slugs: Localized{En: slugOf(f.Labels.En), Es: slugOf(f.Labels.Es), Pt: slugOf(f.Labels.Pt)},
		})
	}
	return t, slugCollision(t.Families)
}

// slugOf is a label as a URL slug: accents dropped, lower case, runs of anything else one dash.
// ponytail: geo and settings each keep an unexported accent folder; share one when either is next touched.
func slugOf(label string) string {
	folded, _, err := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn))), label)
	if err != nil {
		folded = label
	}
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(folded), "-"), "-")
}

// slugCollision names the two job types (by key) that share a slug in one language.
func slugCollision(fams []RoleFamily) error {
	for _, loc := range []struct {
		name string
		of   func(RoleFamily) string
	}{
		{"en", func(f RoleFamily) string { return f.Slugs.En }},
		{"es", func(f RoleFamily) string { return f.Slugs.Es }},
		{"pt", func(f RoleFamily) string { return f.Slugs.Pt }},
	} {
		owner := map[string]string{}
		for _, f := range fams {
			if first, dup := owner[loc.of(f)]; dup {
				return fmt.Errorf("countrystats: job types %s and %s have the same %s URL slug", first, f.Key, loc.name)
			}
			owner[loc.of(f)] = f.Key
		}
	}
	return nil
}

func bandsOf(bands []settings.SeniorityBand) []Band {
	out := make([]Band, 0, len(bands))
	for _, b := range bands {
		out = append(out, Band{Key: b.Key, Labels: Localized{En: b.Labels.En, Es: b.Labels.Es, Pt: b.Labels.Pt}})
	}
	return out
}

// roleOf is one job type's figures from its jobs in a country: the same figures as the country's, and the US$ ranges.
func roleOf(jobs []Job, minSalaried int, bands []settings.SeniorityBand) Role {
	r := Role{Figures: figuresOf(jobs)}
	all, byBand := usdAmounts(jobs, bands)
	r.USDSalariedJobs = len(all)
	if len(all) < minSalaried {
		return r
	}
	for _, b := range bands {
		if amounts := byBand[b.Key]; len(amounts) >= minSalaried {
			if r.USDSalaryBands == nil {
				r.USDSalaryBands = map[string]BandRange{}
			}
			r.USDSalaryBands[b.Key] = BandRange{Jobs: len(amounts), Percentiles: percentiles(amounts)}
		}
	}
	if len(r.USDSalaryBands) > 0 {
		p := percentiles(all)
		r.USDSalaryRange = &p
	}
	return r
}

// usdAmounts are the monthly amounts of the jobs that state their salary in US$, all together and per band. A job
// whose seniority is in no band is only in the first.
func usdAmounts(jobs []Job, bands []settings.SeniorityBand) (all []float64, byBand map[string][]float64) {
	bandOf := map[string]string{}
	for _, b := range bands {
		for _, v := range b.Seniority {
			bandOf[v] = b.Key
		}
	}
	byBand = map[string][]float64{}
	for _, j := range jobs {
		cur, amount, ok := monthly(j.Features)
		if !ok || cur != "USD" {
			continue
		}
		all = append(all, amount)
		if j.Features.Seniority != nil {
			if key, in := bandOf[j.Features.Seniority.Value]; in {
				byBand[key] = append(byBand[key], amount)
			}
		}
	}
	return all, byBand
}

func percentiles(amounts []float64) Percentiles {
	s := slices.Sorted(slices.Values(amounts))
	return Percentiles{P25: percentile(s, 25), P50: percentile(s, 50), P75: percentile(s, 75)}
}
