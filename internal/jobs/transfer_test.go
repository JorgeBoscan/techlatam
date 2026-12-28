package jobs

// v1-76: how many bytes the server receives from the database per call, and the seed that makes the number real.
//
// The counting dialer wraps every connection of a pool and adds up what the client socket reads from Postgres: what a
// hosted database bills as egress, without TLS. The seed goes through the real ingest write path (the real parser,
// gazetteer and eligibility rules over /data-sample) so the feature, eligibility and source documents have real shapes
// and sizes. `TRANSFER_MEASURE=1 go test -run TestTransferReport -v ./internal/jobs/` seeds 6,500 jobs and logs one
// line per path; the default tests seed a few hundred.

import (
	"context"
	"fmt"
	"math/rand"
	"net"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

var (
	seedRoles = []string{
		"Backend Engineer",
		"Frontend Engineer",
		"Full Stack Engineer",
		"Data Engineer",
		"DevOps Engineer",
		"Site Reliability Engineer",
		"Mobile Engineer",
		"QA Engineer",
		"Data Scientist",
		"Product Designer",
		"Product Manager",
		"Engineering Manager",
		"Customer Support Specialist",
		"Marketing Analyst",
		"Account Executive",
	}
	seedLevels = []string{"", "", "Junior ", "Senior ", "Senior ", "Staff ", "Lead ", "Principal "}
	seedPlaces = []string{
		"Sao Paulo, Brazil",
		"Brazil",
		"Mexico City, Mexico",
		"Mexico",
		"Bogota, Colombia",
		"Colombia",
		"Buenos Aires, Argentina",
		"Argentina",
		"Santiago, Chile",
		"Chile",
		"Lima, Peru",
		"Montevideo, Uruguay",
		"San Jose, Costa Rica",
		"Remote",
		"Remote",
		"Remote - LATAM",
		"Remote - LATAM",
		"Remote - Americas",
		"Worldwide",
		"Remote - US only",
		"Berlin, Germany",
		"Austin, TX, United States",
		"Toronto, Canada",
		"London, United Kingdom",
	}
	seedModes = []string{"", "remote", "remote", "hybrid", "onsite"}
	seedMoney = []struct{ cur, interval string }{
		{"USD", "per-year-salary"},
		{"BRL", "per-month-salary"},
		{"MXN", "per-month-salary"},
	}
	seedSkills = []string{
		"Go",
		"Postgres",
		"Kubernetes",
		"AWS",
		"React",
		"TypeScript",
		"Python",
		"Docker",
		"Terraform",
		"Kafka",
		"Redis",
	}
	seedSources = []string{"greenhouse", "greenhouse", "greenhouse", "lever", "getonbrd"}
	seedSent    = []string{
		"We are building a product used by thousands of teams across the region.",
		"You will design, build and run services that other engineers depend on.",
		"Our team works asynchronously and writes things down before meeting.",
		"We offer flexible hours, a learning budget and a home office stipend.",
		"Fluent English is required for daily work with colleagues in other time zones.",
		"Experience with automated testing and code review is expected.",
		"You will mentor teammates and help us decide how the system should grow.",
		"We hire people for their skills and care about a clear, respectful process.",
	}
)

// bytesIn counts what the client socket reads from Postgres.
type bytesIn struct {
	n atomic.Int64
	q queryCounter // the statements the pool ran
}

type countedConn struct {
	net.Conn
	n *atomic.Int64
}

type pathRow struct {
	path    string
	calls   int
	bytes   int64
	queries int64
	rows    int
}

// world is a seeded database and a Service whose reads are counted.
type world struct {
	t       *testing.T
	e       *env // the uncounted pool and the user with a profile
	rx      *bytesIn
	pool    *pgxpool.Pool // counted
	svc     *Service      // on the counted pool
	v       *schema.Validator
	set     *settings.Set
	setID   pgtype.UUID
	lim     source.Limits
	parsing ingest.Parsing
	now     time.Time
	posts   []seedPosting
	ids     []uuid.UUID // the rankable jobs, ordered by url
	other   uuid.UUID   // a second user with a profile
}

// seedPosting is one posting as an adapter would hand it over.
type seedPosting struct {
	raw     source.RawJob
	company pgtype.UUID
	name    string
}

func (c countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n.Add(int64(n))

	return n, err
}

func (b *bytesIn) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err //nolint:wrapcheck // a test dialer
	}

	return countedConn{Conn: conn, n: &b.n}, nil
}

// countingPool opens a second pool on the test database whose reads are counted. No idle health check, so no traffic
// runs between two readings.
func countingPool(t *testing.T, rx *bytesIn) *pgxpool.Pool {
	t.Helper()

	cfg, err := pgxpool.ParseConfig(testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	cfg.ConnConfig.DialFunc = rx.dial
	cfg.ConnConfig.Tracer = &rx.q
	cfg.HealthCheckPeriod = time.Hour
	cfg.MaxConns = 4

	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if err = pool.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}

	return pool
}

// postings builds n deterministic postings over about n/20 companies (at most 300); job-board postings get the
// discovered employer the real run records.
func (w *world) postings(n int) []seedPosting {
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // a deterministic seed, not security
	companies := min(300, max(5, n/20))
	ids := make([]pgtype.UUID, companies)

	for i := range ids {
		id := uuid.New()
		ids[i] = pgtype.UUID{Bytes: id, Valid: true}
		board := fmt.Sprintf("seed-%d", i)
		w.e.exec("INSERT INTO companies (id, name, source, board) VALUES ($1, $2, $3, $4)",
			id, fmt.Sprintf("Seed Company %d", i), seedSources[i%2*3], board)
	}

	out := make([]seedPosting, 0, n)
	for i := range n {
		out = append(out, w.posting(rng, i, ids))
	}

	return out
}

func (w *world) posting(rng *rand.Rand, i int, companies []pgtype.UUID) seedPosting {
	src := seedSources[rng.Intn(len(seedSources))]
	p := seedPosting{name: ""}

	if src != "getonbrd" {
		c := rng.Intn(len(companies))
		src = seedSources[c%2*3] // the company's own source
		p.company, p.name = companies[c], fmt.Sprintf("Seed Company %d", c)
	} else {
		p.name = fmt.Sprintf("Board Employer %d", i%40)

		c, err := ingest.RecordBoardEmployer(context.Background(), store.New(w.e.pool), src, p.name)
		if err != nil {
			w.t.Fatal(err)
		}

		p.company = c.ID
	}

	place := seedPlaces[rng.Intn(len(seedPlaces))]
	url := fmt.Sprintf("https://jobs.example.test/%s/%d", src, i)
	raw := source.RawJob{
		SourceKey:      src,
		ExternalID:     fmt.Sprint(i),
		URL:            url,
		Title:          seedLevels[rng.Intn(len(seedLevels))] + seedRoles[rng.Intn(len(seedRoles))],
		RawDescription: seedDescription(rng),
		PostedAt:       w.now.Add(-time.Duration(rng.Intn(60*24)) * time.Hour),
		Attribution: source.Attribution{
			Name:        map[bool]string{true: "Get on Board", false: "Greenhouse"}[src == "getonbrd"],
			Type:        "ats",
			URL:         url,
			RetrievedAt: w.now,
		},
		Facts: source.Facts{Locations: []string{place}, WorkMode: seedModes[rng.Intn(len(seedModes))]},
	}

	if src == "getonbrd" {
		raw.EmployerName = p.name
	}

	if rng.Intn(100) < 40 {
		c := seedMoney[rng.Intn(len(seedMoney))]
		lo := float64(1000 + rng.Intn(60)*100)
		hi := lo + float64(500+rng.Intn(40)*100)
		raw.Facts.Salary = &source.Salary{Min: &lo, Max: &hi, Currency: c.cur, Interval: c.interval}
	}

	p.raw = raw

	return p
}

// seedDescription is HTML of 200 to 3,500 characters (the excerpt cap cuts what is stored) that names a few skills.
func seedDescription(rng *rand.Rand) string {
	var b strings.Builder

	for b.Len() < 200+rng.Intn(3300) {
		fmt.Fprintf(
			&b,
			"<p>%s You will work with %s and %s.</p>",
			seedSent[rng.Intn(len(seedSent))],
			seedSkills[rng.Intn(len(seedSkills))],
			seedSkills[rng.Intn(len(seedSkills))],
		)
	}

	return b.String()
}

func (w *world) upsert(db ingest.DB, p seedPosting) {
	w.t.Helper()

	_, err := ingest.Upsert(context.Background(), db, w.v, p.company, p.raw, w.lim, w.parsing,
		ingest.WithSettings(w.set, w.setID, w.now), ingest.WithCompanyName(p.name))
	if err != nil {
		w.t.Fatalf("Upsert %s: %v", p.raw.URL, err)
	}
}

// newWorld empties the test database, activates the /data-sample settings, stores n postings through ingest.Upsert, and
// gives the user a profile, statuses, reports and added jobs, so a list has something of every kind to merge.
func newWorld(t *testing.T, n int) *world {
	t.Helper()

	e := newEnv(t)
	w := &world{t: t, e: e, rx: &bytesIn{}, now: time.Now().UTC().Truncate(time.Second)}

	var err error
	if w.v, err = schema.New(); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	sets := settings.NewStore(e.pool, w.v)

	if _, err = sets.Activate(
		ctx,
		os.DirFS("../../data-sample"),
		"local:test",
		"cli:test",
		"settings.load",
	); err != nil {
		t.Fatalf("activate sample settings: %v", err)
	}

	if w.set, w.setID, err = sets.Active(ctx); err != nil {
		t.Fatal(err)
	}

	if w.lim, err = source.LimitsFrom(w.set); err != nil {
		t.Fatal(err)
	}

	p, err := parse.Load(w.set.FS())
	if err != nil {
		t.Fatal(err)
	}

	g, err := geo.Load(w.set.FS())
	if err != nil {
		t.Fatal(err)
	}

	w.parsing = ingest.Parsing{Parser: p, Gazetteer: g, Evaluator: geo.Current()}

	for _, c := range []string{"USD", "BRL", "MXN"} {
		e.exec(
			"INSERT INTO fx_rates (date, currency, usd_rate) VALUES (current_date, $1, $2)",
			c,
			map[string]float64{"USD": 1, "BRL": 5.5, "MXN": 18}[c],
		)
	}

	w.posts = w.postings(n)
	for _, p := range w.posts {
		w.upsert(e.pool, p)
	}

	w.userState()
	w.pool = countingPool(t, w.rx)

	ranker, err := match.Load(os.DirFS("../../data-sample"), w.v)
	if err != nil {
		t.Fatal(err)
	}

	w.svc = NewService(
		store.New(w.pool),
		profile.NewService(w.pool, w.v, 30*24*time.Hour, 24*time.Hour),
		FixedScoring(ranker),
	)

	return w
}

// userState: a profile, statuses, reports (closed, location, another problem) and one added job for the user, and a
// report and an added job for another user.
func (w *world) userState() {
	t, e, ctx := w.t, w.e, context.Background()
	e.saveProfile(noCountryProfile) // no country: every ranked job passes, so every seeded state shows in the list
	w.other = e.otherUser()

	rows, err := e.pool.Query(ctx, `SELECT j.id FROM jobs j JOIN job_features f ON f.job_id = j.id
		WHERE j.status = 'open' AND j.skip_reason IS NULL AND f.rules_version IS NOT NULL ORDER BY j.url`)
	if err != nil {
		t.Fatal(err)
	}

	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}

		w.ids = append(w.ids, id)
	}

	rows.Close()

	if len(w.ids) < 20 {
		t.Fatalf("only %d rankable jobs were seeded", len(w.ids))
	}

	statuses := []string{"saved", "saved", "saved", "applied", "applied", "interview", "discarded", "discarded"}
	for i, st := range statuses {
		var reason *string
		if st == "discarded" {
			reason = str(DiscardReasons[i%len(DiscardReasons)])
		}

		if err = w.e.svc.SetStatus(ctx, e.user, w.ids[i], st, reason); err != nil {
			t.Fatal(err)
		}
	}

	for i, problem := range []string{"closed", "location", "salary_wrong"} {
		e.report(e.user, w.ids[10+i], problem)
	}

	// A row with no status ("new" again) still counts as a row: has_user_row is true and the status is invalid.
	e.exec("INSERT INTO user_jobs (user_id, job_id) VALUES ($1, $2)", e.user, w.ids[15])

	e.report(w.other, w.ids[14], "closed")
	e.addJob(e.user, addedSpec{title: "My own job", notes: "private notes"})
	e.addJob(w.other, addedSpec{title: "Someone else's job"})
}

// once runs fn once and records the bytes it read and the statements it ran.
func (w *world) once(path string, fn func() int) pathRow {
	before, queries := w.rx.n.Load(), w.rx.q.n.Load()
	rows := fn()

	return pathRow{path: path, calls: 1, bytes: w.rx.n.Load() - before, queries: w.rx.q.n.Load() - queries, rows: rows}
}

func (w *world) list(q Query) Page {
	w.t.Helper()

	p, err := w.svc.List(context.Background(), w.e.user, q)
	if err != nil {
		w.t.Fatalf("List: %v", err)
	}

	return p
}

// paths is every hot reader the mission names, in the order of the report.
func (w *world) paths() []pathRow {
	ctx, t := context.Background(), w.t
	q := store.New(w.pool)
	today := func() int { return len(w.list(Query{Limit: 20}).Items) }
	mcp := func() int {
		return len(w.list(Query{Q: "engineer", Status: "all", Limit: 10, Sort: SortMatch, Locale: ProfileLocale}).Items)
	}
	airun := func() int { return len(w.list(Query{Limit: MaxLimit, Sort: SortMatch}).Items) }
	detail := func() int {
		if _, err := w.svc.Get(ctx, w.e.user, w.ids[20], "en"); err != nil {
			t.Fatal(err)
		}

		return 1
	}
	recheck := func() int {
		tx, err := w.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		res, err := settings.Recheck(ctx, tx, w.set, w.setID, w.now)
		if err != nil {
			t.Fatal(err)
		}

		return res.JobsSkipped + res.JobsUnskipped
	}
	countries := func() int {
		if _, err := countrystats.Current(ctx, q, settings.NewStore(w.pool, w.v), w.now); err != nil {
			t.Fatal(err)
		}

		return 0
	}
	ingestPass := func() int {
		for _, p := range w.posts {
			w.upsert(w.pool, p)
		}

		for _, s := range []string{"greenhouse", "lever", "getonbrd"} {
			urls, err := q.ListOpenJobURLsBySource(ctx, store.ListOpenJobURLsBySourceParams{Source: s})
			if err != nil {
				t.Fatal(err)
			}

			_ = urls
		}

		return len(w.posts)
	}
	settingsCheck := func() int {
		if _, err := q.GetActiveSettingsSetID(ctx); err != nil {
			t.Fatal(err)
		}

		return 1
	}

	return []pathRow{
		w.once("1 Today first page, first call", today),
		w.once("1 Today first page, repeat call", today),
		w.once("1d Today first page, another user, same process", func() int {
			p, err := w.svc.List(ctx, w.other, Query{Limit: 20})
			if err != nil {
				t.Fatal(err)
			}

			return len(p.Items)
		}),
		w.once("2 MCP search, first call after Today", mcp),
		w.once("2 MCP search, repeat call", mcp),
		w.once("3 AI run read (limit 100), repeat", airun),
		w.once("4 Job detail (Get)", detail),
		w.once("5 Settings recheck (settings.Recheck, pages of 1000, rolled back)", recheck),
		w.once("6 Country stats (countrystats.Current)", countries),
		w.once("7 Ingest run, unchanged second pass (Upsert all + ListOpenJobURLsBySource x3)", ingestPass),
		w.once("1c Today first page, after the unchanged ingest pass touched every job", today),
		w.once("8 Per-request settings check (GetActiveSettingsSetID)", settingsCheck),
	}
}

// TestTransferReport logs the bytes per call of every hot path. TRANSFER_MEASURE=1 seeds 6,500 jobs.
func TestTransferReport(t *testing.T) {
	if os.Getenv("TRANSFER_MEASURE") == "" {
		t.Skip("TRANSFER_MEASURE is not set")
	}

	w := newWorld(t, measureN())

	var rankable, total int64

	_ = w.e.pool.QueryRow(context.Background(), `SELECT
		count(*) FILTER (WHERE j.status = 'open' AND j.skip_reason IS NULL AND f.rules_version IS NOT NULL),
		count(*) FROM jobs j LEFT JOIN job_features f ON f.job_id = j.id`).
		Scan(&rankable, &total)

	var tableBytes, featBytes int64

	_ = w.e.pool.QueryRow(context.Background(), `
		SELECT avg(pg_column_size(f.features_json) + pg_column_size(f.eligibility_json)
			+ pg_column_size(f.sources_json)
			+ pg_column_size(j.title) + pg_column_size(j.summary))::bigint,
		avg(pg_column_size(f.features_json))::bigint FROM jobs j JOIN job_features f ON f.job_id = j.id`).
		Scan(&tableBytes, &featBytes)

	t.Logf(
		"seed: %d jobs stored, %d rankable; avg shared payload %d bytes per job (features %d)",
		total,
		rankable,
		tableBytes,
		featBytes,
	)
	t.Log("path | calls | bytes per call (client socket, local, no TLS) | statements per call | rows")

	for _, r := range w.paths() {
		t.Logf("%s | %d | %d | %d | %d", r.path, r.calls, r.bytes, r.queries, r.rows)
	}

	w.reportMark()
	w.reportColdLoad()
	w.reportMemory()
}

// reportColdLoad logs the time of the cold read (the slim shared query, median of 5, client round trip, local) and
// that no row of it still holds an origin string.
func (w *world) reportColdLoad() {
	t, ctx, q := w.t, context.Background(), store.New(w.pool)

	took, left := make([]time.Duration, 0, 5), 0

	for range 5 {
		start := time.Now()

		rows, err := q.ListSharedRankableJobs(ctx)
		if err != nil {
			t.Fatal(err)
		}

		took = append(took, time.Since(start))

		left = 0

		for _, r := range rows {
			if strings.Contains(string(r.FeaturesJson), `"origin"`) {
				left++
			}
		}
	}

	slices.Sort(took)
	t.Logf(
		"cold read (ListSharedRankableJobs): median of 5 calls %v; %d rows still hold an origin string",
		took[2],
		left,
	)
}

// reportMark logs the server time of the change-mark query on the seeded set: the median of 20 timed calls (client
// round trip, local) and the server's own execution time from EXPLAIN (ANALYZE, BUFFERS).
func (w *world) reportMark() {
	t, ctx, q := w.t, context.Background(), store.New(w.pool)

	took := make([]time.Duration, 0, 20)

	for range 20 {
		start := time.Now()
		if _, err := q.SharedRankableJobsMark(ctx); err != nil {
			t.Fatal(err)
		}

		took = append(took, time.Since(start))
	}

	slices.Sort(took)
	t.Logf(
		"mark query: median of 20 calls %v (min %v, max %v), %d bytes per call",
		took[10],
		took[0],
		took[19],
		func() int64 {
			before := w.rx.n.Load()
			_, _ = q.SharedRankableJobsMark(ctx)

			return w.rx.n.Load() - before
		}(),
	)

	file, err := os.ReadFile("../store/queries/43_rankable_shared.sql")
	if err != nil {
		t.Fatal(err)
	}

	text := string(file)
	text = text[strings.Index(text, "-- name: SharedRankableJobsMark :one"):]
	text = text[strings.Index(text, "\n")+1:]
	text = text[:strings.Index(text, ";")]

	rows, err := w.pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+text)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var line string
		if err = rows.Scan(&line); err != nil {
			t.Fatal(err)
		}

		if strings.Contains(line, "Execution Time") || strings.Contains(line, "Planning Time") ||
			strings.Contains(line, "Buffers:") {
			t.Log("explain: " + strings.TrimSpace(line))
		}
	}
}

// reportMemory logs what holding the shared set costs a warm process: the heap after a collection with the set cached,
// minus the heap before it was first read. (Not the cache alone: the call's own result is gone by then.)
func (w *world) reportMemory() {
	var before, after runtime.MemStats

	svc := NewService(store.New(w.pool), w.svc.profiles, w.svc.scoring)

	runtime.GC()
	runtime.ReadMemStats(&before)

	if _, err := svc.List(context.Background(), w.e.user, Query{Limit: 20}); err != nil {
		w.t.Fatal(err)
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	w.t.Logf("memory: the cached shared set of %d rows holds about %d bytes of heap", len(svc.shared.rows),
		int64(after.HeapAlloc-before.HeapAlloc)) //nolint:gosec // a heap size, far below the int64 limit
	runtime.KeepAlive(svc)
}

// A repeat list on an unchanged set reads the shared set no more: one full read for any number of calls and users, and
// at most 2% of what the same call read before this mission (NFR-001: ListRankableJobs, the whole set with every job's
// text). What a repeat still reads is the caller's own state and the page's place, company, features and sources, which
// do not grow with the set, so the bound needs a set of a few hundred jobs or more: 1,000 here, 6,500 in the report.
func TestTransfer_RepeatListReadsNoSharedSetAgain(t *testing.T) {
	w := newWorld(t, 1000)

	first := w.once("first", func() int { return len(w.list(Query{Limit: 20}).Items) })
	repeat := w.once("repeat", func() int { return len(w.list(Query{Limit: 20}).Items) })

	if _, err := w.svc.List(context.Background(), w.other, Query{Limit: 20}); err != nil {
		t.Fatal(err)
	}

	if got := w.svc.shared.loads.Load(); got != 1 {
		t.Errorf("the shared set was read %d times by 3 calls of 2 users, want once", got)
	}

	old := w.once("old read path", func() int {
		rows, err := store.New(w.pool).ListRankableJobs(context.Background(), pgtype.UUID{Bytes: w.e.user, Valid: true})
		if err != nil {
			t.Fatal(err)
		}

		return len(rows)
	})

	if repeat.bytes*50 > old.bytes {
		t.Errorf(
			"a repeat list read %d bytes, the old read path %d: want at most 2%% (NFR-001)",
			repeat.bytes,
			old.bytes,
		)
	}

	t.Logf(
		"old read path %d bytes, first call %d, repeat %d (%.2f%% of the old read path, %.2f%% of the first call)",
		old.bytes,
		first.bytes,
		repeat.bytes,
		100*float64(repeat.bytes)/float64(old.bytes),
		100*float64(repeat.bytes)/float64(first.bytes),
	)
}

// measureN is the number of seeded jobs of the report: 6,500 (about what dev holds), or TRANSFER_JOBS for a quick run.
func measureN() int {
	if n, err := strconv.Atoi(os.Getenv("TRANSFER_JOBS")); err == nil && n > 0 {
		return n
	}

	return 6500
}
