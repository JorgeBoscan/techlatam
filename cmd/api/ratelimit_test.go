package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// The production wiring (rateLimit, apiHandler) limits an ordinary session to the configured calls a minute, leaves an
// admin session alone and limits the admin's own personal token: the limits come from the configuration through the
// one limits policy.
func TestRateLimit_ProductionWiringLimitsByConfigurationAndExemptsOnlyAnAdminSession(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), migratedTestDB(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	cfg := &config.Config{APICallsPerMinute: 2, MCPCallsPerHour: 60, MCPJobsPerDay: 500}
	who := auth.Identity{}
	authn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(rw, r.WithContext(auth.WithIdentity(r.Context(), who)))
		})
	}
	h := apiHandler(nil, authn, nil, rateLimit(cfg, pool), httpapi.WithSecondFactor(verifiedFactor{}))

	statuses := func(id auth.Identity, calls int) []int {
		id.UserID = uuid.New()
		id.Status = auth.StatusActive

		if _, err := pool.Exec(
			context.Background(),
			"INSERT INTO users (id, email) VALUES ($1, $2)",
			id.UserID,
			id.UserID.String()+"@example.test",
		); err != nil {
			t.Fatal(err)
		}

		who = id

		out := make([]int, 0, calls)

		for range calls {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/me/pause", nil))
			out = append(out, rec.Code)
		}

		return out
	}

	user := statuses(auth.Identity{Method: auth.MethodSession}, 3)
	if user[0] == http.StatusTooManyRequests || user[1] == http.StatusTooManyRequests ||
		user[2] != http.StatusTooManyRequests {
		t.Errorf("an ordinary session: statuses %v, want the third call refused with 429", user)
	}

	for i, code := range statuses(auth.Identity{Method: auth.MethodSession, Admin: true}, 5) {
		if code == http.StatusTooManyRequests {
			t.Errorf("an admin session: call %d was refused with 429", i+1)
		}
	}

	pat := statuses(auth.Identity{Method: auth.MethodPersonalToken, Admin: true, TokenID: uuid.New()}, 3)
	if pat[2] != http.StatusTooManyRequests {
		t.Errorf("an admin's personal token: statuses %v, want the third call refused with 429", pat)
	}
}
