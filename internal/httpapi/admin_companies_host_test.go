package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

type setOnly struct{ set *settings.Set }

type noStart struct{ calls int }

func (s setOnly) ActiveSet(context.Context) (*settings.Set, error) { return s.set, nil }

func (n *noStart) Start(context.Context, string, string) error { n.calls++; return nil }

// The host rule over HTTP, with the real service and database: adding or activating a Teamtailor or Workday target
// answers 422 host_site and leaves no override and no audit row (workspace decision 2026-12-18).
func TestAdminCompanies_HostSitesAreRefusedOverHTTPWithTheRealService(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	set, err := settings.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	start := &noStart{}

	svc, err := companiesadmin.New(companiesadmin.Config{
		Pool: pool, Settings: setOnly{set}, Starter: start, Schemas: v, MaxEventAge: time.Hour,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(
		ctx,
		`INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'host-admin', 'host@example.test', 'active')`,
		sourcesAdmin.UserID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(ctx, `INSERT INTO companies (id, name, source, board, status, discovered_via)
		VALUES (gen_random_uuid(), 'Found', 'teamtailor', 'careers.found.example', 'discovered', 'apply_link'),
		       (gen_random_uuid(), 'Example Labs', 'lever', 'examplelabs', 'active', 'manual')`,
	); err != nil {
		t.Fatal(err)
	}

	h := companiesHandler(svc, nil)

	// Example Labs is one data-repo entry with two matches: disabling or activating one of them is refused too.
	for _, rt := range []struct{ method, path, body, code string }{
		{http.MethodPost, "/v1/admin/companies", addBody("teamtailor", "careers.evil.example"), "host_site"},
		{http.MethodPost, "/v1/admin/companies", addBody("workday", "evil.wd5.myworkdayjobs.com"), "host_site"},
		{http.MethodPost, "/v1/admin/companies/teamtailor/careers.found.example/activate", "", "host_site"},
		{http.MethodPost, "/v1/admin/companies/lever/examplelabs/disable", "", "multi_match"},
		{http.MethodPost, "/v1/admin/companies/lever/examplelabs/activate", "", "multi_match"},
	} {
		rec := sendJSON(h, rt.method, rt.path, rt.body)
		if rec.Code != http.StatusUnprocessableEntity || decodeError(t, rec.Body.Bytes()).Error.Code != rt.code {
			t.Errorf("%s %s = %d %s, want 422 %s", rt.method, rt.path, rec.Code, rec.Body, rt.code)
		}
	}

	var overrides, audits int
	if err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM company_overrides), (SELECT count(*) FROM admin_audit)`).
		Scan(&overrides, &audits); err != nil {
		t.Fatal(err)
	}

	if overrides != 0 || audits != 0 {
		t.Errorf("refusals left %d overrides and %d audit rows", overrides, audits)
	}

	// The Check validation over HTTP: a discovered company is not an enabled target; the starter is never called.
	rec := sendJSON(h, http.MethodPost, "/v1/admin/companies/teamtailor/careers.found.example/check", "")
	if rec.Code != http.StatusConflict || start.calls != 0 {
		t.Errorf(
			"Check of a discovered company = %d (starts %d), want 409 and no start: %s",
			rec.Code,
			start.calls,
			rec.Body,
		)
	}
}

func addBody(site, board string) string {
	return `{"name":"Evil","source":"` + site + `","board":"` + board + `"}`
}
