package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

const refreshPath = "/v1/admin/settings/refresh"

var adminSession = auth.Identity{
	UserID: uuid.MustParse("22222222-2222-4222-8222-222222222222"), Subject: "dev:admin",
	Method: auth.MethodSession, Admin: true, Status: auth.StatusActive,
}

// blockingRefresher waits for its context, as a refresh stuck on a slow repo does until its own timeout.
type blockingRefresher struct{ timeout time.Duration }

// deadlineRecorder records the write deadline a handler asks for, as net/http's response writer would honour it.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

type fakeRefresher struct {
	res   settings.Result
	err   error
	actor settings.Actor
	calls int
}

func (f *fakeRefresher) Run(_ context.Context, a settings.Actor) (settings.Result, error) {
	f.calls++
	f.actor = a
	return f.res, f.err
}

// neverRefreshed is the lookup of a database with no settings refresh yet.
func neverRefreshed(context.Context) (time.Duration, bool, error) { return 0, false, nil }

func refreshHandler(f SettingsRefresher) http.Handler {
	return refreshHandlerWith(f, neverRefreshed, 0)
}

func refreshHandlerWith(f SettingsRefresher, last LastRefreshFunc, write time.Duration) http.Handler {
	srv := NewServer(nil, WithSettingsRefresh(f, last, write))
	h, _ := NewHandler(srv, MiddlewaresWithPause(identityAuth(adminSession), nil, verifiedStates{})...)
	return h
}

func post(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, refreshPath, nil))
	return rec
}

func TestRefreshSettings_ReportsCountsAndNamesTheAdmin(t *testing.T) {
	f := &fakeRefresher{res: settings.Result{
		Outcome: settings.OutcomeActivated, Origin: "github:abc", Files: 7, JobsSkipped: 3, JobsUnskipped: 1,
		UnusedJobIDs: []string{"greenhouse:42"},
	}}
	rec := post(refreshHandler(f))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := `{"files":7,"jobs_skipped":3,"jobs_unskipped":1,"origin":"github:abc",` +
		`"outcome":"activated","unused_job_ids":["greenhouse:42"]}`
	gotJSON, _ := json.Marshal(got)
	if string(gotJSON) != want {
		t.Errorf("body = %s, want %s", gotJSON, want)
	}
	if f.actor.UserID != adminSession.UserID.String() {
		t.Errorf("actor %+v, want the admin's user id", f.actor)
	}
}

func TestRefreshSettings_NoUnusedIDsIsAnEmptyList(t *testing.T) {
	rec := post(
		refreshHandler(&fakeRefresher{res: settings.Result{Outcome: settings.OutcomeUnchanged, Origin: "github:a"}}),
	)
	if !strings.Contains(rec.Body.String(), `"unused_job_ids":[]`) {
		t.Errorf("body = %s, want an empty list, not null", rec.Body)
	}
}

func TestRefreshSettings_FailuresMapToStatusAndCodeAndNeverEchoDetail(t *testing.T) {
	const secret = "tok_SECRET"
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrUnreachable), 502, "repo_unreachable"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrAuth), 502, "repo_refused"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrTooLarge), 502, "settings_too_large"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrUpstream), 502, "repo_bad_response"},
		{settings.ErrTokenMissing, 502, "settings_token_missing"},
		{settings.ErrFetch, 502, "repo_unreachable"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrTimeout), 504, "refresh_timeout"},
		{context.DeadlineExceeded, 504, "refresh_timeout"},
		{errors.New("database said " + secret), 500, "refresh_failed"},
	}
	for _, tc := range tests {
		rec := post(refreshHandler(&fakeRefresher{err: tc.err}))
		if rec.Code != tc.status {
			t.Errorf("%v: status %d, want %d", tc.err, rec.Code, tc.status)
		}
		if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != tc.code {
			t.Errorf("%v: code %q, want %q", tc.err, e.Error.Code, tc.code)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%v: the body shows the error text: %s", tc.err, rec.Body)
		}
	}
}

func TestRefreshSettings_ABadSetIs422WithAtMost50Details(t *testing.T) {
	probs := make([]settings.Problem, 0, 60)
	for i := range 60 {
		probs = append(
			probs,
			settings.Problem{File: "settings/global.yaml", Path: fmt.Sprintf("defaults.x%d", i), Rule: "unknown field"},
		)
	}
	rec := post(refreshHandler(&fakeRefresher{err: &settings.ValidationError{Problems: probs}}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	e := decodeError(t, rec.Body.Bytes())
	if e.Error.Code != "settings_invalid" || e.Error.Details == nil || len(*e.Error.Details) != 50 {
		t.Fatalf("error = %+v, want settings_invalid with 50 details", e.Error)
	}
	if d := (*e.Error.Details)[0]; d.File != "settings/global.yaml" || d.Path != "defaults.x0" ||
		d.Rule != "unknown field" {
		t.Errorf("first detail = %+v", d)
	}
}

// One guard only: a user session and a personal token never reach the refresher.
func TestRefreshSettings_OnlyAnAdminSessionReachesTheRefresher(t *testing.T) {
	f := &fakeRefresher{}
	user := adminSession
	user.Admin = false
	token := adminSession
	token.Method = auth.MethodPersonalToken
	for name, id := range map[string]auth.Identity{"user": user, "token": token} {
		h, _ := NewHandler(
			NewServer(nil, WithSettingsRefresh(f, neverRefreshed, 0)),
			MiddlewaresWithPause(identityAuth(id), nil, verifiedStates{})...)
		if rec := post(h); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
	if f.calls != 0 {
		t.Errorf("the refresher ran %d times for callers that are not admins", f.calls)
	}
}

func TestRefreshSettings_WithoutARefresherIsNotImplemented(t *testing.T) {
	h, _ := NewHandler(NewServer(nil), MiddlewaresWithPause(identityAuth(adminSession), nil, verifiedStates{})...)
	if rec := post(h); rec.Code != http.StatusNotImplemented {
		t.Errorf("status %d, want 501", rec.Code)
	}
}

func refreshedAgo(d time.Duration) LastRefreshFunc {
	return func(context.Context) (time.Duration, bool, error) { return d, true, nil }
}

func TestRefreshWait(t *testing.T) {
	tests := []struct {
		age  time.Duration
		want int
	}{
		{0, 60},
		{20 * time.Second, 40},
		{59100 * time.Millisecond, 1}, // rounded up, never 0
		{59 * time.Second, 1},
		{60 * time.Second, 0},
		{61 * time.Second, 0},
		{-5 * time.Second, 60}, // a database clock jump never waits more than the cooldown
	}
	for _, tc := range tests {
		if got := refreshWait(tc.age); got != tc.want {
			t.Errorf("age %v: wait %d, want %d", tc.age, got, tc.want)
		}
	}
}

func TestRefreshSettings_CooldownRefusesWithRetryAfterAndRunsNothing(t *testing.T) {
	tests := []struct {
		ago        time.Duration
		retryAfter string
	}{
		{10 * time.Second, "50"},
		{59200 * time.Millisecond, "1"}, // rounded up, never 0
		{59 * time.Second, "1"},         // one second inside the window still refuses
		{0, "60"},
		{-5 * time.Second, "60"}, // a database clock jump never waits more than the cooldown
	}
	for _, tc := range tests {
		f := &fakeRefresher{res: settings.Result{Outcome: settings.OutcomeActivated}}
		rec := post(refreshHandlerWith(f, refreshedAgo(tc.ago), 0))
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("%v ago: status %d, body %s", tc.ago, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Retry-After"); got != tc.retryAfter {
			t.Errorf("%v ago: Retry-After %q, want %q", tc.ago, got, tc.retryAfter)
		}
		e := decodeError(t, rec.Body.Bytes())
		if e.Error.Code != "rate_limited" {
			t.Errorf("%v ago: code %q, want rate_limited", tc.ago, e.Error.Code)
		}
		const want = "A settings refresh ran less than a minute ago. Try again in a minute."
		if e.Error.Message != want {
			t.Errorf("%v ago: message %q, want %q", tc.ago, e.Error.Message, want)
		}
		if f.calls != 0 {
			t.Errorf(
				"%v ago: Run was called %d times inside the cooldown (it would write an audit row)",
				tc.ago,
				f.calls,
			)
		}
	}
}

func TestRefreshSettings_RunsOnceTheCooldownPassedOrThereIsNoPriorAttempt(t *testing.T) {
	for name, last := range map[string]LastRefreshFunc{
		"60 s ago":   refreshedAgo(60 * time.Second),
		"an hour":    refreshedAgo(time.Hour),
		"no attempt": neverRefreshed,
	} {
		f := &fakeRefresher{res: settings.Result{Outcome: settings.OutcomeUnchanged}}
		rec := post(refreshHandlerWith(f, last, 0))
		if rec.Code != http.StatusOK || f.calls != 1 {
			t.Errorf("%s: status %d, Run calls %d; want 200 and 1", name, rec.Code, f.calls)
		}
	}
}

func TestRefreshSettings_ALookupFailureFailsClosedAndSaysNothingAboutIt(t *testing.T) {
	f := &fakeRefresher{}
	last := func(context.Context) (time.Duration, bool, error) {
		return 0, false, errors.New("db said tok_SECRET")
	}
	rec := post(refreshHandlerWith(f, last, 0))
	if rec.Code != http.StatusInternalServerError || f.calls != 0 {
		t.Fatalf("status %d, Run calls %d; want 500 and 0", rec.Code, f.calls)
	}
	if e := decodeError(
		t,
		rec.Body.Bytes(),
	); e.Error.Code != "internal" ||
		strings.Contains(rec.Body.String(), "tok_SECRET") {
		t.Errorf("body %s, want code internal and no error text", rec.Body)
	}
}

func (b blockingRefresher) Run(ctx context.Context, _ settings.Actor) (settings.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	<-ctx.Done()
	return settings.Result{}, ctx.Err()
}

func TestRefreshSettings_ATimedOutRefreshAnswers504(t *testing.T) {
	rec := post(refreshHandlerWith(blockingRefresher{20 * time.Millisecond}, neverRefreshed, time.Second))
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != "refresh_timeout" {
		t.Errorf("code %q, want refresh_timeout", e.Error.Code)
	}
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error { d.deadline = t; return nil }

func TestRefreshSettings_TheRouteSetsItsOwnWriteDeadline(t *testing.T) {
	h := refreshHandlerWith(&fakeRefresher{}, neverRefreshed, 20*time.Second)
	rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, refreshPath, nil))
	if d := time.Until(rec.deadline); d < 19*time.Second || d > 20*time.Second {
		t.Errorf("write deadline in %v, want about 20s", d)
	}
}

func TestWithSettingsRefresh_ANilLookupPanicsWhenTheServerIsBuilt(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("NewServer with a nil last-refresh lookup did not panic")
		}
	}()
	NewServer(nil, WithSettingsRefresh(&fakeRefresher{}, nil, 0))
}
