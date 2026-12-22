package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

var testVocabulary Vocabulary = func(context.Context) (families, seniority []string, err error) {
	return []string{"engineering", "data"}, []string{"junior", "mid", "senior"}, nil
}

// cvWith is a profile.v1 body with the given role families and seniority.
func cvWith(seniority string, families ...string) json.RawMessage {
	list, _ := json.Marshal(families)

	return json.RawMessage(fmt.Sprintf(
		`{"schema":"profile.v1","role_families":%s,"target_titles":["Backend Engineer"],"seniority":%q,`+
			`"skills":[{"name":"Go"}]}`, list, seniority))
}

func prefsWith(seniority string, families ...string) json.RawMessage {
	list, _ := json.Marshal(families)

	return json.RawMessage(fmt.Sprintf(`{"target_role_families":%s,"seniority":%q}`, list, seniority))
}

// wantRefused asserts err is an ErrInvalid naming exactly the fields and listing the allowed values in its hint.
func wantRefused(t *testing.T, err error, hint string, fields ...string) {
	t.Helper()

	var bad *ErrInvalid
	if !errors.As(err, &bad) {
		t.Fatalf("error %v, want ErrInvalid", err)
	}

	if strings.Join(bad.Fields, ",") != strings.Join(fields, ",") {
		t.Errorf("fields %v, want %v", bad.Fields, fields)
	}

	if !strings.Contains(bad.Hint, hint) {
		t.Errorf("hint %q does not list %q", bad.Hint, hint)
	}
}

func (f *fixture) stored() Document {
	f.t.Helper()

	res, err := f.svc.Get(context.Background(), f.user)
	if err != nil {
		f.t.Fatalf("Get: %v", err)
	}

	return res.Profile
}

// Vocabulary tier (FULL): a new role family or seniority outside the taxonomy is refused on every write path and
// nothing is stored.
func TestVocabulary_RefusesANewValueOnEveryWritePath(t *testing.T) {
	ctx := context.Background()
	paths := map[string]func(f *fixture, seniority string, families ...string) error{
		"PutCV": func(f *fixture, s string, fam ...string) error {
			_, err := f.svc.PutCV(ctx, f.user, cvWith(s, fam...), SourceForm)

			return err
		},
		"SetProfile": func(f *fixture, s string, fam ...string) error {
			_, err := f.svc.SetProfile(ctx, f.user, cvWith(s, fam...))

			return err
		},
		"PutPreferences": func(f *fixture, s string, fam ...string) error {
			_, err := f.svc.PutPreferences(ctx, f.user, prefsWith(s, fam...))

			return err
		},
	}

	for name, write := range paths {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.WithVocabulary(testVocabulary)

			famField := "/role_families/0"
			if name == "PutPreferences" {
				famField = "/target_role_families/0"
			}

			wantRefused(t, write(f, "wizard", "engineering"), "junior, mid, senior", "/seniority")
			wantRefused(t, write(f, "senior", "astronaut"), "engineering, data", famField)

			if f.profileRows() != 0 {
				t.Error("a refused write stored a profile")
			}
		})
	}
}

// Stored values come back unchanged (FULL): a profile that holds a value the taxonomy no longer has still saves.
func TestVocabulary_AcceptsAStoredValueBack(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvWith("Principal Wizard", "engineering", "astronaut"))

	f.svc.WithVocabulary(testVocabulary)

	ctx := context.Background()
	if _, err := f.svc.PutCV(
		ctx,
		f.user,
		cvWith(" principal  wizard ", "engineering", "astronaut"),
		SourceForm,
	); err != nil {
		t.Fatalf("the stored values were refused: %v", err)
	}

	got := f.stored().CV
	if got.Seniority != "principal wizard" || strings.Join(got.RoleFamilies, ",") != "engineering,astronaut" {
		t.Errorf("stored %q %v, want the values unchanged", got.Seniority, got.RoleFamilies)
	}

	_, err := f.svc.PutCV(ctx, f.user, cvWith("principal wizard", "engineering", "astronaut", "pilot"), SourceForm)
	wantRefused(t, err, "engineering, data", "/role_families/2")

	_, err = f.svc.PutCV(ctx, f.user, cvWith("archmage", "engineering"), SourceForm)
	wantRefused(t, err, "junior, mid, senior", "/seniority")
}

func TestVocabulary_AllowedValuesAreCanonicalizedFirst(t *testing.T) {
	f := newFixture(t)
	f.svc.WithVocabulary(testVocabulary)

	res, err := f.svc.PutCV(context.Background(), f.user, cvWith(" Senior ", "data"), SourceForm)
	if err != nil {
		t.Fatalf("PutCV: %v", err)
	}

	if res.Profile.Seniority != "senior" {
		t.Errorf("seniority %q, want senior", res.Profile.Seniority)
	}
}

func TestVocabulary_ALoadFailureRefusesTheWrite(t *testing.T) {
	f := newFixture(t)
	f.svc.WithVocabulary(func(context.Context) ([]string, []string, error) { return nil, nil, errors.New("no set") })

	_, err := f.svc.PutCV(context.Background(), f.user, cvWith("senior", "data"), SourceForm)

	var bad *ErrInvalid
	if err == nil || errors.As(err, &bad) {
		t.Errorf("error %v, want a server error", err)
	}

	if f.profileRows() != 0 {
		t.Error("the write went through without a vocabulary")
	}
}

func TestVocabulary_EmptyListsAreNotChecked(t *testing.T) {
	f := newFixture(t)
	f.svc.WithVocabulary(func(context.Context) ([]string, []string, error) { return nil, nil, nil })

	if _, err := f.svc.PutCV(context.Background(), f.user, cvWith("wizard", "astronaut"), SourceForm); err != nil {
		t.Errorf("PutCV with no vocabulary data: %v", err)
	}
}

// Role families are canonical like the seniority: trimmed and lower-cased on write, and a stored one is compared in
// that form, so a legacy "Astronaut " that the profile already holds is still accepted back.
func TestVocabulary_RoleFamiliesAreCanonicalizedAndComparedCanonically(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	f.mustPutCV(cvWith("senior", "Astronaut "))
	f.svc.WithVocabulary(testVocabulary)

	res, err := f.svc.PutCV(ctx, f.user, cvWith("senior", " ENGINEERING", "astronaut"), SourceForm)
	if err != nil {
		t.Fatalf("PutCV: %v", err)
	}

	if got := strings.Join(res.Profile.RoleFamilies, ","); got != "engineering,astronaut" {
		t.Errorf("role families %q, want the canonical form engineering,astronaut", got)
	}

	_, err = f.svc.PutCV(ctx, f.user, cvWith("senior", "Pilot"), SourceForm)
	wantRefused(t, err, "engineering, data", "/role_families/0")
}

// WithVocabularyDrop (the CV read) drops what is outside the lists instead of refusing, and keeps a stored value.
// Mutation: making the drop refuse again fails the first half.
func TestVocabulary_DropContextDropsNewValuesAndKeepsStoredOnes(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvWith("principal wizard", "astronaut"))
	f.svc.WithVocabulary(testVocabulary)

	ctx := WithVocabularyDrop(context.Background())

	res, err := f.svc.PutCV(ctx, f.user, cvWith("principal wizard", "astronaut", "pilot", "data"), SourceForm)
	if err != nil {
		t.Fatalf("PutCV: %v", err)
	}

	got := strings.Join(res.Profile.RoleFamilies, ",")
	if got != "astronaut,data" || res.Profile.Seniority != "principal wizard" {
		t.Errorf("stored %q %q, want the stored values and data kept, pilot dropped", got, res.Profile.Seniority)
	}

	res, err = f.svc.PutCV(ctx, f.user, cvWith("manager", "data"), SourceForm)
	if err != nil {
		t.Fatalf("PutCV: %v", err)
	}

	if res.Profile.Seniority != "" || strings.Join(res.Profile.RoleFamilies, ",") != "data" {
		t.Errorf("stored %q %v, want the new seniority dropped", res.Profile.Seniority, res.Profile.RoleFamilies)
	}
}

// PreviewCV is what a CV read that must not save (onboarding) returns: the CV part a save would store, values
// outside the vocabulary lists dropped, and nothing written (no profile row, no history).
func TestPreviewCV_DropsOutsideValuesAndStoresNothing(t *testing.T) {
	f := newFixture(t)
	f.svc.WithVocabulary(testVocabulary)

	cv, err := f.svc.PreviewCV(context.Background(), cvWith("wizard", "Engineering", "astronaut"))
	if err != nil {
		t.Fatalf("PreviewCV: %v", err)
	}

	if cv.Seniority != "" || strings.Join(cv.RoleFamilies, ",") != "engineering" || cv.Schema != SchemaVersion {
		t.Errorf(
			"preview = %q %v %q, want the outside values dropped and the rest canonical",
			cv.Seniority,
			cv.RoleFamilies,
			cv.Schema,
		)
	}

	if f.profileRows() != 0 {
		t.Error("PreviewCV stored a profile")
	}

	if _, err = f.svc.PreviewCV(
		context.Background(),
		json.RawMessage(`{"schema":"profile.v1","skills":"x"}`),
	); err == nil {
		t.Error("an invalid body was previewed, want it refused")
	}
}
