package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	day      = 24 * time.Hour
	cooldown = 30 * day
	window   = 24 * time.Hour
)

var migrateOnce sync.Once

var t0 = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// fixture is a service whose clock the test moves, a user, and the pool to look behind the service.
type fixture struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *Service
	user uuid.UUID
	now  time.Time
}

// failingHistoryDB makes the history insert fail inside every transaction it opens.
type failingHistoryDB struct{ DB }

type failingHistoryTx struct{ pgx.Tx }

// testPool resets TEST_DATABASE_URL to the migrated schema once per test binary, then empties users
// for each test. Skips when the variable is unset.
// ponytail: fourth copy of this helper (auth, store, httpapi, here); extract a testdb package next time.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func newUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()

	id := uuid.New()
	if _, err := pool.Exec(context.Background(),
		"INSERT INTO users (id, email) VALUES ($1, $2)", id, id.String()+"@example.test"); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	return id
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatalf("schemas: %v", err)
	}

	pool := testPool(t)
	f := &fixture{t: t, pool: pool, user: newUser(t, pool), now: t0}
	f.svc = NewService(pool, v, cooldown, window)
	f.svc.clock = func() time.Time { return f.now }

	return f
}

func cvBody(skills ...string) json.RawMessage {
	list := make([]string, len(skills))
	for i, s := range skills {
		list[i] = fmt.Sprintf(`{"name":%q}`, s)
	}

	return json.RawMessage(fmt.Sprintf(
		`{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],`+
			`"seniority":"senior","skills":[%s]}`, strings.Join(list, ",")))
}

func (f *fixture) historyCount() int {
	f.t.Helper()

	var n int
	if err := f.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM profile_history WHERE user_id = $1", f.user).Scan(&n); err != nil {
		f.t.Fatalf("count history: %v", err)
	}

	return n
}

func (f *fixture) mustPutCV(body json.RawMessage) Result {
	f.t.Helper()

	res, err := f.svc.PutCV(context.Background(), f.user, body)
	if err != nil {
		f.t.Fatalf("PutCV: %v", err)
	}

	return res
}

func asInvalid(err error, target **ErrInvalid) bool { return errors.As(err, target) }

func skillNames(r Result) []string {
	out := make([]string, 0, len(r.Profile.Skills))
	for _, s := range r.Profile.Skills {
		out = append(out, s.Name)
	}

	return out
}

func equalTime(a *time.Time, b time.Time) bool { return a != nil && a.Equal(b) }

// US1 scenario 1: a first CV part is stored, with history, window and next date.
func TestPutCV_FirstSaveStoresDatesAndHistory(t *testing.T) {
	f := newFixture(t)
	res := f.mustPutCV(cvBody("Go"))

	if !equalTime(res.Dates.UploadedAt, t0) || !equalTime(res.Dates.CorrectionUntil, t0.Add(window)) ||
		!equalTime(res.Dates.NextAllowed, t0.Add(cooldown)) {
		t.Fatalf("dates = %+v, want uploaded now, window +24h, next +30d", res.Dates)
	}

	if n := f.historyCount(); n != 1 {
		t.Fatalf("history rows = %d, want 1", n)
	}

	got, err := f.svc.Get(context.Background(), f.user)
	if err != nil || len(got.Profile.Skills) != 1 || got.Profile.Seniority != "senior" {
		t.Fatalf("Get after PutCV = %+v, %v", got, err)
	}

	if !equalTime(got.Dates.NextAllowed, t0.Add(cooldown)) {
		t.Errorf("stored next allowed = %v", got.Dates.NextAllowed)
	}
}

// The website's generated profile.v1 type carries the schema's $defs block as data, and a client built
// before v0-27 sends it on every save (onboarding step 1 failed on dev with 422 "/"). The server drops a
// top-level "$defs" before validation, on PUT /v1/me/profile and on set_profile alike.
func TestPutCVAndSetProfile_IgnoreATopLevelDefsBlock(t *testing.T) {
	body := json.RawMessage(`{"schema":"profile.v1","$defs":{"skill":{},"language":{"code":"en","level":"A1"},` +
		`"leadership":{}},"target_titles":["Engineer"],"seniority":"senior","years_experience":12,` +
		`"skills":[{"name":"Java"}],"languages":[{"code":"en","level":"C1"}]}`)

	f := newFixture(t)
	if _, err := f.svc.PutCV(context.Background(), f.user, body); err != nil {
		t.Fatalf("PutCV with $defs: %v", err)
	}

	stored, err := f.svc.Get(context.Background(), f.user)
	if err != nil || len(stored.Profile.Languages) != 1 || stored.Profile.Seniority != "senior" {
		t.Fatalf("Get after PutCV = %+v, %v", stored, err)
	}

	g := newFixture(t)
	if _, err = g.svc.SetProfile(context.Background(), g.user, body); err != nil {
		t.Fatalf("SetProfile with $defs: %v", err)
	}
}

// US1 scenario 2: day 2, window closed, different CV part: refused with the date, nothing changes.
func TestPutCV_BlockedOutsideTheWindow(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutCV(context.Background(), f.user, cvBody("Go", "Rust"))

	var blocked *ErrBlocked
	if !errors.As(err, &blocked) || !blocked.NextAllowed.Equal(t0.Add(cooldown)) {
		t.Fatalf("PutCV on day 2 = %v, want ErrBlocked with the date 30 days after the first change", err)
	}

	if n := f.historyCount(); n != 1 {
		t.Errorf("history rows = %d after a refusal, want 1", n)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if names := skillNames(got); len(names) != 1 || names[0] != "Go" {
		t.Errorf("stored skills = %v after a refusal, want [Go]", names)
	}
}

// US1 scenario 3: inside the window a correction is accepted and the next date does not move.
func TestPutCV_CorrectionInsideTheWindow(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(3 * time.Hour)
	res := f.mustPutCV(cvBody("Go", "Rust"))

	if !equalTime(res.Dates.NextAllowed, t0.Add(cooldown)) || !equalTime(res.Dates.CorrectionUntil, t0.Add(window)) ||
		!equalTime(res.Dates.UploadedAt, t0) {
		t.Errorf("dates moved after a correction: %+v", res.Dates)
	}

	if n := f.historyCount(); n != 2 {
		t.Errorf("history rows = %d, want 2", n)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if len(skillNames(got)) != 2 {
		t.Errorf("stored skills = %v, want the corrected two", skillNames(got))
	}
}

// After the cooldown: accepted, and a new cooldown starts (day 31, and exactly at the date).
func TestPutCV_AfterTheCooldownStartsANewOne(t *testing.T) {
	for name, at := range map[string]time.Time{"day 31": t0.Add(31 * day), "exactly at the date": t0.Add(cooldown)} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.mustPutCV(cvBody("Go"))

			f.now = at
			res := f.mustPutCV(cvBody("Go", "Rust"))

			if !equalTime(res.Dates.UploadedAt, at) || !equalTime(res.Dates.NextAllowed, at.Add(cooldown)) ||
				!equalTime(res.Dates.CorrectionUntil, at.Add(window)) {
				t.Errorf("dates = %+v, want a new cooldown from %v", res.Dates, at)
			}

			if n := f.historyCount(); n != 2 {
				t.Errorf("history rows = %d, want 2", n)
			}
		})
	}
}

func TestPutCV_AnIdenticalCVPartChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(2 * day) // blocked for a change, but this is not one
	res := f.mustPutCV(cvBody("Go"))

	if !equalTime(res.Dates.UploadedAt, t0) || f.historyCount() != 1 {
		t.Errorf("an identical CV part moved dates %+v or added history (%d)", res.Dates, f.historyCount())
	}
}

// US1 scenario 4 and 5: preferences are never blocked, and unchanged CV fields do not count.
func TestPutPreferences_NeverBlockedAndUnchangedCVFieldsDoNotCount(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go", "Postgres"))

	f.now = t0.Add(2 * day)

	body := json.RawMessage(`{"target_titles":["Backend Engineer"],"target_role_families":["engineering"],` +
		`"seniority":"senior","skills":["Go","Postgres"],"country":"CL","work_modes":["remote"],` +
		`"min_salary":{"amount":5000,"currency":"USD"},"excluded_keywords":["crypto"]}`)

	res, err := f.svc.PutPreferences(context.Background(), f.user, body)
	if err != nil {
		t.Fatalf("PutPreferences with unchanged CV fields inside the block: %v", err)
	}

	if !equalTime(res.Dates.UploadedAt, t0) || f.historyCount() != 1 {
		t.Errorf("preferences moved dates %+v or added history (%d)", res.Dates, f.historyCount())
	}

	if res.Profile.MinSalary == nil || res.Profile.MinSalary.Amount != 5000 || *res.Profile.Location.Country != "CL" {
		t.Errorf("preferences were not stored: %+v", res.Profile.Prefs)
	}

	// Only preferences, again, still inside the block.
	if _, err = f.svc.PutPreferences(
		context.Background(),
		f.user,
		json.RawMessage(`{"work_modes":["hybrid"]}`),
	); err != nil {
		t.Fatalf("preferences-only change inside the block: %v", err)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if got.Profile.WorkModes[0] != "hybrid" || len(got.Profile.Skills) != 2 || got.Profile.Skills[0].Name != "Go" {
		t.Errorf("merge lost data: %+v", got.Profile)
	}
}

// US1 scenario 6: different skills through preferences refuse the whole request.
func TestPutPreferences_DifferentSkillsInsideTheBlockRefuseEverything(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutPreferences(context.Background(), f.user,
		json.RawMessage(`{"skills":["Go","Rust"],"work_modes":["onsite"]}`))

	var blocked *ErrBlocked
	if !errors.As(err, &blocked) || !blocked.NextAllowed.Equal(t0.Add(cooldown)) {
		t.Fatalf("err = %v, want ErrBlocked with the next allowed date", err)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if len(got.Profile.WorkModes) != 0 || len(skillNames(got)) != 1 {
		t.Errorf("a refused request changed the profile: %+v", got.Profile)
	}
}

// Preferences first: the CV part stays empty and its first save is never blocked.
func TestPreferencesFirstThenTheFirstCVIsNotBlocked(t *testing.T) {
	f := newFixture(t)

	res, err := f.svc.PutPreferences(
		context.Background(),
		f.user,
		json.RawMessage(`{"country":"CL","work_modes":["remote"]}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	if res.Dates.UploadedAt != nil || f.historyCount() != 0 {
		t.Errorf("a preferences-only first save started a cooldown or wrote history: %+v", res.Dates)
	}

	f.now = t0.Add(time.Hour)
	f.mustPutCV(cvBody("Go"))

	if f.historyCount() != 1 {
		t.Errorf("history rows = %d, want 1", f.historyCount())
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if *got.Profile.Location.Country != "CL" || len(got.Profile.Skills) != 1 {
		t.Errorf("the two parts were not kept together: %+v", got.Profile)
	}
}

func TestPutCV_FirstSaveOfCVOnlyStoresEmptyPreferences(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	var prefs string
	if err := f.pool.QueryRow(context.Background(),
		"SELECT prefs_json::text FROM profiles WHERE user_id = $1", f.user).Scan(&prefs); err != nil || prefs != "{}" {
		t.Fatalf("prefs_json = %q, %v; want {}", prefs, err)
	}
}

func TestGet_NoProfileIsNotFound(t *testing.T) {
	f := newFixture(t)

	if _, err := f.svc.Get(context.Background(), f.user); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get with no profile = %v, want ErrNotFound", err)
	}
}

// SetProfile: preferences are always saved; a blocked CV part is left unchanged and reported.
func TestSetProfile_BlockedCVPartIsReportedNotFatal(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(2 * day)

	full := json.RawMessage(`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Rust"}],` +
		`"work_modes":["remote"],"location":{"country":"CL"}}`)

	res, err := f.svc.SetProfile(context.Background(), f.user, full)
	if err != nil {
		t.Fatalf("SetProfile: %v", err)
	}

	if !res.CVBlocked || !equalTime(res.Dates.NextAllowed, t0.Add(cooldown)) {
		t.Errorf("result = %+v, want CVBlocked with the stored next date", res)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if names := skillNames(got); len(names) != 1 || names[0] != "Go" {
		t.Errorf("blocked CV part changed: %v", names)
	}

	if len(got.Profile.WorkModes) != 1 || f.historyCount() != 1 {
		t.Errorf("preferences not saved (%v) or history written (%d)", got.Profile.WorkModes, f.historyCount())
	}
}

func TestSetProfile_AllowedStoresBothParts(t *testing.T) {
	f := newFixture(t)

	res, err := f.svc.SetProfile(context.Background(), f.user,
		json.RawMessage(`{"schema":"profile.v1","skills":[{"name":"Go","years":3}],"work_modes":["remote"]}`))
	if err != nil || res.CVBlocked {
		t.Fatalf("SetProfile = %+v, %v", res, err)
	}

	if f.historyCount() != 1 || len(res.Profile.WorkModes) != 1 || *res.Profile.Skills[0].Years != 3 {
		t.Errorf("both parts were not stored: %+v", res.Profile)
	}
}

// US1 scenario 7: invalid requests name each bad field, never a value, and store nothing.
func TestInvalidRequestsNameFieldsAndStoreNothing(t *testing.T) {
	f := newFixture(t)

	const secret = "SECRETVALUE-d41d8cd9"

	tests := []struct {
		name    string
		call    func() error
		want    []string
		notWant string
	}{
		{"cv: unknown field", func() error {
			_, err := f.svc.PutCV(
				context.Background(),
				f.user,
				json.RawMessage(`{"schema":"profile.v1","`+secret+`":1}`),
			)
			return err
		}, []string{"/"}, secret},
		{"cv: bad preference value", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user,
				json.RawMessage(`{"schema":"profile.v1","min_salary":{"amount":-1},"location":{"country":"chile"}}`))
			return err
		}, []string{"/min_salary/amount", "/location/country"}, ""},
		{"cv: wrong schema", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user, json.RawMessage(`{"schema":"profile.v2"}`))
			return err
		}, []string{"/schema"}, ""},
		{"cv: not an object", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user, json.RawMessage(`"`+secret+`"`))
			return err
		}, []string{""}, secret},
		{"cv: seniority too long", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user,
				json.RawMessage(`{"schema":"profile.v1","seniority":"`+strings.Repeat(secret, 5)+`"}`))
			return err
		}, []string{"/seniority"}, secret},
		{"preferences: bad country and negative salary", func() error {
			_, err := f.svc.PutPreferences(context.Background(), f.user,
				json.RawMessage(`{"country":"`+secret+`","min_salary":{"amount":-1,"currency":"USD"}}`))
			return err
		}, []string{"/country", "/min_salary/amount"}, secret},
		{"preferences: names use the wire shape", func() error {
			_, err := f.svc.PutPreferences(
				context.Background(),
				f.user,
				json.RawMessage(
					`{"target_role_families":["`+strings.Repeat(
						"x",
						101,
					)+`"],"skills":["`+strings.Repeat(
						"y",
						101,
					)+`"]}`,
				),
			)
			return err
		}, []string{"/target_role_families/0", "/skills/0"}, ""},
		{"preferences: unknown field is named by pointer", func() error {
			_, err := f.svc.PutPreferences(
				context.Background(),
				f.user,
				json.RawMessage(`{"foo":"`+secret+`","a/b":1}`),
			)
			return err
		}, []string{"/foo", "/a~1b"}, secret},
		{"set_profile: a country outside the served list", func() error {
			_, err := f.svc.SetProfile(
				context.Background(),
				f.user,
				json.RawMessage(`{"schema":"profile.v1","location":{"country":"US"}}`),
			)
			return err
		}, []string{"/location/country"}, ""},
		{"preferences: a country outside the served list", func() error {
			_, err := f.svc.PutPreferences(context.Background(), f.user, json.RawMessage(`{"country":"US"}`))
			return err
		}, []string{"/country"}, ""},
		{"set_profile: invalid", func() error {
			_, err := f.svc.SetProfile(
				context.Background(),
				f.user,
				json.RawMessage(`{"schema":"profile.v1","min_salary":{"amount":-5}}`),
			)
			return err
		}, []string{"/min_salary/amount"}, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()

			var invalidErr *ErrInvalid
			if !errors.As(err, &invalidErr) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}

			for _, want := range tc.want {
				if !containsString(invalidErr.Fields, want) {
					t.Errorf("fields = %q, want it to include %q", invalidErr.Fields, want)
				}
			}

			// NFR-002: no request value in the error or in its fields.
			if tc.notWant != "" && (strings.Contains(err.Error(), tc.notWant) ||
				strings.Contains(strings.Join(invalidErr.Fields, "|"), tc.notWant)) {
				t.Errorf("the error or its fields echo a request value: %v %q", err, invalidErr.Fields)
			}
		})
	}

	if _, err := f.svc.Get(context.Background(), f.user); !errors.Is(err, ErrNotFound) {
		t.Errorf("invalid requests stored a profile: %v", err)
	}
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}

	return false
}

// NFR-002: refusals and blocks never print a profile value.
func TestBlockedErrorNamesNoProfileValue(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("SENTINELSKILL"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutCV(context.Background(), f.user, cvBody("SENTINELSKILL", "OTHERSKILL"))
	if err == nil || strings.Contains(err.Error(), "SKILL") {
		t.Fatalf("blocked error = %v, want one that names no skill", err)
	}
}

func (d failingHistoryDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.DB.Begin(ctx)

	return failingHistoryTx{tx}, err
}

func (tx failingHistoryTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "profile_history") {
		return pgconn.CommandTag{}, errors.New("forced history failure")
	}

	return tx.Tx.Exec(ctx, sql, args...)
}

// Data-loss path (T006): the profile row and its history entry are one transaction. A failed history
// insert must leave the profile exactly as it was. Mutation proof: using store.New(s.db) instead of
// store.New(tx) in write makes this test fail.
func TestWrite_FailedHistoryInsertLeavesTheProfileUnchanged(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	f.now = t0.Add(time.Hour) // inside the window: accepted, so it writes history

	broken := NewService(failingHistoryDB{f.pool}, f.svc.v, cooldown, window)
	broken.clock = f.svc.clock

	if _, err := broken.PutCV(context.Background(), f.user, cvBody("Go", "Rust")); err == nil {
		t.Fatal("PutCV succeeded although the history insert failed")
	}

	got, err := f.svc.Get(context.Background(), f.user)
	if err != nil {
		t.Fatal(err)
	}

	if names := skillNames(got); len(names) != 1 || names[0] != "Go" {
		t.Errorf("profile changed although its history entry was not written: %v", names)
	}

	if n := f.historyCount(); n != 1 {
		t.Errorf("history rows = %d, want 1", n)
	}

	// The first save has the same property: no profile row without its history entry.
	other := newUser(t, f.pool)
	if _, err = broken.PutCV(context.Background(), other, cvBody("Go")); err == nil {
		t.Fatal("first PutCV succeeded although the history insert failed")
	}

	if _, err = f.svc.Get(context.Background(), other); !errors.Is(err, ErrNotFound) {
		t.Errorf("a profile row exists without its history entry: %v", err)
	}
}

func TestConfigErrorsAreReadable(t *testing.T) {
	if (&ErrInvalid{}).Error() == "" || (&ErrBlocked{}).Error() == "" {
		t.Fatal("empty error text")
	}
}

func fullBody(skill, workMode string) json.RawMessage {
	return json.RawMessage(`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"` + skill + `"}],` +
		`"location":{"country":"CL"},"work_modes":["` + workMode + `"],"min_salary":{"amount":5000,"currency":"USD"}}`)
}

// PutCV takes a full profile.v1: preference fields in the body are saved, the ones left out are kept.
func TestPutCV_FullDocumentStoresPreferencesAndKeepsTheOnesLeftOut(t *testing.T) {
	f := newFixture(t)

	res := f.mustPutCV(fullBody("Go", "remote"))
	if res.Profile.WorkModes[0] != "remote" || res.Profile.MinSalary.Amount != 5000 ||
		*res.Profile.Location.Country != "CL" {
		t.Fatalf("preferences in the body were not stored: %+v", res.Profile.Prefs)
	}

	f.now = t0.Add(2 * day)
	// Same CV part, the preferences it carries change, and the ones it leaves out (min_salary, location) stay.
	res = f.mustPutCV(
		json.RawMessage(
			`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Go"}],"work_modes":["hybrid"]}`,
		),
	)

	if res.Profile.WorkModes[0] != "hybrid" || res.Profile.MinSalary == nil || res.Profile.Location == nil {
		t.Errorf("a field left out of the body was cleared or one in it ignored: %+v", res.Profile.Prefs)
	}

	if f.historyCount() != 1 || !equalTime(res.Dates.UploadedAt, t0) {
		t.Errorf("a preferences-only change moved dates %+v or added history (%d)", res.Dates, f.historyCount())
	}
}

// Data-loss path: a changed CV part inside the block refuses the WHOLE request. Mutation proof: passing
// keepOnBlock=true from PutCV (as SetProfile does), or saving before the check outside the transaction,
// makes this test fail.
func TestPutCV_BlockedCVPartStoresNothingNotEvenPreferences(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(fullBody("Go", "remote"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutCV(context.Background(), f.user, fullBody("Rust", "onsite"))

	var blocked *ErrBlocked
	if !errors.As(err, &blocked) || !blocked.NextAllowed.Equal(t0.Add(cooldown)) {
		t.Fatalf("err = %v, want ErrBlocked with the next allowed date", err)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if names := skillNames(got); len(names) != 1 || names[0] != "Go" || got.Profile.WorkModes[0] != "remote" {
		t.Errorf("a refused request changed the profile: %v %v", names, got.Profile.WorkModes)
	}

	if f.historyCount() != 1 {
		t.Errorf("history rows = %d, want 1", f.historyCount())
	}
}
