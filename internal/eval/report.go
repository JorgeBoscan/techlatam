package main

import (
	"maps"
	"slices"

	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const reportNote = "Every job in this test set is invented. These numbers show regressions between rule versions, " +
	"not real-world accuracy."

// Report is the JSON that make eval writes. It holds counts and ratios only: no job text, no title and no rule
// content. A ratio with nothing to divide by is null, never NaN or 0.
type Report struct {
	Note         string         `json:"note"`
	JobsInvented bool           `json:"jobs_are_invented"`
	Evaluator    EvaluatorInfo  `json:"evaluator"`
	Jobs         int            `json:"jobs"`
	Languages    map[string]int `json:"languages"`
	Features     Features       `json:"features"`
	Requirements Requirements   `json:"requirements"`
	// Country accuracy is the share of jobs whose country set equals the label's, after regions are expanded.
	CountryAccuracy *float64      `json:"country_accuracy"`
	Restricted      Restricted    `json:"restricted"`
	Regions         []RegionStats `json:"regions"`
	Speed           *Speed        `json:"speed,omitempty"`
	// Ranking is P@10 and NDCG@10 per persona against the frozen labels. Gated against main by internal/eval/gate.
	Ranking map[string]PersonaRanking `json:"ranking,omitempty"`
	// AIRanking is the F12 AI re-ranking scored the same way, from a committed recording; null, with the reason in
	// AIRankingAbsent, when there is none to use. Gated by internal/eval/gate like the rules ranking.
	AIRanking       *AIRanking `json:"ai_ranking"`
	AIRankingAbsent string     `json:"ai_ranking_absent,omitempty"`
}

// EvaluatorInfo says which eligibility rules answered.
type EvaluatorInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Features is accuracy for each feature. Origin is not scored. Skills are right when the required set equals the
// label's, NiceToHave likewise for the nice-to-have set; Languages when every language, level and required flag
// matches; SkillYears (only jobs whose label or answer has years) when every skill and its number match;
// HiringModel when engagement, employer of record and pay currency all match. The unknown share is the
// share of jobs where the answer states nothing (no skill, no language, nothing known about hiring).
type Features struct {
	WorkMode       FieldStats `json:"work_mode"`
	Seniority      FieldStats `json:"seniority"`
	Salary         FieldStats `json:"salary"`
	RedFlags       FieldStats `json:"red_flags"`
	Skills         FieldStats `json:"skills"`
	NiceToHave     FieldStats `json:"skills_nice_to_have"`
	SkillYears     FieldStats `json:"skill_years"`
	Languages      FieldStats `json:"languages"`
	HiringModel    FieldStats `json:"hiring_model"`
	EmploymentType FieldStats `json:"employment_type"`
	RoleFamily     FieldStats `json:"role_family"`
}

// Requirements is accuracy for what the eligibility records beyond the countries.
type Requirements struct {
	TZWindow      FieldStats `json:"tz_window"`
	Authorization FieldStats `json:"authorization_required"`
}

// FieldStats is the share of right answers and the share of unknown answers. Red flags have no unknown share: an
// empty list is an answer.
type FieldStats struct {
	Accuracy     *float64 `json:"accuracy"`
	UnknownShare *float64 `json:"unknown_share"`
}

// Restricted is the SC-002 check: how many jobs came out restricted, and how many of those list a country.
type Restricted struct {
	Jobs          int `json:"jobs"`
	WithCountries int `json:"with_countries"`
}

// RegionStats is precision and recall for one region. A job counts for a region when its country set holds every
// country of the region; a region missing from the data, or with no countries, counts for no job.
type RegionStats struct {
	Name      string   `json:"name"`
	InData    bool     `json:"in_data"`
	Predicted int      `json:"predicted"`
	Labelled  int      `json:"labelled"`
	Correct   int      `json:"correct"`
	Precision *float64 `json:"precision"`
	Recall    *float64 `json:"recall"`
}

// scorer collects one tally per field and per region.
type scorer struct {
	workMode, seniority, salary, redFlags, countries              tally
	skills, niceToHave, langFacts, hiring, employment, roleFamily tally
	skillYears                                                    tally
	tz, authorization                                             tally
	restricted                                                    Restricted
	languages                                                     map[string]int
	regionCountries                                               map[string][]string // regions in the data, by name
	regions                                                       map[string]*RegionStats
}

// outcome is what the real rules say about one job.
type outcome struct {
	features parse.Features
	result   geo.Result
}

// tally counts right and unknown answers for one field.
type tally struct{ total, correct, unknown int }

func (t *tally) add(correct, unknown bool) {
	t.total++
	if correct {
		t.correct++
	}
	if unknown {
		t.unknown++
	}
}

func (t tally) stats() FieldStats {
	return FieldStats{Accuracy: ratio(t.correct, t.total), UnknownShare: ratio(t.unknown, t.total)}
}

// ratio is part/whole, or nil when there is no whole.
func ratio(part, whole int) *float64 {
	if whole == 0 {
		return nil
	}
	v := float64(part) / float64(whole)
	return &v
}

// evaluateJob is the one place a job is read: parse it, then decide through geo.Decide, as ingestion does.
func evaluateJob(p *parse.Parser, g *geo.Gazetteer, ev geo.Evaluator, j job) outcome {
	feats, res := rankset.Evaluate(p, g, ev, j.parseInput(), j.CountryCodes)
	return outcome{features: feats, result: res}
}

func newScorer(g *geo.Gazetteer, jobs []job) *scorer {
	s := &scorer{
		languages: map[string]int{}, regionCountries: map[string][]string{}, regions: map[string]*RegionStats{},
	}
	for _, r := range g.Regions() {
		s.regionCountries[r.Name] = r.Countries
		s.regions[r.Name] = &RegionStats{Name: r.Name, InData: true}
	}
	for _, j := range jobs {
		for _, name := range j.Expect.Regions {
			if _, ok := s.regions[name]; !ok {
				s.regions[name] = &RegionStats{Name: name}
			}
		}
	}
	return s
}

// buildReport scores every job against its label. Everything in it is deterministic.
func buildReport(jobs []job, p *parse.Parser, g *geo.Gazetteer, ev geo.Evaluator, evaluatorName string) Report {
	s := newScorer(g, jobs)
	for _, j := range jobs {
		s.score(j, evaluateJob(p, g, ev, j))
	}
	return Report{
		Note: reportNote, JobsInvented: true, Evaluator: EvaluatorInfo{Name: evaluatorName, Version: ev.Version},
		Jobs: len(jobs), Languages: s.languages,
		Features: Features{
			WorkMode: s.workMode.stats(), Seniority: s.seniority.stats(), Salary: s.salary.stats(),
			RedFlags: FieldStats{Accuracy: ratio(s.redFlags.correct, s.redFlags.total)},
			Skills:   s.skills.stats(), NiceToHave: s.niceToHave.stats(), SkillYears: s.skillYears.stats(),
			Languages:   s.langFacts.stats(),
			HiringModel: s.hiring.stats(), EmploymentType: s.employment.stats(), RoleFamily: s.roleFamily.stats(),
		},
		Requirements:    Requirements{TZWindow: s.tz.stats(), Authorization: s.authorization.stats()},
		CountryAccuracy: ratio(s.countries.correct, s.countries.total),
		Restricted:      s.restricted, Regions: s.regionStats(),
	}
}

func (s *scorer) score(j job, o outcome) {
	f, e := o.features, j.Expect
	s.languages[j.Lang]++
	s.workMode.add(f.WorkMode.Value == e.WorkMode, f.WorkMode.Value == unknownValue)
	s.seniority.add(f.Seniority.Value == e.Seniority, f.Seniority.Value == unknownValue)
	s.salary.add(sameSalary(f.Salary, e.salary()), f.Salary.Min == nil && f.Salary.Max == nil)
	s.redFlags.add(slices.Equal(flagLanguages(f), sorted(e.RedFlags)), false)
	if o.result.Status == geo.StatusRestricted {
		s.restricted.Jobs++
		if len(o.result.Countries)+len(o.result.Regions) > 0 {
			s.restricted.WithCountries++
		}
	}
	s.scoreCountries(e, o.result)
	s.scoreFacts(o, e)
}

// scoreCountries compares the label's country set with the answer's, and counts both for each region.
func (s *scorer) scoreCountries(e expectation, res geo.Result) {
	want := s.expand(e.Countries, e.Regions)
	for _, c := range e.Except {
		delete(want, c)
	}
	got := s.expand(res.Countries, res.Regions)
	s.countries.add(maps.Equal(want, got), false)
	for name, r := range s.regions {
		inWant, inGot := covers(s.regionCountries[name], want), covers(s.regionCountries[name], got)
		if inGot {
			r.Predicted++
		}
		if inWant {
			r.Labelled++
		}
		if inGot && inWant {
			r.Correct++
		}
	}
}

// expand turns countries and regions into one country set. A region missing from the data adds nothing.
func (s *scorer) expand(countries, regions []string) map[string]bool {
	set := map[string]bool{}
	for _, c := range countries {
		set[c] = true
	}
	for _, name := range regions {
		for _, c := range s.regionCountries[name] {
			set[c] = true
		}
	}
	return set
}

// covers says whether the set holds every country of a region. A region with no countries covers nothing.
func covers(region []string, set map[string]bool) bool {
	if len(region) == 0 {
		return false
	}
	for _, c := range region {
		if !set[c] {
			return false
		}
	}
	return true
}

// regionStats gives every region, sorted by name, with its precision and recall.
func (s *scorer) regionStats() []RegionStats {
	out := make([]RegionStats, 0, len(s.regions))
	for _, name := range slices.Sorted(maps.Keys(s.regions)) {
		r := *s.regions[name]
		r.Precision, r.Recall = ratio(r.Correct, r.Predicted), ratio(r.Correct, r.Labelled)
		out = append(out, r)
	}
	return out
}

// sameSalary is true only when min, max, currency, period and basis all match.
func sameSalary(got, want parse.Salary) bool {
	return sameAmount(got.Min, want.Min) && sameAmount(got.Max, want.Max) &&
		got.Currency == want.Currency && got.Period == want.Period && got.Basis == want.Basis
}

func sameAmount(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// flagLanguages lists the language of each red flag found, sorted. The label lists languages the same way.
func flagLanguages(f parse.Features) []string {
	langs := make([]string, 0, len(f.RedFlags))
	for _, flag := range f.RedFlags {
		langs = append(langs, flag.Lang)
	}
	return sorted(langs)
}

func sorted(items []string) []string {
	out := slices.Clone(items)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return out
}
