package jobs

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// MatchProfile gives the scorer the languages with their levels, the accepted employment types and the skills.
func TestMatchProfile_CarriesTheNewInputs(t *testing.T) {
	country := "CL"
	p := MatchProfile(profile.Document{
		CV: profile.CV{
			Skills:    []profile.Skill{{Name: "Go"}, {Name: "SQL"}},
			Languages: []profile.Language{{Code: "en", Level: "C1"}, {Code: "es", Level: "native"}},
		},
		Prefs: profile.Prefs{
			EmploymentTypes: []string{"employee"}, Location: &profile.Location{Country: &country},
		},
	})

	if len(p.Skills) != 2 || p.Skills[1] != "SQL" || p.Country != "CL" {
		t.Errorf("skills/country = %v %q", p.Skills, p.Country)
	}

	if len(p.Languages) != 2 || p.Languages[0] != (match.Language{Code: "en", Level: "C1"}) ||
		p.Languages[1].Level != "native" {
		t.Errorf("languages = %+v", p.Languages)
	}

	if len(p.EmploymentTypes) != 1 || p.EmploymentTypes[0] != "employee" {
		t.Errorf("employment types = %v", p.EmploymentTypes)
	}
}

func (e *env) discard(reason string, n int) {
	e.t.Helper()

	for range n {
		id := e.seed(jobSpec{title: "Senior Backend Engineer"})
		e.exec("INSERT INTO user_jobs (user_id, job_id, status, discard_reason) VALUES ($1, $2, 'discarded', $3)",
			e.user, id, reason)
	}
}

// T006: the query counts this user's discards per reason, and only discards that carry a reason.
func TestCountDiscardsByReason(t *testing.T) {
	e := newEnv(t)
	e.discard("seniority", 3)
	e.discard("company", 1)

	// A saved job with a reason, a discard with no reason and another user's discards count for nothing.
	saved := e.seed(jobSpec{title: "x"})
	e.exec("INSERT INTO user_jobs (user_id, job_id, status, discard_reason) VALUES ($1, $2, 'saved', 'salary')",
		e.user, saved)
	bare := e.seed(jobSpec{title: "y"})
	e.exec("INSERT INTO user_jobs (user_id, job_id, status) VALUES ($1, $2, 'discarded')", e.user, bare)

	other := uuid.New()
	e.exec("INSERT INTO users (id, email) VALUES ($1, 'other@example.test')", other)
	theirs := e.seed(jobSpec{title: "z"})
	e.exec("INSERT INTO user_jobs (user_id, job_id, status, discard_reason) VALUES ($1, $2, 'discarded', 'seniority')",
		other, theirs)

	rows, err := store.New(e.pool).CountDiscardsByReason(context.Background(), pgtype.UUID{Bytes: e.user, Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int32{}
	for _, r := range rows {
		got[r.Reason] = r.Discards
	}

	if len(got) != 2 || got["seniority"] != 3 || got["company"] != 1 {
		t.Errorf("counts = %v, want seniority 3 and company 1 only", got)
	}
}

// FR-009 end to end: ten seniority discards lower the seniority maximum for this user, and the maxima still add
// up to 100.
func TestGet_PersonalizationFromDiscards(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	target := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go"})

	before := e.get(target)

	e.discard("seniority", 10)
	e.discard("company", 5)

	after := e.get(target)

	maxOf := func(a match.Analysis, key string) int {
		for _, c := range a.Components {
			if c.Key == key {
				return c.Max
			}
		}

		return -1
	}

	if maxOf(after.Analysis, "seniority") >= maxOf(before.Analysis, "seniority") {
		t.Errorf("seniority max %d after discards, %d before; want it lower",
			maxOf(after.Analysis, "seniority"), maxOf(before.Analysis, "seniority"))
	}

	sum, points := 0, 0

	for _, c := range after.Analysis.Components {
		sum += c.Max
		points += c.Points
	}

	if sum != 100 || points != after.Analysis.Score {
		t.Errorf("maxima add up to %d (want 100), points to %d (score %d)", sum, points, after.Analysis.Score)
	}
}

func (e *env) get(id uuid.UUID) Item {
	e.t.Helper()

	it, err := e.svc.Get(context.Background(), e.user, id, "en")
	if err != nil {
		e.t.Fatalf("Get: %v", err)
	}

	return it
}

// FR-004 and FR-005 through the service: a required language the profile lacks and an employment type it
// excluded filter the job out of the list.
func TestList_LanguageAndEmploymentFilters(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(`{"schema":"profile.v1","role_families":["engineering"],` +
		`"target_titles":["Backend Engineer"],"seniority":"senior","skills":[{"name":"Go"}],` +
		`"languages":[{"code":"en","level":"C1"}],"employment_types":["employee"],` +
		`"location":{"country":"CL"},"work_modes":["remote"]}`)

	ok := e.seed(jobSpec{title: "Senior Backend Engineer", features: func(f *parse.Features) {
		f.Languages = []parse.Language{{Lang: "en", Level: "B2", Required: true}}
		f.HiringModel = parse.HiringModel{Engagement: "employee"}
	}})
	french := e.seed(jobSpec{title: "Senior Backend Engineer", features: func(f *parse.Features) {
		f.Languages = []parse.Language{{Lang: "fr", Required: true}}
	}})
	contractor := e.seed(jobSpec{title: "Senior Backend Engineer", features: func(f *parse.Features) {
		f.HiringModel = parse.HiringModel{Engagement: "contractor"}
	}})

	got := ids(e.list(Query{}))
	if len(got) != 1 || got[0] != ok {
		t.Errorf("listed %v, want only %v", got, ok)
	}

	if a := e.get(french).Analysis; a.Excluded != match.FilterLanguage {
		t.Errorf("French job excluded %q, want language", a.Excluded)
	}

	if a := e.get(contractor).Analysis; a.Excluded != match.FilterEmploymentType {
		t.Errorf("contractor job excluded %q, want employment_type", a.Excluded)
	}
}
