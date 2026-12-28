package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const defaultProfile = `{"schema":"profile.v1","role_families":["engineering"],` +
	`"target_titles":["Backend Engineer"],"seniority":"senior",` +
	`"skills":[{"name":"Go"},{"name":"Postgres"},{"name":"Kubernetes"}],` +
	`"languages":[{"code":"en","level":"B2"}],` +
	`"location":{"country":"CL"},"work_modes":["remote"]}`

const colombiaProfile = `{"schema":"profile.v1","role_families":["engineering"],` +
	`"target_titles":["Backend Engineer"],"seniority":"senior",` +
	`"skills":[{"name":"Go"},{"name":"Postgres"}],` +
	`"languages":[{"code":"en","level":"B2"}],` +
	`"location":{"country":"CO"},"work_modes":["remote"]}`

// jobSpec is one seeded job. Zero values mean a remote senior job open to Chile, with no salary.
type jobSpec struct {
	title, summary string
	workMode       string // default remote
	seniority      string // default senior
	status         string // default open
	eligibility    geo.Eligibility
	salary         parse.Salary
	postedAt       time.Time
	features       func(*parse.Features) // more parsed facts: skills, languages, hiring model
}

// queryCounter is a pgx.QueryTracer that counts the queries a pool runs.
type queryCounter struct{ n atomic.Int64 }

type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	profile *profile.Service
	svc     *Service
	user    uuid.UUID
	company uuid.UUID
	seq     int
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)

	return ctx
}

func (*queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// testPoolWith migrates this package's test database (internal/testdb) once per test binary, then empties users and
// jobs for each test, on a pool with an optional query tracer on every connection. Skips when TEST_DATABASE_URL is
// unset.
func testPoolWith(t *testing.T, tracer pgx.QueryTracer) *pgxpool.Pool {
	t.Helper()

	dsn := testdb.Migrated(t)
	ctx := context.Background()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}

	cfg.ConnConfig.Tracer = tracer

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	for _, q := range []string{
		"TRUNCATE users CASCADE", "TRUNCATE jobs CASCADE", "TRUNCATE companies CASCADE", "TRUNCATE fx_rates",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	return pool
}

func newEnv(t *testing.T) *env {
	t.Helper()

	return newEnvWith(t, nil)
}

// newEnvWith is newEnv on a pool with an optional query tracer.
func newEnvWith(t *testing.T, tracer pgx.QueryTracer) *env {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	pool := testPoolWith(t, tracer)
	e := &env{t: t, pool: pool, user: uuid.New(), company: uuid.New()}
	e.profile = profile.NewService(pool, v, 30*24*time.Hour, 24*time.Hour)
	e.svc = NewService(store.New(pool), e.profile, FixedScoring(ranker))
	e.svc.cacheNow = steppingClock() // no cache window holds by default: a test seeds between two lists

	e.exec("INSERT INTO users (id, email) VALUES ($1, $2)", e.user, "u@example.test")
	e.exec("INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', 'acme')", e.company)

	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()

	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) saveProfile(body string) {
	e.t.Helper()

	// The website form's path: it does not check the required set, so a test can hold a partial profile.
	if _, err := e.profile.PutCV(context.Background(), e.user, json.RawMessage(body), profile.SourceForm); err != nil {
		e.t.Fatalf("PutCV: %v", err)
	}
}

// seed stores one job with parsed features and returns its id.
func (e *env) seed(s jobSpec) uuid.UUID {
	e.t.Helper()

	e.seq++
	id := uuid.New()
	s.workMode = orDefault(s.workMode, "remote")
	s.seniority = orDefault(s.seniority, "senior")
	s.status = orDefault(s.status, "open")

	if s.eligibility.Status == "" {
		s.eligibility = geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}}
	}

	facts := parse.Features{
		WorkMode: parse.Field{Value: s.workMode}, Seniority: parse.Field{Value: s.seniority}, Salary: s.salary,
	}
	if s.features != nil {
		s.features(&facts)
	}

	features, _ := json.Marshal(facts)
	eligibility, _ := json.Marshal(s.eligibility)
	source := fmt.Sprintf(`{"name":"Greenhouse","type":"ats","url":"https://example.test/%s",`+
		`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`, id)

	var posted any
	if !s.postedAt.IsZero() {
		posted = s.postedAt
	}

	e.exec(`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status, posted_at)
		VALUES ($1, $2, 'greenhouse', $3, $4, $5, $6, 'h', $7, $8)`,
		id, e.company, fmt.Sprint(e.seq), "https://example.test/"+id.String(), s.title, s.summary, s.status, posted)
	e.exec(`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version, parsed_at)
		VALUES ($1, $2, $3, $4, 'r1', now())`, id, features, eligibility, source)

	return id
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}

	return v
}

func (e *env) userJobRows() int {
	e.t.Helper()

	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM user_jobs").Scan(&n); err != nil {
		e.t.Fatal(err)
	}

	return n
}

func ids(p Page) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(p.Items))
	for _, it := range p.Items {
		out = append(out, it.ID)
	}

	return out
}

func (e *env) list(q Query) Page {
	e.t.Helper()

	p, err := e.svc.List(context.Background(), e.user, q)
	if err != nil {
		e.t.Fatalf("List: %v", err)
	}

	return p
}

// seedMix stores five jobs: two good ones of different quality, an on-site one (filtered), a closed one and
// one the user discarded.
func (e *env) seedMix() (best, other, onsite, closed, discarded uuid.UUID) {
	best = e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres on AWS"})
	other = e.seed(jobSpec{title: "Senior Frontend Engineer", summary: "React and Go"})
	onsite = e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go", workMode: "onsite"})
	closed = e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go", status: "closed"})
	discarded = e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres"})
	e.exec(
		"INSERT INTO user_jobs (user_id, job_id, status) VALUES ($1, $2, 'discarded')",
		e.user,
		discarded,
	)

	return best, other, onsite, closed, discarded
}

// US2: filtered, closed and discarded jobs are absent, order follows the score, every item has its source.
func TestList_RanksAndFilters(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	best, other, _, _, _ := e.seedMix()
	page := e.list(Query{})

	if got := ids(page); !slices.Equal(got, []uuid.UUID{best, other}) {
		t.Fatalf("list = %v, want [best other] = [%v %v]", got, best, other)
	}

	if page.Items[0].Analysis.Score <= page.Items[1].Analysis.Score {
		t.Errorf(
			"scores %d, %d are not in descending order",
			page.Items[0].Analysis.Score,
			page.Items[1].Analysis.Score,
		)
	}

	for _, it := range page.Items {
		var src map[string]string
		if json.Unmarshal(it.Source, &src) != nil || slices.ContainsFunc(
			[]string{
				"name",
				"type",
				"url",
				"attribution",
				"retrieved_at",
			},
			func(k string) bool { return src[k] == "" },
		) {
			t.Errorf("item %v has an incomplete source: %s", it.ID, it.Source)
		}

		if it.Company != "Acme" {
			t.Errorf("company = %q, want Acme", it.Company)
		}

		sum := 0
		for _, c := range it.Analysis.Components {
			sum += c.Points
		}

		if len(it.Analysis.Components) != 6 || sum != it.Analysis.Score {
			t.Errorf("breakdown %+v does not add up to score %d", it.Analysis.Components, it.Analysis.Score)
		}
	}

	if n := e.userJobRows(); n != 1 { // only the discard row the test inserted
		t.Errorf("user_jobs has %d rows, want the 1 the test made: the service must write nothing", n)
	}
}

// US3: the analysis of a job opened by id equals the one in the list; a filtered job is still returned.
func TestGet_SameAnalysisAsTheList(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	best, _, onsite, closed, discarded := e.seedMix()

	for _, it := range e.list(Query{}).Items {
		got, err := e.svc.Get(context.Background(), e.user, it.ID, "")
		if err != nil {
			t.Fatalf("Get(%v): %v", it.ID, err)
		}

		if !reflect.DeepEqual(got.Analysis, it.Analysis) || got.Title != it.Title ||
			string(got.Source) != string(it.Source) {
			t.Errorf("Get and List disagree for %v:\n%+v\n%+v", it.ID, got, it)
		}
	}

	for name, id := range map[string]uuid.UUID{"on-site": onsite, "discarded": discarded} {
		got, err := e.svc.Get(context.Background(), e.user, id, "")
		if err != nil {
			t.Fatalf("Get(%s): %v", name, err)
		}

		if got.Analysis.Score != 0 || got.Analysis.Excluded == "" || got.Analysis.Why == "" || len(got.Source) == 0 {
			t.Errorf("%s job: analysis %+v, want score 0, a named filter, a why and its source", name, got.Analysis)
		}
	}

	if _, err := e.svc.Get(context.Background(), e.user, closed, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("closed job: %v, want ErrNotFound", err)
	}

	if _, err := e.svc.Get(context.Background(), e.user, uuid.New(), ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job: %v, want ErrNotFound", err)
	}

	if _, err := e.svc.Get(context.Background(), e.user, best, ""); err != nil {
		t.Errorf("Get(best): %v", err)
	}
}

func TestListAndGet_NoProfileIsAnError(t *testing.T) {
	e := newEnv(t)
	id := e.seed(jobSpec{title: "Senior Backend Engineer"})

	if _, err := e.svc.List(context.Background(), e.user, Query{}); !errors.Is(err, ErrProfileRequired) {
		t.Errorf("List without a profile = %v, want ErrProfileRequired", err)
	}

	if _, err := e.svc.Get(context.Background(), e.user, id, ""); !errors.Is(err, ErrProfileRequired) {
		t.Errorf("Get without a profile = %v, want ErrProfileRequired", err)
	}
}

// Cursor pages must cover every item exactly once, in order, for every sort.
func TestList_CursorPagesCoverEveryItemOnce(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	for i := range 7 {
		pay := parse.Salary{}
		if i%2 == 0 {
			amount := float64(50000 + 1000*(i/2)) // ties on purpose: i = 0 and 1 share nothing, 2 and 3 do not
			pay = parse.Salary{Min: &amount, Max: &amount, Currency: "USD", Period: "year", Basis: "gross"}
		}

		e.seed(jobSpec{
			title:    "Senior Backend Engineer",
			summary:  "Go",
			salary:   pay,
			postedAt: base.Add(time.Duration(i/2) * time.Hour),
		})
	}

	for _, sortBy := range []string{SortMatch, SortNewest, SortSalary} {
		t.Run(sortBy, func(t *testing.T) {
			whole := ids(e.list(Query{Sort: sortBy, Limit: MaxLimit}))
			if len(whole) != 7 {
				t.Fatalf("whole list has %d items, want 7", len(whole))
			}

			var paged []uuid.UUID

			cursor := ""
			for range 10 {
				p := e.list(Query{Sort: sortBy, Limit: 3, Cursor: cursor})
				paged = append(paged, ids(p)...)

				if cursor = p.NextCursor; cursor == "" {
					break
				}
			}

			if !slices.Equal(paged, whole) {
				t.Errorf("pages %v differ from the whole list %v", paged, whole)
			}
		})
	}
}

func TestList_SortOrders(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	pay := func(a float64) parse.Salary {
		return parse.Salary{Min: &a, Max: &a, Currency: "USD", Period: "year", Basis: "gross"}
	}
	old := e.seed(
		jobSpec{
			title:    "Senior Backend Engineer",
			salary:   pay(90000),
			postedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	)
	recent := e.seed(
		jobSpec{
			title:    "Senior Frontend Engineer",
			salary:   pay(60000),
			postedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		},
	)
	nopay := e.seed(jobSpec{title: "Senior Data Engineer", postedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)})

	if got := ids(e.list(Query{Sort: SortNewest})); !slices.Equal(got, []uuid.UUID{recent, nopay, old}) {
		t.Errorf("newest = %v, want [recent nopay old]", got)
	}

	if got := ids(e.list(Query{Sort: SortSalary})); !slices.Equal(got, []uuid.UUID{old, recent, nopay}) {
		t.Errorf("salary = %v, want highest first and unknown last", got)
	}

	if got := ids(e.list(Query{Sort: SortMatch})); got[0] != old { // title overlap with "Backend Engineer"
		t.Errorf("match = %v, want the backend job first", got)
	}
}

func TestList_Filters(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(`{"schema":"profile.v1","role_families":["engineering"],"seniority":"senior"}`)

	pay := func(a float64) parse.Salary {
		return parse.Salary{Min: &a, Max: &a, Currency: "USD", Period: "year", Basis: "gross"}
	}
	remote := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go", workMode: "remote", salary: pay(90000)})
	hybrid := e.seed(
		jobSpec{title: "Senior Frontend Engineer", summary: "React", workMode: "hybrid", salary: pay(40000)},
	)
	unknown := e.seed(
		jobSpec{title: "Senior Data Engineer", summary: "Spark", workMode: "unknown", seniority: "unknown"},
	)
	staff := e.seed(
		jobSpec{title: "Staff Platform Engineer", summary: "Go Google", seniority: "staff", workMode: "remote"},
	)
	e.exec("INSERT INTO user_jobs (user_id, job_id, status) VALUES ($1, $2, 'saved')", e.user, hybrid)
	e.exec("INSERT INTO user_jobs (user_id, job_id, status) VALUES ($1, $2, 'applied')", e.user, remote)

	tests := []struct {
		name string
		q    Query
		want []uuid.UUID
	}{
		{"no filter", Query{}, []uuid.UUID{remote, hybrid, unknown, staff}},
		{"work mode keeps unknown", Query{WorkModes: []string{"hybrid"}}, []uuid.UUID{hybrid, unknown}},
		{"seniority keeps unknown", Query{Seniorities: []string{"staff"}}, []uuid.UUID{unknown, staff}},
		{"min salary keeps unknown", Query{MinSalary: intp(50000)}, []uuid.UUID{remote, unknown, staff}},
		{"has salary drops unknown", Query{HasSalary: true}, []uuid.UUID{remote, hybrid}},
		{"has salary with a minimum", Query{HasSalary: true, MinSalary: intp(50000)}, []uuid.UUID{remote}},
		{"q matches whole words", Query{Q: "go"}, []uuid.UUID{remote, staff}},
		{"q needs every word", Query{Q: "go platform"}, []uuid.UUID{staff}},
		{"q is not a substring match", Query{Q: "goo"}, nil},
		{"saved", Query{Status: StatusSaved}, []uuid.UUID{hybrid}},
		{"new", Query{Status: StatusNew}, []uuid.UUID{unknown, staff}},
		{"only new", Query{OnlyNew: true}, []uuid.UUID{unknown, staff}},
		{"all", Query{Status: "all"}, []uuid.UUID{remote, hybrid, unknown, staff}},
		{"min score above everything", Query{MinScore: 101}, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ids(e.list(tc.q))
			slices.SortFunc(got, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })

			want := slices.Clone(tc.want)
			slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })

			if !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func intp(i int) *int { return &i }

func TestList_BadCursor(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	e.seed(jobSpec{title: "Senior Backend Engineer"})

	for _, cursor := range []string{"not-a-cursor", "e30"} { // e30 is base64 of {}: right shape, wrong sort
		if _, err := e.svc.List(context.Background(), e.user, Query{Cursor: cursor}); !errors.Is(err, ErrBadCursor) {
			t.Errorf("cursor %q: %v, want ErrBadCursor", cursor, err)
		}
	}

	// A cursor from one sort order is refused by another.
	for range 3 {
		e.seed(jobSpec{title: "Senior Backend Engineer"})
	}

	p := e.list(Query{Limit: 1, Sort: SortMatch})
	if _, err := e.svc.List(
		context.Background(),
		e.user,
		Query{Sort: SortNewest, Cursor: p.NextCursor},
	); !errors.Is(
		err,
		ErrBadCursor,
	) {
		t.Errorf("a match cursor on the newest order: %v, want ErrBadCursor", err)
	}
}

func TestList_LimitIsClamped(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	for range DefaultLimit + 2 {
		e.seed(jobSpec{title: "Senior Backend Engineer"})
	}

	if n := len(e.list(Query{}).Items); n != DefaultLimit {
		t.Errorf("default page has %d items, want %d", n, DefaultLimit)
	}

	if n := len(e.list(Query{Limit: 100000}).Items); n != DefaultLimit+2 {
		t.Errorf("a huge limit returned %d items, want all %d", n, DefaultLimit+2)
	}
}

// NFR-001: the first page over 5,000 open jobs comes back in under a second.
func TestList_FirstPageOver5000JobsUnderASecond(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode")
	}
	// make test's parallel step (packages and the website build at once) sets this, then times the test alone
	// right after: one wall-clock sample on a saturated CPU measures the load, not the query (v0-32).
	if os.Getenv("SKIP_TIMING_TESTS") != "" {
		t.Skip("SKIP_TIMING_TESTS is set: make test times this test alone after the parallel run")
	}

	e := newEnv(t)
	e.saveProfile(defaultProfile)

	e.exec(`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
		SELECT gen_random_uuid(), $1, 'greenhouse', g::text, 'https://example.test/bulk/' || g,
		       'Senior Backend Engineer ' || g,
		       'We use Go, Postgres and Kubernetes on AWS. ' || repeat('Lorem ipsum. ', 30), 'h', 'open'
		FROM generate_series(1, 5000) AS g`, e.company)
	e.exec(`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
		SELECT id,
		       $1::jsonb, $2::jsonb, $3::jsonb, 'r1'
		FROM jobs WHERE url LIKE 'https://example.test/bulk/%'`,
		`{"work_mode":{"value":"remote"},"seniority":{"value":"senior"},"salary":{},"red_flags":[]}`,
		`{"countries":["CL"],"regions":[],"work_mode":"remote","status":"eligible","reasons":[]}`,
		`{"name":"Greenhouse","type":"ats","url":"https://example.test","attribution":"x",`+
			`"retrieved_at":"2026-12-05T10:00:00Z"}`)

	start := time.Now()
	page := e.list(Query{})

	if took := time.Since(start); took > time.Second {
		t.Errorf("first page over 5000 jobs took %v, want under 1s", took)
	}

	if len(page.Items) != DefaultLimit || page.NextCursor == "" {
		t.Errorf("page = %d items, cursor %q", len(page.Items), page.NextCursor)
	}

	// The timed call ranked every one of the 5,000 jobs, not a shortcut over fewer.
	if page.Total != 5000 {
		t.Errorf("page.Total = %d, want 5000: the timed call must cover every job", page.Total)
	}
}

// A job the active settings skip (v0-09) never reaches a user: absent from the list and not found by id.
func TestListAndGet_SkippedJobIsHidden(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	best, other, _, _, _ := e.seedMix()
	e.exec(`UPDATE jobs SET skip_reason = '{"reason": "test"}' WHERE id = $1`, best)

	if got := ids(e.list(Query{})); !slices.Equal(got, []uuid.UUID{other}) {
		t.Errorf("list = %v, want only %v (the skipped job hidden)", got, other)
	}

	if _, err := e.svc.Get(context.Background(), e.user, best, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(skipped) = %v, want ErrNotFound", err)
	}
}

// seedUnknownLocation stores the four postings of the v0-33 report, whose location the rules read as unknown, and
// one control that is open to Colombia. It returns the four ids and the control's.
func (e *env) seedUnknownLocation() (four []uuid.UUID, control uuid.UUID) {
	e.t.Helper()

	unknown := geo.Eligibility{Status: geo.StatusUnknown}
	for _, title := range []string{
		"Staff Software Engineer", "Sr. People Partner", "Senior People Project Manager", "Sr. Communications Manager",
	} {
		four = append(four, e.seed(jobSpec{title: title, eligibility: unknown, workMode: "unknown"}))
	}

	control = e.seed(jobSpec{
		title:       "Senior Backend Engineer",
		summary:     "Go and Postgres",
		eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}},
	})

	return four, control
}

// v0-33 (FR-009): the ranked feed lists only jobs known to be open to the user's country.
func TestList_HidesUnknownEligibilityForAUserWithACountry(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(colombiaProfile)

	four, control := e.seedUnknownLocation()

	// Open to CO with no stated work mode: an unknown work mode never hides a job, even for a Remote-only profile.
	noMode := e.seed(jobSpec{
		title: "Senior Backend Engineer", summary: "Go", workMode: "unknown",
		eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CO"}},
	})

	got := ids(e.list(Query{}))
	if len(got) != 2 || !slices.Contains(got, control) || !slices.Contains(got, noMode) {
		t.Fatalf(
			"list = %v, want the two jobs open to CO (%v, %v); the four unknown ones are %v",
			got,
			control,
			noMode,
			four,
		)
	}
}

// A user with no country is not filtered on eligibility (and a profile with no work modes not on mode).
func TestList_KeepsUnknownEligibilityForAUserWithoutACountry(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(`{"schema":"profile.v1","role_families":["engineering"],"seniority":"senior"}`)

	four, control := e.seedUnknownLocation()

	got := ids(e.list(Query{}))
	for _, id := range append(four, control) {
		if !slices.Contains(got, id) {
			t.Errorf("list = %v, missing %v", got, id)
		}
	}
}

// My applications (an application_status query) still lists the hidden jobs once saved, and so does the job page.
func TestList_StatusFilterAndGetStillShowUnknownEligibility(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(colombiaProfile)

	four, _ := e.seedUnknownLocation()
	for _, id := range four {
		if err := e.svc.SetStatus(context.Background(), e.user, id, "saved", nil); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
	}

	got := ids(e.list(Query{ApplicationStatuses: []string{"saved"}}))
	for _, id := range four {
		if !slices.Contains(got, id) {
			t.Errorf("application_status=saved = %v, missing %v", got, id)
		}
	}

	item, err := e.svc.Get(context.Background(), e.user, four[0], "")
	if err != nil || item.ID != four[0] {
		t.Fatalf("Get = %v, %v; want the job", item.ID, err)
	}

	if item.Analysis.Excluded != match.FilterEligibility {
		t.Errorf(
			"Get excluded = %q, want %q (score 0, the why names the filter)",
			item.Analysis.Excluded,
			match.FilterEligibility,
		)
	}
}

// F18: a user-added job is shown to its owner whatever its eligibility.
func TestList_UserAddedJobWithUnknownEligibilityIsStillListed(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(colombiaProfile)

	added := e.addJob(e.user, addedSpec{title: "Senior Backend Engineer"})
	e.exec(`UPDATE added_jobs SET eligibility_json = '{"status":"unknown"}'::jsonb, features_json =
		jsonb_set(features_json, '{work_mode,value}', '"unknown"') WHERE id = $1`, added)

	if got := ids(e.list(Query{})); !slices.Contains(got, added) {
		t.Fatalf("list = %v, want the user-added job %v", got, added)
	}
}

// Regression (v0-36): the website saved work_modes ["on_site"] through PUT /v1/me/preferences, jobs carry "onsite", so
// an on-site job never matched and was filtered out. The write now stores the canonical form and the job is listed
// and ranked as matching the work mode.
func TestList_OnSiteSpelledOnSiteMatchesAnOnsiteJob(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	onsite := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go Postgres", workMode: "onsite"})

	if slices.Contains(ids(e.list(Query{})), onsite) {
		t.Fatalf("an on-site job is listed for a remote-only profile: the control of this test is broken")
	}

	if _, err := e.profile.PutPreferences(context.Background(), e.user,
		json.RawMessage(`{"work_modes":["on_site"]}`)); err != nil {
		t.Fatalf("PutPreferences: %v", err)
	}

	page := e.list(Query{})
	if !slices.Contains(ids(page), onsite) {
		t.Fatalf("the on-site job is not listed for a profile with work mode on_site: %v", ids(page))
	}

	for _, it := range page.Items {
		if it.ID == onsite && (it.Analysis.Excluded != "" || it.Analysis.Score == 0) {
			t.Errorf("the on-site job is not ranked as a match: %+v", it.Analysis)
		}
	}
}

// steppingClock is a cache clock that reads a minute later every time, so no TTL (markTTL, dataTTL) ever holds.
func steppingClock() func() time.Time {
	var n atomic.Int64

	base := time.Now()

	return func() time.Time { return base.Add(time.Duration(n.Add(1)) * time.Minute) }
}
