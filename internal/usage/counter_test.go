package usage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

type failStore struct{}

func (r *rig) counterValue(t *testing.T, metric string) float64 {
	t.Helper()

	var v float64

	err := r.pool.QueryRow(context.Background(),
		"SELECT COALESCE(sum(value), 0)::float8 FROM metrics_daily WHERE metric = $1", metric).Scan(&v)
	if err != nil {
		t.Fatal(err)
	}

	return v
}

func (r *rig) newCounter(excluded func(context.Context) ([]string, error), logs *bytes.Buffer) *usage.Counter {
	return usage.NewCounter(r.q, excluded, slog.New(slog.NewTextHandler(logs, nil)))
}

func fixedList(context.Context) ([]string, error) { return []string{adminEmail, testerEmail}, nil }

// FULL tier: an excluded account is never counted, a normal one and a request with no account are (the positive
// controls), and the counted row carries no account.
func TestCounter_SkipsExcludedAccounts(t *testing.T) {
	r := newRig(t, 1)
	normal := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	admin := r.user(t, adminEmail, "2026-12-01T00:00:00Z")
	tester := r.user(t, strings.ToUpper(testerEmail), "2026-12-01T00:00:00Z") // the list is matched lower-cased
	c := r.newCounter(fixedList, &bytes.Buffer{})
	ctx := context.Background()

	c.Add(ctx, normal, "screen:jobs", "req:api")
	c.Add(ctx, uuid.Nil, "screen:jobs")
	c.Add(ctx, admin, "screen:jobs", "req:api")
	c.Add(ctx, tester, "screen:jobs")

	if got := r.counterValue(t, "screen:jobs"); got != 2 {
		t.Errorf("screen:jobs = %v, want 2 (the normal account and the request with no account)", got)
	}

	if got := r.counterValue(t, "req:api"); got != 1 {
		t.Errorf("req:api = %v, want 1 (the admin's request is not counted)", got)
	}

	var cols int
	if err := r.pool.QueryRow(
		context.Background(),
		"SELECT count(*) FROM information_schema.columns WHERE table_name = 'metrics_daily'",
	).Scan(&cols); err != nil || cols != 3 {
		t.Errorf("metrics_daily has %d columns (%v), want date, metric and value only", cols, err)
	}
}

// The test account is matched case-insensitively: the stored email's case does not let it slip through.
func TestCounter_ExclusionIgnoresCase(t *testing.T) {
	r := newRig(t, 1)
	tester := r.user(t, strings.ToUpper(testerEmail), "2026-12-01T00:00:00Z")
	r.newCounter(fixedList, &bytes.Buffer{}).Add(context.Background(), tester, "screen:today")

	if got := r.counterValue(t, "screen:today"); got != 0 {
		t.Errorf("an upper-case stored email was counted %v times, want 0", got)
	}
}

// NFR-002: when the list or the write fails nothing is counted, nothing panics, and the failure is a warning with no
// account data.
func TestCounter_FailuresAreWarningsNeverErrors(t *testing.T) {
	r := newRig(t, 1)
	u := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")

	var logs bytes.Buffer

	r.newCounter(func(context.Context) ([]string, error) { return nil, errors.New("settings down") }, &logs).
		Add(context.Background(), u, "screen:jobs")

	if got := r.counterValue(t, "screen:jobs"); got != 0 {
		t.Errorf("counted %v times without the excluded list, want 0", got)
	}

	failing := usage.NewCounter(failStore{}, fixedList, slog.New(slog.NewTextHandler(&logs, nil)))
	failing.Add(context.Background(), u, "screen:jobs")

	if !strings.Contains(logs.String(), "level=WARN") || strings.Contains(logs.String(), "n@example.test") ||
		strings.Contains(logs.String(), u.String()) {
		t.Errorf("log = %q, want warnings with no account data", logs.String())
	}
}

func (failStore) IncrementCounters(context.Context, store.IncrementCountersParams) error {
	return errors.New("db down")
}

// An empty excluded list is not NULL: it must not make every account look excluded or none counted.
func TestCounter_EmptyListCountsEveryone(t *testing.T) {
	r := newRig(t, 1)
	u := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	r.newCounter(func(context.Context) ([]string, error) { return nil, nil }, &bytes.Buffer{}).
		Add(context.Background(), u, "screen:jobs")

	if got := r.counterValue(t, "screen:jobs"); got != 1 {
		t.Errorf("screen:jobs = %v, want 1", got)
	}
}

func TestRequestKeys(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   []string
	}{
		{200, []string{"req:api"}}, {204, []string{"req:api"}}, {302, []string{"req:api"}},
		{404, []string{"req:api", "req:api:4xx"}}, {500, []string{"req:api", "req:api:5xx"}},
		{503, []string{"req:api", "req:api:5xx"}},
	} {
		if got := usage.RequestKeys("api", tc.status); !slices.Equal(got, tc.want) {
			t.Errorf("status %d: keys %v, want %v", tc.status, got, tc.want)
		}
	}

	if got := usage.RequestKeys("mcp", 401); !slices.Equal(got, []string{"req:mcp", "req:mcp:4xx"}) {
		t.Errorf("mcp 401: %v", got)
	}
}

// Screens are a closed list; anything else is not valid.
func TestValidScreen(t *testing.T) {
	for _, s := range usage.Screens {
		if !usage.ValidScreen(s) {
			t.Errorf("%q is listed but not valid", s)
		}
	}

	for _, s := range []string{"", "admin", "JOBS", "jobs ", "screen:jobs", "__proto__"} {
		if usage.ValidScreen(s) {
			t.Errorf("%q must not be a valid screen", s)
		}
	}
}

func (r *rig) milestonesOf(t *testing.T, u uuid.UUID) (onboarded, saved, applied, mcp bool) {
	t.Helper()

	err := r.pool.QueryRow(context.Background(),
		`SELECT onboarded_at IS NOT NULL, first_saved_at IS NOT NULL, first_applied_at IS NOT NULL,
		        first_mcp_at IS NOT NULL FROM users WHERE id = $1`, u).Scan(&onboarded, &saved, &applied, &mcp)
	if err != nil {
		t.Fatal(err)
	}

	return
}

func (r *rig) channels(t *testing.T, u uuid.UUID) []string {
	t.Helper()

	rows, err := r.pool.Query(context.Background(),
		"SELECT channel FROM user_channel_days WHERE user_id = $1 ORDER BY channel", u)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()

	var out []string

	for rows.Next() {
		var c string
		if err = rows.Scan(&c); err != nil {
			t.Fatal(err)
		}

		out = append(out, c)
	}

	return out
}

// Collection (T003): the web and token touches write the channel day beside the active day, an excluded account's
// activity is still written (its own data), the funnel milestones are stamped once and a later discard keeps them.
func TestCollection_ChannelDaysAndMilestones(t *testing.T) {
	r := newRig(t, 1)
	ctx := context.Background()
	u := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	admin := r.user(t, adminEmail, "2026-12-01T00:00:00Z")

	for _, id := range []uuid.UUID{u, admin} {
		if err := r.q.TouchWebActivity(ctx, pgtype.UUID{Bytes: id, Valid: true}); err != nil {
			t.Fatal(err)
		}

		tok := uuid.New()
		if _, err := r.q.CreateToken(ctx, store.CreateTokenParams{
			ID: pgtype.UUID{Bytes: tok, Valid: true}, UserID: pgtype.UUID{Bytes: id, Valid: true},
			Name: "t", Hash: tok.String(),
		}); err != nil {
			t.Fatal(err)
		}

		if err := r.q.TouchToken(ctx, pgtype.UUID{Bytes: tok, Valid: true}); err != nil {
			t.Fatal(err)
		}
	}

	for name, id := range map[string]uuid.UUID{"normal": u, "excluded": admin} {
		if got := r.channels(t, id); !slices.Equal(got, []string{"mcp", "web"}) {
			t.Errorf("%s account channel days = %v, want mcp and web", name, got)
		}
	}

	if _, _, _, mcp := r.milestonesOf(t, u); !mcp {
		t.Error("the first token use must stamp first_mcp_at")
	}

	job := r.job(t, "lever", "2026-12-01T00:00:00Z", nil)
	uid, jid := pgtype.UUID{Bytes: u, Valid: true}, pgtype.UUID{Bytes: job, Valid: true}
	set := func(status string) {
		t.Helper()

		if err := r.q.UpsertUserJobStatus(ctx, store.UpsertUserJobStatusParams{
			UserID: uid, JobID: jid, Status: pgtype.Text{String: status, Valid: true},
		}); err != nil {
			t.Fatal(err)
		}
	}

	set("discarded")

	if _, saved, applied, _ := r.milestonesOf(t, u); saved || applied {
		t.Error("a discard must not stamp saved or applied")
	}

	set("saved")

	if _, saved, applied, _ := r.milestonesOf(t, u); !saved || applied {
		t.Errorf("saved: saved %v applied %v, want true false", saved, applied)
	}

	set("applied")
	set("discarded") // the milestones are kept

	if _, saved, applied, _ := r.milestonesOf(t, u); !saved || !applied {
		t.Errorf("after a discard: saved %v applied %v, want both kept", saved, applied)
	}

	if onboarded, _, _, _ := r.milestonesOf(t, u); onboarded {
		t.Fatal("onboarded before any profile")
	}

	if err := r.q.UpsertProfile(ctx, store.UpsertProfileParams{
		UserID: uid, CvJson: []byte("{}"), PrefsJson: []byte("{}"), SchemaVersion: "1",
	}); err != nil {
		t.Fatal(err)
	}

	if onboarded, _, _, _ := r.milestonesOf(t, u); !onboarded {
		t.Error("the first profile save must stamp onboarded_at")
	}
}
