package countrystats_test

import (
	"fmt"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/countrystats"
)

func BenchmarkAggregate(b *testing.B) {
	fams := []string{"engineering", "data", "design", "devops_sre", "sales", "unknown"}
	tax, err := countrystats.TaxonomyOf(sampleSet(b))
	if err != nil {
		b.Fatal(err)
	}
	codes := []string{"MX", "BR", "CO", "AR", "CL", "PE", "UY", "EC", "CR", "PA"}
	places := make([]countrystats.Place, 0, len(codes))
	for _, c := range codes {
		places = append(places, countrystats.Place{ISO2: c})
	}
	jobs := make([]countrystats.Job, 0, 20000)
	for i := range 20000 {
		var j countrystats.Job
		j.Company = fmt.Sprintf("Co%d", i%300)
		j.Eligibility.Countries = []string{codes[i%10], codes[(i+3)%10]}
		j.Eligibility.WorkMode = "remote"
		j.Features = jobFeatures(fmt.Sprintf(
			`{"role_family":{"value":%q},"seniority":{"value":"senior"},`+
				`"salary":{"min":%d,"max":%d,"currency":"USD","period":"year"}}`,
			fams[i%6],
			40000+i%500,
			60000+i%700,
		))
		jobs = append(jobs, j)
	}
	b.ResetTimer()
	for range b.N {
		_ = countrystats.Aggregate(places, jobs, countrystats.Config{MinJobs: 20, MinSalariedJobs: 10}, tax, today)
	}
}
