package oauth

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const banAdminEmail = "ban-admin@example.test"

type noSigner struct{}

func (noSigner) SignOut(context.Context, string) error { return nil }

// adminUsers builds the real admin service, so the revoke under test is ban.go's own.
func (e *env) adminUsers(t *testing.T) (*account.AdminUsers, auth.Identity) {
	t.Helper()

	admin := uuid.New()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, admin, admin.String()+banAdminEmail)
	if err != nil {
		t.Fatal(err)
	}

	svc := account.NewAdminUsers(account.AdminUsersConfig{
		Pool: e.pool, Admins: auth.NewEmailAdmins(banAdminEmail), Signer: noSigner{}, Log: slog.Default(),
	})

	return svc, auth.Identity{UserID: admin, Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
}

// B1: a ban revokes every OAuth connection the user owns in the ban's own transaction, a refresh grant fails, and
// an unban does not bring the connection back.
func TestBan_RevokesEveryOAuthConnectionAndUnbanDoesNotRestoreIt(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first, second := e.tokens(t, c, who), e.tokens(t, c, who)
	svc, actor := e.adminUsers(t)

	if err := e.verify(t, first.AccessToken); err != nil {
		t.Fatalf("verify before the ban: %v", err)
	}

	if _, err := svc.Ban(context.Background(), actor, who.UserID, "abuse"); err != nil {
		t.Fatalf("ban: %v", err)
	}

	assertConnectionsDead(t, e, c, who, first, second)

	if _, err := svc.Unban(context.Background(), actor, who.UserID, "mistake"); err != nil {
		t.Fatalf("unban: %v", err)
	}

	assertConnectionsDead(t, e, c, who, first, second)
}

func assertConnectionsDead(t *testing.T, e *env, c Client, who auth.Identity, pairs ...Tokens) {
	t.Helper()

	var live int

	err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL`, who.UserID).Scan(&live)
	if err != nil {
		t.Fatal(err)
	}

	if live != 0 {
		t.Errorf("%d OAuth connections still live, want 0", live)
	}

	for _, p := range pairs {
		if err := e.verify(t, p.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("access token: %v, want ErrUnauthenticated", err)
		}

		if _, err := e.exchange(e.refreshReq(c, p.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
			t.Errorf("refresh grant: %v, want invalid_grant", err)
		}
	}
}

// B2: a live OAuth token of a banned owner (a ban that did not revoke it) is neither unauthenticated nor active: it
// comes back as a banned identity, which the MCP door refuses as 403 account_suspended; its refresh grant fails.
func TestVerify_ReportsABannedOwnersOAuthToken(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	tk := e.tokens(t, c, who)

	if _, err := e.pool.Exec(context.Background(),
		`UPDATE users SET status = 'banned', status_before_ban = 'active', banned_at = now() WHERE id = $1`,
		who.UserID); err != nil {
		t.Fatal(err)
	}

	id, err := e.toks.Verify(context.Background(), tk.AccessToken)
	if err != nil || id.Status != auth.StatusBanned || id.Admin || id.UserID != who.UserID {
		t.Fatalf("Verify = %+v, %v; want the owner's non-admin banned identity", id, err)
	}

	if _, err = e.exchange(e.refreshReq(c, tk.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("refresh for a banned owner: %v, want invalid_grant", err)
	}
}
