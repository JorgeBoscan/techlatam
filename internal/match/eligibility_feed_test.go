package match_test

import (
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/geotest"
	"github.com/JorgeBoscan/techlatam/internal/match"
)

// v0-33 (maintainer, 2026-12-09): a job whose eligibility is unknown is hidden when the profile has a country.
// Every other unknown still never excludes, an unknown work mode included, also for a Remote-only profile (Q10).
func TestRank_UnknownEligibilityFeedRule(t *testing.T) {
	c := loadSample(t)

	cases := []struct {
		name         string
		profile      func(*match.Profile)
		job          func(*match.Job)
		wantExcluded string
	}{
		{
			name:         "unknown eligibility with a country is excluded",
			job:          func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusUnknown} },
			wantExcluded: match.FilterEligibility,
		},
		{
			name:         "empty eligibility status with a country is excluded",
			job:          func(j *match.Job) { j.Eligibility = geo.Eligibility{} },
			wantExcluded: match.FilterEligibility,
		},
		{
			name:    "unknown eligibility without a country is kept",
			profile: func(p *match.Profile) { p.Country = "  " },
			job:     func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusUnknown} },
		},
		{
			name:    "CO-eligible job with an unknown work mode is kept for a Remote-only profile",
			profile: func(p *match.Profile) { p.Country = "CO" },
			job: func(j *match.Job) {
				j.Eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}}
				j.Features.WorkMode.Value = "unknown"
			},
		},
		{
			name:    "CO-eligible job with an empty work mode is kept for a Remote-only profile",
			profile: func(p *match.Profile) { p.Country = "CO" },
			job: func(j *match.Job) {
				j.Eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}}
				j.Features.WorkMode.Value = ""
			},
		},
		{
			name:    "unknown work mode for remote and hybrid is kept",
			profile: func(p *match.Profile) { p.WorkModes = []string{"remote", "hybrid"} },
			job:     func(j *match.Job) { j.Features.WorkMode.Value = "unknown" },
		},
		{
			name:    "unknown work mode with no wanted modes is kept",
			profile: func(p *match.Profile) { p.WorkModes = nil },
			job:     func(j *match.Job) { j.Features.WorkMode.Value = "unknown" },
		},
		{
			name:         "restricted is still excluded",
			job:          func(j *match.Job) { j.Eligibility = geo.Eligibility{Status: geo.StatusRestricted} },
			wantExcluded: match.FilterEligibility,
		},
		{
			name:    "eligible for the country is kept",
			profile: func(p *match.Profile) { p.Country = "CO" },
			job: func(j *match.Job) {
				j.Eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}}
			},
		},
		{
			name:    "other unknown fields never exclude",
			profile: func(p *match.Profile) { p.Country = "CO" },
			job: func(j *match.Job) {
				j.Eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}}
				j.Features.Seniority.Value = "unknown"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, j := baseProfile(), baseJob()
			if tc.profile != nil {
				tc.profile(&p)
			}

			if tc.job != nil {
				tc.job(&j)
			}

			if got := c.Rank(p, j).Excluded; got != tc.wantExcluded {
				t.Fatalf("Excluded = %q, want %q", got, tc.wantExcluded)
			}
		})
	}
}

// The four postings of the v0-33 report reach the scorer with unknown eligibility (the rules read none of their
// places), so a Colombia Remote-only profile no longer sees them; a job open to Colombia still shows.
func TestRank_TheFourReportedPostingsAreHiddenAndTheControlStays(t *testing.T) {
	g, err := geo.Load(os.DirFS(dataSample))
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}

	c := loadSample(t)
	p := baseProfile()
	p.Country = "CO"

	for _, tc := range geotest.FeedUnknowns() {
		t.Run(tc.Name, func(t *testing.T) {
			res := geo.Decide(g, geo.Current(), tc.Input, nil)
			if res.Status != geo.StatusUnknown {
				t.Fatalf(
					"eligibility for %v = %q, want unknown (the case this test is about)",
					tc.Input.Locations,
					res.Status,
				)
			}

			j := baseJob()
			j.Eligibility = res.Eligibility

			if got := c.Rank(p, j).Excluded; got != match.FilterEligibility {
				t.Errorf("Excluded = %q, want %q", got, match.FilterEligibility)
			}
		})
	}

	control := baseJob()
	control.Eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}}

	if got := c.Rank(p, control).Excluded; got != "" {
		t.Errorf("the job open to CO was excluded by %q", got)
	}
}
