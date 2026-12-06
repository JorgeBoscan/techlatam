package aibudget_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The guard's whole surface takes a context and nothing else: no user, no role. If a parameter is added, this stops
// compiling and the change gets looked at (ARCHITECTURE §16: global guards never consult the role).
var (
	_ func(*aibudget.Guard, context.Context) error                     = (*aibudget.Guard).Check
	_ func(*aibudget.Guard, context.Context) (float64, float64, error) = (*aibudget.Guard).Status
)

var migrateOnce sync.Once

func spentOf(v float64) aibudget.SpentFunc {
	return func(context.Context) (float64, error) { return v, nil }
}

func TestCheck(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spent float64
		want  error
	}{
		{"below the budget", 2.99, nil},
		{"at the budget", 3, aibudget.ErrBudgetSpent},
		{"above the budget", 3.01, aibudget.ErrBudgetSpent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := aibudget.New(spentOf(tc.spent), 3)
			if err != nil {
				t.Fatal(err)
			}

			if got := g.Check(context.Background()); !errors.Is(got, tc.want) {
				t.Fatalf("Check = %v, want %v", got, tc.want)
			}
		})
	}
}

// Fail closed: when the spend cannot be read, the guard refuses and the error is not ErrBudgetSpent.
func TestCheck_ASpendErrorRefuses(t *testing.T) {
	boom := errors.New("db down")
	g, _ := aibudget.New(func(context.Context) (float64, error) { return 0, boom }, 3)

	err := g.Check(context.Background())
	if !errors.Is(err, boom) || errors.Is(err, aibudget.ErrBudgetSpent) {
		t.Fatalf("Check = %v, want the spend error", err)
	}
}

func TestStatus(t *testing.T) {
	g, _ := aibudget.New(spentOf(1.25), 3)

	spent, budget, err := g.Status(context.Background())
	if err != nil || spent != 1.25 || budget != 3 {
		t.Fatalf("Status = %v, %v, %v", spent, budget, err)
	}
}

func TestNew_RefusesABudgetThatIsNotPositive(t *testing.T) {
	for _, b := range []float64{0, -1} {
		if _, err := aibudget.New(spentOf(0), b); err == nil {
			t.Errorf("New(budget %v) = nil error", b)
		}
	}

	if _, err := aibudget.New(nil, 3); err == nil {
		t.Error("New(nil spent) = nil error")
	}
}

// testPool resets TEST_DATABASE_URL to the migrated schema once per test binary. Skips when it is unset.
// ponytail: same helper as httpapi, auth and store; extract a testdb package when one more needs it.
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

// The monthly sum counts this UTC month only, and counts every user's rows alike: no role, no user in the query.
func TestGuard_OverTheDatabase_CountsOnlyThisMonthWhateverTheRole(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	for _, q := range []string{
		`INSERT INTO users (id, email) VALUES ('00000000-0000-0000-0000-00000000000a', 'a@example.test'),
		    ('00000000-0000-0000-0000-00000000000b', 'b@example.test')`,
		// Last month: 100 USD, ignored.
		`INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, created_at)
		 VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000000a', 'p', 'm', 100,
		         date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' - interval '1 second')`,
		// This month, two different users: 1.5 + 1.5 = 3.
		`INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, created_at)
		 VALUES (gen_random_uuid(), '00000000-0000-0000-0000-00000000000a', 'p', 'm', 1.5,
		         date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'),
		        (gen_random_uuid(), '00000000-0000-0000-0000-00000000000b', 'p', 'm', 1.5, now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	g, err := aibudget.New(store.New(pool).AiSpendThisMonth, 3)
	if err != nil {
		t.Fatal(err)
	}

	spent, _, err := g.Status(ctx)
	if err != nil || spent != 3 {
		t.Fatalf("Status spent = %v, %v; want 3 (last month's 100 must not count)", spent, err)
	}

	if err := g.Check(ctx); !errors.Is(err, aibudget.ErrBudgetSpent) {
		t.Fatalf("Check = %v, want ErrBudgetSpent at exactly the budget", err)
	}
}
