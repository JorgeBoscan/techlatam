package pass

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	retentionDays = 1095 // the 3 years of the default (CONSENT_RECEIPT_RETENTION_DAYS)
	day           = 24 * time.Hour
)

// passNow is the clock every purge test runs the pass at, so the boundary cases never depend on when the test runs.
var passNow = time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)

// retentionCutoff is the moment the purge draws its line at: a receipt kept before it goes, one kept after stays.
var retentionCutoff = passNow.AddDate(0, 0, -retentionDays)

// seedReceipt keeps one consent receipt as it was written at the given time; the hash stands for a person.
func seedReceipt(t *testing.T, pool *pgxpool.Pool, who byte, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO consent_receipts
		(subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at)
		VALUES ($1, 'fp', 'ai_run', 'v1', true, $2, $2)`, []byte{who}, at)
	if err != nil {
		t.Fatal(err)
	}
}

func receiptOwners(t *testing.T, pool *pgxpool.Pool) []byte {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT subject_key FROM consent_receipts ORDER BY kept_at")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []byte
	for rows.Next() {
		var key []byte
		if err = rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		out = append(out, key...)
	}
	return out
}

func runPass(t *testing.T, pool *pgxpool.Pool, opts Options) (string, error) {
	t.Helper()
	countingSources(t)
	activate(t, pool, sampleFS(t))
	var out bytes.Buffer
	opts.Now = func() time.Time { return passNow }
	err := Run(context.Background(), pool, &out, opts)
	return out.String(), err
}

// The boundary is both-sided and run at a fixed clock: a receipt kept 1096 days ago goes, one kept 1094 days ago stays,
// and so do the ones a minute either side of the line (FR-006).
func TestRun_PurgesReceiptsKeptMoreThanTheRetentionAgoAndOnlyThose(t *testing.T) {
	pool := freshPool(t)
	seedReceipt(t, pool, 1, passNow.Add(-1096*day))
	seedReceipt(t, pool, 2, passNow.Add(-1094*day))
	seedReceipt(t, pool, 3, passNow.Add(-day))
	seedReceipt(t, pool, 4, retentionCutoff.Add(-time.Minute))
	seedReceipt(t, pool, 5, retentionCutoff.Add(time.Minute))

	out, err := runPass(t, pool, Options{ReceiptRetentionDays: retentionDays})
	if err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if got := receiptOwners(t, pool); string(got) != string([]byte{5, 2, 3}) {
		t.Errorf("receipts left, by owner = %v, want [5 2 3]: older than the cutoff goes, newer stays", got)
	}

	if !strings.Contains(out, "consent receipts: 2 purged") {
		t.Errorf("the run did not report the purge count: %s", out)
	}
}

// A purge that fails is logged and retried the next day: it never fails the ingest run it rides on.
func TestRun_AFailingReceiptPurgeDoesNotFailTheRun(t *testing.T) {
	pool := freshPool(t)
	if _, err := pool.Exec(context.Background(), "DROP TABLE consent_receipts"); err != nil {
		t.Fatal(err)
	}

	if _, err := runPass(t, pool, Options{ReceiptRetentionDays: retentionDays}); err != nil {
		t.Fatalf("Run = %v, want nil: a failed purge must not fail the run", err)
	}
}

// Without a retention (a caller that never read the configuration) nothing is purged: zero must not mean "keep none".
func TestRun_NoRetentionPurgesNothing(t *testing.T) {
	pool := freshPool(t)
	seedReceipt(t, pool, 1, passNow.Add(-2000*day))
	seedReceipt(t, pool, 2, passNow.Add(-time.Minute))

	if _, err := runPass(t, pool, Options{}); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	if got := receiptOwners(t, pool); len(got) != 2 {
		t.Errorf("receipts left = %v, want both kept", got)
	}
}
