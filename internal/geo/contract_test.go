package geo

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// answer returns an evaluator that says r, whatever the input, and counts its calls.
func answer(r Result, calls *int) Evaluator {
	return Evaluator{Version: "test", Evaluate: func(*Gazetteer, Input) Result {
		*calls++
		return r
	}}
}

func eligible(countries ...string) Result {
	return Result{Eligibility: Eligibility{Status: StatusEligible, Countries: countries}}
}

// fits fails the test unless r validates against eligibility.v1 and has no null list.
func fits(t *testing.T, name string, r Result) {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r.Eligibility)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("%s: null in %s", name, raw)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if err := v.Validate("eligibility.v1", payload); err != nil {
		t.Errorf("%s: %s does not fit eligibility.v1: %v", name, raw, err)
	}
	if r.Unresolved == nil {
		t.Errorf("%s: Unresolved is nil", name)
	}
}

func wantInvalid(t *testing.T, name string, res Result, mode string) {
	t.Helper()
	fits(t, name, res)
	if res.Status != StatusUnknown || !reflect.DeepEqual(res.Reasons, []string{ReasonInvalidResult}) ||
		len(res.Countries)+len(res.Regions) != 0 || res.WorkMode != mode {
		t.Errorf("%s: got %+v, want unknown with invalid_result and work mode %s", name, res.Eligibility, mode)
	}
}

func TestRedFlagsRestrictWithoutRules(t *testing.T) {
	res := Decide(nil, Unknown, Input{WorkMode: "remote"}, []string{"us_only", "us_only", "must-reside"})
	fits(t, "unknown evaluator", res)
	want := Eligibility{
		Countries: []string{}, Regions: []string{}, WorkMode: "remote", Status: StatusRestricted,
		Reasons: []string{"red_flag:must-reside", "red_flag:us_only"},
	}
	if !reflect.DeepEqual(res.Eligibility, want) {
		t.Errorf("got %+v, want %+v", res.Eligibility, want)
	}
	if got := Decide(nil, Evaluator{}, Input{}, []string{"x"}); got.Status != StatusRestricted {
		t.Errorf("zero evaluator: status %s", got.Status)
	}
}

func TestRulesCannotUndoARestriction(t *testing.T) {
	calls := 0
	everyone := answer(Result{Eligibility: Eligibility{
		Status: StatusEligible, Countries: []string{"US", "CL"}, Regions: []string{"LATAM"}, Reasons: []string{"place"},
	}, Unresolved: []string{"Atlantis"}}, &calls)
	panics := Evaluator{Version: "panics", Evaluate: func(*Gazetteer, Input) Result { panic("called") }}
	res := Decide(nil, everyone, Input{Locations: []string{"Chile"}, WorkMode: "hybrid"}, []string{"us_only"})
	fits(t, "everyone eligible", res)
	if res.Status != StatusRestricted || len(res.Countries)+len(res.Regions)+len(res.Unresolved) != 0 {
		t.Errorf("everyone eligible: got %+v", res)
	}
	if calls != 0 {
		t.Errorf("the evaluator was called %d times for a red-flagged job", calls)
	}
	// An evaluator that panics proves it is never called, even when the counter is not looked at.
	if got := Decide(nil, panics, Input{}, []string{"us_only"}); got.Status != StatusRestricted {
		t.Errorf("panics: got %+v", got)
	}
}

func TestARedFlagAlwaysRestricts(t *testing.T) {
	cases := map[string]struct {
		mode  string
		ids   []string
		want  string
		wantR []string
	}{
		"invalid id and mode": {"weird", []string{"Bad Id"}, "unknown", []string{}},
		"only the valid ids": {
			"onsite",
			[]string{"Bad Id", "", "ok", strings.Repeat("a", 65)},
			"onsite",
			[]string{"red_flag:ok"},
		},
		"empty work mode":        {"", []string{"ok"}, "unknown", []string{"red_flag:ok"}},
		"uppercase id is no id":  {"remote", []string{"UPPER"}, "remote", []string{}},
		"invalid mode, valid id": {"Remote", []string{"ok"}, "unknown", []string{"red_flag:ok"}},
	}
	for name, c := range cases {
		res := Decide(nil, Unknown, Input{WorkMode: c.mode}, c.ids)
		fits(t, name, res)
		if res.Status != StatusRestricted || res.WorkMode != c.want || !reflect.DeepEqual(res.Reasons, c.wantR) {
			t.Errorf("%s: got %+v", name, res.Eligibility)
		}
	}
}

func TestDecideCopiesTheWorkMode(t *testing.T) {
	calls := 0
	res := eligible("CL")
	res.WorkMode = "remote" // the evaluator's work mode is not used
	for _, mode := range []string{"remote", "hybrid", "onsite", "unknown"} {
		if got := Decide(
			nil,
			answer(res, &calls),
			Input{WorkMode: mode},
			nil,
		); got.WorkMode != mode ||
			got.Status != StatusEligible {
			t.Errorf("work mode %s: got %+v", mode, got.Eligibility)
		}
	}
	if got := Decide(nil, answer(res, &calls), Input{}, nil); got.WorkMode != "unknown" {
		t.Errorf("empty work mode became %q", got.WorkMode)
	}
	wantInvalid(t, "bad work mode", Decide(nil, answer(res, &calls), Input{WorkMode: "Remote"}, nil), "unknown")
}

func TestInvalidResultsBecomeUnknown(t *testing.T) {
	many := make([]string, maxCountries+1)
	for i := range many {
		many[i] = fmt.Sprintf("%c%c", 'A'+i/26, 'A'+i%26)
	}
	cases := map[string]Result{
		"restricted without a red flag": {Eligibility: Eligibility{Status: StatusRestricted}},
		"eligible without a country":    {Eligibility: Eligibility{Status: StatusEligible}},
		"eligible, regions only":        {Eligibility: Eligibility{Status: StatusEligible, Regions: []string{"LATAM"}}},
		"unknown with countries":        {Eligibility: Eligibility{Status: StatusUnknown, Countries: []string{"CL"}}},
		"unknown with regions":          {Eligibility: Eligibility{Status: StatusUnknown, Regions: []string{"LATAM"}}},
		"empty status":                  {},
		"status not in the schema":      {Eligibility: Eligibility{Status: "maybe"}},
		"lowercase country":             eligible("cl"),
		"three-letter country":          eligible("CHL"),
		"too many countries":            eligible(many...),
		"unknown reason": {
			Eligibility: Eligibility{Status: StatusUnknown, Reasons: []string{"because"}},
		},
		"red flag reason from rules": {
			Eligibility: Eligibility{Status: StatusUnknown, Reasons: []string{"red_flag:x"}},
		},
		"empty region name": {
			Eligibility: Eligibility{Status: StatusEligible, Countries: []string{"CL"}, Regions: []string{""}},
		},
		"invalid UTF-8 in a region": {Eligibility: Eligibility{
			Status: StatusEligible, Countries: []string{"CL"}, Regions: []string{"LAT\xffAM"},
		}},
		"invalid UTF-8 in a country": eligible("C\xff"),
		"invalid UTF-8 in a reason": {
			Eligibility: Eligibility{Status: StatusUnknown, Reasons: []string{"place\xff"}},
		},
		"invalid UTF-8 in a status": {Eligibility: Eligibility{Status: "unknown\xff"}},
		"invalid UTF-8 in an unresolved": {
			Eligibility: Eligibility{Status: StatusUnknown},
			Unresolved:  []string{"At\xfflantis"},
		},
		"long region name": {Eligibility: Eligibility{
			Status: StatusEligible, Countries: []string{"CL"}, Regions: []string{strings.Repeat("é", 101)},
		}},
	}
	for name, r := range cases {
		calls := 0
		wantInvalid(t, name, Decide(nil, answer(r, &calls), Input{WorkMode: "hybrid"}, nil), "hybrid")
		if calls != 1 {
			t.Errorf("%s: evaluator called %d times", name, calls)
		}
	}
}

func TestResultsAreSortedWithoutDuplicatesOrNulls(t *testing.T) {
	calls := 0
	r := Result{
		Eligibility: Eligibility{
			Status: StatusEligible, Countries: []string{"US", "CL", "US", "AR"}, Regions: []string{"b", "a", "b"},
			Reasons: []string{"region", "place", "region"},
		},
		Unresolved: []string{"zz", "Atlantis", "zz"},
	}
	got := Decide(nil, answer(r, &calls), Input{WorkMode: "remote"}, nil)
	fits(t, "unsorted", got)
	want := Result{
		Eligibility: Eligibility{
			Status: StatusEligible, Countries: []string{"AR", "CL", "US"}, Regions: []string{"a", "b"},
			Reasons: []string{"place", "region"}, WorkMode: "remote",
		},
		Unresolved: []string{"Atlantis", "zz"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if r.Countries[0] != "US" {
		t.Error("Decide changed the evaluator's slice")
	}
	fits(t, "nil lists", Decide(nil, answer(eligible("CL"), &calls), Input{}, nil))
}

func TestOnlyRedFlagsRestrict(t *testing.T) {
	calls := 0
	got := Decide(nil, answer(Result{Eligibility: Eligibility{Status: StatusRestricted}}, &calls), Input{}, nil)
	if got.Status == StatusRestricted {
		t.Error("an evaluator without a red flag restricted a job")
	}
}

func TestUnknownIsTheSafeDefault(t *testing.T) {
	for name, e := range map[string]Evaluator{"Unknown": Unknown, "zero": {}} {
		res := Decide(nil, e, Input{Locations: []string{"Chile"}, WorkMode: "remote"}, nil)
		fits(t, name, res)
		if res.Status != StatusUnknown || len(res.Countries) != 0 || res.WorkMode != "remote" || len(res.Reasons) != 0 {
			t.Errorf("%s: got %+v", name, res.Eligibility)
		}
	}
	if Unknown.Version == "" {
		t.Error("Unknown has no version")
	}
	if Current().Version == "" || Current().Evaluate == nil {
		t.Error("Current is not an evaluator")
	}
}

// TestLimitsMatchTheSchema pins the sizes Decide enforces: the most the schema allows is valid, one more is not.
func TestLimitsMatchTheSchema(t *testing.T) {
	countries := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%c%c", 'A'+i/26, 'A'+i%26)
		}
		return out
	}
	regions := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("region %d", i)
		}
		return out
	}
	build := func(c, r int) Result {
		return Result{Eligibility: Eligibility{Status: StatusEligible, Countries: countries(c), Regions: regions(r)}}
	}
	eligibleIn := func(region string) Result {
		return Result{
			Eligibility: Eligibility{Status: StatusEligible, Countries: []string{"CL"}, Regions: []string{region}},
		}
	}
	calls := 0
	for name, c := range map[string]struct {
		res  Result
		fits bool
	}{
		"300 countries":   {build(300, 0), true},
		"301 countries":   {build(301, 0), false},
		"1000 regions":    {build(1, 1000), true},
		"1001 regions":    {build(1, 1001), false},
		"100-letter name": {eligibleIn(strings.Repeat("é", 100)), true},
	} {
		got := Decide(nil, answer(c.res, &calls), Input{WorkMode: "remote"}, nil)
		fits(t, name, got)
		if (got.Status == StatusEligible) != c.fits {
			t.Errorf("%s: status %s, want valid=%v", name, got.Status, c.fits)
		}
	}
	// Reasons: only red flags can reach the limit (an evaluator has seven codes to choose from).
	ids := make([]string, maxReasons+5)
	for i := range ids {
		ids[i] = fmt.Sprintf("flag%d", i)
	}
	got := Decide(nil, Unknown, Input{WorkMode: "remote"}, ids)
	fits(t, "20105 red flags", got)
	if len(got.Reasons) != 20100 {
		t.Errorf("%d reasons, want the schema maximum of 20100", len(got.Reasons))
	}
}
