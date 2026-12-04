package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var migrateOnce sync.Once

// capOf answers a fixed active-user cap.
type capOf int

// testPool resets TEST_DATABASE_URL to the migrated schema once per test
// binary, then empties users for each test. Skips when the variable is unset.
// ponytail: third copy of this helper (auth, store, here); extract a testdb package when a fourth is needed.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users CASCADE"); err != nil {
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
