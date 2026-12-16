package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
)

type grantCall struct {
	op, note string
	actor    auth.Identity
	user     uuid.UUID
}

// recordingGrants records what the handlers pass and answers err.
type recordingGrants struct {
	calls []grantCall
	err   error
}

func (r *recordingGrants) Grant(_ context.Context, actor auth.Identity, u uuid.UUID, note string) error {
	r.calls = append(r.calls, grantCall{"grant", note, actor, u})

	return r.err
}

func (r *recordingGrants) Revoke(_ context.Context, actor auth.Identity, u uuid.UUID, note string) error {
	r.calls = append(r.calls, grantCall{"revoke", note, actor, u})

	return r.err
}

func grantRequest(t *testing.T, svc AIGrantService, method, body string) *httptest.ResponseRecorder {
	t.Helper()

	var opts []ServerOption
	if svc != nil {
		opts = append(opts, WithAIGrants(svc))
	}

	h, _ := NewHandler(
		NewServer(nil, opts...),
		MiddlewaresWithPause(identityAuth(adminSession), nil, verifiedStates{})...)
	req := httptest.NewRequestWithContext(
		context.Background(), method, "/v1/admin/users/"+uuid.Nil.String()+"/ai-grant", strings.NewReader(body),
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestAIGrant_NoServiceIs501(t *testing.T) {
	for _, m := range []string{http.MethodPut, http.MethodDelete} {
		if rec := grantRequest(t, nil, m, ""); rec.Code != http.StatusNotImplemented {
			t.Errorf("%s with no service: %d, want 501", m, rec.Code)
		}
	}
}

func TestAIGrant_PassesTheActorTheAccountAndATrimmedNote(t *testing.T) {
	svc := &recordingGrants{}

	for _, tc := range []struct{ method, body, op, note string }{
		{http.MethodPut, `{"note":"  vouched for  "}`, "grant", "vouched for"},
		{http.MethodPut, ``, "grant", ""},
		{http.MethodPut, `{}`, "grant", ""},
		{http.MethodDelete, `{"note":"left the programme"}`, "revoke", "left the programme"},
		{http.MethodDelete, ``, "revoke", ""},
		{http.MethodPut, `{"note":"` + strings.Repeat("ñ", 200) + `"}`, "grant", strings.Repeat("ñ", 200)},
	} {
		svc.calls = nil

		if rec := grantRequest(t, svc, tc.method, tc.body); rec.Code != http.StatusNoContent {
			t.Fatalf("%s %q: %d %s, want 204", tc.method, tc.body, rec.Code, rec.Body)
		}

		if len(svc.calls) != 1 || svc.calls[0].op != tc.op || svc.calls[0].note != tc.note ||
			svc.calls[0].user != uuid.Nil || svc.calls[0].actor.Subject != adminSession.Subject {
			t.Errorf(
				"%s %q: service saw %+v, want %s with note %q for the admin",
				tc.method,
				tc.body,
				svc.calls,
				tc.op,
				tc.note,
			)
		}
	}
}

func TestAIGrant_RefusesABadNoteBeforeTheService(t *testing.T) {
	svc := &recordingGrants{}

	for name, body := range map[string]string{
		"a 201-character note":    `{"note":"` + strings.Repeat("ñ", 201) + `"}`,
		"another field":           `{"note":"x","reason":"y"}`,
		"not JSON":                `{"note":`,
		"a note that is a number": `{"note":5}`,
	} {
		for _, m := range []string{http.MethodPut, http.MethodDelete} {
			rec := grantRequest(t, svc, m, body)
			if rec.Code != http.StatusBadRequest || codeOf(t, rec) != "bad_request" {
				t.Errorf("%s %s: %d %s, want 400 bad_request", m, name, rec.Code, rec.Body)
			}
		}
	}

	if len(svc.calls) != 0 {
		t.Errorf("the service was called %d times for a bad note", len(svc.calls))
	}
}

func TestAIGrant_ServiceErrorsMapToTheStandardAnswers(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{account.ErrUserNotFound, http.StatusNotFound},
		{errors.New("db down"), http.StatusInternalServerError},
	} {
		rec := grantRequest(t, &recordingGrants{err: tc.err}, http.MethodPut, "")
		if rec.Code != tc.code {
			t.Errorf("service error %v: %d, want %d", tc.err, rec.Code, tc.code)
		}
	}
}
