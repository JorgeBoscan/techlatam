package rank_test

// v1-76 WP02 (FR-008): the database transactions of one ranking run on the test setup (jobs, profile and settings are
// fakes here, so only the ranking's own reads and writes are counted). `TRANSFER_MEASURE=1 go test -run
// TestRoundTrips -v ./internal/airun/rank/` logs it.

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestRoundTrips(t *testing.T) {
	if os.Getenv("TRANSFER_MEASURE") == "" {
		t.Skip("TRANSFER_MEASURE is not set")
	}

	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.llm.answers = []fakeAnswer{e.validAnswer()}

	xacts := func() (n int64) {
		time.Sleep(1500 * time.Millisecond) // Postgres folds a backend's counters in at most once a second

		err := e.pool.QueryRow(context.Background(),
			"SELECT xact_commit + xact_rollback FROM pg_stat_database WHERE datname = current_database()").Scan(&n)
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	before := xacts()
	e.startOK(u) // the fake invoker runs the ranking inline

	t.Logf(
		"one start and ranking run: %d transactions",
		xacts()-before-1,
	) // the first read's own commit is not the run's
}
