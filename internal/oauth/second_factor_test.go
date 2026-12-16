package oauth

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// stateStub answers one fixed factor state (or an error) and remembers what it was asked.
type stateStub struct {
	state auth.FactorState
	err   error
	asked []string
}

func (s *stateStub) State(_ context.Context, _ uuid.UUID, sessionID string) (auth.FactorStatus, error) {
	s.asked = append(s.asked, sessionID)

	return auth.FactorStatus{State: s.state}, s.err
}

func (e *env) admin(t *testing.T) auth.Identity {
	t.Helper()

	who := e.user(t, "active")
	who.Admin = true
	who.SessionID = "website-session"

	return who
}

// grantOf is the approval's flag, and the connection's flag, for a client's request.
func (e *env) grantOf(t *testing.T, c Client) (requestFlag, tokenFlag bool) {
	t.Helper()

	row := `SELECT r.second_factor_verified, t.admin_second_factor
	        FROM oauth_requests r JOIN api_tokens t ON t.id = r.token_id WHERE r.client_id = $1`
	if err := e.pool.QueryRow(context.Background(), row, c.ID).Scan(&requestFlag, &tokenFlag); err != nil {
		t.Fatalf("read the grant: %v", err)
	}

	return requestFlag, tokenFlag
}

// Admin tier (FULL): FR-012 / D2. The approval records whether the approving website session had presented a code, the
// connection copies it, and a refresh keeps it.
func TestApprove_RecordsTheSecondFactorAndTheConnectionKeepsIt(t *testing.T) {
	for name, tc := range map[string]struct {
		state auth.FactorState
		admin bool
		want  bool
	}{
		"admin, verified session":  {auth.FactorVerified, true, true},
		"admin, unverified":        {auth.FactorRequired, true, false},
		"admin, no factor":         {auth.FactorNone, true, false},
		"admin, locked":            {auth.FactorLocked, true, false},
		"user: the flag is false":  {auth.FactorVerified, false, false},
		"an unknown state is open": {"surprise", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			stub := &stateStub{state: tc.state}
			e.svc.WithSecondFactor(stub)

			c := e.client(t)
			who := e.user(t, "active")
			who.Admin, who.SessionID = tc.admin, "website-session"

			tk := e.tokens(t, c, who)

			if reqFlag, tokFlag := e.grantOf(t, c); reqFlag != tc.want || tokFlag != tc.want {
				t.Fatalf("request flag %v, connection flag %v, want both %v", reqFlag, tokFlag, tc.want)
			}

			if tc.admin && (len(stub.asked) != 1 || stub.asked[0] != "website-session") {
				t.Errorf("the state was asked for %v, want the approving session once", stub.asked)
			}

			if !tc.admin && len(stub.asked) != 0 {
				t.Errorf("a non-admin approval asked the second factor: %v", stub.asked)
			}

			// A refresh rotates the tokens on the same row: the flag stays.
			if _, err := e.exchange(e.refreshReq(c, tk.RefreshToken)); err != nil {
				t.Fatalf("refresh: %v", err)
			}

			if _, tokFlag := e.grantOf(t, c); tokFlag != tc.want {
				t.Errorf("after a refresh the connection flag is %v, want %v", tokFlag, tc.want)
			}
		})
	}
}

// Admin tier (FULL): without a second-factor service, or when the state cannot be read, an admin's approval is never
// recorded as verified; an unreadable state refuses the approval and leaves the request open to decide again.
func TestApprove_FailsClosedWithoutOrOnAnUnreadableSecondFactor(t *testing.T) {
	e := newEnv(t) // no WithSecondFactor
	c, who := e.client(t), e.admin(t)
	e.tokens(t, c, who)

	if reqFlag, tokFlag := e.grantOf(t, c); reqFlag || tokFlag {
		t.Fatalf("an approval with no second-factor service was recorded as verified: %v %v", reqFlag, tokFlag)
	}

	e2 := newEnv(t)
	e2.svc.WithSecondFactor(&stateStub{err: errors.New("database unreachable")})

	c2, who2 := e2.client(t), e2.admin(t)
	id := e2.request(t, c2)

	if _, err := e2.svc.Approve(context.Background(), id, who2); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Approve with an unreadable state = %v, want an error", err)
	}

	// The request was not decided: it can still be approved once the state is readable.
	e2.svc.WithSecondFactor(&stateStub{state: auth.FactorVerified})

	if _, err := e2.svc.Approve(context.Background(), id, who2); err != nil {
		t.Fatalf("the request was spent by the failed approval: %v", err)
	}
}

// A personal access token connection never carries the grant.
func TestPersonalTokensNeverCarryTheGrant(t *testing.T) {
	e := newEnv(t)
	who := e.user(t, "active")

	tok, err := auth.NewTokens(store.New(e.pool)).Create(context.Background(), who.UserID, "pat")
	if err != nil {
		t.Fatal(err)
	}

	var flag bool
	if err := e.pool.QueryRow(context.Background(),
		`SELECT admin_second_factor FROM api_tokens WHERE id = $1`, tok.ID).Scan(&flag); err != nil || flag {
		t.Fatalf("a personal token has admin_second_factor = %v, %v", flag, err)
	}
}
