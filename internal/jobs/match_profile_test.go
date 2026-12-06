package jobs

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/profile"
)

// The years a profile states per skill reach the scorer; a skill without years is left out.
func TestMatchProfile_CarriesSkillYears(t *testing.T) {
	five := 5

	var d profile.Document

	d.Skills = []profile.Skill{{Name: "Go", Years: &five}, {Name: "Docker"}}

	p := MatchProfile(d)
	if len(p.SkillYears) != 1 || p.SkillYears["Go"] != 5 {
		t.Errorf("SkillYears = %v, want only Go: 5", p.SkillYears)
	}
}
