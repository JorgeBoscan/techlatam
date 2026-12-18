package tailor_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// markers are strings of the tailored answer, the prompt and the job that must never be kept: the tailored bullet's
// own marker, a tailored sentence, the job's title and summary, and a phrase from the model's answer.
var markers = []string{tailoredMarker, "Payments backend engineer, Go and PostgreSQL", "JOBTITLEMARK", "JOBSUMMARYMARK"}

// scan returns every "table.column" whose text holds needle, across every text-like column of the schema.
func scan(t *testing.T, e *env, needle string) []string {
	t.Helper()

	ctx := context.Background()

	rows, err := e.pool.Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public' AND data_type IN ('text', 'character varying', 'jsonb', 'json', 'bytea')
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}

	cols, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Column string }])
	if err != nil {
		t.Fatal(err)
	}

	var found []string

	for _, c := range cols {
		q := fmt.Sprintf("SELECT count(*) FROM %s WHERE %s::text LIKE $1", pgx.Identifier{c.Table}.Sanitize(),
			pgx.Identifier{c.Column}.Sanitize())

		var n int
		if err = e.pool.QueryRow(ctx, q, "%"+needle+"%").Scan(&n); err != nil {
			t.Fatalf("%s.%s: %v", c.Table, c.Column, err)
		}

		if n > 0 {
			found = append(found, c.Table+"."+c.Column)
		}
	}

	return found
}

// NFR-003 (full rigour): after a tailoring, no text, json or bytea column of any table holds the tailored text, the
// prompt's job text or the answer. The positive control: the scan does reach the stored CV content.
func TestPrivacy_NothingOfATailoringIsStored(t *testing.T) {
	e, u, job := ready(t)

	if status, body := e.tailor(u, job); status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if got := scan(t, e, "ledger service in Go"); len(got) != 1 || got[0] != "cv_contents.content_json" {
		t.Fatalf("positive control: the stored CV text was found in %q, want only cv_contents.content_json", got)
	}

	for _, m := range markers {
		if got := scan(t, e, m); len(got) != 0 {
			t.Errorf("%q is stored in %q", m, got)
		}
	}

	// What is stored of the tailoring is a hash.
	var hash string
	if err := e.pool.QueryRow(context.Background(), "SELECT content_hash FROM tailorings").
		Scan(&hash); err != nil ||
		len(hash) != 64 {
		t.Errorf("content_hash = %q, %v, want a 64-character sha256", hash, err)
	}
}

// NFR-003 (full rigour): no log line holds the prompt, the answer, the CV text or the tailored text, on a success and
// on every failure path. The positive control: the failure paths do log (a class), so the capture works.
func TestPrivacy_NoBodyIsLogged(t *testing.T) {
	e, u, job := ready(t)
	e.llm.queue(goodAnswer())

	if status, _ := e.tailor(u, job); status != http.StatusOK {
		t.Fatal("the success path failed")
	}

	e.llm.queue(notTheSchema, untraceableAnswer)
	e.tailor(u, job)

	e.llm.queue(
		strings.Replace(goodAnswer(), `"origin": "summary"`, `"origin": "summary", "extra": "`+tailoredMarker+`"`, 1),
		goodAnswer(),
	)
	e.tailor(u, job)

	e.set.paused = true
	e.tailor(u, job)

	logged := e.logs.String()
	if !strings.Contains(logged, "no usable model answer") {
		t.Fatalf("positive control: the failure was not logged at all: %q", logged)
	}

	for _, secret := range append(markers, "Zorblax", "Quillfeather", "ledger service", "mentor", "Backend Engineer") {
		if strings.Contains(logged, secret) {
			t.Errorf("a log line holds %q: %s", secret, logged)
		}
	}
}

// Every response of the tailoring routes is the contract's, and no refusal echoes a request value.
func TestPrivacy_RefusalsEchoNothing(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("g-echo", false)

	status, body := e.do(u, http.MethodPost, "/v1/tailor/not-a-uuid?marker=QSMARK123")
	if status != http.StatusBadRequest || strings.Contains(string(body), "QSMARK123") ||
		strings.Contains(string(body), "not-a-uuid") {
		t.Errorf("a bad id: %d %s, want 400 with nothing echoed", status, body)
	}
}
