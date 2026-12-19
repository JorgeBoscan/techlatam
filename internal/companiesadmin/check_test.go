package companiesadmin_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

// checkRig has Northwind (greenhouse) and Quetzal (lever) as enabled targets that answered yesterday.
func checkRig(t *testing.T, edit func(fstest.MapFS)) *rig {
	t.Helper()

	r := newRig(t, loadSample(t, edit))
	yesterday := fixedNow.Add(-24 * time.Hour)
	r.company(t, "greenhouse", "northwind-software", "Northwind Software", "manual", &yesterday, 0)
	r.company(t, "lever", "quetzal-labs", "Quetzal Labs", "manual", &yesterday, 0)

	return r
}

func TestCheck_StartsTheOneCompanyAndAuditsOnce(t *testing.T) {
	r := checkRig(t, nil)

	next, err := r.svc.Check(context.Background(), r.admin, "greenhouse", "northwind-software")
	if err != nil {
		t.Fatal(err)
	}

	if r.starter.count() != 1 || r.starter.started[0] != (start{"greenhouse", "northwind-software"}) {
		t.Errorf("starts = %v, want the one company", r.starter.started)
	}

	if next == nil || next.Sub(fixedNow) < 5*time.Hour {
		t.Errorf("next check at = %v, want about the 6 h cooldown from now", next)
	}

	if r.auditsOf(t, "company.check") != 1 || r.audits(t) != 1 {
		t.Errorf("want exactly one company.check audit row, have %d rows", r.audits(t))
	}

	if n := r.count(t, "SELECT count(*) FROM source_runs"); n != 0 {
		t.Errorf("a Check wrote %d source_runs rows", n)
	}
}

func TestCheck_UnknownCompanyIsNotFoundAndNothingStarts(t *testing.T) {
	r := checkRig(t, nil)

	_, err := r.svc.Check(context.Background(), r.admin, "greenhouse", "no-such-co")
	if !errors.Is(err, companiesadmin.ErrNotFound) || r.starter.count() != 0 || r.audits(t) != 0 {
		t.Errorf("error = %v, starts = %d, audits = %d", err, r.starter.count(), r.audits(t))
	}
}

// The validation: a board that is a row of the companies table but not an enabled target of the set is refused, and
// the starter is never called (AGENTS.md exception 7).
func TestCheck_ABoardThatIsNotAnEnabledTargetNeverReachesTheStarter(t *testing.T) {
	r := checkRig(t, nil)
	r.company(t, "greenhouse", "found-co", "Found Co", "apply_link", nil, 0) // discovered
	r.company(t, "getonbrd", "1234", "Example Labs", "manual", nil, 0)       // a board's employer row
	r.company(t, "ashby", "paused-co", "Paused Co", "manual", nil, 0)        // disabled in the data

	for _, c := range [][2]string{{"greenhouse", "found-co"}, {"getonbrd", "1234"}, {"ashby", "paused-co"}} {
		_, err := r.svc.Check(context.Background(), r.admin, c[0], c[1])
		if got := conflictOf(t, err); got.Reason != "disabled" {
			t.Errorf("%v reason = %q, want disabled", c, got.Reason)
		}
	}

	if r.starter.count() != 0 || r.audits(t) != 0 {
		t.Errorf("starts = %d, audits = %d, want none", r.starter.count(), r.audits(t))
	}
}

func TestCheck_ASwitchedOffSourceOrCompanyIsDisabled(t *testing.T) {
	r := checkRig(t, nil)
	r.exec(t, `INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('lever', false, $1)`, r.admin)
	r.exec(
		t,
		`INSERT INTO company_overrides (source, board, enabled, updated_by)
		VALUES ('greenhouse', 'northwind-software', false, $1)`,
		r.admin,
	)

	for _, c := range [][2]string{{"lever", "quetzal-labs"}, {"greenhouse", "northwind-software"}} {
		_, err := r.svc.Check(context.Background(), r.admin, c[0], c[1])
		if got := conflictOf(t, err); got.Reason != "disabled" {
			t.Errorf("%v reason = %q, want disabled", c, got.Reason)
		}
	}

	if r.starter.count() != 0 {
		t.Error("a switched-off target was started")
	}
}

func TestCheck_AnActivatedDiscoveredCompanyCanBeChecked(t *testing.T) {
	r := checkRig(t, nil)
	r.company(t, "greenhouse", "found-co", "Found Co", "apply_link", nil, 0)

	if _, err := r.svc.Activate(context.Background(), r.admin, "greenhouse", "found-co"); err != nil {
		t.Fatal(err)
	}

	if _, err := r.svc.Check(context.Background(), r.admin, "greenhouse", "found-co"); err != nil {
		t.Fatalf("the activated company was refused: %v", err)
	}
}

func TestCheck_RunningSourceRefuses(t *testing.T) {
	r := checkRig(t, nil)
	r.exec(
		t,
		`INSERT INTO source_runs (source, started_at, outcome) VALUES ('greenhouse', $1, 'ok')`,
		fixedNow.Add(-time.Minute),
	)

	_, err := r.svc.Check(context.Background(), r.admin, "greenhouse", "northwind-software")
	if c := conflictOf(t, err); c.Reason != "running" {
		t.Errorf("reason = %q, want running", c.Reason)
	}

	// An interrupted run (older than the ingest time limit) does not block; neither does another source's.
	r2 := checkRig(t, nil)
	r2.exec(
		t,
		`INSERT INTO source_runs (source, started_at, outcome) VALUES ('greenhouse', $1, 'ok')`,
		fixedNow.Add(-2*time.Hour),
	)
	r2.exec(
		t,
		`INSERT INTO source_runs (source, started_at, outcome) VALUES ('lever', $1, 'ok')`,
		fixedNow.Add(-time.Minute),
	)

	if _, err = r2.svc.Check(context.Background(), r2.admin, "greenhouse", "northwind-software"); err != nil {
		t.Errorf("an interrupted run blocked the Check: %v", err)
	}
}

func TestCheck_ThePreviousCheckStillStartingRefuses(t *testing.T) {
	r := checkRig(t, func(m fstest.MapFS) {
		raw := string(m["settings/global.yaml"].Data)
		m["settings/global.yaml"] = &fstest.MapFile{
			Data: []byte(strings.Replace(raw, "source_rerun_cooldown_hours: 6", "source_rerun_cooldown_hours: 0", 1)),
		}
	})
	ctx := context.Background()

	if _, err := r.svc.Check(ctx, r.admin, "greenhouse", "northwind-software"); err != nil {
		t.Fatal(err)
	}

	// With no cooldown, only the unanswered first Check refuses the second.
	_, err := r.svc.Check(ctx, r.admin, "greenhouse", "northwind-software")
	if c := conflictOf(t, err); c.Reason != "running" {
		t.Errorf("reason = %q, want running", c.Reason)
	}

	// Another company of the same source is not blocked by it.
	r.company(t, "greenhouse", "cedro-data", "Cedro Data", "manual", nil, 0)

	if _, err = r.svc.Check(ctx, r.admin, "greenhouse", "cedro-data"); err != nil {
		t.Errorf("another company was blocked: %v", err)
	}

	// Once the company has answered since the request the next Check is allowed.
	r.now = r.now.Add(time.Minute)
	r.exec(t, `UPDATE companies SET last_ok_at = now() + interval '1 second' WHERE board = 'northwind-software'`)

	if _, err = r.svc.Check(ctx, r.admin, "greenhouse", "northwind-software"); err != nil {
		t.Errorf("an answered Check still blocks: %v", err)
	}

	if r.auditsOf(t, "company.check") != 3 {
		t.Errorf("company.check rows = %d, want 3 (the refusal wrote none)", r.auditsOf(t, "company.check"))
	}
}

func TestCheck_CooldownRefusesWithItsEnd(t *testing.T) {
	r := checkRig(t, nil)
	ctx := context.Background()

	if _, err := r.svc.Check(ctx, r.admin, "lever", "quetzal-labs"); err != nil {
		t.Fatal(err)
	}

	r.exec(t, `UPDATE companies SET last_ok_at = now() + interval '1 second' WHERE board = 'quetzal-labs'`) // answered

	r.now = fixedNow.Add(2 * time.Hour)
	_, err := r.svc.Check(ctx, r.admin, "lever", "quetzal-labs")

	c := conflictOf(t, err)
	if c.Reason != "cooldown" || c.NextAt == nil || !c.NextAt.After(r.now) {
		t.Errorf("conflict = %+v, want a cooldown with its end", c)
	}

	if r.starter.count() != 1 || r.auditsOf(t, "company.check") != 1 {
		t.Errorf(
			"starts = %d, audits = %d, want the one accepted Check only",
			r.starter.count(),
			r.auditsOf(t, "company.check"),
		)
	}

	r.now = fixedNow.Add(7 * time.Hour)
	if _, err = r.svc.Check(ctx, r.admin, "lever", "quetzal-labs"); err != nil {
		t.Errorf("the Check after the cooldown was refused: %v", err)
	}
}

func TestCheck_AFailedStartRollsBackTheAuditAndTheCooldown(t *testing.T) {
	r := checkRig(t, nil)
	r.starter.err = errors.New("lambda is down")

	_, err := r.svc.Check(context.Background(), r.admin, "lever", "quetzal-labs")
	if !errors.Is(err, companiesadmin.ErrUnavailable) {
		t.Fatalf("error = %v, want unavailable", err)
	}

	if r.audits(t) != 0 {
		t.Error("a Check that did not start left an audit row")
	}

	r.starter.err = nil
	if _, err = r.svc.Check(context.Background(), r.admin, "lever", "quetzal-labs"); err != nil {
		t.Errorf("the failed start used the cooldown: %v", err)
	}
}
