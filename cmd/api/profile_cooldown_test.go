package main

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// The regular profile route over the real wiring: with the same stored dates (cooldown running, window over) a CV
// change is refused for a user and accepted for an admin, because the CV cooldown comes from the limits policy
// (FR-008, ARCHITECTURE §16).
func TestProfileRoute_CVCooldownFollowsTheLimitsPolicy(t *testing.T) {
	w := newAddedJobsWorld(t)
	changed := strings.Replace(addJobProfile, `"Backend Engineer"`, `"Staff Engineer"`, 1)

	for _, admin := range []bool{false, true} {
		if _, err := w.pool.Exec(context.Background(),
			`UPDATE profiles SET correction_until = now() - interval '1 hour',
			 next_cv_upload_at = now() + interval '10 days' WHERE user_id = $1`, w.a); err != nil {
			t.Fatal(err)
		}

		w.who = auth.Identity{UserID: w.a, Method: auth.MethodSession, Status: auth.StatusActive, Admin: admin}
		code, body := w.do(http.MethodPut, "/v1/me/profile", changed)

		switch {
		case admin && code != http.StatusOK:
			t.Errorf("an admin's CV change = %d %v, want 200", code, body)
		case !admin && code != http.StatusConflict:
			t.Errorf("a user's CV change inside the cooldown = %d %v, want 409", code, body)
		}
	}
}
