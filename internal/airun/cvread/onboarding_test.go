package cvread

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// purposeGuards records the purpose each check was made for.
type purposeGuards struct{ seen *[]airun.Purpose }

// spyProfiles fails the test when the profile service is asked to store, and counts every call.
type spyProfiles struct {
	Profiles
	t       *testing.T
	puts    int
	previed int
}

type spyContents struct{ t *testing.T }

func (g purposeGuards) Check(_ context.Context, _ airun.User, p airun.Purpose) error {
	*g.seen = append(*g.seen, p)

	return nil
}

func (s *spyProfiles) PutCV(context.Context, uuid.UUID, json.RawMessage, profile.Source) (profile.Result, error) {
	s.puts++

	s.t.Error("a read with save=false asked the profile service to store the CV part")

	return profile.Result{}, nil
}

func (s *spyProfiles) PreviewCV(ctx context.Context, body json.RawMessage) (profile.CV, error) {
	s.previed++

	return s.Profiles.PreviewCV(ctx, body)
}

func (s spyContents) UpsertCVContent(context.Context, store.UpsertCVContentParams) error {
	s.t.Error("a read with save=false stored cv_content.v1")

	return nil
}

// readSave is read with the save parameter set.
func (r *rig) readSave(save bool) (int, map[string]any) {
	r.t.Helper()

	resp, err := r.svc.ReadAIRunCV(r.ctx(false), httpapi.ReadAIRunCVRequestObject{
		Params: httpapi.ReadAIRunCVParams{Save: &save},
		Body:   formReader(r.t, "file", "cv_fixture.txt", fixture(r.t, "cv_fixture.txt")),
	})
	if err != nil {
		r.t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	if err = resp.VisitReadAIRunCVResponse(rec); err != nil {
		r.t.Fatal(err)
	}

	var body map[string]any
	if err = json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		r.t.Fatalf("body is not JSON: %v", err)
	}

	return rec.Code, body
}

// FR-006 (privacy, mutation-proven): a read with save=false stores nothing and the profile service is never asked to
// store: no profile, profile history or cv_content row, no contact detail or CV text in any table or log. The
// response carries the contact details and the CV part (positive control).
func TestReadCV_NoSaveStoresNothingAndLeaksNothing(t *testing.T) {
	buf := logs(t)
	r := newRig(t, echoAnswer())
	spy := &spyProfiles{Profiles: r.svc.Profiles, t: t}
	r.svc.Profiles, r.svc.Contents = spy, spyContents{t}

	code, body := r.readSave(false)
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, body)
	}

	if spy.puts != 0 || spy.previed != 1 {
		t.Errorf("PutCV %d times, PreviewCV %d times; want 0 and 1", spy.puts, spy.previed)
	}

	contact, _ := body["contact"].(map[string]any)
	part, _ := body["profile_cv_part"].(map[string]any)

	if contact["email"] != "valentina.quispe@example.com" || part["seniority"] != "senior" {
		t.Fatalf("the response must carry the contact details and the CV part: %v", body)
	}

	if _, bad := part["unknown_field"]; bad {
		t.Error("unknown fields must be dropped")
	}

	for _, table := range []string{"profiles", "profile_history", "cv_contents"} {
		if n := r.count(table); n != 0 {
			t.Errorf("%s holds %d rows after a no-save read", table, n)
		}
	}

	text, _ := Extract("cv_fixture.txt", fixture(t, "cv_fixture.txt"))

	assertNone(t, "the database", r.dump(), secrets)
	assertNone(t, "the database", r.dump(), []string{text[:120], `"contact"`, "<cv>"})
	assertNone(t, "the logs", buf.String(), append(secrets, text[:60], "<cv>"))

	if len(r.ledger.entries) != 1 || !r.ledger.entries[0].Succeeded ||
		r.ledger.entries[0].Purpose != airun.PurposeCVRead {
		t.Errorf("ledger = %+v, want one successful cv_read row", r.ledger.entries)
	}
}

// A no-save read is guarded as the onboarding purpose, a saving read (default or explicit) as the CV read, and the
// guards run before the model in both.
func TestReadCV_GuardPurposeFollowsSave(t *testing.T) {
	for name, c := range map[string]struct {
		save *bool
		want airun.Purpose
	}{
		"false":   {ptr(false), airun.PurposeCVReadOnboarding},
		"true":    {ptr(true), airun.PurposeCVRead},
		"default": {nil, airun.PurposeCVRead},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, echoAnswer())

			var seen []airun.Purpose

			r.svc.Shared.Guards = purposeGuards{&seen}

			resp, err := r.svc.ReadAIRunCV(r.ctx(false), httpapi.ReadAIRunCVRequestObject{
				Params: httpapi.ReadAIRunCVParams{Save: c.save},
				Body:   formReader(t, "file", "cv_fixture.txt", fixture(t, "cv_fixture.txt")),
			})
			if err != nil {
				t.Fatal(err)
			}

			if rec := httptest.NewRecorder(); resp.VisitReadAIRunCVResponse(rec) != nil || rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}

			if len(seen) != 1 || seen[0] != c.want {
				t.Errorf("guards asked for %v, want [%s]", seen, c.want)
			}
		})
	}
}

// A read with save=false refuses as the guards say before any model call, and keeps the same refusals (kill switch,
// budget, consent, the per-user cap) as a saving read.
func TestReadCV_NoSaveGuardRefusalsStopBeforeTheModel(t *testing.T) {
	for _, reason := range []string{"no_consent", "used", "paused", "budget", "not_eligible"} {
		t.Run(reason, func(t *testing.T) {
			r := newRig(t, echoAnswer())
			r.svc.Shared.Guards = fakeGuards{err: &airun.Refusal{Reason: reason}}

			code, body := r.readSave(false)
			if errCode(body) != reason || code < http.StatusBadRequest {
				t.Fatalf("got %d %v", code, body)
			}

			if len(r.llm.reqs) != 0 || len(r.ledger.entries) != 0 {
				t.Error("a refused read must not call the model or write a ledger row")
			}
		})
	}
}

// The 30-day CV cooldown protects a stored CV part; a read that stores nothing is not held by it.
func TestReadCV_NoSaveIgnoresTheCooldown(t *testing.T) {
	r := newRig(t, echoAnswer(), echoAnswer())

	if code, body := r.readSave(true); code != http.StatusOK {
		t.Fatalf("first: %d %v", code, body)
	}

	r.exec(
		`UPDATE profiles SET prefs_json = '{"location":{"country":"CL"},"work_modes":["remote"]}',` +
			` cv_json = jsonb_set(cv_json, '{target_titles}', '["Somebody Else"]'),` +
			` correction_until = now() - interval '1 hour', next_cv_upload_at = now() + interval '10 days'` +
			` WHERE user_id = $1`,
	)

	if code, body := r.readSave(true); code != http.StatusForbidden || errCode(body) != "cv_cooldown" {
		t.Fatalf("a saving read inside the cooldown: %d %v, want cv_cooldown", code, body)
	}

	if code, body := r.readSave(false); code != http.StatusOK {
		t.Fatalf("a no-save read inside the cooldown: %d %v, want 200", code, body)
	}
}

// 1.17.1: a role family or seniority outside the taxonomy is dropped from the answer, never a failed read, with
// nothing stored.
func TestReadCV_NoSaveDropsValuesOutsideTheTaxonomy(t *testing.T) {
	r := newRig(t, answerWith("manager", "Software Engineering", "engineering"))

	code, body := r.readSave(false)
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, body)
	}

	part, _ := body["profile_cv_part"].(map[string]any)
	if got, _ := json.Marshal(part["role_families"]); string(got) != `["engineering"]` {
		t.Errorf("role families %s, want only the allowed one", got)
	}

	if part["seniority"] != nil && part["seniority"] != "" {
		t.Errorf("seniority %v, want it dropped", part["seniority"])
	}

	if r.count("profiles") != 0 {
		t.Error("a no-save read stored a profile")
	}
}

func ptr[T any](v T) *T { return &v }
