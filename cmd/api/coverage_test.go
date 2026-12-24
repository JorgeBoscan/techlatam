package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Parity (FR-005): the bytes the HTTP route answers are the bytes `stats coverage` writes to its file, from the same
// database, and both are dated by the day the last ingest run finished, not by today.
func TestPublicCoverage_AnswersTheBytesStatsCoverageWritesDatedByTheLastRun(t *testing.T) {
	dsn := migratedTestDB(t)
	pool := openPool(t, dsn)
	seedCountries(t, pool)

	status, cacheControl, body := fetchPublic(t, dsn, "/v1/public/coverage")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if cacheControl != "public, max-age=21600" {
		t.Errorf("Cache-Control = %q, want public, max-age=21600", cacheControl)
	}

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	// What `cmd/stats coverage` does: coverage.Current, then coverage.Write to its -out file.
	f, err := coverage.Current(context.Background(), store.New(pool), settings.NewStore(pool, v), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "coverage.json")
	if err = coverage.Write(out, f, v); err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(out) //nolint:gosec // a path in the test's own temp dir
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != string(want) {
		t.Fatalf("the route and the file differ:\nroute: %s\nfile:  %s", body, want)
	}

	var doc coverage.File
	if err = json.Unmarshal(body, &doc); err != nil || doc.Generated != lastRunDay ||
		doc.TotalOpenJobs != 4 || len(doc.Companies) != 1 || doc.Companies[0].Name != "Acme" {
		t.Errorf("answer = %+v, %v; want generated %s and Acme with 4 open jobs", doc, err, lastRunDay)
	}
}

// FR-006 (FULL): the answer carries no job title, link, summary, company note, user email, profile text or added job.
// The fixture's jobs and user carry unique markers in every such field (the user has an added job too); none may
// appear in the bytes.
func TestPublicCoverage_CarriesNoUserDataAndNoJobText(t *testing.T) {
	dsn := migratedTestDB(t)
	seedCountries(t, openPool(t, dsn))

	status, _, body := fetchPublic(t, dsn, "/v1/public/coverage")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if !strings.Contains(string(body), "Acme") {
		t.Fatalf("the control failed: the answer has no figures to check: %s", body)
	}

	for _, leak := range []string{
		markTitle, markURL, markSummary, markLink, markNote, markEmail, markCV, markAdded,
		"00000000-0000-0000-0000-0000000000a1", "https://",
	} {
		if strings.Contains(string(body), leak) {
			t.Errorf("the public answer contains %q", leak)
		}
	}
}
