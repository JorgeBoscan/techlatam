package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const testName = "Zelda Quispe"

// bodyKeys decodes a response into its top-level keys.
func bodyKeys(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()

	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("not an object: %v: %s", err, body)
	}

	return m
}

// seededUser makes (or finds) one account and returns its id.
func seededUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()

	u, err := auth.NewAccounts(pool, auth.Uncapped{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Resolve(context.Background(),
			auth.Claims{Subject: "name-owner", Email: "name-owner@example.test", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}

	return u.ID.Bytes
}

// The name of a website session reaches GET /v1/me, GET /v1/me/settings and the PATCH answer, never cached.
func TestDisplayName_NamedSessionCarriesItOnMeAndSettings(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/v1/me", ""},
		{"GET", "/v1/me/settings", ""},
		{"PATCH", "/v1/me/settings", `{"theme":"dark"}`},
	} {
		rec := send(h, tc.method, tc.path, "dev-user", tc.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s = %d %s", tc.method, tc.path, rec.Code, rec.Body)
		}

		var s Session
		err := json.Unmarshal(rec.Body.Bytes(), &s)
		if err != nil || s.DisplayName == nil || *s.DisplayName != "Dev User" {
			t.Errorf("%s %s: display_name = %v (%v); %s", tc.method, tc.path, s.DisplayName, err, rec.Body)
		}

		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s: Cache-Control = %q, want no-store", tc.method, tc.path, got)
		}
	}
}

// An unnamed session has no key at all: not "", not null.
func TestDisplayName_UnnamedSessionHasNoKey(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	for _, path := range []string{"/v1/me", "/v1/me/settings"} {
		rec := send(h, "GET", path, "dev-admin", "")
		if _, has := bodyKeys(t, rec.Body.Bytes())["display_name"]; has {
			t.Errorf("%s: display_name present for an unnamed session: %s", path, rec.Body)
		}
	}
}

// Privacy tier (FULL): a personal token and an OAuth token never get the name, even when the identity holds one. Two
// guards each get their own test: WithIdentity clears it, and the session builder checks the method.
func TestDisplayName_TokensNeverGetIt(t *testing.T) {
	pool := testPool(t)

	for _, tc := range []struct {
		name string
		id   auth.Identity
	}{
		{"personal token", auth.Identity{Method: auth.MethodPersonalToken, DisplayName: testName}},
		{"oauth token", auth.Identity{Method: auth.MethodPersonalToken, OAuth: true, DisplayName: testName}},
	} {
		t.Run(tc.name+" through the context", func(t *testing.T) {
			tc.id.UserID, tc.id.Status = seededUser(t, pool), auth.StatusActive

			h := meHandler(pool, identityAuth(tc.id))
			for _, path := range []string{"/v1/me", "/v1/me/settings"} {
				rec := call(h, http.MethodGet, path, "")
				if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "display_name") ||
					strings.Contains(rec.Body.String(), testName) {
					t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
				}
			}
		})

		// The identity never went through WithIdentity, so only the method check in session() stands.
		t.Run(tc.name+" in the session builder", func(t *testing.T) {
			tc.id.UserID, tc.id.Status = seededUser(t, pool), auth.StatusActive

			s, err := NewServer(queries(pool)).session(context.Background(), tc.id)
			if err != nil || s.DisplayName != nil {
				t.Fatalf("display name = %v (err %v), want none for a token", s.DisplayName, err)
			}
		})
	}

	t.Run("a session identity keeps it", func(t *testing.T) {
		id := auth.Identity{
			Method: auth.MethodSession, DisplayName: testName, UserID: seededUser(t, pool), Status: auth.StatusActive,
		}

		s, err := NewServer(queries(pool)).session(context.Background(), id)
		if err != nil || s.DisplayName == nil || *s.DisplayName != testName {
			t.Fatalf("display name = %v (err %v)", s.DisplayName, err)
		}
	})
}

// WithIdentity is the backstop: no non-session identity keeps a name in the context.
func TestDisplayName_WithIdentityClearsItForTokens(t *testing.T) {
	for _, m := range []auth.Method{auth.MethodPersonalToken, 0} {
		ctx := auth.WithIdentity(context.Background(), auth.Identity{Method: m, DisplayName: testName})

		if id, _ := auth.FromContext(ctx); id.DisplayName != "" {
			t.Errorf("method %d kept the display name", m)
		}
	}

	ctx := auth.WithIdentity(context.Background(), auth.Identity{Method: auth.MethodSession, DisplayName: testName})
	if id, _ := auth.FromContext(ctx); id.DisplayName != testName {
		t.Errorf("a session lost its display name")
	}
}

// The export carries the name from the session, only for a named session.
func TestDisplayName_ExportCarriesIt(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	named := bodyKeys(t, send(h, "GET", "/v1/me/export", "dev-user", "").Body.Bytes())
	if string(named["display_name"]) != `"Dev User"` {
		t.Errorf("named export display_name = %s", named["display_name"])
	}

	unnamed := bodyKeys(t, send(h, "GET", "/v1/me/export", "dev-admin", "").Body.Bytes())
	if _, has := unnamed["display_name"]; has {
		t.Errorf("unnamed export has display_name")
	}
}

// Privacy tier (FULL): no print form of an Identity holds the name.
func TestDisplayName_IdentityNeverPrintsIt(t *testing.T) {
	id := auth.Identity{Method: auth.MethodSession, DisplayName: testName, Subject: "sub-x"}

	if out := fmt.Sprintf("%v %+v %#v", id, id, id); strings.Contains(out, testName) {
		t.Errorf("fmt printed the name: %s", out)
	}

	var buf bytes.Buffer

	slog.New(slog.NewJSONHandler(&buf, nil)).Info("who", "id", id)
	slog.New(slog.NewTextHandler(&buf, nil)).Info("who", "id", id)

	if strings.Contains(buf.String(), testName) {
		t.Errorf("slog printed the name: %s", buf.String())
	}
}

// Privacy tier (FULL): a whole named GET /v1/me request, logged at debug level, leaves the name out of the log.
func TestDisplayName_RequestLogsHoldNoName(t *testing.T) {
	var buf bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()

	slog.SetDefault(log)
	t.Cleanup(func() { slog.SetDefault(prev) })

	a := newAccountRig(t)

	mw, err := auth.Middleware(auth.Config{
		Verifier: auth.DevVerifier{},
		Admins:   auth.NewEmailAdmins(auth.DevAdminEmail),
		Accounts: auth.NewAccounts(a.pool, auth.Uncapped{}, log),
		Public:   PublicRoutes(),
		Log:      log,
	})
	if err != nil {
		t.Fatal(err)
	}

	h := a.handler(mw)
	for _, path := range []string{"/v1/me", "/v1/me/settings", "/v1/me/export"} {
		send(h, "GET", path, "dev-user", "")
	}

	send(h, "PATCH", "/v1/me/settings", "dev-user", `{"theme":"light"}`)

	if buf.Len() == 0 {
		t.Log("nothing was logged at all")
	}

	if strings.Contains(buf.String(), "Dev User") {
		t.Errorf("the log holds the name: %s", buf.String())
	}
}
