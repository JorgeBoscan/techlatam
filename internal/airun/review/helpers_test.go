package review_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/review"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// now is the fixed clock of every test: the middle of a month, so "this month" and "last month" are unambiguous.
var now = time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)

var (
	thisMonth = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	lastMonth = time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
)

type user struct {
	id    uuid.UUID
	admin bool
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *review.Service
	logs *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(context.Background(), "TRUNCATE users CASCADE"); err != nil {
		t.Fatal(err)
	}

	logs := &bytes.Buffer{}
	svc := review.New(
		store.New(pool),
		func(u airun.User) bool { return !u.Admin },
		slog.New(slog.NewTextHandler(logs, nil)),
	)
	svc.Now = func() time.Time { return now }

	return &env{t: t, pool: pool, svc: svc, logs: logs}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()

	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) addUser(admin bool) user {
	e.t.Helper()

	u := user{id: uuid.New(), admin: admin}
	e.exec("INSERT INTO users (id, cognito_sub, email, status, locale) VALUES ($1, $2, $3, 'active', 'es')",
		u.id, "sub-"+u.id.String(), u.id.String()+"@example.test")

	return u
}

// addRanking inserts a ranking of the owner for the month starting at monthStart, in the given status.
func (e *env) addRanking(owner user, monthStart time.Time, status string) uuid.UUID {
	e.t.Helper()

	id := uuid.New()
	e.exec(`INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, status, created_at)
		VALUES ($1, $2, $3::date, '{}', '[]', 'test/model', $4, $3::date)`, id, owner.id, monthStart, status)

	return id
}

func (u user) ctx() context.Context {
	return auth.WithIdentity(context.Background(), auth.Identity{
		UserID: u.id, Subject: "sub-" + u.id.String(), Username: "Google_" + u.id.String(),
		Method: auth.MethodSession, Admin: u.admin, Status: auth.StatusActive,
	})
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()

	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}

	return n
}
