package httpapi

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// v1-76: GET /v1/me reads three flags and the source from a slim query. For every stored profile they must equal what
// the whole document gave before (GetProfile, then filled and profile.Complete), including a profile that is missing
// one required field at a time.
func TestProfileFlags_SlimQueryEqualsTheWholeDocument(t *testing.T) {
	pool := testPool(t)
	owner := seededUser(t, pool)
	q := store.New(pool)

	const cvBody = `"role_families":["engineering"],"target_titles":["Backend"],"seniority":"senior",` +
		`"skills":[{"name":"Go"}],"languages":[{"code":"en","level":"B2"}],"years_experience":5`
	const prefsBody = `"location":{"country":"CL"},"work_modes":["remote"]`

	docs := map[string][2]string{
		"complete":      {`{` + cvBody + `}`, `{` + prefsBody + `}`},
		"empty objects": {`{}`, `{}`},
		"json nulls":    {`null`, `null`},
		"cv only":       {`{` + cvBody + `}`, `{}`},
		"prefs only":    {`{}`, `{` + prefsBody + `}`},
		"empty lists": {
			`{"target_titles":[],"skills":[],"languages":[]}`,
			`{"location":{"country":""},"work_modes":[]}`,
		},
		"wrong type required": {
			`{"target_titles":"x","skills":[{"name":"Go"}],"languages":[{"code":"en"}]}`,
			`{` + prefsBody + `}`,
		},
	}

	// One document per required pointer with that pointer left out.
	for _, p := range profile.RequiredPointers {
		cv, prefs := `{`+cvBody+`}`, `{`+prefsBody+`}`
		switch p {
		case "/location/country":
			prefs = `{"location":{},"work_modes":["remote"]}`
		case "/work_modes":
			prefs = `{"location":{"country":"CL"}}`
		case "/target_titles":
			cv = `{"skills":[{"name":"Go"}],"languages":[{"code":"en"}]}`
		case "/skills":
			cv = `{"target_titles":["Backend"],"languages":[{"code":"en"}]}`
		case "/languages":
			cv = `{"target_titles":["Backend"],"skills":[{"name":"Go"}]}`
		default:
			t.Fatalf("a new required pointer %s: add its case here", p)
		}

		docs["without "+p] = [2]string{cv, prefs}
	}

	for name, d := range docs {
		t.Run(name, func(t *testing.T) {
			if _, err := pool.Exec(context.Background(), "DELETE FROM profiles"); err != nil {
				t.Fatal(err)
			}

			if _, err := pool.Exec(context.Background(),
				"INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1, $2, $3, 'profile.v1')",
				owner, d[0], d[1]); err != nil {
				t.Fatal(err)
			}

			id := pgtype.UUID{Bytes: owner, Valid: true}

			full, err := q.GetProfile(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}

			flags, err := q.GetProfileFlags(
				context.Background(),
				store.GetProfileFlagsParams{UserID: id, Keys: requiredKeys},
			)
			if err != nil {
				t.Fatal(err)
			}

			filled := func(b []byte) bool { s := string(b); return s != "" && s != "null" && s != "{}" }
			got := fmt.Sprint(
				flags.HasCv,
				flags.HasPrefs,
				profile.Complete(flags.CvRequired, flags.PrefsRequired),
				flags.Source,
			)
			want := fmt.Sprint(
				filled(full.CvJson),
				filled(full.PrefsJson),
				profile.Complete(full.CvJson, full.PrefsJson),
				full.Source,
			)

			if got != want {
				t.Errorf("slim flags %s, whole document %s", got, want)
			}
		})
	}
}
