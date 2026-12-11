package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	day      = 24 * time.Hour
	cooldown = 30 * day
	window   = 24 * time.Hour
)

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

// testPool migrates this package's test database (internal/testdb) once per test binary, then empties users
// for each test. Skips when TEST_DATABASE_URL is unset.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := testdb.Migrated(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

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

// completeBody is a profile.v1 document holding the whole required set.
func completeBody(skills ...string) json.RawMessage {
	list := make([]string, len(skills))
	for i, s := range skills {
		list[i] = fmt.Sprintf(`{"name":%q}`, s)
	}

	return json.RawMessage(fmt.Sprintf(
		`{"schema":"profile.v1","target_titles":["Backend Engineer"],"skills":[%s],`+
			`"languages":[{"code":"en","level":"B2"}],"location":{"country":"CL"},"work_modes":["remote"],`+
			`"employment_types":["employee"],"exclude_keywords":["gambling"]}`, strings.Join(list, ",")))
}

// cvOnlyBody is a complete CV part (titles, skills, languages) and no preferences, like a CV-only set_profile.
func cvOnlyBody(skills ...string) json.RawMessage {
	list := make([]string, len(skills))
	for i, s := range skills {
		list[i] = fmt.Sprintf(`{"name":%q}`, s)
	}

	return json.RawMessage(fmt.Sprintf(
		`{"schema":"profile.v1","target_titles":["Backend Engineer"],"skills":[%s],`+
			`"languages":[{"code":"en","level":"B2"}]}`, strings.Join(list, ",")))
}

func (f *fixture) sourceOf() (src *string) {
	f.t.Helper()

	err := f.pool.QueryRow(context.Background(), "SELECT source FROM profiles WHERE user_id = $1", f.user).Scan(&src)
	if err != nil {
		f.t.Fatalf("read source: %v", err)
	}

	return src
}

func (f *fixture) profileRows() (n int) {
	f.t.Helper()

	if err := f.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM profiles WHERE user_id = $1", f.user).Scan(&n); err != nil {
		f.t.Fatalf("count profiles: %v", err)
	}

	return n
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

	res, err := f.svc.PutCV(context.Background(), f.user, body, SourceForm)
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
		`"skills":[{"name":"Java"}],"languages":[{"code":"en","level":"C1"}],` +
		`"location":{"country":"CL"},"work_modes":["remote"]}`)

	f := newFixture(t)
	if _, err := f.svc.PutCV(context.Background(), f.user, body, SourceForm); err != nil {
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
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutCV(context.Background(), f.user, completeBody("Go", "Rust"), SourceForm)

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
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(3 * time.Hour)
	res := f.mustPutCV(completeBody("Go", "Rust"))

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
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutPreferences(context.Background(), f.user,
		json.RawMessage(`{"skills":["Go","Rust"],"work_modes":["onsite"]}`))

	var blocked *ErrBlocked
	if !errors.As(err, &blocked) || !blocked.NextAllowed.Equal(t0.Add(cooldown)) {
		t.Fatalf("err = %v, want ErrBlocked with the next allowed date", err)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if got.Profile.WorkModes[0] != "remote" || len(skillNames(got)) != 1 {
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
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(2 * day)

	full := json.RawMessage(`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Rust"}],` +
		`"work_modes":["hybrid"],"location":{"country":"CL"}}`)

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

	if len(got.Profile.WorkModes) != 1 || got.Profile.WorkModes[0] != "hybrid" || f.historyCount() != 1 {
		t.Errorf("preferences not saved (%v) or history written (%d)", got.Profile.WorkModes, f.historyCount())
	}
}

func TestSetProfile_AllowedStoresBothParts(t *testing.T) {
	f := newFixture(t)

	res, err := f.svc.SetProfile(context.Background(), f.user,
		json.RawMessage(`{"schema":"profile.v1","target_titles":["Engineer"],"skills":[{"name":"Go","years":3}],`+
			`"languages":[{"code":"en","level":"C1"}],"location":{"country":"CL"},"work_modes":["remote"]}`))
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
				SourceForm,
			)
			return err
		}, []string{"/"}, secret},
		{"cv: bad preference value", func() error {
			_, err := f.svc.PutCV(
				context.Background(),
				f.user,
				json.RawMessage(
					`{"schema":"profile.v1","min_salary":{"amount":-1},"location":{"country":"chile"}}`,
				),
				SourceForm,
			)
			return err
		}, []string{"/min_salary/amount", "/location/country"}, ""},
		{"cv: wrong schema", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user, json.RawMessage(`{"schema":"profile.v2"}`), SourceForm)
			return err
		}, []string{"/schema"}, ""},
		{"cv: not an object", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user, json.RawMessage(`"`+secret+`"`), SourceForm)
			return err
		}, []string{""}, secret},
		{"cv: seniority too long", func() error {
			_, err := f.svc.PutCV(context.Background(), f.user,
				json.RawMessage(`{"schema":"profile.v1","seniority":"`+strings.Repeat(secret, 5)+`"}`), SourceForm)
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
	f.mustPutCV(completeBody("SENTINELSKILL"))

	f.now = t0.Add(2 * day)

	_, err := f.svc.PutCV(context.Background(), f.user, completeBody("SENTINELSKILL", "OTHERSKILL"), SourceForm)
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

	if _, err := broken.PutCV(context.Background(), f.user, cvBody("Go", "Rust"), SourceForm); err == nil {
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
	if _, err = broken.PutCV(context.Background(), other, cvBody("Go"), SourceForm); err == nil {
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
		`"target_titles":["Engineer"],"languages":[{"code":"en","level":"B2"}],` +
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
			`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Go"}],"target_titles":["Engineer"],` +
				`"languages":[{"code":"en","level":"B2"}],"work_modes":["hybrid"]}`,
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

	_, err := f.svc.PutCV(context.Background(), f.user, fullBody("Rust", "onsite"), SourceForm)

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

// Required set (v0-36): the check is on the result of the overlay, inside the write.

// (a) An empty account and a CV-only set_profile: refused, naming every missing field, nothing stored.
func TestSetProfile_EmptyAccountCVOnlyIsRefusedAndStoresNothing(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.SetProfile(context.Background(), f.user, cvBody("Go"))

	var inc *ErrIncomplete
	if !errors.As(err, &inc) {
		t.Fatalf("SetProfile = %v, want ErrIncomplete", err)
	}

	want := []string{"/location/country", "/work_modes", "/languages"}
	if strings.Join(inc.Fields, ",") != strings.Join(want, ",") {
		t.Errorf("missing = %v, want %v", inc.Fields, want)
	}

	if f.profileRows() != 0 || f.historyCount() != 0 {
		t.Errorf("an incomplete set_profile stored something: rows %d, history %d", f.profileRows(), f.historyCount())
	}
}

// (b) A complete stored profile and a CV-only set_profile: accepted, and the stored preferences stay.
// The old behaviour replaced the preferences with the empty ones the call did not send (data loss).
func TestSetProfile_CVOnlyKeepsTheStoredPreferences(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(31 * day) // past the cooldown, so the new CV part is accepted

	res, err := f.svc.SetProfile(context.Background(), f.user, cvOnlyBody("Go", "Rust"))
	if err != nil {
		t.Fatalf("SetProfile = %v, want accepted", err)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if names := skillNames(got); len(names) != 2 {
		t.Errorf("the CV part was not replaced: %v", names)
	}

	p := got.Profile
	if p.Location == nil || p.Location.Country == nil || *p.Location.Country != "CL" || len(p.WorkModes) != 1 ||
		len(p.EmploymentTypes) != 1 || len(p.ExcludeKeywords) != 1 {
		t.Errorf("stored preferences were lost: %+v", p.Prefs)
	}

	if res.Profile.WorkModes == nil {
		t.Errorf("the result does not show the kept preferences")
	}
}

// (c) A profile stored before the country was required still loads and reads.
func TestGet_OldProfileWithoutACountryStillLoads(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	got, err := f.svc.Get(context.Background(), f.user)
	if err != nil || got.Profile.Location != nil {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	if len(Missing(got.Profile)) == 0 {
		t.Errorf("an old profile without a country counts as complete")
	}
}

// (d) Paste is checked, form is not (step 1 saves its half alone).
func TestPutCV_PasteIsCheckedFormIsNot(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.PutCV(context.Background(), f.user, cvBody("Go"), SourcePaste)

	var inc *ErrIncomplete
	if !errors.As(err, &inc) || f.profileRows() != 0 {
		t.Fatalf(
			"paste of an incomplete profile = %v (rows %d), want ErrIncomplete and nothing stored",
			err,
			f.profileRows(),
		)
	}

	if _, err = f.svc.PutCV(context.Background(), f.user, cvBody("Go"), SourceForm); err != nil {
		t.Fatalf("form save without a country = %v, want accepted", err)
	}

	f2 := newFixture(t)
	if _, err = f2.svc.PutCV(context.Background(), f2.user, completeBody("Go"), SourcePaste); err != nil {
		t.Fatalf("complete paste = %v, want accepted", err)
	}
}

// (e) The source is recorded per path, and the preferences write keeps it.
func TestProfileSource_RecordedPerPath(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	if _, err := f.svc.PutPreferences(ctx, f.user, json.RawMessage(`{"country":"CL"}`)); err != nil {
		t.Fatalf("PutPreferences: %v", err)
	}

	if got := f.sourceOf(); got != nil {
		t.Errorf("source after a preferences-only first write = %q, want NULL", *got)
	}

	steps := []struct {
		name string
		run  func() error
		want string
	}{
		{"form", func() error { _, err := f.svc.PutCV(ctx, f.user, cvBody("Go"), SourceForm); return err }, "form"},
		{"prefs keep it", func() error {
			_, err := f.svc.PutPreferences(ctx, f.user, json.RawMessage(`{"work_modes":["remote"]}`))
			return err
		}, "form"},
		{
			"paste",
			func() error { _, err := f.svc.PutCV(ctx, f.user, completeBody("Go"), SourcePaste); return err },
			"paste",
		},
		{"prefs keep paste", func() error {
			_, err := f.svc.PutPreferences(ctx, f.user, json.RawMessage(`{"min_salary":null}`))
			return err
		}, "paste"},
		{"mcp", func() error { _, err := f.svc.SetProfile(ctx, f.user, completeBody("Go")); return err }, "mcp"},
		{
			"no source keeps mcp",
			func() error { _, err := f.svc.PutCV(ctx, f.user, completeBody("Go"), ""); return err },
			"mcp",
		},
	}

	for _, st := range steps {
		if err := st.run(); err != nil {
			t.Fatalf("%s: %v", st.name, err)
		}

		if got := f.sourceOf(); got == nil || *got != st.want {
			t.Errorf("%s: source = %v, want %q", st.name, got, st.want)
		}
	}
}

// A refusal because of the 30-day rule or the required set never changes the stored source.
func TestSetProfile_RefusedCallKeepsSourceAndProfile(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))

	if _, err := f.svc.SetProfile(
		context.Background(),
		f.user,
		json.RawMessage(`{"schema":"profile.v1","location":{}}`),
	); err == nil {
		t.Fatalf("a call that empties the country was accepted")
	}

	if got := f.sourceOf(); got == nil || *got != "form" {
		t.Errorf("source = %v after a refused call, want form", got)
	}

	if got, _ := f.svc.Get(
		context.Background(),
		f.user,
	); got.Profile.Location == nil ||
		len(got.Profile.WorkModes) != 1 {
		t.Errorf("a refused call changed the stored profile: %+v", got.Profile.Prefs)
	}
}

// v0-36 (maintainer): a stored profile missing a required field counts as no CV yet, so any path may save the CV
// part inside the cooldown, and the save starts the usual dates.

// noLanguagesBody is a complete profile minus its languages.
func noLanguagesBody() json.RawMessage {
	var m map[string]any
	_ = json.Unmarshal(completeBody("Go"), &m)
	delete(m, "languages")

	b, _ := json.Marshal(m)

	return b
}

// fixtureInsideCooldown stores body at t0 and moves the clock two days on: past the correction window, inside the
// 30-day cooldown.
func fixtureInsideCooldown(t *testing.T, body json.RawMessage) *fixture {
	t.Helper()

	f := newFixture(t)
	f.mustPutCV(body)
	f.now = t0.Add(2 * day)

	return f
}

func (f *fixture) wantFreshDates(res Result) {
	f.t.Helper()

	if res.CVBlocked || res.Dates.UploadedAt == nil || !equalTime(res.Dates.UploadedAt, f.now) ||
		!equalTime(
			res.Dates.NextAllowed,
			f.now.Add(cooldown),
		) || !equalTime(res.Dates.CorrectionUntil, f.now.Add(window)) {
		f.t.Errorf("result = %+v, want the CV saved with dates started at %v", res, f.now)
	}
}

// (1) and (2): completing the profile inside the cooldown, through every path.
func TestIncompleteStoredProfile_AnyPathMayCompleteItInsideTheCooldown(t *testing.T) {
	paths := map[string]func(f *fixture) (Result, error){
		"set_profile": func(f *fixture) (Result, error) {
			return f.svc.SetProfile(context.Background(), f.user, cvOnlyBody("Go"))
		},
		"form": func(f *fixture) (Result, error) {
			return f.svc.PutCV(context.Background(), f.user, cvOnlyBody("Go"), SourceForm)
		},
		"paste": func(f *fixture) (Result, error) {
			return f.svc.PutCV(context.Background(), f.user, cvOnlyBody("Go"), SourcePaste)
		},
		"no source": func(f *fixture) (Result, error) {
			return f.svc.PutCV(context.Background(), f.user, cvOnlyBody("Go"), "")
		},
	}

	for name, run := range paths {
		t.Run(name, func(t *testing.T) {
			f := fixtureInsideCooldown(t, noLanguagesBody())

			res, err := run(f)
			if err != nil {
				t.Fatalf("completing the profile inside the cooldown = %v, want accepted", err)
			}

			f.wantFreshDates(res)

			if f.historyCount() != 2 {
				t.Errorf("history entries = %d, want 2 (the incomplete CV and the completing one)", f.historyCount())
			}
		})
	}
}

// (3) Once the stored profile is complete the normal rule applies.
func TestCompleteStoredProfile_CVChangeInsideTheCooldownIsStillBlocked(t *testing.T) {
	f := fixtureInsideCooldown(t, completeBody("Go"))

	var blocked *ErrBlocked

	_, err := f.svc.PutCV(context.Background(), f.user, cvOnlyBody("Rust"), SourceForm)
	if !errors.As(err, &blocked) {
		t.Fatalf("PutCV = %v, want ErrBlocked", err)
	}

	if _, err = f.svc.PutCV(context.Background(), f.user, cvOnlyBody("Rust"), SourcePaste); !errors.As(err, &blocked) {
		t.Fatalf("paste PutCV = %v, want ErrBlocked", err)
	}

	res, err := f.svc.SetProfile(context.Background(), f.user, cvOnlyBody("Rust"))
	if err != nil || !res.CVBlocked {
		t.Fatalf("SetProfile = %+v, %v, want the CV part reported as blocked", res, err)
	}
}

// (4) An incomplete stored profile, inside its cooldown, saving a CV that is still incomplete: accepted.
func TestIncompleteStoredProfile_StillIncompleteCVIsAccepted(t *testing.T) {
	f := fixtureInsideCooldown(t, noLanguagesBody())

	res, err := f.svc.PutCV(context.Background(), f.user, cvBody("Go", "Rust"), SourceForm)
	if err != nil {
		t.Fatalf("PutCV = %v, want accepted", err)
	}

	f.wantFreshDates(res)
}

// v0-36 (maintainer): a stored profile never ends up without the required set. A write that would turn a complete
// stored profile into an incomplete one is refused with ErrIncomplete and writes nothing, on every path.

func (f *fixture) wantRefusedAndUnchanged(err error, want ...string) {
	f.t.Helper()

	var inc *ErrIncomplete
	if !errors.As(err, &inc) || strings.Join(inc.Fields, ",") != strings.Join(want, ",") {
		f.t.Fatalf("err = %v (%+v), want ErrIncomplete naming %v", err, inc, want)
	}

	got, _ := f.svc.Get(context.Background(), f.user)
	if len(Missing(got.Profile)) != 0 || f.historyCount() != 1 {
		f.t.Errorf("a refused write changed the stored profile: %+v (history %d)", got.Profile, f.historyCount())
	}
}

// (1) set_preferences' path (PutPreferences) emptying the work modes of a complete profile.
func TestCompleteStoredProfile_PreferencesCannotEmptyAWorkMode(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))

	_, err := f.svc.PutPreferences(context.Background(), f.user, json.RawMessage(`{"work_modes":[]}`))
	f.wantRefusedAndUnchanged(err, "/work_modes")
}

// (2) A form save that sends a location without a country overwrites the stored one (the preferences route
// cannot clear a country at all: a null or missing country leaves it).
func TestCompleteStoredProfile_FormSaveCannotDropTheCountry(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))

	body := strings.Replace(
		string(completeBody("Go")),
		`"location":{"country":"CL"}`,
		`"location":{"city":"Santiago"}`,
		1,
	)

	_, err := f.svc.PutCV(context.Background(), f.user, json.RawMessage(body), SourceForm)
	f.wantRefusedAndUnchanged(err, "/location/country")
}

// (3) A form save is not checked for completeness, but it may not empty a complete profile either.
func TestCompleteStoredProfile_FormSaveCannotEmptyTheSkills(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))

	f.now = t0.Add(31 * day) // the cooldown is not what refuses it

	_, err := f.svc.PutCV(
		context.Background(),
		f.user,
		json.RawMessage(
			`{"schema":"profile.v1","target_titles":["Dev"],"skills":[],"languages":[{"code":"en","level":"B2"}]}`,
		),
		SourceForm,
	)
	f.wantRefusedAndUnchanged(err, "/skills")
}

// (4) An incomplete stored profile (onboarding: CV saved, no preferences) keeps saving its halves.
func TestIncompleteStoredProfile_PreferencesHalfStillSaves(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(cvBody("Go"))

	res, err := f.svc.PutPreferences(context.Background(), f.user, json.RawMessage(`{"country":"CL"}`))
	if err != nil {
		t.Fatalf("PutPreferences on an incomplete profile = %v, want accepted", err)
	}

	if len(Missing(res.Profile)) == 0 {
		t.Errorf("the profile was complete after a country alone: %+v", res.Profile)
	}
}

// A caller whose limits carry no CV cooldown (an admin, through limits.Policy) changes the CV part at will, even over
// stored future dates; one whose limits carry a cooldown is still blocked by it (FR-008).
func TestWithLimits_CVCooldown(t *testing.T) {
	ordinary := limits.NewPolicy(1, 1).WithCVCooldown(cooldown, window)

	t.Run("exempt caller ignores stored future dates", func(t *testing.T) {
		f := newFixture(t)
		f.mustPutCV(completeBody("Go"))
		f.now = t0.Add(2 * day) // the window is over and the cooldown runs

		ctx := WithLimits(context.Background(), ordinary.For(true))
		res, err := f.svc.PutCV(ctx, f.user, completeBody("Go", "Rust"), SourceForm)
		if err != nil {
			t.Fatalf("PutCV for an exempt caller = %v, want it accepted", err)
		}

		if res.Dates.NextAllowed == nil || res.Dates.NextAllowed.After(f.now) {
			t.Errorf("exempt dates = %+v, want no future next-allowed date", res.Dates)
		}
	})

	t.Run("ordinary caller is still blocked", func(t *testing.T) {
		f := newFixture(t)
		f.mustPutCV(completeBody("Go"))
		f.now = t0.Add(2 * day)

		ctx := WithLimits(context.Background(), ordinary.For(false))
		_, err := f.svc.PutCV(ctx, f.user, completeBody("Go", "Rust"), SourceForm)

		var blocked *ErrBlocked
		if !errors.As(err, &blocked) {
			t.Fatalf("PutCV for an ordinary caller = %v, want ErrBlocked", err)
		}
	})

	t.Run("limits durations replace the service's own", func(t *testing.T) {
		f := newFixture(t)
		ctx := WithLimits(context.Background(), limits.NewPolicy(1, 1).WithCVCooldown(2*cooldown, window).For(false))

		res, err := f.svc.PutCV(ctx, f.user, completeBody("Go"), SourceForm)
		if err != nil || res.Dates.NextAllowed == nil || !res.Dates.NextAllowed.Equal(t0.Add(2*cooldown)) {
			t.Fatalf("dates = %+v, %v; want next allowed from the limits' cooldown", res.Dates, err)
		}
	})
}

// A zero Limits{} in the context (no cooldown, CVExempt false) is not an exemption: stored future dates still block
// (FR-020).
func TestWithLimits_ZeroLimitsDoNotExempt(t *testing.T) {
	f := newFixture(t)
	f.mustPutCV(completeBody("Go"))
	f.now = t0.Add(2 * day)

	ctx := WithLimits(context.Background(), limits.Limits{})
	if _, err := f.svc.PutCV(ctx, f.user, completeBody("Go", "Rust"), SourceForm); err == nil {
		t.Fatal("PutCV with a zero Limits{} was accepted over stored future dates, want it blocked")
	}
}
