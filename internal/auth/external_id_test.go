package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type claimsVerifier Claims

func (c claimsVerifier) Verify(context.Context, string) (Claims, error) { return Claims(c), nil }

// The provider id reaches the request's identity (the AI run's subject key reads it there), for a session only, and
// nothing prints it.
func TestMiddleware_CarriesTheExternalID(t *testing.T) {
	g := newRig(claimsVerifier{Subject: "sub", Username: "Google_g-id-9f3c2e", ExternalID: "g-id-9f3c2e"}, DenyAll{},
		fixedUser(uuid.New(), StatusActive))

	if rec := g.do("GET", "/v1/me", "Bearer a.b.c"); rec.Code != 204 || g.got.ExternalID != "g-id-9f3c2e" {
		t.Fatalf("status %d, ExternalID %q; want 204 and the id", rec.Code, g.got.ExternalID)
	}

	if strings.Contains(g.logs.String(), "g-id-9f3c2e") {
		t.Errorf("a log line carries the external id: %s", g.logs.String())
	}
}

func TestDevVerifier_HasAnExternalIDPerUser(t *testing.T) {
	for bearer, want := range map[string]string{"dev-user": "dev:user", "dev-admin": "dev:admin"} {
		got, err := DevVerifier{}.Verify(context.Background(), bearer)
		if err != nil || got.ExternalID != want {
			t.Errorf("%s: ExternalID = %q, %v; want %q", bearer, got.ExternalID, err, want)
		}
	}
}
