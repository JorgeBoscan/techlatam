package mcpserver

import (
	"slices"
	"testing"
	"time"
)

// v0-33 (FR-009): list_new_jobs and search_jobs return only jobs known to be open to the user's country (CL here),
// and keep the positive control.
func TestLists_HideJobsWithUnknownEligibility(t *testing.T) {
	r := newRig(t, time.Hour)
	_, token := r.user()
	s := r.as(token)
	mustSetProfile(t, s)

	control := r.seedJob("Senior Backend Engineer", "Go and Postgres")
	hidden := make([]string, 0, 4)

	for _, title := range []string{
		"Staff Software Engineer Backend", "Sr. People Partner Backend", "Senior People Project Manager Backend",
		"Sr. Communications Manager Backend",
	} {
		id := r.seedJob(title, "Go and Postgres")
		r.exec(`UPDATE job_features SET eligibility_json = '{"status":"unknown"}' WHERE job_id = $1`, id)

		hidden = append(hidden, id.String())
	}

	listed := idsOf(r.list(s, nil))
	if !slices.Equal(listed, []string{control.String()}) {
		t.Fatalf("list_new_jobs = %v, want only %v (hidden: %v)", listed, control, hidden)
	}

	page := r.object(ToolSearchJobs, callTool(t, s, ToolSearchJobs, map[string]any{"q": "backend"}))
	found := arr(page["jobs"])
	searched := make([]string, 0, len(found))

	for _, j := range found {
		searched = append(searched, str(obj(j)["id"]))
	}

	if !slices.Equal(searched, []string{control.String()}) {
		t.Fatalf("search_jobs = %v, want only %v (hidden: %v)", searched, control, hidden)
	}
}
