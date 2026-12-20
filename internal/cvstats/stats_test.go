package cvstats_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/cvstats"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

func find(gs []cvstats.Group, key string) (cvstats.Group, bool) {
	for _, g := range gs {
		if g.Key == key {
			return g, true
		}
	}

	return cvstats.Group{}, false
}

func wantCell(t *testing.T, what string, got usage.Cell, want usage.Cell) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

func goPerson(consent []bool) person {
	return person{consent: consent, skills: []string{"Go"}, statuses: []string{"applied"}}
}

// Consent gating (privacy, FULL): a person counts only when the LATEST consent row is a grant. 20 consenting, 5 who
// never consented, 5 whose latest row is a withdrawal, 5 who withdrew and granted again, 5 who only ever refused: the
// Go group has 25 people. Mutation: reading the earliest (or any granted) row counts the withdrawn five and gives 30.
func TestCompute_CountsOnlyThoseWhoseLatestConsentIsAGrant(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, goPerson(granted))
	r.add(t, 5, goPerson(never))
	r.add(t, 5, goPerson(withdrawn))
	r.add(t, 5, goPerson(regranted))
	r.add(t, 5, goPerson(onlyRefused))

	got := r.compute(t)

	g, ok := find(got.BySkill, "go")
	if !ok {
		t.Fatalf("the Go group is missing: %s", body(t, got))
	}

	wantCell(t, "go people", g.People, usage.Cell{N: 25})
	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 25})
	wantCell(t, "applicants", got.Applicants, usage.Cell{N: 25})
}

// Small groups (privacy, FULL): a skill, role family or seniority under k is not listed at all, a tailored or total
// count under k is {lt: k} with no rates, a group of exactly k shows its rates, and a bigger k from the settings cuts
// the 20-person group. Mutations: dropping the comparison in cut shows the 19-person groups; listing small skills, role
// families or seniority (k = 0 at their call site) shows "figma", "design" or "junior".
func TestCompute_CutsGroupsUnderK(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{
		consent:   granted,
		skills:    []string{"Go"},
		roles:     []string{"data"},
		seniority: "senior",
		statuses:  []string{"interview"},
	})
	r.add(t, 19, person{
		consent:   granted,
		skills:    []string{"Figma"},
		roles:     []string{"design"},
		seniority: "junior",
		statuses:  []string{"applied"},
	})

	got := r.compute(t)

	data, _ := find(got.ByRoleFamily, "data")
	wantCell(t, "data people", data.People, usage.Cell{N: 20})

	if data.InterviewRate == nil || *data.InterviewRate != 1 || data.OfferRate == nil || *data.OfferRate != 0 {
		t.Errorf("data rates = %v, %v, want 1 and 0", data.InterviewRate, data.OfferRate)
	}

	senior, _ := find(got.BySeniority, "senior")
	wantCell(t, "senior people", senior.People, usage.Cell{N: 20})

	if senior.InterviewRate == nil || *senior.InterviewRate != 1 {
		t.Errorf("senior rates = %v, want 1", senior.InterviewRate)
	}

	// Role family and seniority are free text, like skills: a group under k is not listed at all.
	if len(got.ByRoleFamily) != 1 || len(got.BySeniority) != 1 {
		t.Errorf("role families %d, seniorities %d, want only the 20-person ones: %s",
			len(got.ByRoleFamily), len(got.BySeniority), body(t, got))
	}

	if _, listed := find(got.BySkill, "figma"); listed {
		t.Error("a 19-person skill is listed")
	}

	if _, listed := find(got.BySkill, "go"); !listed {
		t.Error("the 20-person skill is missing")
	}

	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 39})
	wantCell(t, "tailored", got.Tailored.People, usage.Cell{Lt: 20})
	wantCell(t, "not tailored", got.NotTailored.People, usage.Cell{N: 39})

	for _, name := range []string{"igma", "design", "junior"} {
		if strings.Contains(body(t, got), name) {
			t.Errorf("the small group %q is in the response: %s", name, body(t, got))
		}
	}

	r.k = 25
	got = r.compute(t)

	if len(got.ByRoleFamily) != 0 || len(got.BySeniority) != 0 {
		t.Errorf("at k=25 the 20-person role family or seniority is listed: %s", body(t, got))
	}

	if _, listed := find(got.BySkill, "go"); listed || got.MinGroup != 25 {
		t.Errorf("at k=25 the 20-person skill is listed or min_group = %d", got.MinGroup)
	}

	wantCell(t, "consenting users at k=25", got.ConsentingUsers, usage.Cell{N: 39})
}

// The floor of 20 (privacy, FULL): a k below 20 is raised to 20, so a 19-person group is cut even if a caller (or a
// settings struct built by hand) asks for less. Mutation: removing the floor in Compute fails here.
func TestCompute_KNeverGoesBelow20(t *testing.T) {
	r := newRig(t)
	r.add(
		t,
		19,
		person{consent: granted, skills: []string{"Go"}, roles: []string{"data"}, statuses: []string{"applied"}},
	)

	for _, k := range []int{1, 5, 19, 0, -3} {
		got, err := r.svc.Compute(context.Background(), nil, k, now)
		if err != nil {
			t.Fatal(err)
		}

		if got.MinGroup != 20 || len(got.ByRoleFamily) != 0 || len(got.BySkill) != 0 || got.ConsentingUsers.Lt != 20 {
			t.Errorf("k=%d: min_group %d, role families %d, skills %d, consenting %+v, want 20, none, none, {lt:20}",
				k, got.MinGroup, len(got.ByRoleFamily), len(got.BySkill), got.ConsentingUsers)
		}
	}
}

// Withdrawal (privacy, FULL): a person is counted, calls Withdraw, and the next computation no longer counts them. It
// needs no text version, and nothing but the consent row is written.
func TestWithdraw_LeavesThePersonOutOfTheNextComputation(t *testing.T) {
	r := newRig(t)
	ids := r.add(t, 20, goPerson(granted))

	wantCell(t, "before", r.compute(t).ConsentingUsers, usage.Cell{N: 20})

	r.ver = "" // withdrawing works even when the consent is unavailable
	if err := r.svc.Withdraw(context.Background(), ids[0]); err != nil {
		t.Fatal(err)
	}

	got := r.compute(t)
	wantCell(t, "after", got.ConsentingUsers, usage.Cell{Lt: 20})

	if _, listed := find(got.BySkill, "go"); listed {
		t.Error("the Go group (19 people now) is still listed")
	}

	var granted bool
	latest := `SELECT granted FROM consents WHERE user_id = $1 AND purpose = 'cv_statistics'
		ORDER BY created_at DESC LIMIT 1`
	if err := r.pool.QueryRow(context.Background(), latest, ids[0]).Scan(&granted); err != nil || granted {
		t.Errorf("latest consent granted = %v (%v), want a withdrawal", granted, err)
	}

	var profiles, jobs int

	_ = r.pool.QueryRow(context.Background(), "SELECT count(*) FROM profiles WHERE user_id = $1", ids[0]).
		Scan(&profiles)
	_ = r.pool.QueryRow(context.Background(), "SELECT count(*) FROM user_jobs WHERE user_id = $1", ids[0]).Scan(&jobs)

	if profiles != 1 || jobs != 1 {
		t.Errorf("a withdrawal deleted data: %d profiles, %d jobs", profiles, jobs)
	}
}

// Excluded accounts (privacy, FULL): an admin and a test account that consented and applied are not counted, whatever
// the case of their email. Mutation: not passing the list (or passing NULL) counts them: 22 instead of 20.
func TestCompute_LeavesOutExcludedAccounts(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, goPerson(granted))

	for _, e := range []string{adminEmail, "QA-Tester@Example.test"} {
		p := goPerson(granted)
		p.email = e
		r.add(t, 1, p)
	}

	got := r.compute(t)
	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 20})

	g, _ := find(got.BySkill, "go")
	wantCell(t, "go people", g.People, usage.Cell{N: 20})

	// An empty list is a list, not NULL: every account is still counted.
	all, err := r.svc.Compute(context.Background(), nil, 20, now)
	if err != nil {
		t.Fatal(err)
	}

	wantCell(t, "no exclusions", all.ConsentingUsers, usage.Cell{N: 22})
}

// The definitions: only applied, interview and offer make an applicant (saved and rejected do not, and neither does an
// added job); interview and offer give interviewed; an offer gives both; the rates are over people and rounded to
// three decimals.
func TestCompute_Definitions(t *testing.T) {
	r := newRig(t)
	r.add(t, 8, person{consent: granted, skills: []string{"Go"}, statuses: []string{"applied"}})
	r.add(t, 5, person{consent: granted, skills: []string{"Go"}, statuses: []string{"interview"}})
	r.add(t, 4, person{consent: granted, skills: []string{"Go"}, statuses: []string{"interview", "offer"}})
	r.add(t, 3, person{consent: granted, skills: []string{"Go"}, statuses: []string{"offer"}})
	// Not applicants: saved, rejected, nothing, or only an added job.
	r.add(t, 2, person{consent: granted, skills: []string{"Go"}, statuses: []string{"saved"}})
	r.add(t, 2, person{consent: granted, skills: []string{"Go"}, statuses: []string{"rejected"}})
	r.add(t, 2, person{consent: granted, skills: []string{"Go"}, addedStatus: "offer"})
	r.add(t, 1, person{consent: granted, skills: []string{"Go"}})

	got := r.compute(t)
	g, _ := find(got.BySkill, "go")

	wantCell(t, "go people", g.People, usage.Cell{N: 20})
	wantCell(t, "applicants", got.Applicants, usage.Cell{N: 20})
	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 27})

	if g.InterviewRate == nil || *g.InterviewRate != 0.6 || g.OfferRate == nil || *g.OfferRate != 0.35 {
		t.Errorf("rates = %v, %v, want 0.6 and 0.35", g.InterviewRate, g.OfferRate)
	}
}

// Tailored means a tailorings row for one of the person's applied, interview or offer jobs.
func TestCompute_TailoredSplit(t *testing.T) {
	r := newRig(t)
	r.add(t, 10, person{consent: granted, statuses: []string{"interview"}, tailored: true})
	r.add(t, 10, person{consent: granted, statuses: []string{"applied"}, tailored: true})
	r.add(t, 5, person{consent: granted, statuses: []string{"interview"}})
	r.add(t, 15, person{consent: granted, statuses: []string{"applied"}})

	// A tailoring on a job that is only saved does not make an application tailored: the first job is applied, the
	// tailoring row sits on the shared job, which is the saved one here.
	for _, id := range r.add(t, 3, person{consent: granted, statuses: []string{"saved", "applied"}}) {
		r.exec(
			t,
			"INSERT INTO tailorings (id, user_id, job_id, content_hash) VALUES (gen_random_uuid(), $1, $2, 'h')",
			id,
			r.job,
		)
	}

	got := r.compute(t)

	if got.Tailored.People != (usage.Cell{N: 20}) || got.Tailored.InterviewRate == nil ||
		*got.Tailored.InterviewRate != 0.5 {
		t.Errorf("tailored = %+v, want 20 people and an interview rate of 0.5", got.Tailored)
	}

	if got.NotTailored.People != (usage.Cell{N: 23}) || got.NotTailored.InterviewRate == nil ||
		*got.NotTailored.InterviewRate != 0.217 {
		t.Errorf("not tailored = %+v, want 23 people and an interview rate of 0.217", got.NotTailored)
	}
}

// With nobody consenting every count is cut, and the lists are empty (never null).
func TestCompute_NoConsentingUsers(t *testing.T) {
	r := newRig(t)

	got := r.compute(t)
	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{Lt: 20})
	wantCell(t, "applicants", got.Applicants, usage.Cell{Lt: 20})
	wantCell(t, "tailored", got.Tailored.People, usage.Cell{Lt: 20})
	wantCell(t, "not tailored", got.NotTailored.People, usage.Cell{Lt: 20})

	if got.Tailored.Key != "tailored" || got.NotTailored.Key != "not_tailored" {
		t.Errorf("keys = %q, %q", got.Tailored.Key, got.NotTailored.Key)
	}

	for _, want := range []string{`"by_skill":[]`, `"by_role_family":[]`, `"by_seniority":[]`} {
		if !strings.Contains(body(t, got), want) {
			t.Errorf("the body lacks %s: %s", want, body(t, got))
		}
	}
}

// Skills are grouped by lower(trim(name)), empty names are skipped, a person counts once per group, and the list is
// sorted by people (most first), then key.
func TestCompute_SkillGroupingAndOrder(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, skills: []string{"Go", " go ", "GO", ""}, statuses: []string{"applied"}})
	r.add(t, 5, person{consent: granted, skills: []string{"Rust"}, statuses: []string{"applied"}})
	r.add(t, 20, person{consent: granted, skills: []string{"Python"}, seniority: " ", statuses: []string{"applied"}})
	r.add(t, 5, person{consent: granted, skills: []string{"Rust"}, statuses: []string{"applied"}})

	got := r.compute(t)

	keys := make([]string, 0, len(got.BySkill))
	for _, g := range got.BySkill {
		keys = append(keys, g.Key)
	}

	if strings.Join(keys, ",") != "go,python" {
		t.Errorf("by_skill = %v, want go then python (rust is under k)", keys)
	}

	if g, _ := find(got.BySkill, "go"); g.People != (usage.Cell{N: 20}) {
		t.Errorf("go people = %+v, want one count per person", g.People)
	}

	if len(got.BySeniority) != 0 {
		t.Errorf("an empty seniority is listed: %v", got.BySeniority)
	}
}

// Report writes the audit row of the view first. A failed audit refuses the view and no figure is read. Mutation:
// moving the audit after Compute (or ignoring its error) fails here.
func TestReport_AuditsBeforeReading(t *testing.T) {
	r := newRig(t)
	admin := r.addOne(t, person{email: adminEmail})

	r.rec.auditErr = errAudit

	if _, err := r.svc.Report(context.Background(), admin); err == nil {
		t.Fatal("a failed audit still gave a report")
	}

	if r.rec.reads != 0 {
		t.Errorf("%d figure reads after a failed audit, want 0", r.rec.reads)
	}

	r.rec.auditErr = nil

	got, err := r.svc.Report(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}

	if r.rec.audits != 2 || r.rec.reads != 2 || got.MinGroup != 20 || !got.GeneratedAt.Equal(now) {
		t.Errorf("audits %d, reads %d, min_group %d, at %v", r.rec.audits, r.rec.reads, got.MinGroup, got.GeneratedAt)
	}

	var n int
	if err = r.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_audit WHERE action = 'usage.view' AND target_type = 'usage'
		 AND reason = 'admin usage dashboard' AND details_json->>'tab' = 'cv_statistics'`,
	).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d audit rows (%v), want 1", n, err)
	}
}

// NFR-002: 10,000 consenting users with applications and profiles are computed in under two seconds. Reported, not a
// CI gate: it only fails when it is slower than 10 s, which no machine should be.
func TestCompute_TenThousandUsers(t *testing.T) {
	r := newRig(t)

	r.exec(t, `INSERT INTO users (id, email)
		SELECT gen_random_uuid(), 'bulk-' || g || '@example.test' FROM generate_series(1, 10000) g`)
	r.exec(t, `INSERT INTO consents (id, user_id, purpose, granted, text_version)
		SELECT gen_random_uuid(), id, 'cv_statistics', true, 'v' FROM users`)
	r.exec(t, `INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		SELECT id, jsonb_build_object('skills', jsonb_build_array(
		                                  jsonb_build_object('name', 'Skill' || (abs(hashtext(id::text)) % 50)),
		                                  jsonb_build_object('name', 'Go')),
		                              'role_families', jsonb_build_array('role' || (abs(hashtext(id::text)) % 10)),
		                              'seniority', 'level' || (abs(hashtext(id::text)) % 4)), '{}', 'x' FROM users`)
	r.exec(t, `INSERT INTO user_jobs (user_id, job_id, status)
		SELECT id, $1, (ARRAY['applied','interview','offer'])[1 + abs(hashtext(id::text)) % 3] FROM users`, r.job)
	r.exec(
		t,
		`INSERT INTO tailorings (id, user_id, job_id, content_hash) SELECT gen_random_uuid(), id, $1, 'h' FROM users
		WHERE abs(hashtext(id::text)) % 2 = 0`,
		r.job,
	)
	r.exec(t, "ANALYZE")

	start := time.Now()
	got := r.compute(t)
	took := time.Since(start)

	t.Logf("NFR-002: Compute over 10,000 consenting users took %v", took)

	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 10000})

	if g, ok := find(got.BySkill, "go"); !ok || g.People != (usage.Cell{N: 10000}) {
		t.Errorf("go = %+v (%v)", g, ok)
	}

	if took > 10*time.Second {
		t.Errorf("Compute took %v", took)
	}
}

// Statistics filter (privacy, FULL): role families and seniority count only the active set's values, compared
// case-folded and trimmed. "Backend " merges into one group with "data", free text such as "astronaut" or "wizard"
// forms no group even at k. Mutation: dropping the allowed-list filter from the query lists "astronaut" and "wizard".
func TestCompute_CountsOnlyAllowedRoleFamiliesAndSeniority(t *testing.T) {
	r := newRig(t)
	r.add(
		t,
		12,
		person{consent: granted, roles: []string{"Data "}, seniority: " Senior", statuses: []string{"applied"}},
	)
	r.add(t, 12, person{consent: granted, roles: []string{"data"}, seniority: "senior", statuses: []string{"applied"}})
	r.add(t, 25, person{
		consent: granted, roles: []string{"astronaut"}, seniority: "Principal Wizard", statuses: []string{"applied"},
	})

	got := r.compute(t)

	if len(got.ByRoleFamily) != 1 || got.ByRoleFamily[0].Key != "data" || got.ByRoleFamily[0].People.N != 24 {
		t.Errorf("role families = %s, want one data group of 24", body(t, got))
	}

	if len(got.BySeniority) != 1 || got.BySeniority[0].Key != "senior" || got.BySeniority[0].People.N != 24 {
		t.Errorf("seniority = %s, want one senior group of 24", body(t, got))
	}
}
