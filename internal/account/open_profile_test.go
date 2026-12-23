// Integration tests for the audited profile read (v1-61, F11) against TEST_DATABASE_URL.
package account

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (b *banRig) withProfile(t *testing.T) testUser {
	t.Helper()

	u := b.addUser(t, "active", "en")
	b.exec(t, `INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		VALUES ($1, '{"seniority":"senior","target_titles":["Backend engineer"]}',
		'{"work_modes":["remote"],"location":{"city":"Lima"}}', 'profile.v1')`, u.id)

	return u
}

func TestOpenProfile_ReturnsTheProfileAndAuditsOnce(t *testing.T) {
	b := newBanRig(t)
	u := b.withProfile(t)

	res, err := b.svc.OpenProfile(context.Background(), b.actor(), u.id, "  support email  ")
	if err != nil {
		t.Fatal(err)
	}

	if res.Profile == nil || res.Profile.Seniority != "senior" || res.Profile.Location == nil ||
		res.Profile.Location.City != "Lima" {
		t.Fatalf("profile = %+v, want the stored CV part and preferences", res.Profile)
	}

	rows := b.audit(t, "user.open_profile")
	if len(rows) != 1 {
		t.Fatalf("open audit rows = %d, want 1", len(rows))
	}

	if a := rows[0]; a.Admin != b.admin.id.String() || a.TargetType != "user" || a.Target != u.id.String() ||
		a.Reason != "support email" {
		t.Fatalf("audit row = %+v, want actor, target and the trimmed reason", a)
	}
}

func TestOpenProfile_NoProfileIsNilAndStillAudited(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "waitlist", "en")

	res, err := b.svc.OpenProfile(context.Background(), b.actor(), u.id, "why")
	if err != nil || res.Profile != nil {
		t.Fatalf("OpenProfile = %+v, %v; want a nil profile", res, err)
	}

	if n := len(b.audit(t, "user.open_profile")); n != 1 {
		t.Fatalf("open audit rows = %d, want 1", n)
	}
}

func TestOpenProfile_BadReasonIsRefusedWithoutARow(t *testing.T) {
	for name, reason := range map[string]string{
		"empty": "", "blank": " \t\n ", "too long": strings.Repeat("é", MaxReasonLength+1),
	} {
		t.Run(name, func(t *testing.T) {
			b := newBanRig(t)
			u := b.withProfile(t)

			res, err := b.svc.OpenProfile(context.Background(), b.actor(), u.id, reason)
			if !errors.Is(err, ErrInvalidReason) || res.Profile != nil {
				t.Fatalf("OpenProfile = %+v, %v; want ErrInvalidReason and no profile", res, err)
			}

			if n := len(b.audit(t, "user.open_profile")); n != 0 {
				t.Fatalf("open audit rows = %d, want none", n)
			}
		})
	}
}

func TestOpenProfile_UnknownUserIsNotFoundAndNotAudited(t *testing.T) {
	b := newBanRig(t)

	if _, err := b.svc.OpenProfile(
		context.Background(),
		b.actor(),
		uuid.New(),
		"why",
	); !errors.Is(
		err,
		ErrUserNotFound,
	) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}

	if n := len(b.audit(t, "user.open_profile")); n != 0 {
		t.Fatalf("open audit rows = %d, want none", n)
	}
}

// admin_audit.admin_user_id is a foreign key: an actor with no users row makes the insert fail, and then no profile
// is returned (the row and the read stand or fall together).
func TestOpenProfile_AFailedAuditReturnsNoProfile(t *testing.T) {
	b := newBanRig(t)
	u := b.withProfile(t)
	actor := b.actor()
	actor.UserID = uuid.New()

	res, err := b.svc.OpenProfile(context.Background(), actor, u.id, "why")
	if err == nil || res.Profile != nil {
		t.Fatalf("OpenProfile = %+v, %v; want an error and no profile", res, err)
	}

	if n := len(b.audit(t, "user.open_profile")); n != 0 {
		t.Fatalf("open audit rows = %d, want none", n)
	}
}

func TestOpenProfile_LogsHoldNoReasonOrProfile(t *testing.T) {
	b := newBanRig(t)
	u := b.withProfile(t)

	if _, err := b.svc.OpenProfile(context.Background(), b.actor(), u.id, "secret-reason-xyz"); err != nil {
		t.Fatal(err)
	}

	for _, s := range []string{"secret-reason-xyz", u.email, "Backend engineer"} {
		if strings.Contains(b.logs.String(), s) {
			t.Fatalf("the logs hold %q: %s", s, b.logs)
		}
	}
}
