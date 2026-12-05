// Tests for refresh.go (WP07 folded T049, T052): one refresh service, read the
// token, fetch, then activate; every attempt is audited, the token is never
// shown, and a slow fetch ends within the limit.
package settings_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

const secretToken = "tok_SECRET_123"

type auditRow struct{ Actor, Action, Target, Reason, Details string }

// refresherWith is a Refresher over a fresh database whose fetch is fetch.
func refresherWith(t *testing.T, fetch settings.FetchFunc) (*settings.Refresher, *pgxpool.Pool) {
	t.Helper()
	s, pool := storeFor(t)
	return &settings.Refresher{
		Store: s, Pool: pool, Repo: "example-org/example-data", Ref: "main", Token: secretToken, Fetch: fetch,
	}, pool
}

func fetchOf(files fs.FS, sha string) settings.FetchFunc {
	return func(_ context.Context, _, _, _ string) (fs.FS, string, error) { return files, sha, nil }
}

func audits(t *testing.T, pool *pgxpool.Pool) []auditRow {
	t.Helper()
	rows, err := pool.Query(
		context.Background(),
		`SELECT actor, action, COALESCE(target_id, ''), COALESCE(reason, ''), details_json::text
		 FROM admin_audit ORDER BY created_at, id`,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.Actor, &r.Action, &r.Target, &r.Reason, &r.Details); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestRefresh_FetchesThenActivatesAndAudits(t *testing.T) {
	var gotToken, gotRepo, gotRef string
	r, pool := refresherWith(t, func(_ context.Context, token, repo, ref string) (fs.FS, string, error) {
		gotToken, gotRepo, gotRef = token, repo, ref
		return sampleFS(t), "abc123", nil
	})

	res, err := r.Run(context.Background(), settings.Actor{CLI: "ops"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Outcome != settings.OutcomeActivated || res.Origin != "github:abc123" || res.Files == 0 {
		t.Errorf("result = %+v, want activated from github:abc123", res)
	}
	if gotToken != secretToken || gotRepo != "example-org/example-data" || gotRef != "main" {
		t.Errorf("fetch got %q %q %q", gotToken, gotRepo, gotRef)
	}
	rows := audits(t, pool)
	if len(rows) != 1 || rows[0].Action != "settings.refresh" || rows[0].Actor != "cli:ops" ||
		rows[0].Target != "github:abc123" {
		t.Errorf("audit rows = %+v, want one settings.refresh by cli:ops for github:abc123", rows)
	}

	again, err := r.Run(context.Background(), settings.Actor{CLI: "ops"})
	if err != nil || again.Outcome != settings.OutcomeUnchanged {
		t.Errorf("same content again: %+v, %v; want unchanged", again, err)
	}
}

// R-4: the token is read from the parameter each time, with no caching, and a
// token given directly (local runs) is never looked up.
func TestRefresh_ReadsTheTokenParameterEachTime(t *testing.T) {
	var reads atomic.Int32
	var seen []string
	r, _ := refresherWith(t, func(_ context.Context, token, _, _ string) (fs.FS, string, error) {
		seen = append(seen, token)
		return sampleFS(t), "abc123", nil
	})
	r.Token, r.TokenParam = "", "/techlatam/dev/settings-token"
	r.ReadParam = func(_ context.Context, name string) (string, error) {
		reads.Add(1)
		if name != "/techlatam/dev/settings-token" {
			t.Errorf("parameter name %q", name)
		}
		return "param-token-" + string('0'+reads.Load()), nil
	}
	for range 2 {
		if _, err := r.Run(context.Background(), settings.Actor{CLI: "ops"}); err != nil {
			t.Fatal(err)
		}
	}
	if reads.Load() != 2 || len(seen) != 2 || seen[0] == seen[1] {
		t.Errorf("parameter reads %d, tokens %v: want a fresh read each time", reads.Load(), seen)
	}

	r.Token = secretToken
	if _, err := r.Run(context.Background(), settings.Actor{CLI: "ops"}); err != nil || reads.Load() != 2 {
		t.Errorf("a direct token must not read the parameter: reads %d, err %v", reads.Load(), err)
	}
}

// A missing token, a fetch failure of every class and a bad set each leave the
// old set active, are audited as failed, and show the class, never the token.
func TestRefresh_FailuresAreAuditedAndNeverShowTheToken(t *testing.T) {
	leaky := func(cause error) settings.FetchFunc {
		return func(_ context.Context, token, _, _ string) (fs.FS, string, error) {
			return nil, "", errors.Join(
				cause,
				errors.New("request to https://example.test/?access_token="+token+" failed"),
			)
		}
	}
	tests := []struct {
		name  string
		setup func(r *settings.Refresher)
		want  error
	}{
		{"token missing", func(r *settings.Refresher) { r.Token, r.TokenParam = "", "" }, settings.ErrTokenMissing},
		{"token parameter unreadable", func(r *settings.Refresher) {
			r.Token, r.TokenParam = "", "/x"
			r.ReadParam = func(context.Context, string) (string, error) {
				return "", errors.New("denied " + secretToken)
			}
		}, settings.ErrTokenMissing},
		{"unreachable", func(r *settings.Refresher) { r.Fetch = leaky(github.ErrUnreachable) }, github.ErrUnreachable},
		{"refused", func(r *settings.Refresher) { r.Fetch = leaky(github.ErrAuth) }, github.ErrAuth},
		{"too large", func(r *settings.Refresher) { r.Fetch = leaky(github.ErrTooLarge) }, github.ErrTooLarge},
		{"timeout", func(r *settings.Refresher) { r.Fetch = leaky(github.ErrTimeout) }, github.ErrTimeout},
		{"anything else", func(r *settings.Refresher) { r.Fetch = leaky(errors.New("boom")) }, settings.ErrFetch},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, pool := refresherWith(t, fetchOf(sampleFS(t), "abc"))
			if _, err := r.Run(context.Background(), settings.Actor{CLI: "ops"}); err != nil { // an old set to keep
				t.Fatal(err)
			}
			tc.setup(r)

			_, err := r.Run(context.Background(), settings.Actor{CLI: "ops"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if !errors.Is(err, settings.ErrFetch) && !errors.Is(err, settings.ErrTokenMissing) {
				t.Errorf("error %v is neither a fetch nor a token error", err)
			}
			rows := audits(t, pool)
			last := rows[len(rows)-1]
			if len(rows) != 2 || last.Reason != settings.OutcomeFailed || last.Action != "settings.refresh" {
				t.Errorf("audit rows = %+v, want a failed settings.refresh row after the first", rows)
			}
			for _, shown := range []string{err.Error(), last.Details, last.Target, last.Actor} {
				if strings.Contains(shown, secretToken) || strings.Contains(shown, "access_token") {
					t.Errorf("the token or the request leaked: %q", shown)
				}
			}
			if n := count(t, pool, "SELECT count(*) FROM settings_sets WHERE active"); n != 1 {
				t.Errorf("%d active sets, want the old one only", n)
			}
		})
	}
}

// A set that breaks its schema is a *ValidationError, the old set stays, and the
// attempt is audited (by the store).
func TestRefresh_AnInvalidSetKeepsTheOldOne(t *testing.T) {
	r, pool := refresherWith(t, fetchOf(sampleFS(t), "good"))
	if _, err := r.Run(context.Background(), settings.Actor{CLI: "ops"}); err != nil {
		t.Fatal(err)
	}
	bad := fstest.MapFS{}
	for k, v := range sampleFS(t) {
		bad[k] = v
	}
	delete(bad, "settings/global.yaml")
	r.Fetch = fetchOf(bad, "bad")

	_, err := r.Run(context.Background(), settings.Actor{CLI: "ops"})
	var verr *settings.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("error = %v, want a *ValidationError", err)
	}
	rows := audits(t, pool)
	if len(rows) != 2 || rows[1].Reason != settings.OutcomeFailed {
		t.Errorf("audit rows = %+v, want the failed attempt audited", rows)
	}
}

// NFR-002: a fetch that never answers ends at the refresh's own limit, with a
// timeout error, and the failed attempt is still written.
func TestRefresh_ASlowFetchEndsWithinTheLimit(t *testing.T) {
	r, pool := refresherWith(t, func(ctx context.Context, _, _, _ string) (fs.FS, string, error) {
		<-ctx.Done()
		return nil, "", ctx.Err()
	})
	r.Timeout = 100 * time.Millisecond

	start := time.Now()
	_, err := r.Run(context.Background(), settings.Actor{CLI: "ops"})
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("took %s, want about the 100 ms limit", took)
	}
	if !errors.Is(err, github.ErrTimeout) {
		t.Errorf("error = %v, want a timeout", err)
	}
	if rows := audits(t, pool); len(rows) != 1 || rows[0].Reason != settings.OutcomeFailed {
		t.Errorf("audit rows = %+v, want the timeout audited after the deadline passed", rows)
	}
}

// An HTTP actor is named in the failure row as user:<id> (the store's rows do the same).
func TestRefresh_AnHTTPActorIsNamedInTheAuditRow(t *testing.T) {
	r, pool := refresherWith(t, func(context.Context, string, string, string) (fs.FS, string, error) {
		return nil, "", github.ErrAuth
	})
	user := "11111111-1111-4111-8111-111111111111"
	if _, err := pool.Exec(
		context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'admin@example.test')`,
		user,
	); err != nil {
		t.Fatal(err)
	}
	_, _ = r.Run(context.Background(), settings.Actor{UserID: user})
	rows := audits(t, pool)
	if len(rows) != 1 || rows[0].Actor != "user:"+user {
		t.Fatalf("audit rows = %+v, want one by user:%s", rows, user)
	}
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT admin_user_id::text FROM admin_audit`).
		Scan(&id); err != nil ||
		id != user {
		t.Errorf("admin_user_id %q (%v), want %s", id, err, user)
	}
}
