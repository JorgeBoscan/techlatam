package companiesadmin_test

import (
	"testing"
	"time"
)

// NFR-003: the page's list stays under a second with 2,000 companies, 20,000 jobs and 90 days of re-runs and Checks.
func TestList_StaysUnderASecondWithTwoThousandCompanies(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	r.exec(t, `INSERT INTO companies (id, name, source, board, status, discovered_via, last_ok_at, fail_streak)
		SELECT gen_random_uuid(), 'Company ' || g, (ARRAY['greenhouse','lever','ashby','gem'])[1 + g % 4],
		       'board-' || g,
		       'active', CASE WHEN g % 5 = 0 THEN 'apply_link' ELSE 'manual' END, now() - interval '1 day', g % 4 / 3
		FROM generate_series(1, 2000) g`)
	r.exec(t, `INSERT INTO jobs (id, company_id, source, url)
		SELECT gen_random_uuid(), c.id, 'lever', 'https://x.test/' || c.board || '/' || j
		FROM companies c, generate_series(1, 10) j`)
	r.exec(t, `INSERT INTO job_features (job_id, eligibility_json, sources_json)
		SELECT id, jsonb_build_object('status', CASE WHEN random() < 0.5 THEN 'eligible' ELSE 'not_eligible' END),
		       '[]' FROM jobs`)
	// source_runs keeps one row per source (the list does not read it), so the 90 days are the audit trail of manual
	// re-runs and Checks.
	r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
		SELECT gen_random_uuid(), $1, 'source.rerun', 'source', 'lever', 'manual re-run',
		       now() - make_interval(hours => g * 6)
		FROM generate_series(1, 360) g`, r.admin)
	r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
		SELECT gen_random_uuid(), $1, 'company.check', 'company', 'lever/board-' || g, 'manual check',
		       now() - make_interval(days => g % 90)
		FROM generate_series(1, 1000) g`, r.admin)

	start := time.Now()
	page := r.list(t)
	took := time.Since(start)

	if len(page.Companies) != 2000 {
		t.Fatalf("rows = %d, want 2000", len(page.Companies))
	}

	t.Logf("List of 2000 companies with 20000 jobs: %v", took)

	if took > time.Second {
		t.Errorf("List took %v, want under 1 s (NFR-003)", took)
	}

}
