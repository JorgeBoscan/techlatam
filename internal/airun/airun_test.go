package airun

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func TestUserFromContext(t *testing.T) {
	id := auth.Identity{UserID: uuid.New(), Username: "Google_123", Method: auth.MethodSession, Admin: true}

	got, ok := UserFromContext(auth.WithIdentity(context.Background(), id))
	if !ok || got.ID != id.UserID || got.Username != "Google_123" || !got.Admin {
		t.Errorf("session: got %+v, %v", got, ok)
	}

	id.Method = auth.MethodPersonalToken
	if _, ok = UserFromContext(auth.WithIdentity(context.Background(), id)); ok {
		t.Error("a personal token must not give a user")
	}

	if _, ok = UserFromContext(context.Background()); ok {
		t.Error("no identity must not give a user")
	}
}
