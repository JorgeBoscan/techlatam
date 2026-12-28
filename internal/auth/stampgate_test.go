package auth

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// v1-76: a stamp is sent once per gate window per id: the first call goes, one inside the window does not, one after
// it does again, another id is unaffected, and a failed send reopens the gate.
func TestStampGate_OneSendPerWindow(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	g := newStampGate(5*time.Minute, func() time.Time { return now })
	a, b := uuid.New(), uuid.New()

	if !g.allow(a) {
		t.Fatal("the first call must go")
	}

	now = now.Add(4*time.Minute + 59*time.Second)

	if g.allow(a) {
		t.Fatal("a call inside the window must not go")
	}

	if !g.allow(b) {
		t.Fatal("another id has its own window")
	}

	now = now.Add(time.Second)

	if !g.allow(a) {
		t.Fatal("a call after the window must go")
	}

	g.forget(a)

	if !g.allow(a) {
		t.Fatal("after a failed send the next call goes at once")
	}
}

// The map stays bounded: a full map of live entries lets calls through without remembering them.
func TestStampGate_IsBounded(t *testing.T) {
	now := time.Now()
	g := newStampGate(time.Hour, func() time.Time { return now })

	for range maxGateEntries + 50 {
		g.allow(uuid.New())
	}

	if len(g.last) > maxGateEntries {
		t.Fatalf("%d entries, want at most %d", len(g.last), maxGateEntries)
	}

	now = now.Add(2 * time.Hour) // all expired: they go, and new ids are remembered again
	id := uuid.New()
	g.allow(id)

	if _, ok := g.last[id]; !ok || len(g.last) != 1 {
		t.Fatalf("expired entries were not dropped: %d", len(g.last))
	}
}

// The web stamp goes through the gate: a busy session sends one statement, not one per request.
func TestWebActivity_ABusySessionStampsOnce(t *testing.T) {
	rec := &touchRecorder{}
	a := &authenticator{
		activity: rec, touched: newStampGate(webActivityGate, time.Now),
		log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
	}
	id := Identity{UserID: uuid.New(), Method: MethodSession}

	for range 20 {
		a.touchWebActivity(context.Background(), id)
	}

	if len(rec.ids) != 1 {
		t.Fatalf("%d stamps for 20 requests, want 1", len(rec.ids))
	}
}

// v1-76: a token's use is stamped once per gate window by this process; the sign-in checks (status, revocation) still
// run on every call. A call after the window stamps again.
func TestTouch_TheGateSkipsTheStatementInsideItsWindow(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)
	now := time.Now()
	tokens.touched = newStampGate(tokenTouchGate, func() time.Time { return now })

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	verify := func() {
		if _, err := tokens.Verify(context.Background(), created.Token); err != nil {
			t.Fatal(err)
		}
	}
	forget := func() { // what the statement would have written, were it sent: the column back to empty
		if _, err := pool.Exec(context.Background(), "UPDATE api_tokens SET last_used_at = NULL"); err != nil {
			t.Fatal(err)
		}
	}
	stamped := func() bool {
		var at pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT last_used_at FROM api_tokens").Scan(&at); err != nil {
			t.Fatal(err)
		}

		return at.Valid
	}

	verify()

	if !stamped() {
		t.Fatal("the first use was not stamped")
	}

	forget()
	verify() // inside the gate: no statement is sent, so the column stays empty

	if stamped() {
		t.Fatal("a second use inside the gate sent the statement")
	}

	now = now.Add(tokenTouchGate)
	verify()

	if !stamped() {
		t.Fatal("a use after the gate was not stamped")
	}

	if _, err := pool.Exec(context.Background(), "UPDATE api_tokens SET revoked_at = now()"); err != nil {
		t.Fatal(err)
	}

	if _, err := tokens.Verify(context.Background(), created.Token); err == nil {
		t.Fatal("a revoked token was accepted: the gate must not skip the sign-in checks")
	}
}
