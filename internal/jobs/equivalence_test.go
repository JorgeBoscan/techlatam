package jobs

// v1-76: the cached shared set gives exactly the lists the old read path gave. The oracle reads every candidate the old
// way (ListRankableJobs: one query, the caller's state joined in) and runs the same ranking and paging; the service
// under test reads the shared set from its cache and the caller's state apart. Both run on the seeded database.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	noCountryProfile = `{"schema":"profile.v1","role_families":["engineering"],"seniority":"senior",` +
		`"skills":[{"name":"Go"}],"languages":[{"code":"en","level":"B2"}],"work_modes":["remote"]}`
	dataProfile = `{"schema":"profile.v1","role_families":["data"],"target_titles":["Data Engineer"],` +
		`"seniority":"junior","skills":[{"name":"Python"},{"name":"Postgres"}],` +
		`"languages":[{"code":"en","level":"B2"}],` +
		`"location":{"country":"CO"},"work_modes":["remote","hybrid"],` +
		`"min_salary":{"amount":60000,"currency":"USD","period":"year","basis":"gross"}}`
	productProfile = `{"schema":"profile.v1","role_families":["product","design"],"seniority":"mid",` +
		`"skills":[{"name":"React"}],"languages":[{"code":"en","level":"C1"},{"code":"pt","level":"C2"}],` +
		`"location":{"country":"BR"},"work_modes":["remote"]}`
	noSalaryProfile = `{"schema":"profile.v1","role_families":["engineering"],"seniority":"senior",` +
		`"skills":[{"name":"Go"},{"name":"AWS"}],"languages":[{"code":"es","level":"C2"}],` +
		`"location":{"country":"MX"},"work_modes":["remote"],"include_no_salary":false,` +
		`"min_salary":{"amount":20000,"currency":"MXN","period":"month","basis":"gross"}}`
)

// newUser is a user with the given profile, saved the way the website form saves it.
func (w *world) newUser(body string) uuid.UUID {
	w.t.Helper()

	id := uuid.New()
	w.e.exec("INSERT INTO users (id, email) VALUES ($1, $2)", id, id.String()+"@example.test")

	if _, err := w.e.profile.PutCV(context.Background(), id, json.RawMessage(body), profile.SourceForm); err != nil {
		w.t.Fatalf("profile: %v", err)
	}

	return id
}

// oracle is List as it was: every candidate read by ListRankableJobs (the shared jobs with the caller's state joined in
// and the caller's reports filtered out) and ListRankableAddedJobs.
func (w *world) oracle(user uuid.UUID, qry Query) (Page, error) {
	ctx, s, uid := context.Background(), w.e.svc, pgtype.UUID{Bytes: user, Valid: true}
	q := store.New(w.e.pool)

	prof, cfg, doc, err := s.loadProfileAndConfig(ctx, user, qry.Locale)
	if err != nil {
		return Page{}, err
	}

	shared, err := q.ListRankableJobs(ctx, uid)
	if err != nil {
		return Page{}, err //nolint:wrapcheck // a test
	}

	added, err := q.ListRankableAddedJobs(ctx, uid)
	if err != nil {
		return Page{}, err //nolint:wrapcheck // a test
	}

	rows := make([]candidate, 0, len(shared)+len(added))
	for _, r := range shared {
		rows = append(rows, candidate{row: r})
	}

	for _, r := range added {
		rows = append(rows, candidate{row: store.ListRankableJobsRow(r), added: true})
	}

	kept, counts := s.tally(rows, cfg, prof, qry, doc.IncludeNoSalary != nil && !*doc.IncludeNoSalary)

	page, err := paginate(kept, qry)
	if err != nil {
		return Page{}, err
	}

	page.Total, page.Counts, page.Country = len(kept), counts, prof.Country

	refreshed, err := q.LastJobsRefresh(ctx)
	if err != nil {
		return Page{}, err //nolint:wrapcheck // a test
	}

	if refreshed.Valid {
		page.UpdatedAt = &refreshed.Time
	}

	return page, nil
}

// listAs is the service under test (the one with the cache) listing one page.
func (w *world) listAs(user uuid.UUID, qry Query) Page {
	w.t.Helper()

	p, err := w.e.svc.List(context.Background(), user, qry)
	if err != nil {
		w.t.Fatalf("List: %v", err)
	}

	return p
}

// firstDifference says where two pages differ, or "" when they are equal.
func firstDifference(a, b Page) string {
	if reflect.DeepEqual(a, b) {
		return ""
	}

	switch {
	case a.Total != b.Total || a.Counts != b.Counts || a.Country != b.Country || a.NextCursor != b.NextCursor:
		return fmt.Sprintf("totals: %d %+v %q %q vs %d %+v %q %q", a.Total, a.Counts, a.Country, a.NextCursor,
			b.Total, b.Counts, b.Country, b.NextCursor)
	case len(a.Items) != len(b.Items):
		return fmt.Sprintf("%d items vs %d", len(a.Items), len(b.Items))
	}

	for i := range a.Items {
		if !reflect.DeepEqual(a.Items[i], b.Items[i]) {
			return fmt.Sprintf("item %d: %+v vs %+v", i, a.Items[i], b.Items[i])
		}
	}

	return "pages differ outside the items"
}

// same fails unless the service gives, for every page of qry (following the cursors to the end), the oracle's page.
func (w *world) same(label string, user uuid.UUID, qry Query) (pages int) {
	w.t.Helper()

	for {
		got, want := w.listAs(user, qry), mustOracle(w, user, qry)
		if d := firstDifference(got, want); d != "" {
			w.t.Fatalf("%s (cursor %q): %s", label, qry.Cursor, d)
		}

		pages++

		if got.NextCursor == "" || pages > 400 {
			return pages
		}

		qry.Cursor = got.NextCursor
	}
}

func mustOracle(w *world, user uuid.UUID, qry Query) Page {
	w.t.Helper()

	p, err := w.oracle(user, qry)
	if err != nil {
		w.t.Fatalf("oracle: %v", err)
	}

	return p
}

// matrix is the queries of the equivalence test: every tab, sort and filter, with paging.
func matrix() []Query {
	return []Query{
		{Limit: 20},
		{Limit: 3},
		{Limit: 100},
		{},
		{
			Status: StatusNew,
			Limit:  20,
		},
		{Status: StatusSaved, Limit: 20},
		{Status: "all", Limit: 20},
		{OnlyNew: true, Limit: 20},
		{Sort: SortMatch, Limit: 20},
		{Sort: SortNewest, Limit: 20},
		{Sort: SortSalary, Limit: 20},
		{Sort: SortNewest, Status: StatusNew, Limit: 3},
		{Sort: SortSalary, Status: "all", Limit: 100},
		{MinScore: 50, Limit: 20},
		{MinScore: 80, Limit: 20},
		{MinScore: 20, Sort: SortNewest, Limit: 20},
		{WorkModes: []string{"remote"}, Limit: 20},
		{WorkModes: []string{"hybrid", "onsite"}, Limit: 20},
		{Seniorities: []string{"senior", "staff"}, Limit: 20},
		{Seniorities: []string{"junior"}, Limit: 100},
		{RoleFamilies: []string{"engineering"}, Limit: 20},
		{RoleFamilies: []string{"data", "product"}, Limit: 20},
		{Q: "engineer", Limit: 20},
		{Q: "senior", Sort: SortNewest, Limit: 20},
		{Q: "no such job title", Limit: 20},
		{
			HasSalary: true,
			Limit:     20,
		},
		{MinSalary: intp(50000), Limit: 20},
		{MinSalary: intp(90000), HasSalary: true, Limit: 20},
		{
			ApplicationStatuses: []string{"saved", "applied"},
			Limit:               20,
		},
		{ApplicationStatuses: []string{StatusDiscarded}, Limit: 20},
		{ApplicationStatuses: []string{"interview", StatusDiscarded}, Status: "all", Limit: 20},
		{Locale: "es", Limit: 20},
		{Locale: ProfileLocale, Limit: 20},
		{
			Status:      StatusNew,
			WorkModes:   []string{"remote"},
			Seniorities: []string{"senior"},
			MinScore:    30,
			Sort:        SortNewest,
			Limit:       7,
		},
	}
}

func TestEquivalence_EveryProfileAndQueryMatchesTheOldReadPath(t *testing.T) {
	w := newWorld(t, 300)

	users := map[string]uuid.UUID{"default": w.e.user, "other": w.other, "no country": w.newUser(noCountryProfile),
		"data": w.newUser(dataProfile), "product": w.newUser(productProfile), "no salary": w.newUser(noSalaryProfile)}

	// the shared set is read once for all of them: the equivalence must hold from a warm cache
	pages := 0

	for name, user := range users {
		for i, q := range matrix() {
			pages += w.same(fmt.Sprintf("%s query %d %+v", name, i, q), user, q)
		}
	}

	if got := w.e.svc.shared.loads.Load(); got != 1 {
		t.Errorf("the shared set was read %d times, want once", got)
	}

	t.Logf("%d pages compared over %d profiles and %d queries", pages, len(users), len(matrix()))
}

// dropOrigins decodes a features document and removes every "origin" key at any depth, so two documents can be compared
// without them.
func dropOrigins(t *testing.T, raw []byte) any {
	t.Helper()

	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	var walk func(v any)

	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			delete(x, "origin")

			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}

	walk(doc)

	return doc
}

// T019: the cached rows have no origin strings, place, company or sources. For every job of the seed and every profile,
// the slim row ranks exactly as the full row (the score, the components, the why, the exclusion), has the same filter
// values and salary key, and its features equal the full ones but for the origins. Together with the matrix above (same
// items, order, totals, counts, scores and every field) this is the proof that nothing the ranking or the filters read
// was cut.
func TestSlimRows_RankAndFilterAsTheFullRows(t *testing.T) {
	w := newWorld(t, 300)
	ctx, q := context.Background(), store.New(w.e.pool)

	// One job whose origin strings hold a quote, a backslash, a non-ASCII character and the text of an origin pair
	// (the seniority origin follows a comma, the salary one precedes one): the cut must take exactly the strings.
	hostile := "rule:q\"b\\\u00e9 \"origin\": \"x\""
	if _, err := w.e.pool.Exec(ctx, `UPDATE job_features SET features_json = jsonb_set(
			jsonb_set(features_json, '{seniority,origin}', to_jsonb($1::text)), '{salary,origin}', to_jsonb($1::text))
		WHERE job_id = (SELECT job_id FROM job_features WHERE rules_version IS NOT NULL ORDER BY job_id LIMIT 1)`,
		hostile); err != nil {
		t.Fatal(err)
	}

	var planted int
	if err := w.e.pool.QueryRow(ctx,
		`SELECT count(*) FROM job_features WHERE features_json -> 'seniority' ->> 'origin' = $1`, hostile,
	).Scan(&planted); err != nil || planted != 1 {
		t.Fatalf("the hostile origin is planted in %d rows (%v), want 1", planted, err)
	}

	slim, err := q.ListSharedRankableJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}

	full, err := q.ListRankableJobs(ctx, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}

	fullOf := map[pgtype.UUID]store.ListRankableJobsRow{}
	for _, r := range full {
		fullOf[r.ID] = r
	}

	if len(slim) != len(full) || len(slim) < 100 {
		t.Fatalf("%d slim rows, %d full rows", len(slim), len(full))
	}

	withOrigin := 0

	for _, u := range []uuid.UUID{w.e.user, w.other, w.newUser(noCountryProfile), w.newUser(dataProfile),
		w.newUser(productProfile), w.newUser(noSalaryProfile)} {
		prof, cfg, _, err := w.e.svc.loadProfileAndConfig(ctx, u, ProfileLocale)
		if err != nil {
			t.Fatal(err)
		}

		for _, s := range slim {
			f := fullOf[s.ID]
			if strings.Contains(string(s.FeaturesJson), `"origin"`) ||
				!strings.Contains(string(f.FeaturesJson), `"origin"`) {
				t.Fatalf("job %x: origins in the slim row or none in the full one", s.ID.Bytes)
			}

			withOrigin++

			sr, sj, ok1 := decodeRow(store.ListRankableJobsRow{ID: s.ID, Title: s.Title, Summary: s.Summary,
				PostedAt: s.PostedAt, FirstSeenAt: s.FirstSeenAt, FeaturesJson: s.FeaturesJson,
				EligibilityJson: s.EligibilityJson}, true)
			fr, fj, ok2 := decodeRow(f, false)

			if !ok1 || !ok2 {
				t.Fatalf("job %x does not decode: slim %v full %v", s.ID.Bytes, ok1, ok2)
			}

			if !reflect.DeepEqual(cfg.Rank(prof, sj), cfg.Rank(prof, fj)) {
				t.Fatalf("job %x ranks differently without its origins", s.ID.Bytes)
			}

			sHigh, sOK := cfg.YearlyHighUSD(sj.Features.Salary)
			fHigh, fOK := cfg.YearlyHighUSD(fj.Features.Salary)

			if sHigh != fHigh || sOK != fOK || sr.postedAt != fr.postedAt ||
				sr.item.Eligibility != fr.item.Eligibility ||
				sr.hasUserRow != fr.hasUserRow {
				t.Fatalf("job %x: salary, date, eligibility or state differ", s.ID.Bytes)
			}

			if !reflect.DeepEqual(dropOrigins(t, s.FeaturesJson), dropOrigins(t, f.FeaturesJson)) {
				t.Fatalf("job %x: the slim features differ from the full ones beyond the origins", s.ID.Bytes)
			}
		}
	}

	t.Logf("%d (job, profile) pairs ranked the same", withOrigin)
}

func TestEquivalence_StateOfTheSeedIsWhatTheMatrixTests(t *testing.T) {
	w := newWorld(t, 300)
	p := w.listAs(w.e.user, Query{Status: "all", Limit: 100})

	if p.Counts.Saved == 0 || p.Counts.New == p.Counts.All || p.Total == 0 {
		t.Fatalf("the seed does not exercise the user state: %+v total %d", p.Counts, p.Total)
	}

	var nullStatusRow int

	row := w.e.pool.QueryRow(
		context.Background(),
		`SELECT count(*) FROM user_jobs WHERE user_id = $1 AND status IS NULL`,
		w.e.user,
	)
	if err := row.Scan(&nullStatusRow); err != nil || nullStatusRow != 1 {
		t.Fatalf("a user_jobs row with a null status: %d, %v", nullStatusRow, err)
	}

	// the new tab holds the null-status job (a row exists, but the status is "new" again): HasUserRow means "not new".
	if mustOracle(w, w.e.user, Query{Status: StatusNew, Limit: 100}).Total != p.Counts.New {
		t.Error("oracle's new count differs from the service's")
	}
}

// step changes the database, then checks the service gives the oracle's page and whether the shared set was read again.
func (w *world) step(t *testing.T, name string, reload bool, change func(target uuid.UUID)) {
	t.Helper()

	q := Query{Status: "all", Sort: SortNewest, Limit: 100}
	before := w.listAs(w.e.user, q)
	loads := w.e.svc.shared.loads.Load()

	var target uuid.UUID

	free := map[uuid.UUID]bool{}
	for _, id := range w.ids[16:] {
		free[id] = true // shared jobs with no status or report (an added job is not one of them)
	}

	for _, it := range before.Items {
		if free[it.ID] {
			target = it.ID

			break
		}
	}

	if target == uuid.Nil {
		t.Fatalf("%s: no job to change in the page", name)
	}

	change(target)

	after := w.listAs(w.e.user, q)
	if d := firstDifference(after, mustOracle(w, w.e.user, q)); d != "" {
		t.Fatalf("%s: the service differs from the oracle: %s", name, d)
	}

	grew := w.e.svc.shared.loads.Load() - loads

	switch {
	case reload && grew != 1:
		t.Errorf("%s: the shared set was read %d times after the change, want once", name, grew)
	case !reload && grew != 0:
		t.Errorf("%s: a change nobody sees read the shared set %d times, want 0", name, grew)
	}

	if reload && reflect.DeepEqual(before, after) {
		t.Errorf("%s: the change is not visible in the page: the test checks nothing", name)
	}

	if !reload && !reflect.DeepEqual(before, after) {
		t.Errorf("%s: the page changed", name)
	}
}

func TestInvalidation_EveryChangeOfTheSharedSetShowsOnTheNextList(t *testing.T) {
	w := newWorld(t, 300)
	exec := func(sql string, args ...any) { w.e.exec(sql, args...) }

	// a job nobody can see yet (no parse), for the last step
	hidden := w.e.seed(jobSpec{title: "Unparsed Backend Engineer"})
	exec("UPDATE job_features SET rules_version = NULL WHERE job_id = $1", hidden)

	w.step(t, "close a job", true, func(id uuid.UUID) { exec("UPDATE jobs SET status = 'closed' WHERE id = $1", id) })
	w.step(
		t,
		"skip a job",
		true,
		func(id uuid.UUID) { exec(`UPDATE jobs SET skip_reason = '{"reason":"x"}' WHERE id = $1`, id) },
	)
	w.step(t, "re-parse a job's features", true, func(id uuid.UUID) {
		exec(`UPDATE job_features SET features_json = jsonb_set(features_json, '{work_mode,value}', '"onsite"'),
			parsed_at = now() WHERE job_id = $1`, id)
	})
	w.step(t, "re-parse a job's eligibility", true, func(id uuid.UUID) {
		exec(`UPDATE job_features SET eligibility_json = jsonb_set(eligibility_json, '{status}', '"restricted"')
			WHERE job_id = $1`, id)
	})
	w.step(
		t,
		"rewrite a job's text",
		true,
		func(id uuid.UUID) { exec("UPDATE jobs SET title = 'Renamed ' || title WHERE id = $1", id) },
	)
	w.step(t, "rename a company", true, func(id uuid.UUID) {
		exec("UPDATE companies SET name = 'Renamed Company' WHERE id = (SELECT company_id FROM jobs WHERE id = $1)", id)
	})
	w.step(t, "insert a job", true, func(uuid.UUID) { w.e.seed(jobSpec{title: "Brand New Backend Engineer"}) })
	w.step(t, "delete a job", true, func(id uuid.UUID) {
		exec("DELETE FROM job_features WHERE job_id = $1", id)
		exec("DELETE FROM jobs WHERE id = $1", id)
	})
	w.step(t, "parse a job that had no rules version", true, func(uuid.UUID) {
		exec("UPDATE job_features SET rules_version = 'r1', parsed_at = now() WHERE job_id = $1", hidden)
	})

	// what ingest writes on every run without changing anything a list shows
	w.step(t, "last seen and missed runs of a job", false, func(id uuid.UUID) {
		exec("UPDATE jobs SET last_seen_at = now(), missed_runs = missed_runs + 1 WHERE id = $1", id)
	})
	w.step(t, "MarkJobSeen", false, func(id uuid.UUID) {
		var url string
		if err := w.e.pool.QueryRow(context.Background(), "SELECT url FROM jobs WHERE id = $1", id).
			Scan(&url); err != nil {
			t.Fatal(err)
		}

		if err := store.New(w.e.pool).MarkJobSeen(context.Background(), url); err != nil {
			t.Fatal(err)
		}
	})
	w.step(t, "MarkCompanyOK", false, func(id uuid.UUID) {
		exec(`UPDATE companies SET status = 'active', last_ok_at = now(), fail_streak = 0
			WHERE id = (SELECT company_id FROM jobs WHERE id = $1)`, id)
	})
	w.step(t, "the jobs' settings stamp and application questions", false, func(id uuid.UUID) {
		exec(`UPDATE jobs SET application_questions_json = '[{"label":"Why us?","required":true}]' WHERE id = $1`, id)
	})
}

func TestPerUserState_ShowsOnTheNextListWithoutReadingTheSharedSetAgain(t *testing.T) {
	w := newWorld(t, 300)
	q := Query{Status: "all", Sort: SortNewest, Limit: 100}
	_ = w.listAs(w.e.user, q)
	loads := w.e.svc.shared.loads.Load()
	free := func() []uuid.UUID { // the jobs of the first page the seed left alone
		var out []uuid.UUID

		for _, it := range w.listAs(w.e.user, q).Items {
			if !contains(w.ids[:16], it.ID) && it.Status == nil {
				out = append(out, it.ID)
			}
		}

		return out
	}()

	ctx := context.Background()

	check := func(name string, change func()) {
		t.Helper()

		before := w.listAs(w.e.user, q)

		change()

		after := w.listAs(w.e.user, q)
		if reflect.DeepEqual(before, after) {
			t.Errorf("%s: not visible on the next list", name)
		}

		if d := firstDifference(after, mustOracle(w, w.e.user, q)); d != "" {
			t.Errorf("%s: %s", name, d)
		}
	}

	check("save a job", func() { _ = w.e.svc.SetStatus(ctx, w.e.user, free[0], "saved", nil) })
	check(
		"discard a job with a reason",
		func() { _ = w.e.svc.SetStatus(ctx, w.e.user, free[1], StatusDiscarded, str("salary")) },
	)
	check("report a job as closed", func() { w.e.report(w.e.user, free[2], "closed") })
	check("report a job's place", func() { w.e.report(w.e.user, free[3], "location") })
	check("add a job", func() { w.e.addJob(w.e.user, addedSpec{title: "Freshly added"}) })

	if got := w.e.svc.shared.loads.Load(); got != loads {
		t.Errorf("the user's own changes read the shared set %d more times, want 0", got-loads)
	}
}

func TestPerUserState_NeverReachesAnotherUser(t *testing.T) {
	w := newWorld(t, 300)
	ctx := context.Background()
	a, b := w.e.user, w.newUser(defaultProfile)
	q := Query{Status: "all", Sort: SortNewest, Limit: 100}

	// B lists first on the same Service, then changes everything of theirs
	aBefore := ids(w.listAs(a, q))
	before := w.listAs(b, q)
	target := before.Items[0].ID
	added := w.e.addJob(b, addedSpec{title: "B's private job"})

	if err := w.e.svc.SetStatus(ctx, b, target, StatusDiscarded, str("role")); err != nil {
		t.Fatal(err)
	}

	w.e.report(b, before.Items[1].ID, "closed")

	for _, user := range []uuid.UUID{a, b, w.other} {
		w.same("after B's changes", user, q)
	}

	aList := ids(w.listAs(a, q))
	if contains(aList, added) {
		t.Error("A sees B's added job")
	}

	// A's list is what the old read path gives A, and what it was before B did anything: B's report, discard and added
	// job change nothing of A's.
	if want := ids(mustOracle(w, a, q)); !slices.Equal(aList, want) || !slices.Equal(aList, aBefore) {
		t.Errorf(
			"A's list changed with B's actions: now %d jobs, oracle %d, before %d",
			len(aList),
			len(want),
			len(aBefore),
		)
	}

	if !contains(aList, before.Items[1].ID) && !contains(aBefore, before.Items[1].ID) {
		t.Fatal("the job B reported was not in A's list to begin with: the check proves nothing")
	}

	if !contains(aList, before.Items[1].ID) {
		t.Error("B's closed report hid a job from A")
	}

	if got := w.listAs(
		a,
		Query{ApplicationStatuses: []string{StatusDiscarded}, Limit: 100},
	); contains(
		ids(got),
		target,
	) {
		t.Error("B's discard shows in A's discarded list")
	}
}

func TestConcurrency_ListsWhileJobsClose(t *testing.T) {
	w := newWorld(t, 300)
	users := []uuid.UUID{w.e.user, w.newUser(dataProfile)}
	q := Query{Status: "all", Sort: SortNewest, Limit: 100}

	var wg sync.WaitGroup

	errs := make(chan error, 64)
	victims := ids(w.listAs(users[0], q))[20:50]

	wg.Add(1)

	go func() {
		defer wg.Done()

		for _, id := range victims {
			if _, err := w.e.pool.Exec(
				context.Background(),
				"UPDATE jobs SET status = 'closed' WHERE id = $1",
				id,
			); err != nil {
				errs <- err

				return
			}
		}
	}()

	for g := range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 15 {
				p, err := w.e.svc.List(context.Background(), users[g%2], q)
				if err != nil {
					errs <- err

					return
				}

				seen := map[uuid.UUID]bool{}
				for _, it := range p.Items {
					if seen[it.ID] {
						errs <- fmt.Errorf("duplicate job %s in one page", it.ID)

						return
					}

					seen[it.ID] = true
				}
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}

	for _, u := range users {
		w.same("after the jobs closed", u, q)
	}
}

// B1: a change of the shared set shows after markTTL, not inside it; the caller's own state shows at once.
func TestSharedSet_ChangeShowsAfterTheWindowNotInsideIt(t *testing.T) {
	w := newWorld(t, 300)
	now := time.Now()
	w.e.svc.cacheNow = func() time.Time { return now }

	set, ctx := w.e.svc.shared, context.Background()
	q := Query{Status: "all", Sort: SortNewest, Limit: 100}
	first := w.listAs(w.e.user, q)

	if set.loads.Load() != 1 || set.marks.Load() != 1 {
		t.Fatalf("a cold list: %d loads, %d mark queries, want 1 and 1", set.loads.Load(), set.marks.Load())
	}

	var free []uuid.UUID

	for _, it := range first.Items {
		if contains(w.ids[16:], it.ID) {
			free = append(free, it.ID)
		}
	}

	w.e.exec("UPDATE jobs SET status = 'closed' WHERE id = $1", free[0])

	now = now.Add(markTTL - time.Second)

	if got := w.listAs(w.e.user, q); !reflect.DeepEqual(got, first) {
		t.Errorf("inside the window the list changed: %s", firstDifference(got, first))
	}

	// the caller's own state is not delayed
	if err := w.e.svc.SetStatus(ctx, w.e.user, free[1], "saved", nil); err != nil {
		t.Fatal(err)
	}

	if got := w.listAs(w.e.user, q); reflect.DeepEqual(got, first) {
		t.Error("inside the window the user's own status was not seen")
	}

	if set.loads.Load() != 1 || set.marks.Load() != 1 {
		t.Errorf("inside the window: %d loads, %d mark queries, want 1 and 1", set.loads.Load(), set.marks.Load())
	}

	now = now.Add(2 * time.Second) // past the window

	if d := firstDifference(w.listAs(w.e.user, q), mustOracle(w, w.e.user, q)); d != "" {
		t.Errorf("after the window: %s", d)
	}

	if set.loads.Load() != 2 || set.marks.Load() != 2 {
		t.Errorf("after the window: %d loads, %d mark queries, want 2 and 2", set.loads.Load(), set.marks.Load())
	}

	now = now.Add(markTTL + time.Second) // nothing changed: the mark is checked, the set is not read

	_ = w.listAs(w.e.user, q)

	if set.loads.Load() != 2 || set.marks.Load() != 3 {
		t.Errorf("an unchanged set: %d loads, %d mark queries, want 2 and 3", set.loads.Load(), set.marks.Load())
	}
}
