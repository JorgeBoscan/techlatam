package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const addJobProfile = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
	`"seniority":"senior","skills":[{"name":"Go"}],"languages":[{"code":"en","level":"B2"}],` +
	`"location":{"country":"CL"},"work_modes":["remote"]}`

const addJobBody = `{"url":"https://careers.example.com/jobs/42","company":"Elsewhere Inc",` +
	`"title":"Senior Backend Engineer","location":"Remote - Chile","notes":"Go. Fully remote."}`

// addedJobsWorld is the real wiring (serviceOptions: the same services the API starts with) over a migrated test
// database, with two signed-in users who each have a profile.
type addedJobsWorld struct {
	t       *testing.T
	handler http.Handler
	who     auth.Identity // the caller of the next request
	a, b    uuid.UUID
	pool    *pgxpool.Pool
}

func newAddedJobsWorld(t *testing.T) *addedJobsWorld {
	t.Helper()

	dsn := migratedTestDB(t)

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(pool, v).Activate(
		context.Background(), os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatalf("activating the sample settings: %v", err)
	}

	cfg := &config.Config{
		ProfileCVCooldownDays: 30, ProfileCorrectionWindowHours: 24, AddedJobsDailyLimit: 2, AddedJobsTotalLimit: 200,
	}

	opts, err := serviceOptions(cfg, pool)
	if err != nil {
		t.Fatal(err)
	}

	w := &addedJobsWorld{t: t, a: uuid.New(), b: uuid.New(), pool: pool}
	authn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(rw, r.WithContext(auth.WithIdentity(r.Context(), w.who)))
		})
	}
	w.handler = apiHandler(
		store.New(pool),
		authn,
		nil,
		httpapi.NoLimits,
		append(opts, httpapi.WithSecondFactor(verifiedFactor{}))...)

	profiles := profile.NewService(pool, v, 30*24*time.Hour, 24*time.Hour)

	for _, id := range []uuid.UUID{w.a, w.b} {
		if _, err = pool.Exec(
			context.Background(),
			"INSERT INTO users (id, email) VALUES ($1, $2)",
			id,
			id.String()+"@example.test",
		); err != nil {
			t.Fatal(err)
		}

		if _, err = profiles.SetProfile(context.Background(), id, json.RawMessage(addJobProfile)); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

func (w *addedJobsWorld) as(id uuid.UUID) {
	w.who = auth.Identity{UserID: id, Method: auth.MethodSession, Status: auth.StatusActive}
}

func (w *addedJobsWorld) do(method, path, body string) (int, map[string]any) {
	w.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)

	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)

	return rec.Code, out
}

// The WP01 seam wired to the real services: 201 with the stored job, 400 and 429 in the error shape, the counter, and
// user B getting 404 on user A's job (FR-006).
func TestAddedJobs_EndToEndOverHTTP(t *testing.T) {
	w := newAddedJobsWorld(t)
	w.as(w.a)

	code, job := w.do(http.MethodPost, "/v1/me/added-jobs", addJobBody)
	src, _ := job["source"].(map[string]any)

	if code != http.StatusCreated || src["type"] != "user_added" || src["name"] != "careers.example.com" ||
		src["attribution"] != "Added by you" || job["id"] == nil {
		t.Fatalf("POST = %d %v, want 201 with a complete user_added source", code, job)
	}

	id, _ := job["id"].(string)

	code, bad := w.do(http.MethodPost, "/v1/me/added-jobs", strings.Replace(addJobBody, "https://", "http://", 1))
	errBody, _ := bad["error"].(map[string]any)

	if code != http.StatusBadRequest || errBody["code"] != "invalid_url" ||
		strings.Contains(w.mustJSON(bad), "careers.example") {
		t.Errorf("a http link = %d %v, want 400 invalid_url without the value", code, bad)
	}

	if code, _ = w.do(http.MethodPost, "/v1/me/added-jobs", addJobBody); code != http.StatusCreated {
		t.Fatalf("second add = %d, want 201 (limit is 2 a day in this test)", code)
	}

	code, limited := w.do(http.MethodPost, "/v1/me/added-jobs", addJobBody)
	errBody, _ = limited["error"].(map[string]any)

	if code != http.StatusTooManyRequests || errBody["code"] != "daily_limit_reached" ||
		errBody["next_allowed_at"] == nil {
		t.Errorf("third add = %d %v, want 429 daily_limit_reached with next_allowed_at", code, limited)
	}

	usage := w.expect(http.MethodGet, "/v1/me/added-jobs/usage", "", http.StatusOK)
	if usage["today"] != float64(2) || usage["daily_limit"] != float64(2) || usage["total_limit"] != float64(200) {
		t.Errorf("usage = %v, want 2 today with limits 2 and 200", usage)
	}

	if got := w.expect(http.MethodGet, "/v1/jobs/"+id, "", http.StatusOK); got["id"] != id { // owner control
		t.Errorf("owner GET job = %v, want the job", got)
	}

	w.as(w.b)
	w.expect(http.MethodGet, "/v1/jobs/"+id, "", http.StatusNotFound)

	if list := w.expect(http.MethodGet, "/v1/jobs", "", http.StatusOK); strings.Contains(w.mustJSON(list), id) {
		t.Error("B's list contains A's job")
	}

	w.expect(http.MethodPatch, "/v1/jobs/"+id+"/status", `{"status":"saved"}`, http.StatusNotFound)
}

// expect makes a request and fails the test unless it answers want.
func (w *addedJobsWorld) expect(method, path, body string, want int) map[string]any {
	w.t.Helper()

	code, out := w.do(method, path, body)
	if code != want {
		w.t.Errorf("%s %s = %d %v, want %d", method, path, code, out, want)
	}

	return out
}

func (w *addedJobsWorld) mustJSON(v any) string {
	w.t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		w.t.Fatal(err)
	}

	return string(raw)
}
