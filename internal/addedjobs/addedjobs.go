package addedjobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// ParsingSource returns the rules that read a job's fields: the parser and the places of the active settings set.
type ParsingSource func(ctx context.Context) (ingest.Parsing, error)

// Service adds a user's own jobs (F18). It validates the link by shape alone, applies the limits, reads the
// user's fields once with the rules a posting is read with, and stores the result in added_jobs. Nothing here opens
// the link or calls a model.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	jobs    *jobs.Service
	policy  limits.Policy
	parsing ParsingSource
	schemas *schema.Validator
	now     func() time.Time
}

// row is what one add stores.
type row struct {
	in                    Input
	domain                string
	features, eligibility []byte
}

// New builds the service. jobsSvc ranks the stored job for the answer.
func New(
	pool *pgxpool.Pool, jobsSvc *jobs.Service, policy limits.Policy, parsing ParsingSource, v *schema.Validator,
) *Service {
	return &Service{
		pool: pool, q: store.New(pool), jobs: jobsSvc, policy: policy, parsing: parsing, schemas: v, now: time.Now,
	}
}

// Add validates, limits, parses and stores one job for userID, and returns it as the owner sees it. admin is true
// only for an admin's website session; a personal token is never admin. A user with no profile (or no scoring data
// yet) still adds: the job comes back without a score.
func (s *Service) Add(ctx context.Context, userID uuid.UUID, admin bool, in Input) (jobs.Item, error) {
	clean, domain, err := validate(in)
	if err != nil {
		return jobs.Item{}, err
	}

	parsing, err := s.parsing(ctx)
	if err != nil {
		return jobs.Item{}, fmt.Errorf("added job: reading the parsing rules: %w", err)
	}

	features, eligibility := parsing.InterpretUserFields(
		s.schemas,
		clean.Title,
		clean.Location,
		clean.Salary,
		clean.Notes,
	)

	id, err := s.insert(
		ctx,
		userID,
		admin,
		row{in: clean, domain: domain, features: features, eligibility: eligibility},
	)
	if err != nil {
		return jobs.Item{}, err
	}

	item, err := s.jobs.Get(ctx, userID, id, jobs.ProfileLocale)
	if errors.Is(err, jobs.ErrProfileRequired) || errors.Is(err, jobs.ErrScoringUnavailable) {
		item, err = s.jobs.UnrankedAdded(ctx, userID, id)
	}

	if err != nil {
		return jobs.Item{}, fmt.Errorf("added job: reading the stored job: %w", err)
	}

	return item, nil
}

// Usage is how many jobs the user added today (since UTC midnight) and in total, with their limits (nil for none).
func (s *Service) Usage(ctx context.Context, userID uuid.UUID, admin bool) (Usage, error) {
	counts, err := s.q.CountAddedJobs(ctx, store.CountAddedJobsParams{
		Since: pgtype.Timestamptz{
			Time:  utcMidnight(s.now()),
			Valid: true,
		},
		UserID: pgtype.UUID{Bytes: userID, Valid: true},
	})
	if err != nil {
		return Usage{}, fmt.Errorf("added job: counting: %w", err)
	}

	lim := s.policy.For(admin)

	return Usage{
		Today: int(counts.Today), Total: int(counts.Total),
		DailyLimit: limitPtr(lim.AddedJobsPerDay), TotalLimit: limitPtr(lim.AddedJobsTotal),
	}, nil
}

// insert counts and inserts in one transaction that holds a lock on the user's row, so two adds of one user at the
// limit cannot both pass. The day is UTC, and it is the same clock that stamps the row.
func (s *Service) insert(ctx context.Context, userID uuid.UUID, admin bool, r row) (uuid.UUID, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("added job: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q, uid, now := s.q.WithTx(tx), pgtype.UUID{Bytes: userID, Valid: true}, s.now().UTC()

	if err = q.LockUserForAddedJob(ctx, uid); err != nil {
		return uuid.Nil, fmt.Errorf("added job: lock: %w", err)
	}

	counts, err := q.CountAddedJobs(ctx, store.CountAddedJobsParams{
		Since: pgtype.Timestamptz{Time: utcMidnight(now), Valid: true}, UserID: uid,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("added job: counting: %w", err)
	}

	if err = checkLimits(s.policy.For(admin), int(counts.Today), int(counts.Total), now); err != nil {
		return uuid.Nil, err
	}

	id := uuid.New()

	if _, err = q.InsertAddedJob(ctx, insertParams(id, uid, r, now)); err != nil {
		return uuid.Nil, fmt.Errorf("added job: insert: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("added job: commit: %w", err)
	}

	return id, nil
}

func insertParams(id uuid.UUID, owner pgtype.UUID, r row, now time.Time) store.InsertAddedJobParams {
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

	return store.InsertAddedJobParams{
		ID: pgtype.UUID{Bytes: id, Valid: true}, UserID: owner, Url: r.in.URL, SiteDomain: text(r.domain),
		Company: text(r.in.Company), Title: text(r.in.Title), LocationText: text(r.in.Location),
		SalaryText: text(r.in.Salary), Notes: text(r.in.Notes),
		FeaturesJson: r.features, EligibilityJson: r.eligibility,
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}
}

// checkLimits refuses an add when the user is at a limit; zero means none. The total limit is reported first: it does
// not reset, so telling the user to try again tomorrow would be wrong.
func checkLimits(lim limits.Limits, today, total int, now time.Time) error {
	if lim.AddedJobsTotal > 0 && total >= lim.AddedJobsTotal {
		return &LimitError{Limit: LimitTotal}
	}

	if lim.AddedJobsPerDay > 0 && today >= lim.AddedJobsPerDay {
		next := utcMidnight(now).AddDate(0, 0, 1)

		return &LimitError{Limit: LimitDaily, ResetsAt: &next}
	}

	return nil
}

func utcMidnight(t time.Time) time.Time {
	y, m, d := t.UTC().Date()

	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func limitPtr(n int) *int {
	if n <= 0 {
		return nil
	}

	return &n
}

// SettingsParsing reads the parser and the places from the active settings set, the data a run of ingestion reads
// them from. The set is read again only when the active one changes, so a refresh applies without a restart. With no
// active set it fails, and the add fails with it.
func SettingsParsing(pool *pgxpool.Pool, v *schema.Validator) ParsingSource {
	var (
		mu     sync.Mutex
		cached ingest.Parsing
		cachID pgtype.UUID
	)

	sets, q := settings.NewStore(pool, v), store.New(pool)

	return func(ctx context.Context) (ingest.Parsing, error) {
		id, err := q.GetActiveSettingsSetID(ctx)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ingest.Parsing{}, settings.ErrNoActiveSet
			}

			return ingest.Parsing{}, fmt.Errorf("checking the active settings set: %w", err)
		}

		mu.Lock()
		defer mu.Unlock()

		if cached.Parser != nil && id == cachID {
			return cached, nil
		}

		set, setID, err := sets.Active(ctx)
		if err != nil {
			return ingest.Parsing{}, err //nolint:wrapcheck // the settings package's error says what failed
		}

		p, err := parse.Load(set.FS())
		if err != nil {
			return ingest.Parsing{}, fmt.Errorf("loading the parsing rules: %w", err)
		}

		g, err := geo.Load(set.FS())
		if err != nil {
			return ingest.Parsing{}, fmt.Errorf("loading the places: %w", err)
		}

		cached, cachID = ingest.Parsing{Parser: p, Gazetteer: g, Evaluator: geo.Current()}, setID

		return cached, nil
	}
}
