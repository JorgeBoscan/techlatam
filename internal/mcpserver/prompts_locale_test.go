package mcpserver

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

func getProfilePrompt(t *testing.T, svc *Services) string {
	t.Helper()

	srv := httptest.NewServer(
		Authenticate("aws", staticVerifier{}, New(Config{Name: "t", Version: "0", Services: svc})),
	)
	t.Cleanup(srv.Close)

	res, err := connectAs(
		t,
		srv.URL,
		"any",
	).GetPrompt(context.Background(), &mcp.GetPromptParams{Name: PromptProfileFromCV})
	if err != nil || len(res.Messages) != 1 {
		t.Fatalf("profile_from_cv = %+v, %v", res, err)
	}

	return promptText(t, res)[0]
}

// FR-006: the prompt follows the account's stored locale; anything else, a failed lookup or no lookup is English.
func TestProfileFromCVPromptFollowsTheStoredLocale(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		loc  func(context.Context, uuid.UUID) (string, error)
		want string
	}{
		{"es", func(context.Context, uuid.UUID) (string, error) { return "es", nil }, "es"},
		{"pt", func(context.Context, uuid.UUID) (string, error) { return "pt", nil }, "pt"},
		{"en", func(context.Context, uuid.UUID) (string, error) { return "en", nil }, "en"},
		{"unknown", func(context.Context, uuid.UUID) (string, error) { return "xx", nil }, "en"},
		{"error", func(context.Context, uuid.UUID) (string, error) { return "", errors.New("db down") }, "en"},
		{"no lookup wired", nil, "en"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := getProfilePrompt(t, &Services{Schemas: v, UserLocale: c.loc})
			if want := profilePromptFor(c.want); got != want {
				t.Errorf("prompt = %q, want the %s text", got, c.want)
			}
		})
	}
}

// The real lookup: the account's users.locale picks the prompt text.
func TestProfileFromCVPromptReadsUsersLocale(t *testing.T) {
	r := newRig(t, time.Hour)

	for _, loc := range promptLocales {
		id, token := r.user()
		r.exec("UPDATE users SET locale = $2 WHERE id = $1", id, loc)

		res, err := r.as(token).GetPrompt(context.Background(), &mcp.GetPromptParams{Name: PromptProfileFromCV})
		if err != nil {
			t.Fatal(err)
		}

		if got := promptText(t, res)[0]; got != profilePromptFor(loc) {
			t.Errorf("locale %s: got %.60q", loc, got)
		}
	}
}
