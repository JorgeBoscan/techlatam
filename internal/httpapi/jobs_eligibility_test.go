package httpapi

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// v0-33 (FR-009): GET /v1/jobs lists only jobs known to be open to the user's country; the job page still opens
// one that is not.
func TestJobs_UnknownEligibilityIsHiddenFromTheFeedButNotFromTheJobPage(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	control := f.seedJob("Senior Backend Engineer", "Go and Postgres", "remote")

	unknown := make([]uuid.UUID, 0, 3)

	for _, title := range []string{"Staff Software Engineer", "Sr. People Partner", "Senior People Project Manager"} {
		id := f.seedJob(title, "Somewhere", "remote")
		if _, err := f.pool.Exec(context.Background(),
			`UPDATE job_features SET eligibility_json = '{"status":"unknown"}' WHERE job_id = $1`, id); err != nil {
			t.Fatal(err)
		}

		unknown = append(unknown, id)
	}

	f.saveProfile()

	listed := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body).Jobs
	got := make([]uuid.UUID, 0, len(listed))

	for _, j := range listed {
		got = append(got, j.Id)
	}

	if !slices.Equal(got, []uuid.UUID{control}) {
		t.Fatalf("GET /v1/jobs = %v, want only the job open to CL (%v)", got, control)
	}

	f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+unknown[0].String(), "")
}
