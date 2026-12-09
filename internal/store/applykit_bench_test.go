package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// BenchmarkApplyKit is NFR-001: opening a job's Apply kit adds no more than 50 ms p95 over the job detail it
// starts from. Run it with
//
//	go test -run '^$' -bench ApplyKit -benchtime 300x ./internal/store/
//
// Each variant reports its own p95 (p95-ms) from the timing of every iteration; the kit's is the detail's plus the
// kit's own cost. The table holds 1000 other open jobs, as a real one would.
func BenchmarkApplyKit(b *testing.B) {
	r := newReportsRig(b, 20)
	user := r.user()

	for range 1000 {
		r.job("Other job")
	}

	job := r.job("Senior Backend Engineer")
	global := fixedGlobal{settings.Global{ApplyChecklist: []settings.Step{{EN: "Read", ES: "Lee", PT: "Leia"}}}}
	kit := applykit.NewService(r.jobs, global)

	benchEach(b, "job_detail", func(ctx context.Context) error {
		_, err := r.jobs.Get(ctx, user, job, "en")

		return err
	})
	benchEach(b, "apply_kit", func(ctx context.Context) error {
		_, err := kit.Get(ctx, user, job, "en", "en")

		return err
	})
}

func benchEach(b *testing.B, name string, call func(ctx context.Context) error) {
	b.Helper()

	b.Run(name, func(b *testing.B) {
		ctx := context.Background()
		times := make([]time.Duration, 0, b.N)

		b.ResetTimer()

		for range b.N {
			start := time.Now()
			if err := call(ctx); err != nil {
				b.Fatal(err)
			}

			times = append(times, time.Since(start))
		}

		slices.Sort(times)
		b.ReportMetric(float64(times[len(times)*95/100].Microseconds())/1000, "p95-ms")
	})
}
