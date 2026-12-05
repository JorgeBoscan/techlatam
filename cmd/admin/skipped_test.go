package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedSkipped stores two companies and four open jobs: three skipped for
// different reasons (one with a hostile title) and one not skipped. A closed
// skipped job is there too, and must not be listed.
func seedSkipped(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`INSERT INTO companies (id, name, source, board, status) VALUES
		   ('00000000-0000-4000-8000-000000000001', 'Acme Co', 'lever', 'acme', 'active'),
		   ('00000000-0000-4000-8000-000000000002', 'Beta Co', 'greenhouse', 'beta', 'active')`,
		`INSERT INTO jobs (id, company_id, source, url, title, status, skip_reason) VALUES
		   ('10000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-000000000001', 'lever', 'https://e.test/1',
		    'Engineer' || E'\x1b[31m' || ' red' || E'\n' || 'next line', 'open',
		    '{"setting":"exclude_title_keywords","layer":"job site","value":"engineer"}'),
		   ('10000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-000000000001', 'lever', 'https://e.test/2',
		    'Manager', 'open', '{"setting":"exclude_title_keywords","layer":"company","value":"manager"}'),
		   ('10000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000002', 'greenhouse',
		    'https://e.test/3',
		    'Designer', 'open', '{"setting":"allowed_work_modes","layer":"job site","value":"onsite"}'),
		   ('10000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-000000000002', 'greenhouse',
		    'https://e.test/4',
		    'Kept job', 'open', NULL),
		   ('10000000-0000-4000-8000-000000000005', '00000000-0000-4000-8000-000000000002', 'greenhouse',
		    'https://e.test/5',
		    'Closed one', 'closed', '{"setting":"max_age_days","layer":"job site","value":"90"}')`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func TestSkipped_ListsOpenSkippedJobsWithTheirReason(t *testing.T) {
	pool := freshDatabase(t)
	seedSkipped(t, pool)
	out, errOut := capture(t)

	if code := run(context.Background(), []string{"skipped"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got := out.String()
	for _, want := range []string{
		"Manager", "Designer", "allowed_work_modes", "company", "job site", "onsite", "Acme Co", "greenhouse",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"Kept job", "Closed one", "\x1b", "next line\n"} {
		if strings.Contains(got, not) {
			t.Errorf("output must not contain %q:\n%s", not, got)
		}
	}
	if n := strings.Count(got, "\n"); n != 4 { // header and three jobs
		t.Errorf("%d lines, want 4:\n%s", n, got)
	}
}

func TestSkipped_FiltersAndLimit(t *testing.T) {
	pool := freshDatabase(t)
	seedSkipped(t, pool)
	out, _ := capture(t)

	cases := []struct {
		args []string
		want []string
		not  []string
	}{
		{[]string{"skipped", "--site", "greenhouse"}, []string{"Designer"}, []string{"Manager"}},
		{[]string{"skipped", "--company", "acme"}, []string{"Manager"}, []string{"Designer"}},
		{[]string{"skipped", "--company", "beta co"}, []string{"Designer"}, []string{"Manager"}},
		{[]string{"skipped", "--reason", "allowed_work_modes"}, []string{"Designer"}, []string{"Manager"}},
	}
	for _, c := range cases {
		out.Reset()
		if code := run(context.Background(), c.args); code != 0 {
			t.Fatalf("%v: exit %d", c.args, code)
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%v: lacks %q:\n%s", c.args, w, out)
			}
		}
		for _, n := range c.not {
			if strings.Contains(out.String(), n) {
				t.Errorf("%v: has %q:\n%s", c.args, n, out)
			}
		}
	}
	out.Reset()
	if code := run(
		context.Background(),
		[]string{"skipped", "--limit", "1"},
	); code != 0 ||
		strings.Count(out.String(), "\n") != 2 {
		t.Errorf("--limit 1: exit %d, output:\n%s", code, out)
	}
}

func TestSkipped_CountsPerSettingLayerSiteAndCompany(t *testing.T) {
	pool := freshDatabase(t)
	seedSkipped(t, pool)
	out, errOut := capture(t)

	if code := run(context.Background(), []string{"skipped", "--counts"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 { // header and three groups of one job each
		t.Fatalf("lines = %d, want 4:\n%s", len(lines), out)
	}
	for _, want := range []string{
		"exclude_title_keywords", "job site", "lever", "Acme Co", "allowed_work_modes", "greenhouse",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("counts lack %q:\n%s", want, out)
		}
	}
	if strings.Contains(out.String(), "max_age_days") {
		t.Errorf("a closed job was counted:\n%s", out)
	}
}

func TestSkipped_BadFlagIsAUsageError(t *testing.T) {
	_, errOut := capture(t)
	if code := run(context.Background(), []string{"skipped", "--nope"}); code != exitUsageError {
		t.Errorf("exit %d, want %d; stderr %q", code, exitUsageError, errOut)
	}
}
