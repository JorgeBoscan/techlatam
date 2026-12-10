package profile

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

var workModeCases = []struct{ in, want string }{
	{"onsite", "onsite"}, {"on_site", "onsite"}, {"on-site", "onsite"}, {"On Site", "onsite"}, {"ONSITE", "onsite"},
	{" On_Site ", "onsite"}, {"remote", "remote"}, {"Remote", "remote"}, {"REMOTE", "remote"},
	{"hybrid", "hybrid"}, {"Hy-brid", "hybrid"}, {"HYBRID", "hybrid"},
	{"Part Time", "part time"}, {"  Flex ", "flex"}, {"", ""},
}

func TestCanonicalWorkMode(t *testing.T) {
	for _, c := range workModeCases {
		if got := CanonicalWorkMode(c.in); got != c.want {
			t.Errorf("CanonicalWorkMode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Every variant is stored canonical, through every service path that writes preferences.
func TestWorkModes_EveryWritePathStoresTheCanonicalForm(t *testing.T) {
	ctx := context.Background()
	paths := map[string]func(f *fixture, mode string) error{
		"set_profile": func(f *fixture, mode string) error {
			_, err := f.svc.SetProfile(ctx, f.user, withWorkModes(t, completeBody("Go"), mode, "REMOTE"))
			return err
		},
		"put profile form": func(f *fixture, mode string) error {
			_, err := f.svc.PutCV(ctx, f.user, withWorkModes(t, completeBody("Go"), mode, "REMOTE"), SourceForm)
			return err
		},
		"put profile paste": func(f *fixture, mode string) error {
			_, err := f.svc.PutCV(ctx, f.user, withWorkModes(t, completeBody("Go"), mode, "REMOTE"), SourcePaste)
			return err
		},
		"put preferences (set_preferences)": func(f *fixture, mode string) error {
			f.mustPutCV(completeBody("Go"))
			b, _ := json.Marshal(map[string]any{"work_modes": []string{mode, "REMOTE"}})
			_, err := f.svc.PutPreferences(ctx, f.user, b)

			return err
		},
	}

	for name, run := range paths {
		for _, c := range workModeCases[:12] {
			t.Run(name+"/"+c.in, func(t *testing.T) {
				f := newFixture(t)
				if err := run(f, c.in); err != nil {
					t.Fatalf("save: %v", err)
				}

				got, _ := f.svc.Get(ctx, f.user)
				if want := []string{
					c.want,
					"remote",
				}; c.want == "remote" &&
					!slices.Equal(got.Profile.WorkModes, []string{"remote"}) ||
					c.want != "remote" && !slices.Equal(got.Profile.WorkModes, want) {
					t.Errorf("stored work_modes = %v for %q", got.Profile.WorkModes, c.in)
				}
			})
		}
	}
}

func withWorkModes(t *testing.T, body json.RawMessage, modes ...string) json.RawMessage {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}

	m["work_modes"] = modes

	out, _ := json.Marshal(m)

	return out
}

// The migration rewrites what the website stored before: on_site and its variants, repeats and empties.
func TestMigration00022_RewritesStoredWorkModes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	raw, err := os.ReadFile("../store/migrations/00022_work_modes_canonical.sql")
	if err != nil {
		t.Fatal(err)
	}

	up, down, _ := strings.Cut(string(raw), "-- +goose Down")
	up = strings.SplitN(up, "-- +goose Up", 2)[1]

	f.mustPutCV(completeBody("Go"))
	set := func(prefs string) {
		if _, perr := f.pool.Exec(
			ctx,
			"UPDATE profiles SET prefs_json = $2::jsonb WHERE user_id = $1",
			f.user,
			prefs,
		); perr != nil {
			t.Fatal(perr)
		}
	}
	read := func() string {
		var out string
		if qerr := f.pool.QueryRow(ctx, "SELECT prefs_json->>'work_modes' FROM profiles WHERE user_id = $1", f.user).
			Scan(&out); qerr != nil {
			t.Fatal(qerr)
		}

		return out
	}

	set(`{"work_modes":["on_site","Remote","on-site"," Hybrid ","","Part Time"],"location":{"country":"CL"}}`)

	if _, err = f.pool.Exec(ctx, up); err != nil {
		t.Fatalf("up: %v", err)
	}

	if got, want := read(), `["onsite", "remote", "hybrid", "part time"]`; got != want {
		t.Errorf("after up: work_modes = %s, want %s", got, want)
	}

	var country string
	_ = f.pool.QueryRow(ctx, "SELECT prefs_json->'location'->>'country' FROM profiles WHERE user_id = $1", f.user).
		Scan(&country)

	if country != "CL" {
		t.Errorf("the migration changed another preference: country %q", country)
	}

	set(`{"location":{"country":"CL"}}`) // no work_modes at all: untouched

	if _, err = f.pool.Exec(ctx, up); err != nil {
		t.Fatalf("up on a row without work_modes: %v", err)
	}

	set(`{"work_modes":["onsite","remote"]}`)

	if _, err = f.pool.Exec(ctx, down); err != nil {
		t.Fatalf("down: %v", err)
	}

	if got, want := read(), `["on_site", "remote"]`; got != want {
		t.Errorf("after down: work_modes = %s, want %s", got, want)
	}
}
