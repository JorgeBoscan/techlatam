package profile

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

var seniorityCases = []struct{ in, want string }{
	{
		"Senior",
		"senior",
	},
	{" SENIOR ", "senior"},
	{"senior", "senior"},
	{"Lead / Staff", "staff"},
	{"lead/staff", "staff"},
	{"Staff  /  Lead", "staff"},
	{"STAFF/LEAD", "staff"},
	{"Principal", "principal"},
	{"Intern", "intern"},
	{"Lead", "lead"},
	{"Mid  Level", "mid level"},
	{"unknown Thing", "unknown thing"},
	{"", ""},
	{"  ", ""},
}

// periodCases: case and spacing, then the synonyms of salary_periods.json in English, Spanish and Portuguese.
var periodCases = []struct{ in, want string }{
	{"month", "month"},
	{"Month", "month"},
	{" YEAR ", "year"},
	{"Hour", "hour"},
	{"Monthly", "month"},
	{"monthly", "month"},
	{"mensual", "month"},
	{"mensal", "month"},
	{"Per  Month", "month"},
	{"por mes", "month"},
	{"por mês", "month"},
	{"al mes", "month"},
	{"ao mês", "month"},
	{
		"yearly",
		"year",
	},
	{"annual", "year"},
	{"annually", "year"},
	{"per year", "year"},
	{"anual", "year"}, //nolint:misspell // Spanish and Portuguese

	{"por año", "year"},
	{"al año", "year"},
	{"por ano", "year"},
	{"ao ano", "year"},
	{"hourly", "hour"},
	{"per hour", "hour"},
	{"por hora", "hour"},
	{"Por  Hora", "hour"},
	{"weekly", "weekly"},
	{"Bi Weekly", "bi weekly"},
	{"", ""},
}

func TestCanonicalSeniority(t *testing.T) {
	for _, c := range seniorityCases {
		if got := CanonicalSeniority(c.in); got != c.want {
			t.Errorf("CanonicalSeniority(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCanonicalPeriod(t *testing.T) {
	for _, c := range periodCases {
		if got := CanonicalPeriod(c.in); got != c.want {
			t.Errorf("CanonicalPeriod(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The data file only maps to the three periods the form offers, and every synonym is already in canonical spacing.
func TestSalaryPeriodSynonymsAreWellFormed(t *testing.T) {
	if len(periodSynonyms) < 20 {
		t.Fatalf("only %d period synonyms loaded", len(periodSynonyms))
	}

	for syn, canon := range periodSynonyms {
		if canon != "month" && canon != "year" && canon != "hour" {
			t.Errorf("%q maps to %q", syn, canon)
		}

		if syn != canonSpace(syn) {
			t.Errorf("synonym %q is not lowercase with single spaces", syn)
		}
	}
}

// FR-007/FR-008: every service path that writes stores the canonical seniority and period.
func TestSeniorityAndPeriod_EveryWritePathStoresTheCanonicalForm(t *testing.T) {
	ctx := context.Background()
	extra := func(sen, per string) map[string]any {
		return map[string]any{
			"seniority":  sen,
			"min_salary": map[string]any{"amount": 5000, "currency": "USD", "period": per},
		}
	}
	paths := map[string]func(f *fixture, x map[string]any) error{
		"set_profile": func(f *fixture, x map[string]any) error {
			_, err := f.svc.SetProfile(ctx, f.user, withExtra(t, completeBody("Go"), x))
			return err
		},
		"put profile form": func(f *fixture, x map[string]any) error {
			_, err := f.svc.PutCV(ctx, f.user, withExtra(t, completeBody("Go"), x), SourceForm)
			return err
		},
		"put profile paste": func(f *fixture, x map[string]any) error {
			_, err := f.svc.PutCV(ctx, f.user, withExtra(t, completeBody("Go"), x), SourcePaste)
			return err
		},
		// set_preferences has no period field: it keeps the stored one, which an older write left in its raw spelling.
		"put preferences (set_preferences)": func(f *fixture, x map[string]any) error {
			f.mustPutCV(completeBody("Go"))

			sal, _ := json.Marshal(x["min_salary"])
			if _, err := f.pool.Exec(
				ctx,
				"UPDATE profiles SET prefs_json = jsonb_set(prefs_json, '{min_salary}', $2::jsonb) "+
					"WHERE user_id = $1",
				f.user,
				string(sal),
			); err != nil {
				return err
			}

			b, _ := json.Marshal(map[string]any{"seniority": x["seniority"]})
			_, err := f.svc.PutPreferences(ctx, f.user, b)

			return err
		},
	}

	for name, run := range paths {
		for i, c := range seniorityCases[:12] {
			per := periodCases[i%len(periodCases)]
			t.Run(name+"/"+c.in+"/"+per.in, func(t *testing.T) {
				f := newFixture(t)
				if err := run(f, extra(c.in, per.in)); err != nil {
					t.Fatalf("save: %v", err)
				}

				got, _ := f.svc.Get(ctx, f.user)
				if got.Profile.Seniority != c.want {
					t.Errorf("stored seniority = %q for %q, want %q", got.Profile.Seniority, c.in, c.want)
				}

				if p := got.Profile.MinSalary; p == nil || p.Period != per.want {
					t.Errorf("stored period = %+v for %q, want %q", p, per.in, per.want)
				}
			})
		}
	}
}

func withExtra(t *testing.T, body json.RawMessage, extra map[string]any) json.RawMessage {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}

	for k, v := range extra {
		m[k] = v
	}

	out, _ := json.Marshal(m)

	return out
}

func migration00023(t *testing.T) (up, down string) {
	t.Helper()

	raw, err := os.ReadFile("../store/migrations/00023_seniority_period_canonical.sql")
	if err != nil {
		t.Fatal(err)
	}

	up, down, _ = strings.Cut(string(raw), "-- +goose Down")

	return strings.SplitN(up, "-- +goose Up", 2)[1], down
}

// The migration rewrites what was stored before: seniority and period variants, in both stored parts, and leaves
// everything else alone.
func TestMigration00023_RewritesStoredVariants(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	up, _ := migration00023(t)

	f.mustPutCV(completeBody("Go"))

	set := func(cv, prefs string) {
		if _, err := f.pool.Exec(ctx,
			"UPDATE profiles SET cv_json = cv_json || $2::jsonb, prefs_json = $3::jsonb WHERE user_id = $1",
			f.user, cv, prefs); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (sen, per, country string) {
		if err := f.pool.QueryRow(ctx, `SELECT COALESCE(cv_json->>'seniority',''),
			COALESCE(prefs_json->'min_salary'->>'period',''), COALESCE(prefs_json->'location'->>'country','')
			FROM profiles WHERE user_id = $1`, f.user).Scan(&sen, &per, &country); err != nil {
			t.Fatal(err)
		}

		return sen, per, country
	}

	for _, c := range seniorityCases {
		set(`{"seniority":`+quote(c.in)+`}`, `{"location":{"country":"CL"}}`)
		runUp(t, f, up)

		if sen, _, country := read(); sen != c.want || country != "CL" {
			t.Errorf("seniority %q -> %q (want %q), country %q", c.in, sen, c.want, country)
		}
	}

	for _, c := range periodCases {
		set(`{}`, `{"location":{"country":"CL"},"min_salary":{"amount":5,"currency":"USD","period":`+quote(c.in)+`}}`)
		runUp(t, f, up)

		if _, per, country := read(); per != c.want || country != "CL" {
			t.Errorf("period %q -> %q (want %q), country %q", c.in, per, c.want, country)
		}
	}

	// Rows without the fields, with a null salary or a non-string period are untouched; a second run changes nothing.
	for _, prefs := range []string{
		`{"location": {"country": "CL"}}`, `{"min_salary": null}`, `{"min_salary": {"period": 5}}`,
	} {
		set(`{}`, prefs)
		runUp(t, f, up)
		runUp(t, f, up)

		var got string
		if err := f.pool.QueryRow(ctx, "SELECT prefs_json::text FROM profiles WHERE user_id = $1", f.user).
			Scan(&got); err != nil {
			t.Fatal(err)
		}

		if got != prefs {
			t.Errorf("the migration changed %s into %s", prefs, got)
		}
	}
}

// Every synonym of the data file is rewritten by the migration's SQL: the two cannot drift apart.
func TestMigration00023_CoversEverySalaryPeriodSynonym(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	up, _ := migration00023(t)

	f.mustPutCV(completeBody("Go"))

	for syn, canon := range periodSynonyms {
		prefs := `{"min_salary":{"amount":5,"currency":"USD","period":` + quote(syn) + `}}`
		if _, err := f.pool.Exec(
			ctx,
			"UPDATE profiles SET prefs_json = $2::jsonb WHERE user_id = $1",
			f.user,
			prefs,
		); err != nil {
			t.Fatal(err)
		}

		runUp(t, f, up)

		var got string
		const q = "SELECT prefs_json->'min_salary'->>'period' FROM profiles WHERE user_id = $1"
		if err := f.pool.QueryRow(ctx, q, f.user).Scan(&got); err != nil {
			t.Fatal(err)
		}

		if got != canon {
			t.Errorf("the migration maps period %q to %q, the data file says %q", syn, got, canon)
		}
	}
}

// The other direction: every synonym the SQL maps (the literals of its IN lists) is in the data file, so a word added
// to the SQL alone fails here.
func TestMigration00023_EverySQLPeriodSynonymIsInTheDataFile(t *testing.T) {
	up, _ := migration00023(t)
	lists := regexp.MustCompile(`canon IN \(([^)]*)\)`).FindAllStringSubmatch(up, -1)

	var found int

	for _, l := range lists {
		for _, lit := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(l[1], -1) {
			if lit[1] == "lead/staff" || lit[1] == "staff/lead" {
				continue // the seniority rule, not a period synonym
			}

			found++

			if _, ok := periodSynonyms[lit[1]]; !ok {
				t.Errorf("the migration maps period %q, which is not in salary_periods.json", lit[1])
			}
		}
	}

	if found == 0 {
		t.Fatal("found no synonym literals in the migration; the test's pattern is stale")
	}
}

func TestMigration00023_DownIsANoOp(t *testing.T) {
	_, down := migration00023(t)
	if !regexp.MustCompile(`(?m)^SELECT 1;`).MatchString(down) {
		t.Errorf("Down is not a no-op: %q", down)
	}
}

func runUp(t *testing.T, f *fixture, up string) {
	t.Helper()

	if _, err := f.pool.Exec(context.Background(), up); err != nil {
		t.Fatalf("up: %v", err)
	}
}

func quote(s string) string {
	b, _ := json.Marshal(s)

	return string(b)
}
