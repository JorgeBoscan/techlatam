package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// addedSpec is one seeded added job. Zero values mean a remote senior job open to Chile.
type addedSpec struct {
	title, notes string
	workMode     string
	createdAt    time.Time
}

// addJob stores one added job for owner, the way the add path does, and returns its id.
func (e *env) addJob(owner uuid.UUID, s addedSpec) uuid.UUID {
	e.t.Helper()

	id := uuid.New()
	features, _ := json.Marshal(parse.Features{
		WorkMode: parse.Field{Value: orDefault(s.workMode, "remote")}, Seniority: parse.Field{Value: "senior"},
	})
	eligibility, _ := json.Marshal(geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}})

	if s.createdAt.IsZero() {
		s.createdAt = time.Now()
	}

	e.exec(`INSERT INTO added_jobs (id, user_id, url, site_domain, company, title, location_text, notes,
			features_json, eligibility_json, created_at, updated_at)
		VALUES ($1, $2, $8, 'jobs.example.com', 'Elsewhere Inc', $3, 'Chile', $4,
			$5, $6, $7, $7)`,
		id, owner, s.title, s.notes, features, eligibility, s.createdAt, "https://jobs.example.com/"+id.String())

	return id
}

// otherUser creates a second user with a full profile, like e.user.
func (e *env) otherUser() uuid.UUID {
	e.t.Helper()

	other := uuid.New()
	e.exec("INSERT INTO users (id, email) VALUES ($1, $2)", other, "other@example.test")

	if _, err := e.profile.SetProfile(context.Background(), other, json.RawMessage(defaultProfile)); err != nil {
		e.t.Fatalf("SetProfile: %v", err)
	}

	return other
}

func (e *env) pageFor(user uuid.UUID, q Query) Page {
	e.t.Helper()

	p, err := e.svc.List(context.Background(), user, q)
	if err != nil {
		e.t.Fatalf("List: %v", err)
	}

	return p
}

// FR-009, FR-010: the owner sees an added job in New, Saved (after saving), All and the application_status
// filters, ranked with the shared jobs, with its complete user_added source.
func TestAdded_OwnerSeesItInEveryTab(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	shared := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres on AWS"})
	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer", notes: "Go and Postgres, found on a blog"})

	if got := ids(e.list(Query{Status: StatusNew})); !slices.Contains(got, added) || !slices.Contains(got, shared) {
		t.Fatalf("new = %v, want the shared job and the added one %v", got, added)
	}

	page := e.list(Query{})
	if page.Total != 2 || page.Counts.All != 2 || page.Counts.New != 2 || page.Counts.Saved != 0 {
		t.Fatalf("total %d counts %+v, want 2 jobs, both new", page.Total, page.Counts)
	}

	var item Item

	for _, it := range page.Items {
		if it.ID == added {
			item = it
		}
	}

	var src map[string]string
	if json.Unmarshal(item.Source, &src) != nil || src["type"] != "user_added" || src["name"] != "jobs.example.com" ||
		src["attribution"] != "Added by you" || src["retrieved_at"] == "" || src["url"] == "" {
		t.Errorf("source = %s, want a complete user_added source", item.Source)
	}

	if item.Company != "Elsewhere Inc" || item.Summary != "Go and Postgres, found on a blog" ||
		item.Analysis.Score == 0 {
		t.Errorf("item = %+v, want company, the notes as summary and a score", item)
	}

	if err := e.svc.SetStatus(context.Background(), e.user, added, "saved", nil); err != nil {
		t.Fatalf("SetStatus saved: %v", err)
	}

	if got := ids(e.list(Query{Status: StatusSaved})); !slices.Equal(got, []uuid.UUID{added}) {
		t.Errorf("saved = %v, want only the added job", got)
	}

	if got := ids(e.list(Query{Status: StatusNew})); slices.Contains(got, added) {
		t.Errorf("new = %v still has the saved added job", got)
	}

	if got := ids(e.list(Query{ApplicationStatuses: []string{"saved"}})); !slices.Equal(got, []uuid.UUID{added}) {
		t.Errorf("application_status=saved = %v, want only the added job", got)
	}

	got, err := e.svc.Get(context.Background(), e.user, added, "en")
	if err != nil || got.ID != added || got.Status == nil || *got.Status != "saved" {
		t.Errorf("Get = %+v, %v; want the added job with its status", got, err)
	}
}

// FR-006 (SC-002): another user, with a full profile, gets the job in no list, and cannot read or change it.
func TestAdded_OtherUserNeverSeesIt(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	other := e.otherUser()
	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer", notes: "Go"})
	ctx := context.Background()

	for name, q := range map[string]Query{
		"all": {}, "new": {Status: StatusNew}, "search": {Q: "Backend"},
		"applications": {ApplicationStatuses: []string{"saved", "applied", "discarded"}},
	} {
		if got := e.pageFor(other, q); len(got.Items) != 0 || got.Total != 0 || got.Counts.All != 0 {
			t.Errorf("%s list for the other user = %+v, want nothing", name, got)
		}
	}

	if _, err := e.svc.Get(ctx, other, added, "en"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get by another user = %v, want ErrNotFound", err)
	}

	if _, err := e.svc.UnrankedAdded(ctx, other, added); !errors.Is(err, ErrNotFound) {
		t.Errorf("UnrankedAdded by another user = %v, want ErrNotFound", err)
	}

	if err := e.svc.SetStatus(ctx, other, added, "saved", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetStatus by another user = %v, want ErrNotFound", err)
	}

	var status *string
	if err := e.pool.QueryRow(ctx, "SELECT status FROM added_jobs WHERE id = $1", added).
		Scan(&status); err != nil ||
		status != nil {
		t.Errorf("stored status = %v, %v; the other user's attempt must change nothing", status, err)
	}

	// positive control: the owner still has it.
	if got := ids(e.list(Query{})); !slices.Equal(got, []uuid.UUID{added}) {
		t.Errorf("owner list = %v, want the added job", got)
	}
}

// Maintainer Q3 (2026-12-05): an added job whose place the profile cannot accept is still shown, with the
// mismatch in its analysis; the same job from a shared source is dropped.
func TestAdded_IneligibleStaysInTheList(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	e.seed(jobSpec{title: "Senior Backend Engineer", workMode: "onsite"}) // shared: dropped by the work-mode filter
	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer", workMode: "onsite"})

	page := e.list(Query{})
	if got := ids(page); !slices.Equal(got, []uuid.UUID{added}) {
		t.Fatalf("list = %v, want only the added on-site job", got)
	}

	if it := page.Items[0]; it.Analysis.Excluded == "" || it.Analysis.Why == "" {
		t.Errorf("analysis = %+v, want the mismatch reported (excluded and a why)", it.Analysis)
	}
}

// FR-010: the same statuses as a shared job; the reason only with discarded; new clears.
func TestAdded_Statuses(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer"})
	ctx := context.Background()
	reason := "salary"

	stored := func() (status, why *string) {
		e.t.Helper()

		if err := e.pool.QueryRow(ctx, "SELECT status, discard_reason FROM added_jobs WHERE id = $1", added).
			Scan(&status, &why); err != nil {
			e.t.Fatal(err)
		}

		return status, why
	}

	if err := e.svc.SetStatus(ctx, e.user, added, "applied", &reason); err != nil {
		t.Fatal(err)
	}

	if s, r := stored(); s == nil || *s != "applied" || r != nil {
		t.Errorf("applied: status %v reason %v, want applied and no reason", s, r)
	}

	if err := e.svc.SetStatus(ctx, e.user, added, "discarded", &reason); err != nil {
		t.Fatal(err)
	}

	if s, r := stored(); s == nil || *s != "discarded" || r == nil || *r != reason {
		t.Errorf("discarded: status %v reason %v, want discarded with the reason", s, r)
	}

	if got := ids(e.list(Query{})); len(got) != 0 {
		t.Errorf("list = %v, want the discarded added job hidden from the feed", got)
	}

	if got := e.list(
		Query{ApplicationStatuses: []string{"discarded"}},
	); len(got.Items) != 1 ||
		got.Items[0].Reason != reason {
		t.Errorf("discarded filter = %+v, want the job with its reason", got.Items)
	}

	if err := e.svc.SetStatus(ctx, e.user, added, "new", nil); err != nil {
		t.Fatal(err)
	}

	if s, r := stored(); s != nil || r != nil {
		t.Errorf("new: status %v reason %v, want both cleared", s, r)
	}

	if err := e.svc.SetStatus(ctx, e.user, added, "nonsense", nil); !errors.Is(err, ErrInvalidStatus) {
		t.Errorf("SetStatus nonsense = %v, want ErrInvalidStatus", err)
	}

	if err := e.svc.SetStatus(ctx, e.user, uuid.New(), "saved", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetStatus unknown id = %v, want ErrNotFound", err)
	}
}

// The stored notes are the owner's summary, cut to the display limit; newest sorting uses the add time.
func TestAdded_SummaryCutAndNewestSort(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	long := make([]rune, 700)
	for i := range long {
		long[i] = 'é'
	}

	older := e.addJob(
		e.user,
		addedSpec{title: "Senior Backend Engineer", notes: string(long), createdAt: time.Now().Add(-48 * time.Hour)},
	)
	newer := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer", createdAt: time.Now().Add(-time.Hour)})

	page := e.list(Query{Sort: SortNewest})
	if got := ids(page); !slices.Equal(got, []uuid.UUID{newer, older}) {
		t.Fatalf("newest = %v, want [newer older]", got)
	}

	if n := len([]rune(page.Items[1].Summary)); n != 500 {
		t.Errorf("summary has %d characters, want the notes cut to 500", n)
	}
}

// With no profile the add path still answers: UnrankedAdded gives the stored facts and a complete source.
func TestAdded_UnrankedWithoutProfile(t *testing.T) {
	e := newEnv(t) // no profile saved
	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer"})

	if _, err := e.svc.Get(context.Background(), e.user, added, "en"); !errors.Is(err, ErrProfileRequired) {
		t.Fatalf("Get without a profile = %v, want ErrProfileRequired", err)
	}

	it, err := e.svc.UnrankedAdded(context.Background(), e.user, added)
	if err != nil || it.ID != added || it.Company != "Elsewhere Inc" || it.Analysis.Score != 0 ||
		it.Features.WorkMode.Value != "remote" {
		t.Fatalf("UnrankedAdded = %+v, %v; want the stored job without a score", it, err)
	}
}

// NFR-002: 200 added jobs add no query to List and at most 100 ms (median of 5, same-test baseline).
func TestAdded_ListTimingWith200(t *testing.T) {
	counter := &queryCounter{}
	e := newEnvWith(t, counter)
	e.saveProfile(defaultProfile)

	for range 20 {
		e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres on AWS"})
	}

	// Newest first, and the added jobs are newer than every shared one: the first page is then all added jobs, however
	// the ties of a score would fall (an id breaks them, and ids are random).
	newest := Query{Sort: SortNewest}

	// measure warms the pool, then returns the median of 5 List calls and the queries one warm call runs.
	measure := func() (time.Duration, int64) {
		e.list(newest)

		before := counter.n.Load()
		e.list(newest)
		queries := counter.n.Load() - before

		times := make([]time.Duration, 5)

		for i := range times {
			start := time.Now()
			e.list(newest)

			times[i] = time.Since(start)
		}

		slices.Sort(times)

		return times[len(times)/2], queries
	}

	without, queriesWithout := measure()

	for range 200 {
		e.addJob(e.user, addedSpec{title: "Senior Backend Engineer", notes: "Go", createdAt: time.Now().Add(time.Hour)})
	}

	with, queriesWith := measure()
	t.Logf("List with 20 shared jobs: median %v, %d queries; with 200 added jobs on top: median %v, %d queries (+%v)",
		without, queriesWithout, with, queriesWith, with-without)

	// With 200 added jobs the first page holds no shared job, so it skips the one details query (T019): exactly one
	// fewer, and no query per added job.
	if queriesWith != queriesWithout-1 {
		t.Errorf(
			"List runs %d queries with 0 added jobs and %d with 200, want exactly one fewer (no details query)",
			queriesWithout,
			queriesWith,
		)
	}

	if with-without > 100*time.Millisecond {
		t.Errorf("200 added jobs add %v to List (median of 5), want at most 100ms", with-without)
	}
}
