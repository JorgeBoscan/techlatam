package companiesadmin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

// seedList seeds one row of every status and origin over the sample set: Northwind (curated, answered, 3 jobs of
// which 2 LATAM), Quetzal (curated, failed twice), a discovered one the data does not hold, Paused Co (the data turns
// it off), and Jacaranda whose row never answered.
func seedList(t *testing.T, r *rig) {
	t.Helper()

	yesterday := fixedNow.Add(-24 * time.Hour)
	north := r.company(t, "greenhouse", "northwind-software", "Northwind Software", "manual", &yesterday, 0)
	r.job(t, north, true)
	r.job(t, north, true)
	r.job(t, north, false)
	r.company(t, "lever", "quetzal-labs", "Quetzal Labs", "manual", &yesterday, 2)
	r.company(t, "greenhouse", "found-co", "Found Co", "apply_link", nil, 0)
	r.company(t, "ashby", "paused-co", "Paused Co", "manual", &yesterday, 0)
	r.company(t, "ashby", "jacaranda-systems", "Jacaranda Systems", "manual", nil, 0)
	r.company(t, "getonbrd", "1234", "Example Labs", "manual", nil, 0) // a board's employer row: never a company here
}

func TestList_EveryStatusAndOriginWithItsCounts(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	seedList(t, r)

	page := r.list(t)

	siteOf := map[string]string{
		"quetzal-labs": "lever", "found-co": "greenhouse", "paused-co": "ashby",
		"jacaranda-systems": "ashby", "northwind-software": "greenhouse",
	}
	want := map[string][2]string{ // board -> origin, status
		"northwind-software": {"curated", "active"},
		"quetzal-labs":       {"curated", "failing"},
		"found-co":           {"discovered", "discovered"},
		"paused-co":          {"curated", "disabled"},
		"jacaranda-systems":  {"curated", "active"},
	}

	for board, w := range want {
		got := find(t, page, siteOf[board], board)

		if got.Origin != w[0] || got.Status != w[1] {
			t.Errorf("%s: origin %s status %s, want %v", board, got.Origin, got.Status, w)
		}
	}

	if len(page.Companies) != 5 {
		t.Errorf("rows = %d, want 5 (a board's employer row is not a company)", len(page.Companies))
	}

	north := find(t, page, "greenhouse", "northwind-software")
	if north.JobsTotal == nil || *north.JobsTotal != 3 || *north.JobsLatam != 2 || north.LastOKAt == nil {
		t.Errorf(
			"northwind counts = %v / %v, last ok %v, want 2 of 3",
			north.JobsLatam,
			north.JobsTotal,
			north.LastOKAt,
		)
	}

	if found := find(t, page, "greenhouse", "found-co"); found.LastOKAt != nil || found.JobsTotal != nil {
		t.Errorf("a company that never answered shows counts: %+v", found)
	}

	if page.Tiles != (companiesadmin.Tiles{Active: 2, ATSCount: 2, Discovered: 1, Failing: 1}) {
		t.Errorf("tiles = %+v", page.Tiles)
	}

	if page.Companies[0].Status != "failing" || page.Companies[len(page.Companies)-1].Status != "disabled" {
		t.Errorf("rows are not sorted failing first and disabled last: %+v", page.Companies)
	}
}

func TestList_AuditsTheViewFirst(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.list(t)

	if n := r.auditsOf(t, "companies.view"); n != 1 {
		t.Errorf("companies.view rows = %d, want 1", n)
	}
}

func TestList_AFailedAuditRefusesTheView(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(t, "DROP TABLE admin_audit CASCADE")

	if _, err := r.svc.List(context.Background(), r.admin); err == nil {
		t.Error("the view was served without its audit row")
	}
}

func TestList_SwitchedOffSourceMakesItsCompaniesDisabled(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	seedList(t, r)
	r.exec(t, `INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('greenhouse', false, $1)`, r.admin)

	page := r.list(t)

	if got := find(t, page, "greenhouse", "northwind-software"); got.Status != "disabled" || got.Pending {
		t.Errorf("northwind = %+v, want disabled (its source is off)", got)
	}

	if page.PendingCount != 1 {
		t.Errorf("pending count = %d, want 1 (the source switch)", page.PendingCount)
	}
}

func TestList_PendingAddsAndSwitches(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	seedList(t, r)
	r.exec(t, `INSERT INTO company_overrides (source, board, name, enabled, updated_by) VALUES
		('lever', 'new-co', 'New Co', true, $1),
		('greenhouse', 'northwind-software', NULL, false, $1),
		('lever', 'quetzal-labs', NULL, true, $1)`, r.admin) // the last equals the data: not pending

	page := r.list(t)

	if got := find(
		t,
		page,
		"lever",
		"new-co",
	); got.Origin != "added" || got.Status != "active" || !got.Pending ||
		got.Name != "New Co" {
		t.Errorf("new-co = %+v, want a pending active added company", got)
	}

	if got := find(
		t,
		page,
		"greenhouse",
		"northwind-software",
	); got.Status != "disabled" || !got.Pending ||
		got.Origin != "curated" {
		t.Errorf("northwind = %+v, want a pending disable", got)
	}

	if got := find(t, page, "lever", "quetzal-labs"); got.Pending {
		t.Errorf("an override equal to the data is shown as pending: %+v", got)
	}

	if page.PendingCount != 2 {
		t.Errorf("pending count = %d, want 2", page.PendingCount)
	}
}

func TestList_CheckStateAndNextCheck(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	yesterday := fixedNow.Add(-24 * time.Hour)
	r.company(t, "greenhouse", "northwind-software", "Northwind Software", "manual", &yesterday, 0)
	r.company(t, "lever", "quetzal-labs", "Quetzal Labs", "manual", &yesterday, 0)
	r.company(t, "ashby", "jacaranda-systems", "Jacaranda Systems", "manual", &yesterday, 0)

	check := func(target string, ago time.Duration) {
		r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
			VALUES (gen_random_uuid(), $1, 'company.check', 'company', $2, 'manual check', $3)`,
			r.admin, target, fixedNow.Add(-ago))
	}

	check("greenhouse/northwind-software", 10*time.Minute) // queued: starting
	check("lever/quetzal-labs", 2*time.Hour)               // past the queue's age and unanswered: dropped
	check(
		"ashby/jacaranda-systems",
		48*time.Hour,
	) // the company's last answer is newer than yesterday? no: older

	// Jacaranda answered after its check (yesterday is 24 h ago, the check 48 h ago): nothing to show.
	page := r.list(t)

	north := find(t, page, "greenhouse", "northwind-software")
	if north.Check == nil || north.Check.State != "starting" {
		t.Errorf("northwind check = %+v, want starting", north.Check)
	}

	if north.NextCheckAt == nil || !north.NextCheckAt.Equal(fixedNow.Add(-10*time.Minute).Add(6*time.Hour)) {
		t.Errorf("next check at = %v, want the check plus the 6 h cooldown", north.NextCheckAt)
	}

	if q := find(t, page, "lever", "quetzal-labs"); q.Check == nil || q.Check.State != "dropped" {
		t.Errorf("quetzal check = %+v, want dropped", q.Check)
	}

	if j := find(t, page, "ashby", "jacaranda-systems"); j.Check != nil || j.NextCheckAt != nil {
		t.Errorf("jacaranda = %+v, want no check state and no cooldown (answered since, cooldown over)", j)
	}
}

func TestList_AFailedFetchAlsoEndsTheCheck(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.company(t, "lever", "quetzal-labs", "Quetzal Labs", "manual", nil, 0)
	r.exec(t, `UPDATE companies SET last_failed_at = $1 WHERE board = 'quetzal-labs'`, fixedNow.Add(-5*time.Minute))
	r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
		VALUES (gen_random_uuid(), $1, 'company.check', 'company', 'lever/quetzal-labs', 'manual check', $2)`,
		r.admin, fixedNow.Add(-10*time.Minute))

	if q := find(t, r.list(t), "lever", "quetzal-labs"); q.Check != nil {
		t.Errorf("a failed fetch after the check left its state: %+v", q.Check)
	}
}

// Addable and AddRule are WP01's, but the host rule rests on them: Teamtailor and Workday name hosts as ids.
func TestAddable_TeamtailorAndWorkdayAreNeverAddable(t *testing.T) {
	set := loadSample(t, nil)

	for _, site := range []string{"teamtailor", "workday", "remoteok", "nonsense"} {
		if set.Addable(site) {
			t.Errorf("Addable(%s) = true", site)
		}

		if set.AddRule()(site, "careers.example.com") || set.AddRule()(site, "acme") {
			t.Errorf("AddRule accepted a %s target", site)
		}
	}

	for _, site := range []string{"greenhouse", "lever", "ashby", "gem"} {
		if !set.Addable(site) || !set.AddRule()(site, "acme") {
			t.Errorf("%s is not addable", site)
		}
	}
}

func TestNew_RequiresItsParts(t *testing.T) {
	if _, err := companiesadmin.New(companiesadmin.Config{}); err == nil {
		t.Error("an empty config was accepted")
	}

	r := newRig(t, loadSample(t, nil))
	_, err := companiesadmin.New(companiesadmin.Config{
		Pool: r.pool, Settings: fakeSettings{}, Starter: r.starter, Schemas: r.val, Log: nil, MaxEventAge: time.Hour,
	})

	if err == nil || errors.Is(err, context.Canceled) {
		t.Error("a config without a logger was accepted")
	}
}
