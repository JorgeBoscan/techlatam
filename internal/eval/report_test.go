package main

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

const (
	remoteWordRule = "- kind: work_mode\n  lang: en\n  pattern: \"(?i)\\\\bremote\\\\b\"\n  output: remote\n"
	usPhrase       = "(?i)must reside in the United States"
)

var latam = []string{"AR", "BR", "CL", "CO", "MX"}

// show prints a ratio that may be null.
func show(v *float64) string {
	if v == nil {
		return "null"
	}
	return strconv.FormatFloat(*v, 'g', -1, 64)
}

func accuracy(t *testing.T, f FieldStats) float64 {
	t.Helper()
	if f.Accuracy == nil {
		t.Fatal("accuracy is null")
	}
	return *f.Accuracy
}

// Deleting a rule must cost accuracy: the report measures the rules it is given. Salary and countries have no sample
// rule to delete (a salary comes from the source's own fields, countries from the evaluator); the test below
// measures them.
func TestReport_DeletingARuleLowersItsField(t *testing.T) {
	const midRule = "- kind: seniority\n  lang: es\n  pattern: \"(?i)semi[- ]?senior\"\n  output: mid\n"
	const spanishPhrase = "- phrase: \"(?i)debes residir en (los )?estados unidos\"\n  lang: es\n" +
		"  reason: Excluye a quienes no residen en Estados Unidos.\n"
	base := reportFor(t, sampleData, lookup(nil))
	for name, c := range map[string]struct {
		file, rule string
		field      func(Report) FieldStats
	}{
		"work mode": {"parsing/rules.yaml", remoteWordRule, func(r Report) FieldStats { return r.Features.WorkMode }},
		"seniority": {"parsing/rules.yaml", midRule, func(r Report) FieldStats { return r.Features.Seniority }},
		"red flags": {
			"parsing/red_flags.yaml", spanishPhrase, func(r Report) FieldStats { return r.Features.RedFlags },
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := copyData(t)
			edit(t, dir, c.file, c.rule, "")
			before, after := accuracy(t, c.field(base)), accuracy(t, c.field(reportFor(t, dir, lookup(nil))))
			if after >= before {
				t.Errorf("accuracy %v did not fall below %v after a rule was deleted", after, before)
			}
		})
	}
}

// Three jobs, and every field scores exactly one of them: one with every answer right, one with no answer at all
// (unknown, empty) though the label has a value, and one with a known answer that is wrong. A report that copies
// the label over the answer, or counts an unknown or an empty answer as right, gives more than a third. Salary is
// wrong when one of its five values differs (here the currency).
func TestReport_EveryFieldScoresTheAnswerNotTheLabel(t *testing.T) {
	salary := func(currency string) *salaryInput {
		return &salaryInput{Min: ptr(1000), Max: ptr(2000), Currency: currency, Interval: "per-month-salary"}
	}
	label := &salaryLabel{Min: ptr(1000), Max: ptr(2000), Currency: "USD", Period: "month"}
	right := job{
		Lang: "en", Title: "Senior Engineer", Text: "Fully remote.", Locations: []string{"right"},
		Salary: salary("USD"), Expect: expectation{
			WorkMode: "remote", Seniority: "senior", Salary: label, Countries: []string{"CL"},
		},
	}
	silent := job{
		Lang: "en", Title: "Engineer", Locations: []string{"silent"},
		Expect: expectation{
			WorkMode: "remote", Seniority: "senior", Salary: label, RedFlags: []string{"es"}, Countries: []string{"CO"},
		},
	}
	wrong := job{
		Lang: "en", Title: "Junior Engineer", Text: "Fully remote.", Locations: []string{"wrong"},
		Salary: salary("EUR"), Expect: expectation{
			WorkMode: "hybrid", Seniority: "senior", Salary: label, RedFlags: []string{"en"}, Countries: []string{"CO"},
		},
	}
	r := smallReport(t, []job{right, silent, wrong}, lookup(map[string][]string{"right": {"CL"}, "wrong": {"AR"}}))

	const third = 1.0 / 3
	for name, f := range map[string]*float64{
		"work mode": r.Features.WorkMode.Accuracy, "seniority": r.Features.Seniority.Accuracy,
		"salary": r.Features.Salary.Accuracy, "red flags": r.Features.RedFlags.Accuracy, "countries": r.CountryAccuracy,
	} {
		if f == nil || *f != third {
			t.Errorf("%s accuracy = %s, want 1/3", name, show(f))
		}
	}
	for name, f := range map[string]FieldStats{
		"work mode": r.Features.WorkMode, "seniority": r.Features.Seniority, "salary": r.Features.Salary,
	} {
		if f.UnknownShare == nil || *f.UnknownShare != third {
			t.Errorf("%s unknown share = %s, want 1/3", name, show(f.UnknownShare))
		}
	}
}

func ptr(v float64) *float64 { return &v }

// NFR-002's measure: one job right through the source's department, one with no answer though the label has a value,
// and one known answer that is wrong. A report that ignores the department, copies the label over the answer, or
// counts an unknown as right gives more or less than a third for both numbers.
func TestReport_RoleFamilyScoresTheAnswerNotTheLabel(t *testing.T) {
	mk := func(title, department, label string) job {
		return job{Lang: "en", Title: title, Department: department, Locations: []string{"x"},
			Expect: expectation{RoleFamily: label}}
	}
	r := smallReport(t, []job{
		mk("Office Wizard", "Sales", "sales"),
		mk("Office Wizard", "", "sales"),
		mk("Backend Engineer", "", "design"),
	}, lookup(nil))

	const third = 1.0 / 3
	if got := r.Features.RoleFamily; got.Accuracy == nil || *got.Accuracy != third ||
		got.UnknownShare == nil || *got.UnknownShare != third {
		t.Errorf(
			"role family accuracy %s unknown share %s, want 1/3 and 1/3",
			show(got.Accuracy),
			show(got.UnknownShare),
		)
	}
}

// A phrase that matches "our US customers" must show up as wrong red flags.
func TestReport_RedFlagLookAlikesAreMeasured(t *testing.T) {
	before := accuracy(t, reportFor(t, sampleData, lookup(nil)).Features.RedFlags)

	dir := copyData(t)
	edit(t, dir, "parsing/red_flags.yaml", usPhrase, usPhrase+"|our US customers")
	after := accuracy(t, reportFor(t, dir, lookup(nil)).Features.RedFlags)

	if after >= before {
		t.Errorf("red-flag accuracy %v did not fall below %v after a phrase was broadened", after, before)
	}
}

// A job with no evidence whose label says remote is wrong, not a free point.
func TestReport_UnknownIsNotCorrect(t *testing.T) {
	j := plain("Nowhere", nil, nil)
	j.Expect.WorkMode, j.Expect.Seniority = "remote", "senior"
	r := smallReport(t, []job{j}, lookup(nil))

	for name, f := range map[string]FieldStats{"work mode": r.Features.WorkMode, "seniority": r.Features.Seniority} {
		if got := accuracy(t, f); got != 0 {
			t.Errorf("%s accuracy = %v, want 0 for an unknown answer", name, got)
		}
		if f.UnknownShare == nil || *f.UnknownShare != 1 {
			t.Errorf("%s unknown share = %s, want 1", name, show(f.UnknownShare))
		}
	}
}

// Four jobs: two right, one wrong answer, and one that should have been answered. Precision is 2/3 and recall is
// 2/4; swapping them is wrong.
func TestReport_PrecisionAndRecallAreSeparate(t *testing.T) {
	jobs := []job{
		plain("A", nil, []string{"LATAM"}), plain("B", nil, nil),
		plain("C", nil, []string{"LATAM"}), plain("D", nil, []string{"LATAM"}),
		plain("E", nil, []string{"LATAM"}),
	}
	r := smallReport(t, jobs, lookup(map[string][]string{"A": latam, "B": latam, "D": latam}))

	region := regionNamed(t, r, "LATAM")
	if region.Precision == nil || *region.Precision != 2.0/3 {
		t.Errorf("precision = %s, want 2/3", show(region.Precision))
	}
	if region.Recall == nil || *region.Recall != 2.0/4 {
		t.Errorf("recall = %s, want 2/4", show(region.Recall))
	}
}

func regionNamed(t *testing.T, r Report, name string) RegionStats {
	t.Helper()
	for _, region := range r.Regions {
		if region.Name == name {
			return region
		}
	}
	t.Fatalf("region %q is not in the report", name)
	return RegionStats{}
}

// A Chile job answered as Brazil must cost country accuracy.
func TestReport_CountryMistakesShow(t *testing.T) {
	chile := []job{plain("Chile", []string{"CL"}, nil)}
	right := smallReport(t, chile, lookup(map[string][]string{"Chile": {"CL"}}))
	wrong := smallReport(t, chile, lookup(map[string][]string{"Chile": {"BR"}}))

	if right.CountryAccuracy == nil || *right.CountryAccuracy != 1 {
		t.Fatalf("control: right answer gave country accuracy %s, want 1", show(right.CountryAccuracy))
	}
	if wrong.CountryAccuracy == nil || *wrong.CountryAccuracy != 0 {
		t.Errorf("wrong answer gave country accuracy %s, want 0", show(wrong.CountryAccuracy))
	}
}

// The evaluator below lists countries for every job, restricted or not. Only geo.Decide stands between it and
// the report, and the check does not depend on what geo.Current is: every job labelled with a red flag must come
// out restricted, and no restricted job lists a country.
func TestReport_NoRestrictedJobListsACountry(t *testing.T) {
	everywhere := lookup(nil)
	everywhere.Evaluate = func(*geo.Gazetteer, geo.Input) geo.Result {
		return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: latam}}
	}
	r := reportFor(t, sampleData, everywhere)

	flagged := 0
	for _, j := range testJobs(t) {
		if len(j.Expect.RedFlags) > 0 {
			flagged++
		}
	}
	if flagged == 0 || r.Restricted.Jobs != flagged {
		t.Errorf("%d jobs are labelled with a red flag but %d came out restricted", flagged, r.Restricted.Jobs)
	}
	if r.Restricted.WithCountries != 0 {
		t.Errorf("%d restricted jobs list a country", r.Restricted.WithCountries)
	}
}

// FR-005: the sample phrases do not match the look-alikes of the test set ("our US customers", "you do not need to
// live in the US"), so no job is flagged wrongly.
func TestReport_SamplePhrasesMissTheLookAlikes(t *testing.T) {
	if got := accuracy(t, reportFor(t, sampleData, lookup(nil)).Features.RedFlags); got != 1 {
		t.Errorf("red-flag accuracy on the sample data = %v, want 1", got)
	}
}

// A region missing from the data counts for no job, so it has no predictions and no labelled jobs.
func TestReport_MissingRegionMatchesNothing(t *testing.T) {
	dir := copyData(t)
	edit(t, dir, "geo/regions.yaml", "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n", "")
	p, g := load(t, dir)
	jobs := []job{plain("A", nil, []string{"LATAM"}), plain("B", nil, nil)}
	r := buildReport(jobs, p, g, lookup(map[string][]string{"A": latam, "B": latam}), "test")

	region := regionNamed(t, r, "LATAM")
	if region.InData || region.Predicted != 0 || region.Labelled != 0 || region.Precision != nil ||
		region.Recall != nil {
		t.Errorf("a region missing from the data matched jobs: %+v", region)
	}
}

// With nothing to divide by the answer is null, never 0 and never NaN.
func TestReport_NoPredictionsIsNull(t *testing.T) {
	r := smallReport(t, []job{plain("A", nil, []string{"LATAM"})}, lookup(nil))
	region := regionNamed(t, r, "LATAM")
	if region.Precision != nil {
		t.Errorf("precision with no predictions = %v, want null", *region.Precision)
	}
	if region.Recall == nil || *region.Recall != 0 {
		t.Errorf("recall = %s, want 0: one job was labelled and not found", show(region.Recall))
	}

	empty := smallReport(t, nil, lookup(nil))
	for name, f := range map[string]*float64{
		"work mode accuracy": empty.Features.WorkMode.Accuracy, "unknown share": empty.Features.WorkMode.UnknownShare,
		"country accuracy": empty.CountryAccuracy,
	} {
		if f != nil {
			t.Errorf("%s with no jobs = %v, want null", name, *f)
		}
	}
	for _, r := range []Report{r, empty} {
		for _, f := range asMap(t, r) {
			if v, ok := f.(float64); ok && math.IsNaN(v) {
				t.Error("the report holds NaN")
			}
		}
	}
}

// Red flags have no unknown share: an empty list is an answer.
func TestReport_RedFlagsHaveNoUnknownShare(t *testing.T) {
	r := reportFor(t, sampleData, lookup(nil))
	if r.Features.RedFlags.UnknownShare != nil {
		t.Errorf("red-flag unknown share = %v, want null", *r.Features.RedFlags.UnknownShare)
	}
}

// Every feature and every region appears, also a region nobody was sent to and one missing from the data.
func TestReport_EveryFieldAndRegionAppears(t *testing.T) {
	m := asMap(t, reportFor(t, sampleData, lookup(nil)))
	features, _ := m["features"].(map[string]any)
	featureNames := []string{
		"work_mode", "seniority", "salary", "red_flags",
		"skills", "skills_nice_to_have", "skill_years", "languages", "hiring_model", "employment_type", "role_family",
	}
	for _, name := range featureNames {
		f, _ := features[name].(map[string]any)
		if _, ok := f["accuracy"]; !ok {
			t.Errorf("feature %q has no accuracy", name)
		}
		if _, ok := f["unknown_share"]; !ok {
			t.Errorf("feature %q has no unknown_share", name)
		}
	}
	if len(features) != len(featureNames) {
		t.Errorf("%d features in the report, want %d", len(features), len(featureNames))
	}
	reqs, _ := m["requirements"].(map[string]any)
	for _, name := range []string{"tz_window", "authorization_required"} {
		f, _ := reqs[name].(map[string]any)
		if acc, _ := f["accuracy"].(float64); acc != 1 {
			t.Errorf("requirement %q: accuracy %v, want 1 on the invented jobs", name, f["accuracy"])
		}
	}
	regions := reportFor(t, sampleData, lookup(nil)).Regions
	names := make([]string, 0, len(regions))
	for _, r := range regions {
		names = append(names, r.Name)
		if r.Predicted != 0 {
			t.Fatalf("control: region %q has predictions although the evaluator answers nothing", r.Name)
		}
	}
	if want := []string{"Centroamérica", "LATAM", "Sudamérica", "caribbean", "worldwide"}; !slices.Equal(names, want) {
		t.Errorf("regions = %v, want %v", names, want)
	}
}

// A label is what a careful reader says, not what the parser answers. These three texts say plainly that the work is
// remote ("work from wherever you like", "remote anywhere in the world", "remote team"), in words the sample rules
// do not know. The parser says unknown, and the miss shows in the accuracy.
func TestTestSet_LabelsAreWhatAReaderSays(t *testing.T) {
	jobs := map[string]job{}
	for _, j := range testJobs(t) {
		jobs[j.Title] = j
	}
	for _, title := range []string{"Data Engineer", "Security Engineer", "Ingeniero de Software"} {
		j, ok := jobs[title]
		if !ok {
			t.Fatalf("job %q is not in the test set", title)
		}
		if j.Expect.WorkMode != "remote" {
			t.Errorf("job %q is labelled %q, a careful reader says remote", title, j.Expect.WorkMode)
		}
	}
}

// A label "region except countries" follows the region's members in the data under test, so the same label
// matches a data set whose LATAM lists other countries.
func TestReport_RegionExceptFollowsTheData(t *testing.T) {
	dir := copyData(t)
	edit(t, dir, "geo/regions.yaml", "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n",
		"- name: LATAM\n  countries: [MX, CO, AR, BR]\n")
	p, g := load(t, dir)
	j := plain("A", nil, []string{"LATAM"})
	j.Expect.Except = []string{"BR"}
	r := buildReport([]job{j}, p, g, lookup(map[string][]string{"A": {"AR", "CO", "MX"}}), "test")
	if r.CountryAccuracy == nil || *r.CountryAccuracy != 1 {
		t.Errorf("country accuracy %s, want 1: LATAM except BR is MX, CO, AR in this data", show(r.CountryAccuracy))
	}
}
