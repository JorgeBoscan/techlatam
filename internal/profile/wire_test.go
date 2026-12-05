package profile

import (
	"encoding/json"
	"reflect"
	"testing"
)

func ptrTo[T any](v T) *T { return &v }

func TestPreferencesRoundTrip_EveryField(t *testing.T) {
	in := Preferences{
		TargetTitles:       ptrTo([]string{"Backend Engineer", "Platform Engineer"}),
		TargetRoleFamilies: ptrTo([]string{"software_engineering"}),
		Seniority:          ptrTo("senior"),
		Skills:             ptrTo([]string{"Go", "Postgres"}),
		Country:            ptrTo("CL"),
		WorkModes:          ptrTo([]string{"remote", "hybrid"}),
		MinSalary:          json.RawMessage(`{"amount":5000.5,"currency":"USD"}`),
		Languages:          ptrTo([]string{"en", "es"}),
		Domains:            ptrTo([]string{"fintech"}),
		ExcludedKeywords:   ptrTo([]string{"crypto"}),
	}

	cv, pr, bad := in.apply(CV{Schema: SchemaVersion}, Prefs{})
	if len(bad) > 0 {
		t.Fatalf("apply reported bad fields %v", bad)
	}

	out := Document{CV: cv, Prefs: pr}.Wire()
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip changed the preferences:\n in  %+v\n out %+v", in, out)
	}

	// Each wire field lands in the profile.v1 field the contract names.
	checks := map[string]bool{
		"target_titles":    reflect.DeepEqual(cv.TargetTitles, []string{"Backend Engineer", "Platform Engineer"}),
		"role_families":    reflect.DeepEqual(cv.RoleFamilies, []string{"software_engineering"}),
		"seniority":        cv.Seniority == "senior",
		"skills[].name":    len(cv.Skills) == 2 && cv.Skills[0].Name == "Go",
		"languages[].code": len(cv.Languages) == 2 && cv.Languages[1].Code == "es",
		"domains":          reflect.DeepEqual(cv.Domains, []string{"fintech"}),
		"location.country": pr.Location != nil && pr.Location.Country != nil && *pr.Location.Country == "CL",
		"work_modes":       reflect.DeepEqual(pr.WorkModes, []string{"remote", "hybrid"}),
		"min_salary":       pr.MinSalary != nil && pr.MinSalary.Amount == 5000.5 && pr.MinSalary.Currency == "USD",
		"exclude_keywords": reflect.DeepEqual(pr.ExcludeKeywords, []string{"crypto"}),
	}
	for field, ok := range checks {
		if !ok {
			t.Errorf("wire field did not map to profile.v1 %s", field)
		}
	}
}

func TestApply_MergeRules(t *testing.T) {
	years := 7
	stored := CV{
		Schema:          SchemaVersion,
		Seniority:       "senior",
		YearsExperience: &years,
		Skills:          []Skill{{Name: "Go", Years: &years, Level: "expert"}, {Name: "Rust"}},
		Languages:       []Language{{Code: "en", Level: "C1"}},
		Leadership:      &Leadership{PeopleManaged: &years},
	}
	storedPrefs := Prefs{
		Location:  &Location{Country: ptrTo("CL"), City: "Santiago"},
		MinSalary: &MinSalary{Amount: 100, Currency: "USD", Period: "month", Basis: "gross"},
		WorkModes: []string{"remote"},
	}

	t.Run("absent fields keep the stored values", func(t *testing.T) {
		cv, pr, bad := Preferences{}.apply(stored, storedPrefs)
		if len(bad) > 0 || !reflect.DeepEqual(cv, stored) || !reflect.DeepEqual(pr, storedPrefs) {
			t.Fatalf("an empty request changed the profile: %+v %+v %v", cv, pr, bad)
		}
	})

	t.Run("stored years and level survive for names already present", func(t *testing.T) {
		cv, _, _ := Preferences{Skills: ptrTo([]string{"Rust", "Go", "Zig"})}.apply(stored, storedPrefs)
		want := []Skill{{Name: "Rust"}, {Name: "Go", Years: &years, Level: "expert"}, {Name: "Zig"}}

		if !reflect.DeepEqual(cv.Skills, want) {
			t.Errorf("skills = %+v, want %+v", cv.Skills, want)
		}

		if cv.YearsExperience == nil || cv.Leadership == nil {
			t.Error("fields the wire shape does not carry were dropped")
		}
	})

	t.Run("a new language gets the lowest level, a stored one keeps its own", func(t *testing.T) {
		cv, _, _ := Preferences{Languages: ptrTo([]string{"es", "en"})}.apply(stored, storedPrefs)
		want := []Language{{Code: "es", Level: defaultLanguageLevel}, {Code: "en", Level: "C1"}}

		if !reflect.DeepEqual(cv.Languages, want) {
			t.Errorf("languages = %+v, want %+v", cv.Languages, want)
		}
	})

	t.Run("country keeps the stored city", func(t *testing.T) {
		_, pr, _ := Preferences{Country: ptrTo("AR")}.apply(stored, storedPrefs)
		if *pr.Location.Country != "AR" || pr.Location.City != "Santiago" {
			t.Errorf("location = %+v, want AR with the stored city", pr.Location)
		}
	})

	t.Run("min_salary keeps stored period and basis, null clears it", func(t *testing.T) {
		_, pr, bad := Preferences{
			MinSalary: json.RawMessage(`{"amount":200,"currency":"EUR"}`),
		}.apply(
			stored,
			storedPrefs,
		)
		want := &MinSalary{Amount: 200, Currency: "EUR", Period: "month", Basis: "gross"}

		if len(bad) > 0 || !reflect.DeepEqual(pr.MinSalary, want) {
			t.Errorf("min_salary = %+v (%v), want %+v", pr.MinSalary, bad, want)
		}

		_, pr, _ = Preferences{MinSalary: json.RawMessage(`null`)}.apply(stored, storedPrefs)
		if pr.MinSalary != nil {
			t.Errorf("null did not clear min_salary: %+v", pr.MinSalary)
		}

		_, pr, _ = Preferences{MinSalary: json.RawMessage(`{"amount":200,"currency":"EUR"}`)}.apply(stored, Prefs{})
		if pr.MinSalary == nil || pr.MinSalary.Period != "" || pr.MinSalary.Basis != "" {
			t.Errorf("a new minimum should have unknown period and basis, got %+v", pr.MinSalary)
		}
	})

	t.Run("a malformed min_salary is named, not stored", func(t *testing.T) {
		for _, raw := range []string{`{"amount":1}`, `{"amount":1,"currency":"USD","x":1}`, `"lots"`, `[1]`} {
			_, _, bad := Preferences{MinSalary: json.RawMessage(raw)}.apply(stored, storedPrefs)
			if !reflect.DeepEqual(bad, []string{"/min_salary"}) {
				t.Errorf("min_salary %s: bad = %v, want [/min_salary]", raw, bad)
			}
		}
	})
}

func TestParsePreferences_RefusesWhatTheContractDoesNot(t *testing.T) {
	for _, body := range []string{`{"nope":1}`, `{"skills":"Go"}`, `[]`, `{"skills":["Go"]} {"x":1}`, `not json`} {
		_, err := ParsePreferences([]byte(body))

		var invalidErr *ErrInvalid
		if !asInvalid(err, &invalidErr) {
			t.Errorf("ParsePreferences(%q) = %v, want ErrInvalid", body, err)
		}
	}

	_, err := ParsePreferences([]byte(`{"zeta":1,"skills":["Go"],"alpha":"x"}`))

	var unknown *ErrInvalid
	if !asInvalid(err, &unknown) || !reflect.DeepEqual(unknown.Fields, []string{"/alpha", "/zeta"}) {
		t.Errorf("unknown fields = %v, want [/alpha /zeta]", err)
	}

	if _, err := ParsePreferences([]byte(`{"skills":["Go"],"min_salary":null}`)); err != nil {
		t.Errorf("a valid body was refused: %v", err)
	}
}

func TestWirePointer(t *testing.T) {
	for in, want := range map[string]string{
		"/role_families":      "/target_role_families",
		"/role_families/2":    "/target_role_families/2",
		"/exclude_keywords/0": "/excluded_keywords/0",
		"/location/country":   "/country",
		"/skills/3/name":      "/skills/3",
		"/languages/1/code":   "/languages/1",
		"/min_salary/amount":  "/min_salary/amount",
		"/target_titles/4":    "/target_titles/4",
		"/":                   "/",
		"/work_modes/0":       "/work_modes/0",
		"/languages/1/level":  "/languages/1",
		"/skills":             "/skills",
		"/location/city":      "/location/city",
	} {
		if got := wirePointer(in); got != want {
			t.Errorf("wirePointer(%q) = %q, want %q", in, got, want)
		}
	}
}
