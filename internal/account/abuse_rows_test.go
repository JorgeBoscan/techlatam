package account

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Ratchets for the rows the abuse controls and the reviews add (v1-01): what an account deletion removes, what a
// reset keeps, what the data export holds, and how often a touch writes an active day.

// seedAbuseRows gives u an active day, a grant, and a review and a review prompt on a done ranking.
func (r *rig) seedAbuseRows(t *testing.T, u testUser) {
	t.Helper()

	r.seedAIRun(t, u)
	r.exec(t, "INSERT INTO user_active_days (user_id, day) VALUES ($1, current_date), ($1, current_date - 1)", u.id)
	r.exec(t, "INSERT INTO ai_grants (user_id) VALUES ($1)", u.id)
	r.exec(t, "INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, comment) "+
		"SELECT gen_random_uuid(), user_id, id, 4, 'useful' FROM ai_rankings WHERE user_id = $1", u.id)
	r.exec(
		t,
		"INSERT INTO review_prompts (user_id, ai_ranking_id) SELECT user_id, id FROM ai_rankings WHERE user_id = $1",
		u.id,
	)
}

func (r *rig) rowsOf(t *testing.T, table string, id uuid.UUID) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE user_id = $1", id).
		Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// FR-018: deleting the account removes the active days, the grant, the reviews and the prompts; the ledger rows that
// carry the one-way subject key stay, so the monthly allowance survives the deletion.
func TestAbuseRows_DeletionRemovesThemAndKeepsTheLedger(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")
	r.seedAbuseRows(t, u)

	for _, table := range []string{"user_active_days", "ai_grants", "service_reviews", "review_prompts"} {
		if r.rowsOf(t, table, u.id) == 0 {
			t.Fatalf("control: no %s row was seeded", table)
		}
	}

	if err := r.svc.Delete(context.Background(), u.identity()); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"user_active_days", "ai_grants", "service_reviews", "review_prompts"} {
		if n := r.rowsOf(t, table, u.id); n != 0 {
			t.Errorf("%s has %d rows after the deletion, want 0", table, n)
		}
	}

	var kept int
	if err := r.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM ai_usage WHERE subject_key IS NOT NULL").Scan(&kept); err != nil || kept == 0 {
		t.Errorf("ai_usage rows with a subject key after the deletion: %d (%v), want them kept", kept, err)
	}
}

// An admin reset keeps what feeds the gate (active days, grant) and removes the reviews and prompts with the rankings.
func TestAbuseRows_ResetKeepsTheGateInputsAndRemovesReviews(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "active", "en")
	b.seedAbuseRows(t, u)

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	for table, want := range map[string]int{
		"user_active_days": 2, "ai_grants": 1, "service_reviews": 0, "review_prompts": 0,
	} {
		if n := b.rowsOf(t, table, u.id); n != want {
			t.Errorf("%s has %d rows after the reset, want %d", table, n, want)
		}
	}
}

// FR-019: "Download my data" holds the account's reviews, active days and grant, and nobody else's.
func TestAbuseRows_TheExportHoldsTheOwnRowsOnly(t *testing.T) {
	r := newRig(t)
	a, b := r.addUser(t, "active", "en"), r.addUser(t, "active", "en")
	r.seedAbuseRows(t, a)
	r.seedAbuseRows(t, b)

	raw, err := r.svc.Export(context.Background(), a.id)
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]json.RawMessage
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	for table, want := range map[string]int{
		"user_active_days": 2, "ai_grants": 1, "service_reviews": 1, "review_prompts": 1,
	} {
		var rows []map[string]any
		if err = json.Unmarshal(doc[table], &rows); err != nil {
			t.Fatalf("%s is not in the export: %v", table, err)
		}

		if len(rows) != want {
			t.Errorf("export %s = %d rows, want %d", table, len(rows), want)
		}

		for _, row := range rows {
			if row["user_id"] != a.id.String() {
				t.Errorf("export %s holds a row of %v", table, row["user_id"])
			}
		}
	}
}

// An admin's export holds the admin's own grant rows, never the grant they gave someone else.
func TestAbuseRows_AnAdminsExportHoldsNoOtherUsersGrant(t *testing.T) {
	b := newBanRig(t)
	other := b.addUser(t, "active", "en")
	b.exec(t, "INSERT INTO ai_grants (user_id) VALUES ($1)", other.id)

	raw, err := b.rig.svc.Export(context.Background(), b.admin.id)
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]json.RawMessage
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	var grants []map[string]any
	if err = json.Unmarshal(doc["ai_grants"], &grants); err != nil || len(grants) != 0 {
		t.Errorf("the admin's export holds %d grant rows (%v), want none", len(grants), err)
	}
}

// NFR-001: a web touch and token touches (personal and OAuth tokens are both api_tokens rows) write at most one
// active day for the user per UTC day, however often they run.
func TestAbuseRows_TheTouchWritesOneActiveDayPerUserPerDay(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")
	q := store.New(r.pool)
	ctx := context.Background()

	// Two tokens: OAuth tokens are api_tokens rows too, and TouchToken is the one touch they share with personal ones.
	tokens := make([]uuid.UUID, 0, 2)

	for range 2 {
		id := uuid.New()
		r.exec(t, "INSERT INTO api_tokens (id, user_id, hash, name) VALUES ($1, $2, $3, 'k')", id, u.id, id.String())

		tokens = append(tokens, id)
	}

	for range 3 {
		if err := q.TouchWebActivity(ctx, toPG(u.id)); err != nil {
			t.Fatal(err)
		}

		for _, id := range tokens {
			r.exec(t, "UPDATE api_tokens SET last_used_at = now() - interval '1 hour' WHERE id = $1", id) // due again

			if err := q.TouchToken(ctx, toPG(id)); err != nil {
				t.Fatal(err)
			}
		}

		r.exec(t, "UPDATE users SET last_web_active_at = now() - interval '2 hours' WHERE id = $1", u.id) // due again
	}

	if n := r.rowsOf(t, "user_active_days", u.id); n != 1 {
		t.Errorf("%d active-day rows after nine touches on one day, want 1", n)
	}

	var day time.Time
	if err := r.pool.QueryRow(ctx, "SELECT day FROM user_active_days WHERE user_id = $1", u.id).Scan(&day); err != nil {
		t.Fatal(err)
	}

	if want := time.Now().UTC().Format("2006-01-02"); day.Format("2006-01-02") != want {
		t.Errorf("the active day is %s, want today's UTC date %s", day.Format("2006-01-02"), want)
	}
}
