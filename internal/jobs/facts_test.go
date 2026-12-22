package jobs

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func TestFactsOf_MapsEveryKnownFeature(t *testing.T) {
	f := parse.Features{
		Skills: parse.Skills{
			Required:   []parse.Field{{Value: "Go", Origin: "rule:a"}, {Value: "PostgreSQL", Origin: "rule:a"}},
			NiceToHave: []parse.Field{{Value: "Terraform", Origin: "rule:b"}},
		},
		Languages: []parse.Language{
			{Lang: "en", Level: "C1", Required: true, Origin: "rule:c"},
			{Lang: "es", Required: false, Origin: "rule:c"},
		},
		HiringModel:    parse.HiringModel{Engagement: "contractor", EOR: true, PayCurrency: "USD", Origin: "rule:d"},
		EmploymentType: parse.Field{Value: "full_time", Origin: "api"},
		RoleFamily:     parse.Field{Value: "design", Origin: "api"},
	}
	posted := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	got := FactsOf(f, &posted)

	want := Facts{
		PostedAt:         &posted,
		SkillsRequired:   []string{"Go", "PostgreSQL"},
		SkillsNiceToHave: []string{"Terraform"},
		Languages:        []Language{{Lang: "en", Level: "C1", Required: true}, {Lang: "es"}},
		HiringModel:      HiringModel{Engagement: "contractor", EOR: true, PayCurrency: "USD"},
		EmploymentType:   "full_time",
		RoleFamily:       "design",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FactsOf =\n%+v\nwant\n%+v", got, want)
	}
}

// A job with nothing parsed gives empty lists and unknowns, never nil lists or empty strings.
func TestFactsOf_NothingKnownGivesUnknownsAndEmptyLists(t *testing.T) {
	got := FactsOf(parse.Features{}, nil)

	want := Facts{
		SkillsRequired: []string{}, SkillsNiceToHave: []string{}, Languages: []Language{},
		HiringModel: HiringModel{Engagement: "unknown", PayCurrency: "unknown"}, EmploymentType: "unknown",
		RoleFamily: "unknown",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FactsOf = %+v, want %+v", got, want)
	}
}

func TestFactsOf_BoundsTheLists(t *testing.T) {
	var f parse.Features

	for range MaxFactItems + 5 {
		f.Skills.Required = append(f.Skills.Required, parse.Field{Value: strings.Repeat("x", MaxFactRunes+5)})
		f.Languages = append(f.Languages, parse.Language{Lang: "en", Required: true})
	}

	got := FactsOf(f, nil)
	if len(got.SkillsRequired) != MaxFactItems || len(got.Languages) != MaxFactItems ||
		len([]rune(got.SkillsRequired[0])) != MaxFactRunes {
		t.Errorf("skills %d x %d runes, languages %d; want %d items of %d runes",
			len(got.SkillsRequired), len([]rune(got.SkillsRequired[0])), len(got.Languages), MaxFactItems, MaxFactRunes)
	}
}

// posted_at comes from jobs.posted_at, and stays absent when the source gave none.
func TestGet_CarriesPostedAt(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	posted := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	with := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go", postedAt: posted})
	without := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go"})

	item, err := e.svc.Get(context.Background(), e.user, with, "en")
	if err != nil || item.PostedAt == nil || !item.PostedAt.Equal(posted) {
		t.Errorf("Get posted_at = %v (%v), want %v", item.PostedAt, err, posted)
	}

	if item, err = e.svc.Get(context.Background(), e.user, without, "en"); err != nil || item.PostedAt != nil {
		t.Errorf("Get posted_at without one = %v (%v), want nil", item.PostedAt, err)
	}
}
