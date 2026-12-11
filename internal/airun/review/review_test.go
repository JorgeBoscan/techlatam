package review_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

func (e *env) get(u user, id uuid.UUID) (httpapi.ServiceReviewState, int) {
	e.t.Helper()

	res, err := e.svc.GetAIRunReview(u.ctx(), httpapi.GetAIRunReviewRequestObject{Id: id})
	if err != nil {
		e.t.Fatal(err)
	}

	switch r := res.(type) {
	case httpapi.GetAIRunReview200JSONResponse:
		return httpapi.ServiceReviewState(r), http.StatusOK
	case httpapi.GetAIRunReview404JSONResponse:
		return httpapi.ServiceReviewState{}, http.StatusNotFound
	}

	e.t.Fatalf("unexpected response %T", res)

	return httpapi.ServiceReviewState{}, 0
}

// put returns the HTTP status the response would carry, and the state when it is a 200.
func (e *env) put(u user, id uuid.UUID, stars int, comment *string) (httpapi.ServiceReviewState, int) {
	e.t.Helper()

	res, err := e.svc.PutAIRunReview(u.ctx(), httpapi.PutAIRunReviewRequestObject{
		Id: id, Body: &httpapi.PutAIRunReviewJSONRequestBody{Stars: stars, Comment: comment},
	})
	if err != nil {
		e.t.Fatal(err)
	}

	switch r := res.(type) {
	case httpapi.PutAIRunReview200JSONResponse:
		return httpapi.ServiceReviewState(r), http.StatusOK
	case httpapi.PutAIRunReview400JSONResponse:
		return httpapi.ServiceReviewState{}, http.StatusBadRequest
	case httpapi.PutAIRunReview403JSONResponse:
		return httpapi.ServiceReviewState{}, http.StatusForbidden
	case httpapi.PutAIRunReview404JSONResponse:
		return httpapi.ServiceReviewState{}, http.StatusNotFound
	case httpapi.PutAIRunReview409JSONResponse:
		return httpapi.ServiceReviewState{}, http.StatusConflict
	}

	e.t.Fatalf("unexpected response %T", res)

	return httpapi.ServiceReviewState{}, 0
}

func (e *env) dismiss(u user, id uuid.UUID) int {
	e.t.Helper()

	res, err := e.svc.DismissAIRunReview(u.ctx(), httpapi.DismissAIRunReviewRequestObject{Id: id})
	if err != nil {
		e.t.Fatal(err)
	}

	switch res.(type) {
	case httpapi.DismissAIRunReview204Response:
		return http.StatusNoContent
	case httpapi.DismissAIRunReview404JSONResponse:
		return http.StatusNotFound
	}

	e.t.Fatalf("unexpected response %T", res)

	return 0
}

func ptr[T any](v T) *T { return &v }

func TestGet_EveryState(t *testing.T) {
	e := newEnv(t)
	owner, admin := e.addUser(false), e.addUser(true)

	offered := e.addRanking(owner, thisMonth, "done")
	dismissed := e.addRanking(owner, thisMonth, "done")
	sent := e.addRanking(owner, thisMonth, "done")
	locked := e.addRanking(owner, lastMonth, "done")
	oldUnreviewed := e.addRanking(owner, lastMonth, "done")
	running := e.addRanking(owner, thisMonth, "running")
	adminOwn := e.addRanking(admin, thisMonth, "done")

	e.dismiss(owner, dismissed)
	e.put(owner, sent, 4, ptr("good"))
	e.exec(`INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, comment) VALUES ($1, $2, $3, 2, 'meh')`,
		uuid.New(), owner.id, locked)

	for _, tc := range []struct {
		name  string
		u     user
		id    uuid.UUID
		state httpapi.ServiceReviewStateState
		stars int
	}{
		{"offer", owner, offered, httpapi.ServiceReviewStateStateOffer, 0},
		{"dismissed", owner, dismissed, httpapi.ServiceReviewStateStateDismissed, 0},
		{"sent in its month", owner, sent, httpapi.ServiceReviewStateStateSent, 4},
		{"locked after its month", owner, locked, httpapi.ServiceReviewStateStateLocked, 2},
		{"an earlier month never reviewed", owner, oldUnreviewed, httpapi.ServiceReviewStateStateNone, 0},
		{"not finished", owner, running, httpapi.ServiceReviewStateStateNone, 0},
		{"admin", admin, adminOwn, httpapi.ServiceReviewStateStateNone, 0},
	} {
		got, status := e.get(tc.u, tc.id)
		if status != http.StatusOK || got.State != tc.state {
			t.Errorf("%s: %d %q, want 200 %q", tc.name, status, got.State, tc.state)
		}

		if tc.stars > 0 && (got.Stars == nil || *got.Stars != tc.stars) {
			t.Errorf("%s: stars %v, want %d", tc.name, got.Stars, tc.stars)
		}

		if tc.stars == 0 && (got.Stars != nil || got.Comment != nil) {
			t.Errorf("%s: carries a review it has not got", tc.name)
		}
	}
}

// Another person's ranking, and one that does not exist, both answer 404 so a ranking's existence never leaks.
func TestAnotherUsersRankingIs404ForEveryOperation(t *testing.T) {
	e := newEnv(t)
	owner, other := e.addUser(false), e.addUser(false)
	id := e.addRanking(owner, thisMonth, "done")

	if _, status := e.get(other, id); status != http.StatusNotFound {
		t.Errorf("GET: %d, want 404", status)
	}

	if _, status := e.put(other, id, 5, nil); status != http.StatusNotFound {
		t.Errorf("PUT: %d, want 404", status)
	}

	if status := e.dismiss(other, id); status != http.StatusNotFound {
		t.Errorf("dismiss: %d, want 404", status)
	}

	if _, status := e.get(owner, uuid.New()); status != http.StatusNotFound {
		t.Errorf("unknown id: %d, want 404", status)
	}

	if n := e.count("SELECT count(*) FROM service_reviews"); n != 0 {
		t.Errorf("%d reviews stored for another user's ranking", n)
	}

	if n := e.count("SELECT count(*) FROM review_prompts"); n != 0 {
		t.Errorf("%d dismissals stored for another user's ranking", n)
	}
}

// F12/FR-004: an admin account never reviews; the server refuses it, whatever the ranking.
func TestPut_AdminIsRefused403AndStoresNothing(t *testing.T) {
	e := newEnv(t)
	admin := e.addUser(true)
	id := e.addRanking(admin, thisMonth, "done")

	if _, status := e.put(admin, id, 5, ptr("hello")); status != http.StatusForbidden {
		t.Fatalf("admin PUT: %d, want 403", status)
	}

	if n := e.count("SELECT count(*) FROM service_reviews"); n != 0 {
		t.Errorf("%d reviews stored for an admin", n)
	}
}

func TestPut_EditInTheMonthReplacesTheReview(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	id := e.addRanking(u, thisMonth, "done")

	if _, status := e.put(u, id, 4, ptr("  fine  ")); status != http.StatusOK {
		t.Fatalf("first PUT: %d", status)
	}

	got, status := e.put(u, id, 5, ptr("   "))
	if status != http.StatusOK || got.State != httpapi.ServiceReviewStateStateSent || *got.Stars != 5 ||
		got.Comment != nil {
		t.Fatalf("second PUT: %d %+v, want sent, 5 stars and no comment (blank is NULL)", status, got)
	}

	if n := e.count(
		"SELECT count(*) FROM service_reviews WHERE ai_ranking_id = $1 AND stars = 5 AND comment IS NULL",
		id,
	); n != 1 {
		t.Errorf("want exactly one replaced review, found %d", n)
	}

	if _, status = e.put(u, id, 3, ptr("  kept as typed inside  ")); status != http.StatusOK {
		t.Fatal(status)
	}

	state, _ := e.get(u, id)
	if state.Comment == nil || *state.Comment != "kept as typed inside" {
		t.Errorf("comment %v, want it trimmed at the ends only", state.Comment)
	}
}

func TestPut_NextMonthIs409AndKeepsTheReview(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	id := e.addRanking(u, thisMonth, "done")
	e.put(u, id, 4, ptr("good"))

	e.svc.Now = func() time.Time { return time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC) }

	if _, status := e.put(u, id, 1, ptr("changed")); status != http.StatusConflict {
		t.Fatalf("PUT next month: %d, want 409", status)
	}

	state, _ := e.get(u, id)
	if state.State != httpapi.ServiceReviewStateStateLocked || *state.Stars != 4 || *state.Comment != "good" {
		t.Errorf("after the month: %+v, want the original review, locked", state)
	}
}

func TestPut_Validation(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	id := e.addRanking(u, thisMonth, "done")

	for _, tc := range []struct {
		name    string
		stars   int
		comment *string
		want    int
	}{
		{"zero stars", 0, nil, http.StatusBadRequest},
		{"six stars", 6, nil, http.StatusBadRequest},
		{"501 characters", 3, ptr(strings.Repeat("a", 501)), http.StatusBadRequest},
		{"501 characters, multi-byte", 3, ptr(strings.Repeat("ñ", 501)), http.StatusBadRequest},
		{"500 characters, multi-byte", 3, ptr(strings.Repeat("ñ", 500)), http.StatusOK},
		{"a NUL byte", 3, ptr("a\x00b"), http.StatusBadRequest},
		{"stars only", 1, nil, http.StatusOK},
	} {
		if _, status := e.put(u, id, tc.stars, tc.comment); status != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, status, tc.want)
		}
	}

	res, err := e.svc.PutAIRunReview(u.ctx(), httpapi.PutAIRunReviewRequestObject{Id: id})
	if _, ok := res.(httpapi.PutAIRunReview400JSONResponse); err != nil || !ok {
		t.Errorf("no body: %T %v, want 400", res, err)
	}

	unfinished := e.addRanking(u, thisMonth, "running")
	if _, status := e.put(u, unfinished, 3, nil); status != http.StatusNotFound {
		t.Errorf("an unfinished ranking: %d, want 404", status)
	}
}

func TestDismiss_IsRememberedAndIdempotent(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	id := e.addRanking(u, thisMonth, "done")

	for range 2 {
		if status := e.dismiss(u, id); status != http.StatusNoContent {
			t.Fatalf("dismiss: %d, want 204", status)
		}
	}

	if state, _ := e.get(u, id); state.State != httpapi.ServiceReviewStateStateDismissed {
		t.Errorf("state %q, want dismissed", state.State)
	}

	if n := e.count("SELECT count(*) FROM review_prompts"); n != 1 {
		t.Errorf("%d dismissal rows, want 1", n)
	}
}

func TestNoSessionIs401(t *testing.T) {
	e := newEnv(t)

	res, err := e.svc.GetAIRunReview(context.Background(), httpapi.GetAIRunReviewRequestObject{Id: uuid.New()})
	if _, ok := res.(httpapi.GetAIRunReview401JSONResponse); err != nil || !ok {
		t.Errorf("%T %v, want 401", res, err)
	}
}

// The comment is never logged: a storage failure logs the error and nothing from the request.
func TestAStorageFailureNeverLogsTheComment(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(false)
	id := e.addRanking(u, thisMonth, "done")
	e.pool.Close()

	const secret = "my secret comment 4711"

	_, err := e.svc.PutAIRunReview(u.ctx(), httpapi.PutAIRunReviewRequestObject{
		Id: id, Body: &httpapi.PutAIRunReviewJSONRequestBody{Stars: 5, Comment: ptr(secret)},
	})
	if err == nil {
		t.Fatal("a closed pool must fail")
	}

	if e.logs.Len() == 0 || strings.Contains(e.logs.String(), secret) {
		t.Errorf("log %q: want an error line without the comment", e.logs.String())
	}
}
