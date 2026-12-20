package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// capOf answers a fixed active-user cap.
type capOf int

// verifiedStates answers "verified" for every admin and session: tests that are not about the second factor use it
// so the guard lets their admin through.
type verifiedStates struct{}

// testPool resets TEST_DATABASE_URL to the migrated schema once per test
// binary, then empties users and deleted_subjects (no foreign key: a deleted dev user would make every later sign-in
// fail with account_deleted) for each test. Skips when TEST_DATABASE_URL is unset.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := testdb.Migrated(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, "TRUNCATE users, deleted_subjects CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func (c capOf) MaxActiveUsers(context.Context) (int, bool, error) { return int(c), true, nil }

// realAuth is the production auth middleware over the dev verifier: the
// bearers "dev-admin" and "dev-user" sign in; DevAdminEmail is the admin.
func realAuth(pool *pgxpool.Pool, userCap auth.UserCap) MiddlewareFunc {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	mw, err := auth.Middleware(auth.Config{
		Verifier: auth.DevVerifier{},
		Admins:   auth.NewEmailAdmins(auth.DevAdminEmail),
		Accounts: auth.NewAccounts(pool, userCap, log),
		Public:   PublicRoutes(),
		Log:      log,
	})
	if err != nil {
		panic(err) // a complete test config: only a code change can break it
	}

	return mw
}

// identityAuth stands in for authentication and sets id, as a personal-token
// verifier would.
func identityAuth(id auth.Identity) MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
		})
	}
}

// call serves one request; bearer "" sends no Authorization header.
func call(h http.Handler, method, path, bearer string) *httptest.ResponseRecorder {
	req := newTestRequest(method, path)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func queries(pool *pgxpool.Pool) *store.Queries { return store.New(pool) }

func (verifiedStates) State(context.Context, uuid.UUID, string) (auth.FactorStatus, error) {
	return auth.FactorStatus{State: auth.FactorVerified}, nil
}
