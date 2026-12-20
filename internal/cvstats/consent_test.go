package cvstats_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/cvstats"
)

func (r *rig) consentRows(t *testing.T, id uuid.UUID) (rows int, latestGranted bool, latestVersion string) {
	t.Helper()

	if err := r.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM consents WHERE user_id = $1 AND purpose = 'cv_statistics'", id).Scan(&rows); err != nil {
		t.Fatal(err)
	}

	if rows > 0 {
		err := r.pool.QueryRow(context.Background(), `SELECT granted, text_version FROM consents
			WHERE user_id = $1 AND purpose = 'cv_statistics' ORDER BY created_at DESC LIMIT 1`, id).
			Scan(&latestGranted, &latestVersion)
		if err != nil {
			t.Fatal(err)
		}
	}

	return rows, latestGranted, latestVersion
}

// A grant is shown with its version, a repeat grant adds no row, and a withdrawal appends granted=false.
func TestConsent_GrantRepeatWithdraw(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	id := r.addOne(t, person{})

	st, err := r.svc.State(ctx, id)
	if err != nil || st.Granted || st.CurrentTextVersion != version || st.TextVersion != nil || st.GrantedAt != nil {
		t.Fatalf("a new account's state = %+v (%v), want not granted at %s", st, err, version)
	}

	for range 2 {
		if err = r.svc.Grant(ctx, id); err != nil {
			t.Fatal(err)
		}
	}

	st, err = r.svc.State(ctx, id)
	if err != nil || !st.Granted || st.TextVersion == nil || *st.TextVersion != version || st.GrantedAt == nil {
		t.Fatalf("after granting = %+v (%v)", st, err)
	}

	if rows, _, _ := r.consentRows(t, id); rows != 1 {
		t.Errorf("a repeat grant left %d rows, want 1", rows)
	}

	if err = r.svc.Withdraw(ctx, id); err != nil {
		t.Fatal(err)
	}

	rows, granted, v := r.consentRows(t, id)
	if rows != 2 || granted || v != version {
		t.Errorf("after withdrawing: %d rows, granted %v, version %q, want 2, false, %q", rows, granted, v, version)
	}

	if st, _ = r.svc.State(ctx, id); st.Granted || st.TextVersion != nil {
		t.Errorf("state after withdrawing = %+v", st)
	}
}

// A new text version asks again: a grant of an older version is not a grant now, and granting records the new one.
func TestConsent_NewTextVersionAsksAgain(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	id := r.addOne(t, person{})

	_ = r.svc.Grant(ctx, id)

	r.ver = "2027-01-stats-2"

	if st, _ := r.svc.State(ctx, id); st.Granted || st.TextVersion == nil || *st.TextVersion != version {
		t.Fatalf("state under a new version = %+v", st)
	}

	if err := r.svc.Grant(ctx, id); err != nil {
		t.Fatal(err)
	}

	if rows, granted, v := r.consentRows(t, id); rows != 2 || !granted || v != r.ver {
		t.Errorf("rows %d, granted %v, version %q", rows, granted, v)
	}
}

// Fail closed (consent, FULL): without a text version State and Grant are ErrNotConfigured and write nothing, and
// Withdraw still works, carrying the last agreed version, else "none". Mutation: making Withdraw require a version
// fails here.
func TestConsent_FailsClosedWithoutATextVersion(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	id, other := r.addOne(t, person{}), r.addOne(t, person{})

	_ = r.svc.Grant(ctx, id)

	r.ver = ""

	if _, err := r.svc.State(ctx, id); !errors.Is(err, cvstats.ErrNotConfigured) {
		t.Errorf("State error = %v, want ErrNotConfigured", err)
	}

	if err := r.svc.Grant(ctx, other); !errors.Is(err, cvstats.ErrNotConfigured) {
		t.Errorf("Grant error = %v, want ErrNotConfigured", err)
	}

	if rows, _, _ := r.consentRows(t, other); rows != 0 {
		t.Errorf("an unavailable consent wrote %d rows", rows)
	}

	if err := r.svc.Withdraw(ctx, id); err != nil {
		t.Fatalf("Withdraw without a version: %v", err)
	}

	if rows, granted, v := r.consentRows(t, id); rows != 2 || granted || v != version {
		t.Errorf("withdrawal: %d rows, granted %v, version %q, want the last agreed %q", rows, granted, v, version)
	}

	if err := r.svc.Withdraw(ctx, other); err != nil {
		t.Fatal(err)
	}

	if rows, granted, v := r.consentRows(t, other); rows != 1 || granted || v != "none" {
		t.Errorf("withdrawal with no history: %d rows, granted %v, version %q, want 1, false, none", rows, granted, v)
	}
}

func TestNew_RequiresItsParts(t *testing.T) {
	if _, err := cvstats.New(cvstats.Config{}); err == nil {
		t.Error("New with nothing succeeded")
	}
}
