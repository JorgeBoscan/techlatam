package match_test

import (
	"bytes"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// ARCHITECTURE §10: a required skill the profile holds with fewer years than the job states loses credit,
// params.skills.years_step_share per year short. Unknown years on either side, or the key absent, lose nothing.

// yearsCase is a job that requires only Go, five years of it, and a profile that holds Go.
func yearsCase(profileYears *int, jobYears int) (match.Profile, match.Job) {
	p, j := fullProfile(), fullJob()
	p.Skills = []string{"Go"}

	if profileYears != nil {
		p.SkillYears = map[string]int{"Go": *profileYears}
	}

	j.Features.Skills = parse.Skills{Required: []parse.Field{{Value: "Go", Years: jobYears}}}

	return p, j
}

func intp(n int) *int { return &n }

func TestYears_PenaltyAndMatchedCount(t *testing.T) {
	c := loadSample(t)

	for name, tc := range map[string]struct {
		have   *int
		job    int
		points int
	}{
		"one year held of five: 1 - 0.15*4 = 0.4 of 30": {intp(1), 5, 12},
		"enough years":             {intp(5), 5, 30},
		"more than enough":         {intp(9), 5, 30},
		"far short floors at zero": {intp(0), 40, 0},
		"profile years unknown":    {nil, 5, 30},
		"job years unknown":        {intp(1), 0, 30},
	} {
		t.Run(name, func(t *testing.T) {
			p, j := yearsCase(tc.have, tc.job)
			a := c.Rank(p, j)

			if got := component(t, a, "skills").Points; got != tc.points {
				t.Errorf("skills points = %d, want %d", got, tc.points)
			}

			// A penalised skill is still held: the summary counts it as matched.
			if a.Skills == nil || a.Skills.Matched != 1 || a.Skills.Total != 1 || len(a.Skills.Missing) != 0 {
				t.Errorf("Skills = %+v, want 1 of 1 matched", a.Skills)
			}
		})
	}
}

func TestYears_KeyAbsentIsToday(t *testing.T) {
	c := loadFrom(t, sampleFS(t, func(name string, body []byte) []byte {
		if name == "scoring/weights.yaml" {
			body = bytes.Replace(body, []byte(", years_step_share: 0.15"), nil, 1)
		}

		return body
	}))

	p, j := yearsCase(intp(1), 5)
	if got := component(t, c.Rank(p, j), "skills").Points; got != 30 {
		t.Errorf("skills points = %d, want 30: with the key absent years are not compared", got)
	}
}

func TestYears_BreakdownSumsToScore(t *testing.T) {
	c := loadSample(t)
	p, j := yearsCase(intp(2), 5)
	a := c.Rank(p, j)
	sum := 0

	for _, comp := range a.Components {
		sum += comp.Points
	}

	if sum != a.Score {
		t.Errorf("components add up to %d, score is %d", sum, a.Score)
	}
}
