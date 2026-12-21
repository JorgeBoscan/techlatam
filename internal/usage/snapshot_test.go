package usage_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// fakeSnapshotStore returns fixed rows and fails the writes of the metrics in fail.
type fakeSnapshotStore struct {
	parse store.AdminParseUnknownRow
	fail  map[string]error
	set   map[string]float64
}

// stored is the value of one metric on one day, ok false when there is no row.
func (r *rig) stored(t *testing.T, day, metric string) (float64, bool) {
	t.Helper()

	var v float64

	err := r.pool.QueryRow(context.Background(),
		"SELECT value::float8 FROM metrics_daily WHERE date = $1::date AND metric = $2", day, metric).Scan(&v)
	if err != nil {
		return 0, false
	}

	return v, true
}

// waitlisted adds n accounts that are waiting for a place.
func (r *rig) waitlisted(t *testing.T, n int, prefix string) {
	t.Helper()

	for i := range n {
		r.waitlistedAs(t, prefix+string(rune('a'+i))+"@example.test")
	}
}

// waitlistedAs puts the account with this email on the waitlist.
func (r *rig) waitlistedAs(t *testing.T, email string) {
	t.Helper()

	id := r.user(t, email, "2026-12-01T09:00:00Z")
	r.exec(t, "UPDATE users SET status = 'waitlist' WHERE id = $1", id)
}

// excluded is the rig's excluded list: the admins' and test accounts' emails.
func excluded(context.Context) ([]string, error) {
	return []string{adminEmail, testerEmail, adminEmail2, testerEmail2}, nil
}

// The snapshot sets both keys on the day it is given, and only on that day.
func TestWriteSnapshots_WritesBothKeysForTheGivenDay(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 2, "w")
	r.waitlistedAs(t, adminEmail) // a waitlisted admin and test account are left out of the count
	r.waitlistedAs(t, strings.ToUpper(testerEmail))

	if err := usage.WriteSnapshots(
		context.Background(),
		r.q,
		time.Date(2026, 12, 15, 17, 30, 0, 0, time.UTC),
		excluded,
	); err != nil {
		t.Fatal(err)
	}

	if v, ok := r.stored(t, "2026-12-15", "ops:waitlist"); !ok || v != 2 {
		t.Errorf(
			"ops:waitlist on Dec 15 = %v (row %v), want 2 (the waitlisted admin and test account are left out)",
			v,
			ok,
		)
	}

	if v, ok := r.stored(t, "2026-12-15", "ops:unknown_term_pct"); !ok || v != 0 {
		t.Errorf("ops:unknown_term_pct on Dec 15 = %v (row %v), want 0 (no job parsed)", v, ok)
	}

	if _, ok := r.stored(t, "2026-12-16", "ops:waitlist"); ok {
		t.Error("a snapshot was written for the day after the one given")
	}

	var rows int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM metrics_daily").
		Scan(&rows); err != nil ||
		rows != 2 {
		t.Errorf("metrics_daily has %d rows (%v), want the two snapshots and nothing else", rows, err)
	}
}

// A second snapshot of the same day replaces the first; it never adds to it.
func TestWriteSnapshots_ARerunReplacesNeverAdds(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 2, "w")

	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	if err := usage.WriteSnapshots(context.Background(), r.q, day, excluded); err != nil {
		t.Fatal(err)
	}

	r.waitlisted(t, 1, "x")

	if err := usage.WriteSnapshots(context.Background(), r.q, day, excluded); err != nil {
		t.Fatal(err)
	}

	if v, _ := r.stored(t, "2026-12-15", "ops:waitlist"); v != 3 {
		t.Errorf("ops:waitlist after a re-run = %v, want 3 (the later value; 5 would mean it added)", v)
	}
}

func (f *fakeSnapshotStore) AdminParseUnknown(context.Context) (store.AdminParseUnknownRow, error) {
	return f.parse, nil
}

func (f *fakeSnapshotStore) UsageWaitlist(context.Context, []string) (int64, error) { return 6, nil }

func (f *fakeSnapshotStore) SetDailyMetric(_ context.Context, a store.SetDailyMetricParams) error {
	if err := f.fail[a.Metric]; err != nil {
		return err
	}

	f.set[a.Metric] = a.Value

	return nil
}

// The unknown-term share is the overview's own figure (three required features a job), and a failed write names its
// metric, does not stop the other snapshot, and is returned for the caller to log.
func TestWriteSnapshots_OneFailureDoesNotStopTheOther(t *testing.T) {
	boom := errors.New("connection reset")
	f := &fakeSnapshotStore{
		parse: store.AdminParseUnknownRow{ParsedJobs: 4, UnknownFields: 3},
		fail:  map[string]error{"ops:unknown_term_pct": boom}, set: map[string]float64{},
	}

	err := usage.WriteSnapshots(context.Background(), f, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), excluded)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "ops:unknown_term_pct") {
		t.Fatalf("err = %v, want the failure of ops:unknown_term_pct, named", err)
	}

	if f.set["ops:waitlist"] != 6 || len(f.set) != 1 {
		t.Errorf("written = %v, want the waitlist written despite the other failure", f.set)
	}

	f.fail = nil

	if err = usage.WriteSnapshots(
		context.Background(),
		f,
		time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		excluded,
	); err != nil {
		t.Fatal(err)
	}

	if got := f.set["ops:unknown_term_pct"]; got != 25 { // 3 unknown fields of 4 jobs x 3 features = 25 %
		t.Errorf("ops:unknown_term_pct = %v, want 25", got)
	}
}

// If the excluded list cannot be read, no waitlist snapshot is written (nothing is counted without the list), the error
// names the metric, and the unknown-term snapshot is still taken.
func TestWriteSnapshots_NoWaitlistWithoutTheExcludedList(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 2, "w")

	unreadable := func(context.Context) ([]string, error) { return nil, errors.New("settings unreadable") }

	err := usage.WriteSnapshots(context.Background(), r.q, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), unreadable)
	if err == nil || !strings.Contains(err.Error(), "ops:waitlist") ||
		!strings.Contains(err.Error(), "settings unreadable") {
		t.Fatalf("err = %v, want the failure of ops:waitlist, named", err)
	}

	if v, ok := r.stored(t, "2026-12-15", "ops:waitlist"); ok {
		t.Errorf("ops:waitlist = %v written without the excluded list, want no row", v)
	}

	if _, ok := r.stored(t, "2026-12-15", "ops:unknown_term_pct"); !ok {
		t.Error("the unknown-term snapshot was not taken because the waitlist one failed")
	}
}
