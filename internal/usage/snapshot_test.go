package usage_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

var (
	dec14 = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	dec15 = time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
)

// fakeSnapshotStore returns fixed rows and fails the writes of the metrics in fail.
type fakeSnapshotStore struct {
	parse store.AdminParseUnknownRow
	fail  map[string]error
	set   map[string]float64
	ai    float64 // the month-to-date AI spend it returns
	aiErr error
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
		usage.SnapshotOptions{},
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
		rows != 3 {
		t.Errorf("metrics_daily has %d rows (%v), want the three snapshots (no AWS reader) and nothing else", rows, err)
	}
}

// A second snapshot of the same day replaces the first; it never adds to it.
func TestWriteSnapshots_ARerunReplacesNeverAdds(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 2, "w")

	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	if err := usage.WriteSnapshots(context.Background(), r.q, day, excluded, usage.SnapshotOptions{}); err != nil {
		t.Fatal(err)
	}

	r.waitlisted(t, 1, "x")

	if err := usage.WriteSnapshots(context.Background(), r.q, day, excluded, usage.SnapshotOptions{}); err != nil {
		t.Fatal(err)
	}

	if v, _ := r.stored(t, "2026-12-15", "ops:waitlist"); v != 3 {
		t.Errorf("ops:waitlist after a re-run = %v, want 3 (the later value; 5 would mean it added)", v)
	}
}

func (f *fakeSnapshotStore) AdminParseUnknown(context.Context) (store.AdminParseUnknownRow, error) {
	return f.parse, nil
}

func (f *fakeSnapshotStore) AiSpendMonthToDay(context.Context, pgtype.Date) (float64, error) {
	return f.ai, f.aiErr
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

	err := usage.WriteSnapshots(context.Background(), f, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), excluded,
		usage.SnapshotOptions{})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "ops:unknown_term_pct") {
		t.Fatalf("err = %v, want the failure of ops:unknown_term_pct, named", err)
	}

	if _, failed := f.set["ops:unknown_term_pct"]; f.set["ops:waitlist"] != 6 || failed {
		t.Errorf("written = %v, want the waitlist written despite the other failure", f.set)
	}

	f.fail = nil

	if err = usage.WriteSnapshots(
		context.Background(),
		f,
		time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		excluded,
		usage.SnapshotOptions{},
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

	err := usage.WriteSnapshots(context.Background(), r.q, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), unreadable,
		usage.SnapshotOptions{})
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

// aiCall stores one AI call that cost usd at the given instant.
func (r *rig) aiCall(t *testing.T, user uuid.UUID, at string, usd float64) {
	t.Helper()
	r.exec(t, `INSERT INTO ai_usage (id, user_id, purpose, model, cost_usd, created_at)
		VALUES ($1, $2, 'ai_rank', 'm', $3, $4::timestamptz)`, uuid.New(), user, usd, at)
}

// The AI sum runs from the first of D's UTC month up to the end of D: the previous month and the day after are out,
// the last minute of D and the first of the month are in. It does not use the clock.
func TestAiSpendMonthToDay_UTCBoundsOfDsMonth(t *testing.T) {
	r := newRig(t, 1)
	u := r.user(t, "payer@example.test", "2026-11-01T00:00:00Z")
	r.aiCall(t, u, "2026-11-30T23:59:59Z", 1)
	r.aiCall(t, u, "2026-12-01T00:00:00Z", 2)
	r.aiCall(t, u, "2026-12-14T23:59:59Z", 4)
	r.aiCall(t, u, "2026-12-15T00:00:00Z", 8)

	got, err := r.q.AiSpendMonthToDay(
		context.Background(),
		pgtype.Date{Time: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Valid: true},
	)
	if err != nil {
		t.Fatal(err)
	}

	if got != 6 { // 2 + 4: not the 1 of November, not the 8 of the 15th
		t.Errorf("AI spend to Dec 14 = %v, want 6", got)
	}

	if none, err := r.q.AiSpendMonthToDay(
		context.Background(),
		pgtype.Date{Time: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), Valid: true},
	); err != nil ||
		none != 0 {
		t.Errorf("a month with no calls = %v (%v), want a measured 0", none, err)
	}
}

// The daily snapshot stores the AI spend of D's month, dated D, through the real query.
func TestWriteSnapshots_StoresAIMonthToDate(t *testing.T) {
	r := newRig(t, 1)
	u := r.user(t, "payer@example.test", "2026-11-01T00:00:00Z")
	r.aiCall(t, u, "2026-12-03T10:00:00Z", 1.25)
	r.aiCall(t, u, "2026-12-15T00:00:00Z", 8)

	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for range 2 { // a second run replaces
		if err := usage.WriteSnapshots(context.Background(), r.q, day, excluded, usage.SnapshotOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	if v, ok := r.stored(t, "2026-12-14", "spend:ai_mtd_usd"); !ok || v != 1.25 {
		t.Errorf("spend:ai_mtd_usd on Dec 14 = %v (row %v), want 1.25", v, ok)
	}
}

func awsReader(v float64, err error) func(context.Context) (float64, error) {
	return func(context.Context) (float64, error) { return v, err }
}

func newFake() *fakeSnapshotStore {
	return &fakeSnapshotStore{ai: 0.27, set: map[string]float64{}}
}

// Same month: both spend rows are written, with the store's and the reader's values.
func TestWriteSnapshots_SpendRowsInTheSameMonth(t *testing.T) {
	f := newFake()

	err := usage.WriteSnapshots(context.Background(), f, dec14, excluded,
		usage.SnapshotOptions{AWSSpend: awsReader(3.41, nil), Now: dec15})
	if err != nil {
		t.Fatal(err)
	}

	if f.set["spend:ai_mtd_usd"] != 0.27 || f.set["spend:aws_mtd_usd"] != 3.41 {
		t.Errorf("written = %v, want ai 0.27 and aws 3.41", f.set)
	}
}

// No budget configured, or D in an earlier month than the run: no AWS row and no error; the AI row is still written.
func TestWriteSnapshots_NoAWSRowWithoutBudgetOrAcrossAMonthBoundary(t *testing.T) {
	cases := map[string]struct {
		day  time.Time
		opts usage.SnapshotOptions
	}{
		"no reader": {dec14, usage.SnapshotOptions{Now: dec15}},
		"the run is in the next month": {
			time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
			usage.SnapshotOptions{AWSSpend: awsReader(9, nil), Now: time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake()

			if err := usage.WriteSnapshots(context.Background(), f, c.day, excluded, c.opts); err != nil {
				t.Fatalf("err = %v, want none", err)
			}

			if _, ok := f.set["spend:aws_mtd_usd"]; ok {
				t.Errorf("an AWS row was written: %v", f.set)
			}

			if _, ok := f.set["spend:ai_mtd_usd"]; !ok {
				t.Errorf("the AI row is missing: %v", f.set)
			}
		})
	}
}

// A budget read error names the metric, hides nothing else, and does not stop the other rows.
func TestWriteSnapshots_AWSReadErrorKeepsTheOtherRows(t *testing.T) {
	f := newFake()
	boom := errors.New("budgets unavailable")

	err := usage.WriteSnapshots(context.Background(), f, dec14, excluded,
		usage.SnapshotOptions{AWSSpend: awsReader(0, boom), Now: dec15})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "spend:aws_mtd_usd") {
		t.Fatalf("err = %v, want the failure of spend:aws_mtd_usd, named", err)
	}

	for _, k := range []string{"spend:ai_mtd_usd", "ops:unknown_term_pct", "ops:waitlist"} {
		if _, ok := f.set[k]; !ok {
			t.Errorf("%s was not written after the AWS failure: %v", k, f.set)
		}
	}

	if _, ok := f.set["spend:aws_mtd_usd"]; ok {
		t.Errorf("an AWS row was written for a failed read: %v", f.set)
	}
}

// An AI query error names its metric, and the AWS row is still written.
func TestWriteSnapshots_AIErrorKeepsTheAWSRow(t *testing.T) {
	f := newFake()
	f.aiErr = errors.New("query cancelled")

	err := usage.WriteSnapshots(context.Background(), f, dec14, excluded,
		usage.SnapshotOptions{AWSSpend: awsReader(3.41, nil), Now: dec15})
	if !errors.Is(err, f.aiErr) || !strings.Contains(err.Error(), "spend:ai_mtd_usd") {
		t.Fatalf("err = %v, want the failure of spend:ai_mtd_usd, named", err)
	}

	if f.set["spend:aws_mtd_usd"] != 3.41 {
		t.Errorf("written = %v, want the AWS row despite the AI failure", f.set)
	}
}
