package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/reports"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const reportsProfile = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
	`"seniority":"senior","skills":[{"name":"Go"},{"name":"Postgres"}],"languages":[{"code":"en","level":"B2"}],` +
	`"location":{"country":"CL"},` +
	`"work_modes":["remote"]}`

type fixedGlobal struct{ g settings.Global }

type reportsRig struct {
	t       testing.TB
	pool    *pgxpool.Pool
	svc     *reports.Service
	jobs    *jobs.Service
	company uuid.UUID
}

func (f fixedGlobal) ActiveGlobal(context.Context) (settings.Global, error) { return f.g, nil }

// newReportsRig migrates a fresh database and builds the services over it, with a daily cap of perDay reports.
func newReportsRig(t testing.TB, perDay int) *reportsRig {
	t.Helper()

	ctx := context.Background()

	dsn := freshMigrated(ctx, t)

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	profiles := profile.NewService(pool, v, 30*24*time.Hour, time.Hour)
	jobsSvc := jobs.NewService(store.New(pool), profiles, jobs.FixedScoring(ranker))
	rig := &reportsRig{
		t: t, pool: pool, jobs: jobsSvc, company: uuid.New(),
		svc: reports.NewService(pool, jobsSvc, fixedGlobal{settings.Global{ReportsPerDay: perDay}}),
	}

	rig.exec("INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', 'acme')", rig.company)

	return rig
}

func (r *reportsRig) exec(sql string, args ...any) {
	r.t.Helper()

	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		r.t.Fatalf("%s: %v", sql, err)
	}
}

func (r *reportsRig) count(sql string, args ...any) int {
	r.t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		r.t.Fatalf("%s: %v", sql, err)
	}

	return n
}

func (r *reportsRig) user() uuid.UUID {
	r.t.Helper()

	id := uuid.New()
	r.exec("INSERT INTO users (id, email) VALUES ($1, $2)", id, id.String()+"@example.test")

	if _, err := profile.NewService(r.pool, mustValidator(r.t), time.Hour, time.Hour).
		SetProfile(context.Background(), id, json.RawMessage(reportsProfile)); err != nil {
		r.t.Fatalf("SetProfile: %v", err)
	}

	return id
}

func mustValidator(t testing.TB) *schema.Validator {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	return v
}

func (r *reportsRig) job(title string) uuid.UUID {
	r.t.Helper()

	id := uuid.New()
	features, _ := json.Marshal(parse.Features{
		WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"},
		Skills: parse.Skills{Required: []parse.Field{{Value: "Go"}, {Value: "Kubernetes"}}},
	})
	eligibility, _ := json.Marshal(geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}})
	source := `{"name":"Greenhouse","type":"ats","url":"https://example.test/` + id.String() +
		`","attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`

	r.exec(`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
		VALUES ($1, $2, 'greenhouse', $3, $4, $5, 'Go on AWS', 'h', 'open')`,
		id, r.company, id.String(), "https://example.test/"+id.String(), title)
	r.exec(`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version, parsed_at)
		VALUES ($1, $2, $3, $4, 'r1', now())`, id, features, eligibility, source)

	return id
}

func (r *reportsRig) file(user, job uuid.UUID, problem string) reports.Filed {
	r.t.Helper()

	got, err := r.svc.File(context.Background(), user, job, problem)
	if err != nil {
		r.t.Fatalf("File(%s): %v", problem, err)
	}

	return got
}

// FR-006: the stored snapshot is the job at report time, whatever happens to the job afterwards.
func TestReports_SnapshotEqualsTheJobAtReportTime(t *testing.T) {
	r := newReportsRig(t, 20)
	user, job := r.user(), r.job("Senior Backend Engineer")

	item, err := r.jobs.Get(context.Background(), user, job, "en")
	if err != nil {
		t.Fatal(err)
	}

	filed := r.file(user, job, reports.ProblemSalary)
	if filed.Hidden {
		t.Error("a salary report is hidden; only closed and location hide the job")
	}

	r.exec("UPDATE jobs SET title = 'Something else entirely' WHERE id = $1", job) // the job changes later

	var raw []byte
	if err = r.pool.QueryRow(context.Background(),
		"SELECT parsed_snapshot_json FROM job_reports WHERE id = $1", filed.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}

	var snap struct {
		Title    string          `json:"title"`
		Company  string          `json:"company"`
		Source   json.RawMessage `json:"source"`
		Analysis struct {
			Score int `json:"score"`
		} `json:"analysis"`
		Features parse.Features `json:"features"`
	}
	if err = json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}

	if snap.Title != "Senior Backend Engineer" || snap.Company != "Acme" ||
		snap.Analysis.Score != item.Analysis.Score ||
		len(snap.Features.Skills.Required) != 2 ||
		string(snap.Source) != string(item.Source) {
		t.Errorf("snapshot = %s", raw)
	}

	var status string
	if err = r.pool.QueryRow(context.Background(),
		"SELECT status FROM job_reports WHERE id = $1", filed.ID).Scan(&status); err != nil ||
		status != "open" {
		t.Errorf("status = %q, err = %v", status, err)
	}
}

// The admin list counts reports, not users; resolving one job's group leaves another job's open.
func TestReports_GroupsCountReportsAndResolveClosesOnlyOneJob(t *testing.T) {
	ctx := context.Background()
	r := newReportsRig(t, 20)
	a, b := r.user(), r.user()
	jobA, jobB := r.job("Job A"), r.job("Job B")

	c := r.user()

	r.file(a, jobA, reports.ProblemSalary)
	r.file(c, jobA, reports.ProblemSalary)
	r.file(b, jobA, reports.ProblemRole)
	r.file(b, jobB, reports.ProblemClosed)

	groups, err := r.svc.ListGroups(ctx, true)
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups = %+v, %v", groups, err)
	}

	if g := groups[0]; g.JobID != jobA || g.Reports != 3 || g.Problem != reports.ProblemSalary || g.JobNow == nil ||
		g.Title != "Job A" {
		t.Errorf("group A = %+v", g)
	}

	admin := r.user()
	if err = r.svc.Resolve(ctx, admin, jobA, reports.OutcomeResolved); err != nil {
		t.Fatal(err)
	}

	if open, _ := r.svc.ListGroups(ctx, true); len(open) != 1 || open[0].JobID != jobB {
		t.Errorf("open groups after resolving A = %+v", open)
	}

	if done, _ := r.svc.ListGroups(
		ctx,
		false,
	); len(done) != 1 || done[0].JobID != jobA ||
		done[0].Status != "resolved" {
		t.Errorf("resolved groups = %+v", done)
	}

	if err = r.svc.Resolve(ctx, admin, jobA, reports.OutcomeResolved); !errors.Is(err, reports.ErrNoReports) {
		t.Errorf("resolving a group twice: %v, want ErrNoReports", err)
	}
}

// FR-012: resolving writes one audit row, in the same transaction; a failing audit write leaves the reports open.
func TestReports_ResolveAuditsInTheSameTransaction(t *testing.T) {
	ctx := context.Background()
	r := newReportsRig(t, 20)
	user, job := r.user(), r.job("Job A")
	r.file(user, job, reports.ProblemOther)

	// An admin id that is not a user makes the audit insert fail (foreign key): the update must roll back with it.
	if err := r.svc.Resolve(ctx, uuid.New(), job, reports.OutcomeResolved); err == nil {
		t.Fatal("Resolve with an audit failure succeeded")
	}

	if n := r.count("SELECT count(*) FROM job_reports WHERE status = 'open'"); n != 1 {
		t.Errorf("open reports = %d after a failed audit, want 1: the update was not rolled back", n)
	}

	admin := r.user()
	if err := r.svc.Resolve(ctx, admin, job, reports.OutcomeNotAProblem); err != nil {
		t.Fatal(err)
	}

	var action, target, reason string
	if err := r.pool.QueryRow(ctx, "SELECT action, target_id, reason FROM admin_audit WHERE admin_user_id = $1", admin).
		Scan(&action, &target, &reason); err != nil || action != "report.dismiss" || target != job.String() ||
		reason != "not_a_problem" {
		t.Errorf("audit row = %q %q %q, %v", action, target, reason, err)
	}

	if n := r.count("SELECT count(*) FROM admin_audit"); n != 1 {
		t.Errorf("audit rows = %d, want 1", n)
	}
}

func TestReports_DailyCapAndAccountDeletion(t *testing.T) {
	r := newReportsRig(t, 2)
	user, other, job := r.user(), r.user(), r.job("Job A")

	job2, job3 := r.job("Job B"), r.job("Job C")

	r.file(user, job, reports.ProblemSalary)
	r.file(user, job2, reports.ProblemRole)

	if _, err := r.svc.File(
		context.Background(),
		user,
		job3,
		reports.ProblemOther,
	); !errors.Is(
		err,
		reports.ErrLimit,
	) {
		t.Errorf("third report: %v, want ErrLimit", err)
	}

	r.file(other, job, reports.ProblemOther) // the cap is per user

	r.exec("DELETE FROM users WHERE id = $1", user)

	if n := r.count("SELECT count(*) FROM job_reports"); n != 1 {
		t.Errorf("reports after deleting the user = %d, want only the other user's", n)
	}
}

// One report per user per job (data integrity): the second report by the same user is refused with
// ErrAlreadyReported by the database's unique index, a different user can still report the job, and the refused
// one does not use up the daily cap.
func TestReports_OnePerUserPerJob(t *testing.T) {
	ctx := context.Background()
	r := newReportsRig(t, 2)
	user, other, job, job2 := r.user(), r.user(), r.job("Job A"), r.job("Job B")

	r.file(user, job, reports.ProblemSalary)

	if _, err := r.svc.File(ctx, user, job, reports.ProblemRole); !errors.Is(err, reports.ErrAlreadyReported) {
		t.Fatalf("second report on the same job: %v, want ErrAlreadyReported", err)
	}

	r.file(other, job, reports.ProblemRole) // a different user reports the same job

	if n := r.count("SELECT count(*) FROM job_reports WHERE job_id = $1", job); n != 2 {
		t.Errorf("reports on the job = %d, want one per user", n)
	}

	r.file(user, job2, reports.ProblemRole) // the refused repeat used no cap: this is the user's second of 2

	got, err := r.jobs.Get(ctx, user, job, "en")
	if err != nil || got.ReportedAt == nil {
		t.Errorf("job for the reporter: ReportedAt = %v, err = %v, want the report date", got.ReportedAt, err)
	}

	if got, err = r.jobs.Get(ctx, r.user(), job, "en"); err != nil || got.ReportedAt != nil {
		t.Errorf("job for someone else: ReportedAt = %v, err = %v, want none", got.ReportedAt, err)
	}
}

func TestReports_UnknownJobIsNotFound(t *testing.T) {
	r := newReportsRig(t, 20)

	if _, err := r.svc.File(
		context.Background(),
		r.user(),
		uuid.New(),
		reports.ProblemSalary,
	); !errors.Is(
		err,
		jobs.ErrNotFound,
	) {
		t.Errorf("err = %v, want jobs.ErrNotFound", err)
	}
}

// The daily cap holds under concurrency: parallel reports by one user on different jobs never pass it together.
func TestReports_DailyCapHoldsUnderParallelReports(t *testing.T) {
	const parallel = 20

	r := newReportsRig(t, 1)
	user := r.user()

	jobIDs := make([]uuid.UUID, parallel)
	for i := range jobIDs {
		jobIDs[i] = r.job("Job")
	}

	var wg sync.WaitGroup

	start := make(chan struct{})

	for _, job := range jobIDs {
		wg.Go(func() {
			<-start

			_, _ = r.svc.File(context.Background(), user, job, reports.ProblemOther)
		})
	}

	close(start)
	wg.Wait()

	if n := r.count("SELECT count(*) FROM job_reports WHERE user_id = $1", user); n != 1 {
		t.Errorf("reports stored with a cap of 1 = %d, want 1", n)
	}
}
