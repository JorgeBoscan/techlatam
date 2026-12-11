package airun

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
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

// A Service with no review part answers 501 for the three review operations, and only for them.
func TestService_NoReviewPartAnswers501(t *testing.T) {
	var s Service

	get, err := s.GetAIRunReview(context.Background(), httpapi.GetAIRunReviewRequestObject{})
	put, err2 := s.PutAIRunReview(context.Background(), httpapi.PutAIRunReviewRequestObject{})
	dismiss, err3 := s.DismissAIRunReview(context.Background(), httpapi.DismissAIRunReviewRequestObject{})

	if err != nil || err2 != nil || err3 != nil {
		t.Fatalf("errors: %v, %v, %v", err, err2, err3)
	}

	for name, got := range map[string]any{"get": get, "put": put, "dismiss": dismiss} {
		if _, ok := got.(httpapi.AIRunNotImplemented); !ok {
			t.Errorf("%s: %T, want httpapi.AIRunNotImplemented", name, got)
		}
	}
}
