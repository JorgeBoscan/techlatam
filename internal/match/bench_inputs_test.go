package match_test

import "github.com/JorgeBoscan/techlatam/internal/match"

// benchProfile is a senior backend engineer in Chile, with the inputs the full scorer reads: languages, accepted
// employment types and discards (personalization).
func benchProfile() match.Profile {
	p := baseProfile()
	p.MinSalary = minUSD(5000, "month", "gross")
	p.Skills = []string{"Go", "PostgreSQL", "Docker", "AWS", "Kubernetes"}
	p.Languages = []match.Language{{Code: "en", Level: "C1"}}
	p.EmploymentTypes = []string{"employee"}
	p.DiscardCounts = map[string]int{"seniority": 4, "salary": 2, "company": 3}

	return p
}
