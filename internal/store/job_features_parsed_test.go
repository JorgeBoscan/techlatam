// Integration tests for the queries mission v0-03 added to the ingestion
// write path (WP06 T015): the features write, the stored-version read, the
// region replacement and the unresolved-place count. The ingestion tests in
// internal/ingest drive the same queries through a whole run; these pin
// what the database itself does, with built rows and no write path above it.
package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// sizeCapBytes is NFR-001's number: the average stored bytes per job.
	sizeCapBytes = 2048
	// sizeRows is how many rows the measurement averages over, and
	// sizeWideRows how many of them list 249 countries (the widest list
	// the data can give a job).
	sizeRows     = 25
	sizeWideRows = 5
	wideCountry  = 249
)

// sizeDescription stands in for a Lever posting's excerpt: invented text of
// the length of a real excerpt (about 430 characters).
const sizeDescription = "We are looking for a Backend Engineer to join our distributed team. " +
	"Responsibilities include designing APIs, reviewing pull requests, and mentoring other engineers on the " +
	"team. You should have experience with Go or a similar statically typed language, PostgreSQL, and cloud " +
	"infrastructure. We offer a fully remote position, flexible hours, and a competitive salary paid in your " +
	"local currency."

// randomHex is incompressible and unique, so a title built from it cannot
// make the measurement look smaller than a real one would.
func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("crypto/rand: %v", err)
	}
	return hex.EncodeToString(b)
}

// builtFeatures is a filled-in features_json: every feature known, a salary
// with every part, no red flag.
func builtFeatures(t *testing.T) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"work_mode": map[string]any{"value": "remote", "origin": "api"},
		"seniority": map[string]any{"value": "senior", "origin": "rule:0123456789ab"},
		"salary": map[string]any{
			"min": 90000, "max": 120000, "currency": "USD", "period": "year", "basis": "unknown", "origin": "api",
		},
		"red_flags": []any{},
	})
	if err != nil {
		t.Fatalf("marshal features: %v", err)
	}
	return b
}

// builtEligibility lists nCountries two-letter codes (AA, AB, ...), or none
// at all with status unknown when nCountries is 0.
func builtEligibility(t *testing.T, nCountries int) []byte {
	t.Helper()
	countries := make([]string, 0, nCountries)
	for i := range nCountries {
		countries = append(countries, string([]byte{byte('A' + i/26), byte('A' + i%26)}))
	}
	status, reasons := "unknown", []string{}
	if nCountries > 0 {
		status, reasons = "eligible", []string{"place"}
	}
	b, err := json.Marshal(map[string]any{
		"countries": countries, "regions": []string{}, "work_mode": "remote", "status": status, "reasons": reasons,
	})
	if err != nil {
		t.Fatalf("marshal eligibility: %v", err)
	}
	return b
}

// storedBytes sums pg_column_size over the columns that hold one job's
// content, the same set internal/ingest's storage test measures.
func storedBytes(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (total, rows int64) {
	t.Helper()
	const query = `
		SELECT COALESCE(SUM(
			pg_column_size(j.source) + COALESCE(pg_column_size(j.external_id), 0) + pg_column_size(j.url) +
			COALESCE(pg_column_size(j.title), 0) + COALESCE(pg_column_size(j.summary), 0) +
			COALESCE(pg_column_size(j.content_hash), 0) + COALESCE(pg_column_size(f.features_json), 0) +
			COALESCE(pg_column_size(f.eligibility_json), 0) + pg_column_size(f.sources_json) +
			COALESCE(pg_column_size(f.rules_version), 0)), 0), COUNT(*)
		FROM jobs j JOIN job_features f ON f.job_id = j.id`
	if err := pool.QueryRow(ctx, query).Scan(&total, &rows); err != nil {
		t.Fatalf("measure: %v", err)
	}
	return total, rows
}

// TestSize_FilledRowsStayWithinTheCap is the first measurement of NFR-001,
// taken before any write path exists: 25 Lever-shaped rows built with a
// direct query, every one with a salary and a unique incompressible title,
// five with a 249-country list. A check on the rows themselves comes first,
// because a measurement over empty feature columns would pass whatever the
// real rows weigh.
func TestSize_FilledRowsStayWithinTheCap(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	pool := poolFor(ctx, t)
	company := seedCompanyAt(ctx, t, q, "lever", "acme")

	for i := range sizeRows {
		url := fmt.Sprintf("https://jobs.lever.co/acme/%s", randomHex(t, 16))
		row, err := q.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
			ID: newUUID(), CompanyID: company, Source: "lever", ExternalID: txt(randomHex(t, 18)), Url: url,
			Title: txt(randomHex(t, 40)), Summary: txt(sizeDescription), ContentHash: txt(randomHex(t, 32)),
		})
		if err != nil {
			t.Fatalf("insert job %d: %v", i, err)
		}
		countries := 0
		if i < sizeWideRows {
			countries = wideCountry
		}
		source := fmt.Sprintf(`{"name":"Lever","type":"ats","url":%q,"attribution":"via Lever",`+
			`"retrieved_at":"2026-12-03T10:00:00Z"}`, url)
		if err := q.UpsertJobFeaturesParsed(ctx, store.UpsertJobFeaturesParsedParams{
			JobID: row.ID, FeaturesJson: builtFeatures(t), EligibilityJson: builtEligibility(t, countries),
			SourcesJson: []byte(source), RulesVersion: txt(randomHex(t, 32)),
		}); err != nil {
			t.Fatalf("insert features %d: %v", i, err)
		}
	}

	// The rows are filled in: a salary everywhere, and 249 countries in five.
	var withSalary, wide int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE features_json -> 'salary' ->> 'max' IS NOT NULL),
		       count(*) FILTER (WHERE jsonb_array_length(eligibility_json -> 'countries') = $1)
		FROM job_features`, wideCountry).Scan(&withSalary, &wide); err != nil {
		t.Fatalf("check rows: %v", err)
	}
	if withSalary != sizeRows || wide != sizeWideRows {
		t.Fatalf("rows are not filled in: %d with a salary (want %d), %d with %d countries (want %d)",
			withSalary, sizeRows, wide, wideCountry, sizeWideRows)
	}

	total, rows := storedBytes(ctx, t, pool)
	if rows != sizeRows {
		t.Fatalf("measured %d rows, want %d", rows, sizeRows)
	}
	avg := float64(total) / float64(rows)
	t.Logf("filled rows: %d bytes over %d rows, average %.1f bytes (cap %d)", total, rows, avg, sizeCapBytes)
	if avg > sizeCapBytes {
		t.Errorf("average stored bytes per job = %.1f, want <= %d (NFR-001)", avg, sizeCapBytes)
	}
}

// TestUpsertJobFeaturesParsed_WritesEverythingAndRefreshesParsedAt: one write
// stores all five columns, a second one replaces them, and parsed_at moves
// forward each time instead of staying at the first value.
func TestUpsertJobFeaturesParsed_WritesEverythingAndRefreshesParsedAt(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	pool := poolFor(ctx, t)
	row := upsertPosting(ctx, t, q, seedCompany(ctx, t, q, "acme"), "greenhouse", postingURL, "Engineer")

	write := func(version pgtype.Text, source string) {
		t.Helper()
		if err := q.UpsertJobFeaturesParsed(ctx, store.UpsertJobFeaturesParsedParams{
			JobID: row.ID, FeaturesJson: builtFeatures(t), EligibilityJson: builtEligibility(t, 3),
			SourcesJson: []byte(source), RulesVersion: version,
		}); err != nil {
			t.Fatalf("write features: %v", err)
		}
	}
	write(txt("v1"), `{"name":"first"}`)

	var features, eligibility, sources string
	var version *string
	const readBack = `SELECT features_json::text, eligibility_json::text, sources_json::text, rules_version
		FROM job_features WHERE job_id = $1`
	if err := pool.QueryRow(ctx, readBack, row.ID).Scan(&features, &eligibility, &sources, &version); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if features == "" || eligibility == "" || sources != `{"name": "first"}` || version == nil || *version != "v1" {
		t.Fatalf("stored = %q %q %q %v, want all five columns written", features, eligibility, sources, version)
	}

	// Pretend the first parse was long ago; a re-parse must bring it to now.
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, "UPDATE job_features SET parsed_at = $1 WHERE job_id = $2", old, row.ID); err != nil {
		t.Fatalf("age parsed_at: %v", err)
	}
	write(pgtype.Text{}, `{"name":"second"}`) // a null version, as a crashed parse stores
	var parsedAt time.Time
	if err := pool.QueryRow(ctx, `SELECT parsed_at, sources_json::text, rules_version
		FROM job_features WHERE job_id = $1`, row.ID).Scan(&parsedAt, &sources, &version); err != nil {
		t.Fatalf("read back again: %v", err)
	}
	if time.Since(parsedAt) > time.Minute {
		t.Errorf("parsed_at = %v after a re-parse, want about now", parsedAt)
	}
	if sources != `{"name": "second"}` || version != nil {
		t.Errorf(
			"sources_json = %q, rules_version = %v, want the second write's values and a null version",
			sources,
			version,
		)
	}
}

// TestGetJobRulesVersion distinguishes the three states a re-parse decision
// reads: no row, a null version and a stored one.
func TestGetJobRulesVersion(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	row := upsertPosting(ctx, t, q, seedCompany(ctx, t, q, "acme"), "greenhouse", postingURL, "Engineer")

	if _, err := q.GetJobRulesVersion(ctx, row.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("no features row: err = %v, want pgx.ErrNoRows", err)
	}
	if err := q.UpsertJobFeatures(
		ctx,
		store.UpsertJobFeaturesParams{JobID: row.ID, SourcesJson: []byte(`{}`)},
	); err != nil {
		t.Fatalf("write sources only: %v", err)
	}
	if got, err := q.GetJobRulesVersion(ctx, row.ID); err != nil || got.Valid {
		t.Fatalf("sources-only row: version = %+v, err = %v, want null", got, err)
	}
	if err := q.UpsertJobFeaturesParsed(ctx, store.UpsertJobFeaturesParsedParams{
		JobID: row.ID, FeaturesJson: builtFeatures(t), EligibilityJson: builtEligibility(t, 0),
		SourcesJson: []byte(`{}`), RulesVersion: txt("abc"),
	}); err != nil {
		t.Fatalf("write parsed: %v", err)
	}
	if got, err := q.GetJobRulesVersion(ctx, row.ID); err != nil || got.String != "abc" {
		t.Fatalf("parsed row: version = %+v, err = %v, want abc", got, err)
	}
}

// replaceRegions runs the replacement the run performs: delete all, insert
// each, in one transaction.
func replaceRegions(ctx context.Context, t *testing.T, pool *pgxpool.Pool, regions map[string][]string) error {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := store.New(tx)
	if err := q.DeleteRegions(ctx); err != nil {
		return err
	}
	for name, countries := range regions {
		if err := q.InsertRegion(ctx, store.InsertRegionParams{Name: name, Countries: countries}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func regionNames(ctx context.Context, t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var names []string
	if err := pool.QueryRow(ctx, "SELECT coalesce(array_agg(name ORDER BY name), '{}') FROM regions").
		Scan(&names); err != nil {
		t.Fatalf("read regions: %v", err)
	}
	return names
}

// TestRegions_ReplaceDropsRemovedAndRollsBackOnFailure: a second replacement
// with fewer regions leaves exactly those, and one that fails halfway leaves
// the previous regions in place.
func TestRegions_ReplaceDropsRemovedAndRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	freshSchema(ctx, t)
	pool := poolFor(ctx, t)

	if err := replaceRegions(ctx, t, pool, map[string][]string{"LATAM": {"AR", "CL"}, "Nordics": {"SE"}}); err != nil {
		t.Fatalf("first replacement: %v", err)
	}
	if err := replaceRegions(ctx, t, pool, map[string][]string{"LATAM": {"AR"}}); err != nil {
		t.Fatalf("second replacement: %v", err)
	}
	if got := regionNames(ctx, t, pool); len(got) != 1 || got[0] != "LATAM" {
		t.Fatalf("regions after the second replacement = %v, want [LATAM] (Nordics was removed)", got)
	}
	// A NUL in a name makes the insert fail after the delete ran.
	if err := replaceRegions(ctx, t, pool, map[string][]string{"Bad\x00Name": {"AR"}}); err == nil {
		t.Fatal("control failed: a region name with a NUL character was accepted")
	}
	if got := regionNames(ctx, t, pool); len(got) != 1 || got[0] != "LATAM" {
		t.Errorf("regions after a failed replacement = %v, want the previous [LATAM]", got)
	}
}

// TestCountUnresolvedPlaces adds one per call and per place.
func TestCountUnresolvedPlaces(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	pool := poolFor(ctx, t)

	for _, places := range [][]string{{"Atlantis", "Narnia"}, {"Atlantis"}} {
		if err := q.CountUnresolvedPlaces(ctx, places); err != nil {
			t.Fatalf("count %v: %v", places, err)
		}
	}
	rows, err := pool.Query(ctx, "SELECT term, count FROM unknown_terms WHERE kind = 'location' ORDER BY term")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Term  string
		Count int
	}])
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(got) != 2 || got[0].Term != "Atlantis" || got[0].Count != 2 || got[1].Term != "Narnia" || got[1].Count != 1 {
		t.Errorf("unknown_terms = %+v, want Atlantis 2 and Narnia 1", got)
	}
}
