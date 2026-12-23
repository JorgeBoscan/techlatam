package countrystats_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

func jobFeatures(s string) countrystats.Features {
	var f countrystats.Features
	if err := json.Unmarshal([]byte(s), &f); err != nil {
		panic(err)
	}
	return f
}

// typed is a Mexican job of a role family and seniority; amount 0 means no salary, otherwise a yearly one.
func typed(family, seniority, currency string, yearly float64) countrystats.Job {
	var j countrystats.Job
	j.Company = "Acme"
	j.Eligibility.Countries = []string{"MX"}
	f := fmt.Sprintf(`{"role_family":{"value":%q},"seniority":{"value":%q}`, family, seniority)
	if yearly > 0 {
		f += fmt.Sprintf(`,"salary":{"min":%v,"max":%v,"currency":%q,"period":"year"}`, yearly, yearly, currency)
	}
	j.Features = jobFeatures(f + "}")
	return j
}

func sampleTaxonomy(t *testing.T) countrystats.Taxonomy {
	t.Helper()
	tax, err := countrystats.TaxonomyOf(sampleSet(t))
	if err != nil {
		t.Fatal(err)
	}
	return tax
}

func aggregateMX(t *testing.T, jobs []countrystats.Job, min int) countrystats.Country {
	t.Helper()
	f := countrystats.Aggregate(
		[]countrystats.Place{{ISO2: "MX"}}, jobs, countrystats.Config{MinJobs: 1, MinSalariedJobs: min},
		sampleTaxonomy(t), today)
	return f.Countries[0]
}

// Eligible jobs count per known role family under the taxonomy's own key (underscore, not kebab); unknown, none and a
// family the taxonomy does not list are in no type. The type's count is the country's by_role_family.
func TestAggregate_CountsEachJobTypeOnceUnderItsTaxonomyKey(t *testing.T) {
	jobs := []countrystats.Job{
		typed(
			"engineering",
			"senior",
			"",
			0,
		),
		typed("engineering", "senior", "", 0),
		typed("engineering", "mid", "", 0),
		typed("design", "mid", "", 0),
		typed("devops_sre", "mid", "", 0),
		typed("unknown", "mid", "", 0),
		typed("not_in_taxonomy", "mid", "", 0),
		{},
	}
	c := aggregateMX(t, jobs, 3)

	want := map[string]int{"engineering": 3, "design": 1, "devops_sre": 1}
	if !reflect.DeepEqual(c.ByRoleFamily, want) {
		t.Errorf("by_role_family = %v, want %v", c.ByRoleFamily, want)
	}
	if len(c.Roles) != 15 {
		t.Errorf("roles has %d entries, want one per taxonomy key (15)", len(c.Roles))
	}
	sum := 0
	for key, r := range c.Roles {
		sum += r.EligibleJobs
		if r.EligibleJobs != want[key] {
			t.Errorf("roles[%s].eligible_jobs = %d, want %d", key, r.EligibleJobs, want[key])
		}
	}
	if sum != 5 || sum > c.EligibleJobs {
		t.Errorf(
			"sum of roles = %d of %d country jobs, want 5: unknown and unlisted families are in no type",
			sum,
			c.EligibleJobs,
		)
	}
	for key := range c.Roles {
		if strings.Contains(key, "-") {
			t.Errorf("role key %q has a dash: keys stay underscore", key)
		}
	}
}

// A type's figures use the same rules as the country's: its own work modes, companies, salaries and so on.
func TestAggregate_ATypesFiguresAreTheCountrysRulesOverItsJobs(t *testing.T) {
	jobs := []countrystats.Job{
		typed("design", "mid", "USD", 36000),
		typed("design", "mid", "", 0),
		typed("data", "mid", "", 0),
	}
	jobs[0].Eligibility.WorkMode = "remote"
	d := aggregateMX(t, jobs, 3).Roles["design"]
	if d.EligibleJobs != 2 || d.SalariedJobs != 1 || d.ByWorkMode.Remote != 1 ||
		len(d.TopCompanies) != 1 || d.TopCompanies[0].Count != 2 {
		t.Errorf("design = %+v", d)
	}
}

func TestTaxonomyOf_SlugsComeFromTheLabels(t *testing.T) {
	tax := sampleTaxonomy(t)
	slugs := map[string]countrystats.Localized{}
	for _, f := range tax.Families {
		slugs[f.Key] = f.Slugs
	}
	want := map[string]countrystats.Localized{
		"design":     {En: "design", Es: "diseno", Pt: "design"},
		"devops_sre": {En: "devops-sre", Es: "devops-sre", Pt: "devops-sre"},
		"people_hr":  {En: "people-and-hr", Es: "personas-y-rr-hh", Pt: "pessoas-e-rh"},
		"customer_success": {
			En: "customer-success-and-support",
			Es: "exito-y-soporte-al-cliente",
			Pt: "sucesso-e-suporte-ao-cliente",
		},
	}
	for key, w := range want {
		if slugs[key] != w {
			t.Errorf("%s slugs = %+v, want %+v", key, slugs[key], w)
		}
	}
	if len(tax.Families) != 15 || tax.Families[0].Key != "engineering" {
		t.Errorf(
			"families = %d, first %q: want the taxonomy's 15 in file order",
			len(tax.Families),
			tax.Families[0].Key,
		)
	}
}

func TestTaxonomyOf_ATaxonomyWithTwoNamesForOneSlugIsAnError(t *testing.T) {
	m := fstest.MapFS{}
	for p, f := range sampleFS(t) {
		m[p] = f
	}
	m["taxonomy/role_families.yaml"] = &fstest.MapFile{Data: []byte(`
- {key: design, labels: {en: "Design", es: "Diseño", pt: "Design"}}
- {key: ux, labels: {en: "Design!", es: "Otro", pt: "Outro"}}
`)}
	set, err := settings.Load(m, validator(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = countrystats.TaxonomyOf(set)
	if err == nil || !strings.Contains(err.Error(), "design") || !strings.Contains(err.Error(), "ux") {
		t.Fatalf("err = %v, want one naming both keys", err)
	}
}

// The defaults used when the settings have no bands are the sample's.
func TestTaxonomyOf_DefaultBandsAreTheSamplesAndAbsentBlockUsesThem(t *testing.T) {
	set, err := settings.Load(os.DirFS(sampleDir), validator(t))
	if err != nil {
		t.Fatal(err)
	}
	tax, err := countrystats.TaxonomyOf(set)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tax.Bands, countrystats.DefaultBands()) {
		t.Errorf("sample bands %+v differ from the defaults %+v", tax.Bands, countrystats.DefaultBands())
	}
	if none, _ := countrystats.TaxonomyOf(nil); !reflect.DeepEqual(none.Bands, countrystats.DefaultBands()) {
		t.Error("no settings must give the default bands")
	}
}

// usd builds n senior design jobs paying yearly, in currency.
func usd(n int, seniority, currency string, yearly float64) []countrystats.Job {
	jobs := make([]countrystats.Job, 0, n)
	for range n {
		jobs = append(jobs, typed("design", seniority, currency, yearly))
	}
	return jobs
}

func TestAggregate_USDRangesNeedTheMinimumAtBothLevels(t *testing.T) {
	cases := []struct {
		name         string
		jobs         []countrystats.Job
		wantUSD      int
		wantBands    []string // sorted keys
		wantSalaried int      // 0: not asserted
	}{
		{
			"ten senior US$ jobs write the band and the total",
			usd(10, "senior", "USD", 120000),
			10,
			[]string{"senior"},
			0,
		},
		{"nine do not", usd(9, "senior", "USD", 120000), 9, nil, 0},
		{
			"EUR jobs count as salaried but not as US$",
			append(usd(9, "senior", "USD", 120000), usd(5, "senior", "EUR", 90000)...),
			9,
			nil,
			14,
		},
		{"ten EUR jobs write nothing", usd(10, "senior", "EUR", 90000), 0, nil, 0},
		{
			"a seniority in no band counts toward the type only",
			append(usd(9, "senior", "USD", 120000), usd(2, "intern", "USD", 24000)...), 11, nil, 0,
		},
		{
			"two bands qualify, a third with nine does not",
			slices.Concat(
				usd(10, "senior", "USD", 120000),
				usd(10, "mid", "USD", 60000),
				usd(9, "junior", "USD", 36000),
			),
			29,
			[]string{"mid", "senior"},
			0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := aggregateMX(t, c.jobs, 10).Roles["design"]
			if c.wantSalaried != 0 && d.SalariedJobs != c.wantSalaried {
				t.Errorf("salaried_jobs = %d, want %d", d.SalariedJobs, c.wantSalaried)
			}
			if d.USDSalariedJobs != c.wantUSD {
				t.Errorf("usd_salaried_jobs = %d, want %d", d.USDSalariedJobs, c.wantUSD)
			}
			var got []string
			for k := range d.USDSalaryBands {
				got = append(got, k)
			}
			slices.Sort(got)
			if !slices.Equal(got, c.wantBands) {
				t.Errorf("bands = %v, want %v", got, c.wantBands)
			}
			if (d.USDSalaryRange != nil) != (len(c.wantBands) > 0) {
				t.Errorf("usd_salary_range = %+v with bands %v", d.USDSalaryRange, c.wantBands)
			}
		})
	}
}

func TestAggregate_USDRangeValuesAndPeriods(t *testing.T) {
	jobs := slices.Concat(usd(10, "senior", "USD", 120000), usd(10, "mid", "USD", 60000))
	hourly := typed("design", "senior", "USD", 0)
	hourly.Features = jobFeatures(`{"role_family":{"value":"design"},"seniority":{"value":"senior"},` +
		`"salary":{"min":50,"max":50,"currency":"USD","period":"hour"}}`)
	jobs = append(jobs, hourly)
	d := aggregateMX(t, jobs, 10).Roles["design"]

	if d.USDSalariedJobs != 20 {
		t.Errorf("usd_salaried_jobs = %d, want 20: an hourly figure is dropped", d.USDSalariedJobs)
	}
	wantSenior := countrystats.BandRange{
		Jobs:        10,
		Percentiles: countrystats.Percentiles{P25: 10000, P50: 10000, P75: 10000},
	}
	if got := d.USDSalaryBands["senior"]; got != wantSenior {
		t.Errorf("senior = %+v", got)
	}
	if d.USDSalaryRange == nil || *d.USDSalaryRange != (countrystats.Percentiles{P25: 5000, P50: 5000, P75: 10000}) {
		t.Errorf("usd_salary_range = %+v, want 5000 / 5000 / 10000 over both bands", d.USDSalaryRange)
	}
}

// A job of unknown type is in no type even when the taxonomy happens to list a key of that name.
func TestAggregate_UnknownIsNeverAType(t *testing.T) {
	jobs := []countrystats.Job{typed("unknown", "mid", "", 0), typed("design", "mid", "", 0)}
	tax := countrystats.Taxonomy{Families: []countrystats.RoleFamily{{Key: "unknown"}, {Key: "design"}}}
	c := countrystats.Aggregate(
		[]countrystats.Place{{ISO2: "MX"}}, jobs, countrystats.Config{MinJobs: 1, MinSalariedJobs: 3}, tax, today,
	).Countries[0]
	if c.Roles["unknown"].EligibleJobs != 0 || c.ByRoleFamily["unknown"] != 0 || c.Roles["design"].EligibleJobs != 1 {
		t.Errorf("roles = %+v, by_role_family = %v", c.Roles, c.ByRoleFamily)
	}
}

// A job whose role-family key the taxonomy lacks still counts in the country's totals but is in no type: its key is in
// neither roles nor by_role_family, and the known keys keep their exact counts.
func TestAggregate_DroppedRoleFamilyKeyIsLeftOut(t *testing.T) {
	jobs := []countrystats.Job{
		typed("engineering", "mid", "", 0),
		typed("engineering", "senior", "", 0),
		typed("data", "mid", "", 0),
		typed("not_in_taxonomy", "mid", "", 0),
	}
	c := aggregateMX(t, jobs, 3)
	if _, ok := c.Roles["not_in_taxonomy"]; ok {
		t.Errorf("roles has the dropped key: %v", c.Roles)
	}
	if _, ok := c.ByRoleFamily["not_in_taxonomy"]; ok {
		t.Errorf("by_role_family has the dropped key: %v", c.ByRoleFamily)
	}
	if want := map[string]int{"engineering": 2, "data": 1}; !reflect.DeepEqual(c.ByRoleFamily, want) {
		t.Errorf("by_role_family = %v, want %v", c.ByRoleFamily, want)
	}
	if c.Roles["engineering"].EligibleJobs != 2 || c.Roles["data"].EligibleJobs != 1 || c.EligibleJobs != 4 {
		t.Errorf("roles = %+v, country eligible_jobs = %d, want 2, 1 and 4", c.Roles, c.EligibleJobs)
	}
}

// The website's fixture (the three page states WP02 screenshots) is a valid countries.v1 file by the producer's schema.
func TestSchema_TheWebsiteFixtureIsValid(t *testing.T) {
	raw, err := os.ReadFile("../../web/fixtures/countries.json")
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err = json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if err = validator(t).Validate(countrystats.SchemaName, v); err != nil {
		t.Fatal(err)
	}
}
