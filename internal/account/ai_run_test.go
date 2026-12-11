package account

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// seedAIRun gives u an AI run the way the monthly AI run leaves one: a consent, a stored CV content, a done
// ranking, and
// two ledger rows of that ranking, one with the person's subject key.
func (r *rig) seedAIRun(t *testing.T, u testUser) {
	t.Helper()

	ranking := uuid.New()
	r.exec(t, "INSERT INTO consents (id, user_id, purpose, granted, text_version) "+
		"VALUES (gen_random_uuid(), $1, 'ai_run', true, 'v1')", u.id)
	r.exec(t, "INSERT INTO cv_contents (user_id, content_json, schema_version) VALUES ($1, '{}', '1')", u.id)
	r.exec(t, "INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, status, vote) "+
		"VALUES ($1, $2, date_trunc('month', now())::date, '{}', '{\"items\":[]}', 'm', 'done', 'algo')", ranking, u.id)
	r.exec(t, "INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, subject_key, ai_ranking_id, succeeded) "+
		"VALUES (gen_random_uuid(), $1, 'ai_rank', 'm', 0.0004, '\\x01'::bytea, $2, true), "+
		"(gen_random_uuid(), $1, 'cv_read', 'm', 0.0002, '\\x01'::bytea, NULL, true)", u.id, ranking)

}

// FR-019: the export of a user with an AI run holds the consent, the CV content and the ranking, and nothing of
// another user's.
func TestExport_HoldsTheAIRun(t *testing.T) {
	r := newRig(t)
	a, b := r.addUser(t, "active", "en"), r.addUser(t, "active", "en")
	r.seedAIRun(t, a)
	r.seedAIRun(t, b)

	raw, err := r.svc.Export(context.Background(), a.id)
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]json.RawMessage
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	rows := func(table string) []map[string]any {
		var out []map[string]any
		_ = json.Unmarshal(doc[table], &out)

		return out
	}

	for _, table := range []string{"consents", "cv_contents", "ai_rankings"} {
		if n := len(rows(table)); n != 1 {
			t.Errorf("export has %d %s rows, want the user's 1", n, table)
		}
	}

	if rk := rows("ai_rankings"); len(rk) == 1 && (rk[0]["status"] != "done" || rk[0]["vote"] != "algo") {
		t.Errorf("exported ranking = %v", rk[0])
	}

	// The subject key is the abuse-prevention identifier of the account: it never leaves the database.
	if strings.Contains(string(raw), "subject_key") {
		t.Error("the export holds a subject_key")
	}

	if len(rows("ai_usage")) != 2 {
		t.Errorf(
			"export has %d ai_usage rows, want the user's 2 (the control that the table is exported)",
			len(rows("ai_usage")),
		)
	}
}

// FR-019, FR-016: an admin reset deletes the AI run's data and keeps the ledger, whose rows lose only their link to the
// ranking that went. This month's spend does not change.
func TestReset_KeepsTheLedgerOfTheAIRun(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "active", "en")
	b.seedAIRun(t, u)

	var spentBefore float64
	if err := b.pool.QueryRow(context.Background(), "SELECT sum(cost_usd)::float8 FROM ai_usage").
		Scan(&spentBefore); err != nil {
		t.Fatal(err)
	}

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"consents", "cv_contents", "ai_rankings"} {
		var n int
		if err := b.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE user_id = $1", u.id).
			Scan(&n); err != nil ||
			n != 0 {
			t.Errorf("%s has %d rows after the reset (%v), want 0", table, n, err)
		}
	}

	var rows int

	var spentAfter float64
	if err := b.pool.QueryRow(context.Background(),
		"SELECT count(*), sum(cost_usd)::float8 FROM ai_usage WHERE user_id = $1 AND ai_ranking_id IS NULL", u.id).
		Scan(&rows, &spentAfter); err != nil || rows != 2 || spentAfter != spentBefore {
		t.Errorf("ledger after the reset: %d rows (%v), spend %v, was %v; want both rows and the same spend",
			rows, err, spentAfter, spentBefore)
	}
}
