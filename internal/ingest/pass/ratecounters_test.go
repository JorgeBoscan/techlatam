package pass

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// seedCounter writes one rate counter for a window that started at the given time.
func seedCounter(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, kind string, windowStart time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO rate_counters (kind, subject, user_id, window_start, count)
		VALUES ($1, $2, $2, $3, 1)`, kind, user, windowStart)
	if err != nil {
		t.Fatal(err)
	}
}

func counterWindows(t *testing.T, pool *pgxpool.Pool) map[time.Time]bool {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT window_start FROM rate_counters")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[time.Time]bool{}
	for rows.Next() {
		var at time.Time
		if err = rows.Scan(&at); err != nil {
			t.Fatal(err)
		}
		out[at.UTC()] = true
	}
	return out
}

// The daily run deletes counters whose window started more than 48 hours before the run, and only those: the current
// windows and the last 48 hours stay.
func TestRun_PurgesRateCountersOlderThan48HoursAndOnlyThose(t *testing.T) {
	pool := freshPool(t)
	user := uuid.New()
	if _, err := pool.Exec(
		context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'who@example.test')`,
		user,
	); err != nil {
		t.Fatal(err)
	}
	old1 := passNow.Add(-49 * time.Hour).Truncate(time.Hour)
	old2 := passNow.Add(-30 * 24 * time.Hour).Truncate(24 * time.Hour)
	recent := passNow.Add(-47 * time.Hour).Truncate(time.Hour)
	current := passNow.Truncate(time.Hour)
	for i, at := range []time.Time{old1, old2, recent, current} {
		seedCounter(t, pool, user, []string{"mcp_calls", "mcp_jobs", "api_calls", "mcp_calls"}[i], at)
	}

	out, err := runPass(t, pool, Options{})
	if err != nil {
		t.Fatalf("Run: %v\n%s", err, out)
	}

	got := counterWindows(t, pool)
	if got[old1] || got[old2] || !got[recent] || !got[current] || len(got) != 2 {
		t.Errorf("windows kept = %v, want only the 47-hour-old and the current one", got)
	}
	if !strings.Contains(out, "rate counters: 2 purged") {
		t.Errorf("summary = %q, want it to say 2 rate counters were purged", out)
	}
}
