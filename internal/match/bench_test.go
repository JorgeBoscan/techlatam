package match_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// benchJobs is the Today list of NFR-001: 500 jobs with every parsed fact the scorer can read.
func benchJobs(n int) []match.Job {
	skills := []string{"Go", "PostgreSQL", "Docker", "AWS", "gRPC", "Kubernetes", "Kafka", "Terraform"}
	jobs := make([]match.Job, n)

	for i := range jobs {
		req := make([]parse.Field, 0, 6)
		for k := range 6 {
			req = append(req, parse.Field{Value: skills[(i+k)%len(skills)]})
		}

		jobs[i] = match.Job{
			ID:      uuid.New(),
			Title:   fmt.Sprintf("Senior Backend Engineer %d", i),
			Summary: "We use Go and Postgres on AWS with Docker and Kubernetes.",
			Features: parse.Features{
				WorkMode:  parse.Field{Value: "remote"},
				Seniority: parse.Field{Value: "senior"},
				Salary:    usd(6000, 8000, "month", "gross"),
				Skills:    parse.Skills{Required: req, NiceToHave: []parse.Field{{Value: "Terraform"}}},
				Languages: []parse.Language{{Lang: "en", Level: "B2", Required: true}},
				HiringModel: parse.HiringModel{
					Engagement: "employee", PayCurrency: "USD",
				},
			},
			Eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL", "AR"}},
		}
	}

	return jobs
}

// BenchmarkRank500 ranks 500 jobs for one profile (NFR-001).
func BenchmarkRank500(b *testing.B) {
	c := loadSample(b)
	p := benchProfile()
	jobs := benchJobs(500)

	b.ResetTimer()

	for range b.N {
		for _, j := range jobs {
			_ = c.Rank(p, j)
		}
	}
}
