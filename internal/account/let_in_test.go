// Integration tests for letting a waitlisted account in (v1-18) against TEST_DATABASE_URL.
package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

func TestLetIn_FlipsWaitlistToActiveAndAuditsOnce(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "waitlist", 0)

	row, err := b.svc.LetIn(context.Background(), b.actor(), u.id, "welcome")
	if err != nil {
		t.Fatal(err)
	}

	if row.Status != "active" {
		t.Fatalf("returned status = %q, want active", row.Status)
	}

	if st, _, _ := b.status(t, u.id); st != "active" {
		t.Fatalf("stored status = %q, want active", st)
	}

	rows := b.audit(t, "user.let_in")
	if len(rows) != 1 {
		t.Fatalf("let-in audit rows = %d, want 1", len(rows))
	}

	if a := rows[0]; a.Admin != b.admin.id.String() || a.Target != u.id.String() || a.Reason != "welcome" ||
		a.Details["previous_status"] != "waitlist" {
		t.Fatalf("audit row = %+v, want actor, target, note and previous status", a)
	}
}

func TestLetIn_RefusesEveryStatusButWaitlist(t *testing.T) {
	for _, status := range []string{"active", "paused", "banned", "deleted"} {
		t.Run(status, func(t *testing.T) {
			b := newBanRig(t)
			u := b.target(t, status, 0)

			if _, err := b.svc.LetIn(context.Background(), b.actor(), u.id, ""); !errors.Is(err, ErrStateConflict) {
				t.Fatalf("err = %v, want ErrStateConflict", err)
			}

			if st, _, _ := b.status(t, u.id); st != status {
				t.Fatalf("status = %q, want it unchanged (%s)", st, status)
			}

			if n := len(b.audit(t, "user.let_in")); n != 0 {
				t.Fatalf("let-in audit rows = %d, want none", n)
			}
		})
	}
}

func TestLetIn_UnknownAccountIsNotFoundAndNotAudited(t *testing.T) {
	b := newBanRig(t)

	if _, err := b.svc.LetIn(context.Background(), b.actor(), uuid.New(), ""); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}

	if n := len(b.audit(t, "user.let_in")); n != 0 {
		t.Fatalf("let-in audit rows = %d, want none", n)
	}
}

// The service takes no cap: the cap only places new sign-ups, so let-in succeeds however many are active already.
func TestLetIn_HasNoCapInputAndSucceedsWithManyActive(t *testing.T) {
	b := newBanRig(t)
	for range 5 {
		b.addUser(t, "active", "en")
	}

	u := b.target(t, "waitlist", 0)

	if _, err := b.svc.LetIn(context.Background(), b.actor(), u.id, ""); err != nil {
		t.Fatal(err)
	}

	if st, _, _ := b.status(t, u.id); st != "active" {
		t.Fatalf("status = %q, want active", st)
	}
}

func TestLetIn_RemainingWaitlistPlacesMoveUp(t *testing.T) {
	b := newBanRig(t)
	ids := make([]uuid.UUID, 3)
	base := time.Now().Add(-time.Hour)

	for i := range ids {
		u := b.target(t, "waitlist", 0)
		b.exec(t, "UPDATE users SET created_at = $2 WHERE id = $1", u.id, base.Add(time.Duration(i)*time.Minute))
		ids[i] = u.id
	}

	if _, err := b.svc.LetIn(context.Background(), b.actor(), ids[0], ""); err != nil {
		t.Fatal(err)
	}

	q := store.New(b.pool)

	for i, want := range []int32{1, 2} {
		u, err := q.GetUserByID(context.Background(), toPG(ids[i+1]))
		if err != nil {
			t.Fatal(err)
		}

		got, err := q.WaitlistPosition(
			context.Background(),
			store.WaitlistPositionParams{CreatedAt: u.CreatedAt, ID: u.ID},
		)
		if err != nil {
			t.Fatal(err)
		}

		if got != want {
			t.Fatalf("place of waitlisted #%d = %d, want %d", i+2, got, want)
		}
	}
}

func TestLetIn_TheAccountReadsActiveAfterwards(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "waitlist", 0)

	if _, err := b.svc.LetIn(context.Background(), b.actor(), u.id, ""); err != nil {
		t.Fatal(err)
	}

	me, err := store.New(b.pool).GetUserByID(context.Background(), toPG(u.id))
	if err != nil {
		t.Fatal(err)
	}

	if me.Status != "active" {
		t.Fatalf("status the session reads = %q, want active", me.Status)
	}
}
