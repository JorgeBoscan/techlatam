// Package reports stores job reports (F14) and lets an admin review them. A report keeps a copy of the job as it
// looked at that moment; a closed or wrong-location report also hides the job from the reporter's own lists (a
// query in internal/store, never a discard). The review half is only ever reached through /v1/admin/*.
package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Problems a report can name.
const (
	ProblemLocation  = "location"
	ProblemSalary    = "salary"
	ProblemSeniority = "seniority"
	ProblemRole      = "role"
	ProblemClosed    = "closed"
	ProblemDuplicate = "duplicate"
	ProblemOther     = "other"
)

// uniqueViolation is PostgreSQL's SQLSTATE for a duplicate key (job_reports_user_job_key).
const uniqueViolation = "23505"

// Outcomes an admin can close a group with; they are also the stored statuses.
const (
	OutcomeResolved    = "resolved"
	OutcomeNotAProblem = "not_a_problem"
	statusOpen         = "open"
)

// Limits: the groups one admin list returns, and the job text kept in a snapshot (the same limits the API puts on
// a job).
const (
	maxGroups           = 200
	maxSnapshotTitle    = 300
	maxSnapshotCompany  = 200
	maxSnapshotLocation = 200
)

// Problems lists every problem a report can name.
var Problems = []string{
	ProblemLocation, ProblemSalary, ProblemSeniority, ProblemRole, ProblemClosed, ProblemDuplicate, ProblemOther,
}

var (
	// ErrInvalid means the problem is not valid.
	ErrInvalid = errors.New("reports: invalid report")
	// ErrLimit means the user already filed the day's cap of reports.
	ErrLimit = errors.New("reports: daily limit reached")
	// ErrAlreadyReported means the user already reported this job: one report per user per job.
	ErrAlreadyReported = errors.New("reports: job already reported by this user")
	// ErrNoReports means the job has no open report to close.
	ErrNoReports = errors.New("reports: no open reports on this job")
)

// Filed is the answer to a new report: its id, and whether the job now leaves the reporter's lists.
type Filed struct {
	ID     uuid.UUID
	Hidden bool
}

// Group is every report in one status family on one job, as an admin sees it. Snapshot is the job at the latest
// report; JobNow is the job today, nil when it no longer exists. Both are JSON objects.
type Group struct {
	JobID           uuid.UUID
	Title, Company  string
	Problem, Status string
	Reports         int
	FirstReportedAt time.Time
	Snapshot        json.RawMessage
	JobNow          json.RawMessage
}

// snapshot is the job as it looked at report time. The analysis keeps the score, the components and the skills
// summary but never the why line, which names the reporter's own profile terms: an admin never sees a profile.
type snapshot struct {
	Title       string          `json:"title"`
	Company     string          `json:"company"`
	Location    string          `json:"location"`
	Source      json.RawMessage `json:"source"`
	Features    parse.Features  `json:"features"`
	Eligibility json.RawMessage `json:"eligibility"`
	Analysis    analysis        `json:"analysis"`
}

// analysis is analysis.v1 without its why line.
type analysis struct {
	Score      int         `json:"score"`
	Confidence string      `json:"confidence"`
	Components []component `json:"components"`
	Skills     *skills     `json:"skills,omitempty"`
}

type component struct {
	Key    string `json:"key"`
	Points int    `json:"points"`
	Max    int    `json:"max"`
	State  string `json:"state"`
}

type skills struct {
	Matched int      `json:"matched"`
	Total   int      `json:"total"`
	Missing []string `json:"missing"`
}

// DB is what the service needs from the database; *pgxpool.Pool implements it.
type DB interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// JobReader reads the job a report is about, as the reporter sees it. *jobs.Service implements it.
type JobReader interface {
	Get(ctx context.Context, userID, jobID uuid.UUID, locale string) (jobs.Item, error)
}

// GlobalSource gives the active settings' global block (the daily cap). *settings.AuthSource implements it.
type GlobalSource interface {
	ActiveGlobal(ctx context.Context) (settings.Global, error)
}

// Service files and reviews reports.
type Service struct {
	db       DB
	jobs     JobReader
	settings GlobalSource
	now      func() time.Time
}

// NewService builds a Service.
func NewService(db DB, j JobReader, g GlobalSource) *Service {
	return &Service{db: db, jobs: j, settings: g, now: time.Now}
}

// Hides says whether a problem removes the job from the reporter's own lists. It mirrors the condition in
// ListRankableJobs (internal/store/queries/12_profile_ranking.sql).
func Hides(problem string) bool { return problem == ProblemClosed || problem == ProblemLocation }

// File stores a report with a snapshot of the job. The user needs a profile (ErrProfileRequired), the job must
// exist and still be open (jobs.Get answers ErrNotFound for a job that is gone or already closed, so a job
// that is closed in the database cannot be reported), and the user must be under the day's cap (settings
// reports_per_day, default 20), the same for every role. A second report by the same user on the same job is
// ErrAlreadyReported (the unique index decides, so two racing requests cannot both get in); it stores nothing, so
// it does not count against the cap.
func (s *Service) File(ctx context.Context, userID, jobID uuid.UUID, problem string) (Filed, error) {
	if !slices.Contains(Problems, problem) {
		return Filed{}, ErrInvalid
	}

	item, err := s.jobs.Get(ctx, userID, jobID, "en")
	if err != nil {
		return Filed{}, err
	}

	snap, err := json.Marshal(snapshotOf(item))
	if err != nil {
		return Filed{}, fmt.Errorf("reports: encoding the snapshot: %w", err)
	}

	id, err := s.insertUnderCap(ctx, store.CreateJobReportParams{
		ID: pgtype.UUID{Bytes: uuid.New(), Valid: true}, UserID: pgtype.UUID{Bytes: userID, Valid: true},
		JobID: pgtype.UUID{Bytes: jobID, Valid: true}, Problem: problem, ParsedSnapshotJson: snap,
	})
	if err != nil {
		return Filed{}, err
	}

	return Filed{ID: id, Hidden: Hides(problem)}, nil
}

// insertUnderCap counts and inserts in one transaction holding a lock on the user's row, so two reports of one user
// at the cap cannot both pass: the user must have filed fewer than the day's cap in the last 24 hours.
func (s *Service) insertUnderCap(ctx context.Context, p store.CreateJobReportParams) (uuid.UUID, error) {
	g, err := s.settings.ActiveGlobal(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("reports: reading the daily cap: %w", err)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("reports: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q := store.New(tx)

	if err = q.LockUser(ctx, p.UserID); err != nil {
		return uuid.Nil, fmt.Errorf("reports: locking the user: %w", err)
	}

	n, err := q.CountUserReportsSince(ctx, store.CountUserReportsSinceParams{
		UserID: p.UserID, CreatedAt: pgtype.Timestamptz{Time: s.now().Add(-24 * time.Hour), Valid: true},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("reports: counting the day's reports: %w", err)
	}

	if int(n) >= g.ReportCap() {
		return uuid.Nil, ErrLimit
	}

	id, err := q.CreateJobReport(ctx, p)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return uuid.Nil, ErrAlreadyReported
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("reports: storing the report: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("reports: commit: %w", err)
	}

	return id.Bytes, nil
}

func snapshotOf(it jobs.Item) snapshot {
	elig := it.EligibilityJSON
	if len(elig) == 0 {
		elig = json.RawMessage("null")
	}

	a := analysis{
		Score: it.Analysis.Score, Confidence: it.Analysis.Confidence,
		Components: make([]component, 0, len(it.Analysis.Components)),
	}

	for _, c := range it.Analysis.Components {
		a.Components = append(a.Components, component{Key: c.Key, Points: c.Points, Max: c.Max, State: c.State})
	}

	if sk := it.Analysis.Skills; sk != nil {
		a.Skills = &skills{Matched: sk.Matched, Total: sk.Total, Missing: append([]string{}, sk.Missing...)}
	}

	return snapshot{
		Title: clip(it.Title, maxSnapshotTitle), Company: clip(it.Company, maxSnapshotCompany),
		Location: clip(it.Location, maxSnapshotLocation), Source: it.Source, Features: it.Features,
		Eligibility: elig, Analysis: a,
	}
}

func clip(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}

	return s
}

// ListGroups returns the reports grouped by job: the open ones, or the resolved ones (resolved and not a
// problem). The oldest first report comes first.
func (s *Service) ListGroups(ctx context.Context, open bool) ([]Group, error) {
	statuses := []string{OutcomeResolved, OutcomeNotAProblem}
	if open {
		statuses = []string{statusOpen}
	}

	rows, err := store.New(s.db).ListReportGroups(ctx, store.ListReportGroupsParams{
		Statuses: statuses, MaxGroups: maxGroups,
	})
	if err != nil {
		return nil, fmt.Errorf("reports: listing groups: %w", err)
	}

	out := make([]Group, 0, len(rows))
	for _, r := range rows {
		out = append(out, groupOf(r))
	}

	return out, nil
}

func groupOf(r store.ListReportGroupsRow) Group {
	var snap struct{ Title, Company string }
	_ = json.Unmarshal(r.SnapshotJson, &snap) // a snapshot we wrote; unreadable gives empty names

	g := Group{
		JobID: r.JobID.Bytes, Title: snap.Title, Company: snap.Company, Problem: r.Problem, Status: r.Status,
		Reports: int(r.Reports), FirstReportedAt: r.FirstReportedAt.Time, Snapshot: r.SnapshotJson,
	}

	if g.Snapshot == nil {
		g.Snapshot = json.RawMessage("{}")
	}

	if !r.NowStatus.Valid {
		return g // the job is gone
	}

	g.Title, g.Company = clip(r.NowTitle, maxSnapshotTitle), clip(r.NowCompany, maxSnapshotCompany)
	g.JobNow, _ = json.Marshal(map[string]any{
		"title": g.Title, "company": g.Company, "location": clip(r.NowLocation, maxSnapshotLocation),
		"status": r.NowStatus.String, "source": rawOrNull(r.NowSourcesJson), "features": rawOrNull(r.NowFeaturesJson),
		"eligibility": rawOrNull(r.NowEligibilityJson),
	})

	return g
}

func rawOrNull(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}

	return raw
}

// Resolve closes every open report on a job with an outcome and writes the admin_audit row in the same
// transaction: both happen or neither does. ErrNoReports when the job has none open.
func (s *Service) Resolve(ctx context.Context, adminID, jobID uuid.UUID, outcome string) error {
	action := map[string]string{OutcomeResolved: "report.resolve", OutcomeNotAProblem: "report.dismiss"}[outcome]
	if action == "" {
		return ErrInvalid
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reports: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q := store.New(tx)

	n, err := q.ResolveJobReports(ctx, store.ResolveJobReportsParams{
		Outcome: pgtype.Text{String: outcome, Valid: true}, JobID: pgtype.UUID{Bytes: jobID, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("reports: closing the reports: %w", err)
	}

	if n == 0 {
		return ErrNoReports
	}

	details, _ := json.Marshal(map[string]int64{"reports": n}) // a map of one integer always encodes

	if _, err = q.CreateAdminAuditEntry(ctx, store.CreateAdminAuditEntryParams{
		ID: pgtype.UUID{Bytes: uuid.New(), Valid: true}, AdminUserID: pgtype.UUID{Bytes: adminID, Valid: true},
		Action: action, TargetType: "job", TargetID: pgtype.Text{String: jobID.String(), Valid: true},
		Reason: outcome, DetailsJson: details,
	}); err != nil {
		return fmt.Errorf("reports: writing the audit row: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("reports: commit: %w", err)
	}

	return nil
}

// RulesURL is the data repository's parsing rules folder on GitHub, built from the configured repository and ref
// ("owner/name", validated by the configuration). It is "" when no repository is configured. It is a link for an
// admin to open; nothing fetches it.
func RulesURL(repo, ref string) string {
	if repo == "" {
		return ""
	}

	if ref == "" {
		ref = "main"
	}

	return "https://github.com/" + repo + "/tree/" + ref + "/parsing"
}
