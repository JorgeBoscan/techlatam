// Tests of WP06 (T017): the reason a posting is refused is fixed words, or a
// field and a rule of our own schema, and never text of the posting. Every text
// here is invented.
package ingest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const reasonMarker = "REASON_TEXT_MARKER_52"

func TestUpsert_RefusalReasonNeverCarriesPostingText(t *testing.T) {
	const goodURL = "https://boards.greenhouse.io/acme/jobs/9"
	cases := []struct {
		name   string
		edit   func(*source.RawJob)
		wantIn string // a fixed part of the reason, so the refusal was reached for the right cause
	}{
		{"link is free text", func(r *source.RawJob) { r.URL = "see the offer " + reasonMarker }, "url"},
		{"link has a marker after a bad start", func(r *source.RawJob) { r.URL = "::" + reasonMarker }, "url"},
		{
			"source link is not a link",
			func(r *source.RawJob) { r.Attribution.URL = "not a link " + reasonMarker },
			"/url",
		},
		{"source link is too long", func(r *source.RawJob) {
			r.Attribution.URL = "https://example.test/" + strings.Repeat("a", 2100) + reasonMarker
		}, "/url"},
		{"source name is too long", func(r *source.RawJob) {
			r.Attribution.Name = strings.Repeat("n", 250) + reasonMarker
		}, "/name"},
		{"marker in the other fields too", func(r *source.RawJob) {
			r.Title, r.RawDescription, r.EmployerName = reasonMarker, reasonMarker, reasonMarker
			r.Attribution.Name = ""
		}, "/name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			_, pool := upsertFreshSchema(ctx, t)
			company := upsertSeedCompany(ctx, t, store.New(pool))
			raw := upsertGreenhouseJob(goodURL, "Some Role")
			c.edit(&raw)

			var res ingest.Result
			logs := withCapturedLogs(t, func() {
				var err error
				res, err = ingest.Upsert(
					ctx,
					pool,
					upsertValidator(t),
					company,
					raw,
					upsertLoadLimits(t),
					ingest.Parsing{},
				)
				if err != nil {
					t.Fatalf("Upsert: %v", err)
				}
			})

			if res.Outcome != ingest.OutcomeRejected || res.Rejection == nil {
				t.Fatalf("control: the posting was not refused: %+v", res)
			}
			if !strings.Contains(res.Rejection.Reason, c.wantIn) {
				t.Errorf("reason %q lost its fixed part %q", res.Rejection.Reason, c.wantIn)
			}
			if strings.Contains(res.Rejection.Reason, reasonMarker) {
				t.Errorf("the reason %q carries text of the posting", res.Rejection.Reason)
			}
			if strings.Contains(logs, reasonMarker) {
				t.Errorf("text of the posting reached the log: %s", logs)
			}
		})
	}
}
