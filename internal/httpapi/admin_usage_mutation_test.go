package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// jsonAt is the raw JSON at the given keys of a response body.
func jsonAt(t *testing.T, body []byte, keys ...string) string {
	t.Helper()

	raw := json.RawMessage(body)

	for _, k := range keys {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("%s: %v", k, err)
		}

		next, ok := obj[k]
		if !ok {
			t.Fatalf("no %q in %s", k, raw)
		}

		raw = next
	}

	return string(raw)
}

// productBody is the Product tab for 7 days, as an admin session asks for it.
func (u usageRig) productBody(t *testing.T) []byte {
	t.Helper()

	rec := call(u.session, http.MethodGet, "/v1/admin/usage/product?days=7", "dev-admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("product = %d: %s", rec.Code, rec.Body)
	}

	return rec.Body.Bytes()
}

// seedNewPeople signs up three normal people today (each onboarded, active on both channels) and gives the admin and
// the test account the same, which must change no figure.
func (u usageRig) seedNewPeople(t *testing.T) {
	t.Helper()

	call(u.session, http.MethodGet, "/v1/admin/usage/operations?days=7", "dev-admin") // signs the dev admin in

	emails := []string{"one@example.test", "two@example.test", "three@example.test", usageTester}
	for _, email := range emails {
		u.exec(
			t,
			"INSERT INTO users (id, email, created_at, onboarded_at) VALUES ($1, $2, now(), now())",
			uuid.New(),
			email,
		)
	}

	u.exec(t, `INSERT INTO user_channel_days (user_id, day, channel)
		SELECT id, (now() AT TIME ZONE 'UTC')::date, c FROM users, unnest(ARRAY['web', 'mcp']) AS c`)
}

// Privacy tier (FULL): through the real handler chain, every new count of people on the Product tab is a cohort cell,
// so a group under k is {"lt": k} and the body carries no number for it, while the same groups show their count once
// they reach k. The admin and the test account are in none of them.
func TestAdminUsage_NewPeopleCountsAreCohortCells(t *testing.T) {
	small := newUsageRigK(t, 5)
	small.seedNewPeople(t)

	body := small.productBody(t)

	for _, tc := range []struct {
		name string
		keys []string
		want string
	}{
		{"funnel_totals.signed_up", []string{"funnel_totals", "signed_up"}, `{"lt":5}`},
		{"funnel_totals.onboarded", []string{"funnel_totals", "onboarded"}, `{"lt":5}`},
		{"funnel_totals.first_mcp", []string{"funnel_totals", "first_mcp"}, `{"lt":5}`},
		{"channels.web.active_users", []string{"channels", "web", "active_users"}, `{"lt":5}`},
		{"channels.mcp.active_users", []string{"channels", "mcp", "active_users"}, `{"lt":5}`},
		{"channels.web.retention_w4", []string{"channels", "web", "retention_w4"}, `null`}, // no week has finished
	} {
		if got := jsonAt(t, body, tc.keys...); got != tc.want {
			t.Errorf("k=5 %s = %s, want %s", tc.name, got, tc.want)
		}
	}

	// Positive control: with k = 1 the same groups show their counts, three people (not five: the admin and the test
	// account are left out), so the cells above were hidden by the cut and not empty.
	open := newUsageRigK(t, 1)
	open.seedNewPeople(t)

	body = open.productBody(t)

	for name, keys := range map[string][]string{
		"funnel_totals.signed_up":   {"funnel_totals", "signed_up"},
		"funnel_totals.onboarded":   {"funnel_totals", "onboarded"},
		"channels.web.active_users": {"channels", "web", "active_users"},
		"channels.mcp.active_users": {"channels", "mcp", "active_users"},
	} {
		if got := jsonAt(t, body, keys...); got != "3" {
			t.Errorf("k=1 %s = %s, want 3", name, got)
		}
	}
}

// Privacy tier (FULL): through the real handler chain, today's people figures and the daily active people are small
// groups cut like every other count of people: {"lt": k} and a null value under k, and the number once they reach k.
// The admin and the test account are in none of them.
func TestAdminUsage_SmallDailyPeopleAreHiddenOverTheWire(t *testing.T) {
	for _, tc := range []struct {
		k       int
		cell    string // today's active users: three people
		value   string // today's point of the daily active people
		pointLt int
	}{
		{5, `{"lt":5}`, "null", 5},
		{1, `3`, "3", 0},
	} {
		u := newUsageRigK(t, tc.k)
		u.seedNewPeople(t)
		u.exec(t, `INSERT INTO user_active_days (user_id, day)
			SELECT id, (now() AT TIME ZONE 'UTC')::date FROM users`)

		rec := call(u.session, http.MethodGet, "/v1/admin/usage/operations?days=7", "dev-admin")
		if rec.Code != http.StatusOK {
			t.Fatalf("operations = %d: %s", rec.Code, rec.Body)
		}

		today := []byte(jsonAt(t, rec.Body.Bytes(), "today"))
		for key, want := range map[string]string{
			"active_users": tc.cell, "signups": "3", "signup_burst": "false", // sign-ups are exact; no threshold is set
		} {
			if got := jsonAt(t, today, key); got != want {
				t.Errorf("k=%d today.%s = %s, want %s", tc.k, key, got, want)
			}
		}

		var dau struct {
			Points []struct {
				Value json.RawMessage `json:"value"`
				Lt    int             `json:"lt"`
			} `json:"points"`
		}
		if err := json.Unmarshal([]byte(jsonAt(t, u.productBody(t), "dau", "total")), &dau); err != nil {
			t.Fatal(err)
		}

		if last := dau.Points[len(dau.Points)-1]; string(last.Value) != tc.value || last.Lt != tc.pointLt {
			t.Errorf("k=%d today's dau point = value %s lt %d, want value %s lt %d", tc.k, last.Value, last.Lt,
				tc.value, tc.pointLt)
		}
	}
}

// The new fields of the other two tabs reach an admin session and nobody else: a user session and a personal token are
// refused on every tab, as the sweep above checks for the three routes; here the same route list is read from the
// contract so a fourth usage route cannot be added without the guard.
func TestAdminUsage_EveryUsageRouteIsAdminOnly(t *testing.T) {
	u := newUsageRig(t)

	doc := loadOpenAPIDoc(t)
	paths, _ := doc["paths"].(map[string]any)
	count := 0

	for path := range paths {
		if !strings.HasPrefix(path, "/v1/admin/usage/") {
			continue
		}

		count++

		if rec := call(u.session, http.MethodGet, path+"?days=7", "dev-user"); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a user session = %d, want 403", path, rec.Code)
		}

		if rec := call(u.token, http.MethodGet, path+"?days=7", ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s with a personal token = %d, want 403", path, rec.Code)
		}
	}

	if count < len(usageTabs) {
		t.Fatalf("found %d usage routes in the contract, want at least %d", count, len(usageTabs))
	}

	if n := u.auditRows(t); n != 0 {
		t.Errorf("refused calls wrote %d audit rows", n)
	}

}
