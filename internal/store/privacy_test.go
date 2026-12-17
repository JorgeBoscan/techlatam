// Privacy assertion test for the v0 schema (WP05 T031, C-009).
//
// A name-based denylist is a heuristic tripwire, not a proof: it catches
// the careless case (a column that accidentally shares a name with a
// personal-data field), not a determined one that stores the same data
// under an innocuous name. The real guarantee that cv_contents never
// holds personal data is cv_content.v1's schema (additionalProperties:
// false at every level, schemas/cv_content.v1.json) plus human review of
// this migration set — this test is the cheap check that catches the
// accident, nothing more.
package store_test

import (
	"context"
	"sort"
	"strings"
	"testing"
)

// personalDataDenylist and paymentDenylist name-match any column that
// looks like it could hold contact details, raw CV text, a sensitive
// attribute (C-009) or payment data (C-011). users.email is the one
// intended exception: email is required there to operate the service and
// is explicitly excluded below.
//
// Single-word terms match a whole underscore-separated token of the
// column name (so "discard_reason" does not falsely match "card"); terms
// that already contain an underscore are compound and match as a
// substring of the full column name instead.
var personalDataDenylist = []string{
	"email", "phone", "address", "full_name", "first_name", "last_name",
	"dob", "date_of_birth", "age", "gender", "nationality", "marital_status",
	"photo", "avatar", "cv_text", "raw_cv", "resume_text",
}

var paymentDenylist = []string{
	"price", "amount_due", "card", "iban", "stripe", "subscription",
}

// consentReceiptColumns, sorted, is the whole of a consent receipt (FR-005, v1-26): a keyed hash of the Google id, the
// hash's key fingerprint, and what was consented to and when. Adding a column here is a privacy decision: it needs the
// maintainer's approval, the privacy policy and DECISIONS, not just this list.
var consentReceiptColumns = []string{
	"consented_at", "granted", "kept_at", "key_fingerprint", "purpose", "subject_key", "text_version",
}

// matchesDenyTerm reports whether column matches term under the rule
// above.
func matchesDenyTerm(column, term string) bool {
	if strings.Contains(term, "_") {
		return strings.Contains(column, term)
	}
	for _, token := range strings.Split(column, "_") {
		if token == term {
			return true
		}
	}
	return false
}

// findDenylistViolations is the pure matching logic, independent of how
// the columns were fetched, so the same function can be run against the
// real schema and against the positive-control fixture below.
func findDenylistViolations(cols []columnInfo) []string {
	denylist := make([]string, 0, len(personalDataDenylist)+len(paymentDenylist))
	denylist = append(denylist, personalDataDenylist...)
	denylist = append(denylist, paymentDenylist...)

	var violations []string
	for _, c := range cols {
		lower := strings.ToLower(c.column)
		for _, term := range denylist {
			if !matchesDenyTerm(lower, term) {
				continue
			}
			if c.table == "users" && c.column == "email" {
				break // the one documented exception (ARCHITECTURE §15, C-009)
			}
			violations = append(violations, c.table+"."+c.column)
			break
		}
	}
	sort.Strings(violations)
	return violations
}

// TestPrivacy_DenylistHasPositiveControl proves findDenylistViolations
// can actually see a violation, using a temporary table created and
// rolled back inside this test's own transaction (same-fixture positive
// control, tactic `acceptance-criteria-non-vacuity`). Without this, a
// denylist query that silently matched nothing would pass every other
// assertion in this file trivially.
func TestPrivacy_DenylistHasPositiveControl(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, createErr := tx.Exec(ctx, `CREATE TABLE privacy_check_control (email_address text)`); createErr != nil {
		t.Fatalf("create control table: %v", createErr)
	}

	rows, err := tx.Query(ctx, `
		SELECT table_name, column_name FROM information_schema.columns
		WHERE table_name = 'privacy_check_control'
	`)
	if err != nil {
		t.Fatalf("query control table columns: %v", err)
	}
	var cols []columnInfo
	for rows.Next() {
		var c columnInfo
		if err := rows.Scan(&c.table, &c.column); err != nil {
			t.Fatalf("scan: %v", err)
		}
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}

	violations := findDenylistViolations(cols)
	if len(violations) != 1 || violations[0] != "privacy_check_control.email_address" {
		t.Fatalf(
			"positive control failed: expected the denylist check to catch "+
				"privacy_check_control.email_address, got %v — the check may be "+
				"asserting nothing",
			violations,
		)
	}
	// Rolled back by the deferred tx.Rollback above: the control table
	// never reaches the real schema.
}

// TestPrivacy_NoPersonalOrPaymentColumns asserts C-009 and C-011 against
// the applied v0 schema: see the package doc comment for what this test
// does and does not prove.
func TestPrivacy_NoPersonalOrPaymentColumns(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	cols, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns: %v", err)
	}

	if violations := findDenylistViolations(cols); len(violations) > 0 {
		t.Errorf("columns that look personal or payment-related (C-009, C-011): %v", violations)
	}
}

// TestPrivacy_CountryStatsHasNoJobTextColumn asserts F19's "no job text on
// public pages" structurally: country_stats' column list is checked
// against a closed allowlist, not a denylist, because it is a small
// public table where any addition should be reviewed deliberately.
func TestPrivacy_CountryStatsHasNoJobTextColumn(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	cols, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns: %v", err)
	}

	allowed := map[string]bool{"date": true, "country": true, "stats_json": true}
	var actual []string
	for _, c := range cols {
		if c.table != "country_stats" {
			continue
		}
		actual = append(actual, c.column)
		if !allowed[c.column] {
			t.Errorf("country_stats has an unexpected column %q; it must stay aggregates-only (F19)", c.column)
		}
	}
	if len(actual) != len(allowed) {
		t.Errorf("country_stats columns = %v, want exactly %v", actual, allowed)
	}
}

// TestPrivacy_ConsentReceiptsKeepNoPersonalField pins the receipt table's exact column set and that it points at no
// other table: a receipt must outlive its account and must not lead back to it (no user_id, no email, no foreign key).
func TestPrivacy_ConsentReceiptsKeepNoPersonalField(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	cols, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns: %v", err)
	}

	var got []string
	for _, c := range cols {
		if c.table == "consent_receipts" {
			got = append(got, c.column)
		}
	}
	sort.Strings(got)

	if strings.Join(got, ",") != strings.Join(consentReceiptColumns, ",") {
		t.Errorf("consent_receipts columns = %v, want exactly %v", got, consentReceiptColumns)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	var fks int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE contype = 'f'
		AND 'consent_receipts' IN (conrelid::regclass::text, confrelid::regclass::text)`,
	).Scan(&fks); err != nil {
		t.Fatalf("foreign keys: %v", err)
	}
	if fks != 0 {
		t.Errorf("consent_receipts is in %d foreign key(s); a receipt must reference no account row", fks)
	}
}
