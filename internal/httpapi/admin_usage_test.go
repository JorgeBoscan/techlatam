package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

const usageTester = "qa-tester@example.test"

var usageTabs = []string{"operations", "traffic", "product"}

// usageRig is the real handler chain (real auth middleware, AdminGuard) over the lane database with the real usage
// service, whose excluded list is the dev admin plus a test account.
type usageRig struct {
	pool    *pgxpool.Pool
	session http.Handler
	token   http.Handler
}

func newUsageRig(t *testing.T) usageRig { return newUsageRigK(t, 1) }

// newUsageRigK is newUsageRig with the small-group threshold k.
func newUsageRigK(t *testing.T, k int) usageRig {
	t.Helper()

	pool := testPool(t)
	if _, err := pool.Exec(context.Background(),
		"TRUNCATE jobs, source_runs, unknown_terms, metrics_daily, deleted_subjects CASCADE"); err != nil {
		t.Fatal(err)
	}

	q := queries(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	guard, err := aibudget.New(q.AiSpendThisMonth, 3)
	if err != nil {
		t.Fatal(err)
	}

	overview, err := metrics.New(metrics.Config{Store: q, AIBudget: guard, CeilingUSD: 10, AlertUSD: 5, Log: log})
	if err != nil {
		t.Fatal(err)
	}

	svc, err := usage.New(usage.Config{
		Store: q, Overview: overview,
		Excluded: func(context.Context) ([]string, error) { return []string{auth.DevAdminEmail, usageTester}, nil },
		MinGroup: func(context.Context) int { return k },
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := func() *Server { return NewServer(q, WithAdminUsage(svc)) }
	session, _ := NewHandler(srv(), MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)
	token, _ := NewHandler(srv(), MiddlewaresWithPause(identityAuth(tokenIdentity), nil, verifiedStates{})...)

	return usageRig{pool: pool, session: session, token: token}
}

func (u usageRig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := u.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (u usageRig) auditRows(t *testing.T) int {
	t.Helper()

	var n int
	if err := u.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE action = 'usage.view'").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// Admin tier (FULL): each tab is reachable by an admin session only, and a refused caller leaves no audit row.
func TestAdminUsage_RefusesEveryoneButAnAdminSession(t *testing.T) {
	u := newUsageRig(t)

	for _, tab := range usageTabs {
		path := "/v1/admin/usage/" + tab + "?days=7"

		for _, tc := range []struct {
			name   string
			h      http.Handler
			bearer string
			want   int
		}{
			{"no header", u.session, "", http.StatusUnauthorized},
			{"invalid token", u.session, "nonsense", http.StatusUnauthorized},
			{"user session", u.session, "dev-user", http.StatusForbidden},
			{"personal token", u.token, "", http.StatusForbidden},
		} {
			if rec := call(tc.h, http.MethodGet, path, tc.bearer); rec.Code != tc.want {
				t.Errorf("%s as %s: status %d, want %d", tab, tc.name, rec.Code, tc.want)
			}
		}
	}

	if n := u.auditRows(t); n != 0 {
		t.Errorf("refused calls wrote %d audit rows, want 0", n)
	}

	// Positive control: the same routes answer an admin session, or the refusals above prove nothing.
	for _, tab := range usageTabs {
		if rec := call(
			u.session,
			http.MethodGet,
			"/v1/admin/usage/"+tab+"?days=7",
			"dev-admin",
		); rec.Code != http.StatusOK {
			t.Fatalf("%s as admin = %d: %s", tab, rec.Code, rec.Body)
		}
	}
}

// Every view writes one audit row with the tab and the range, and a range outside 7, 30 and 90 is a 400 with its own
// code and no audit row.
func TestAdminUsage_AuditsEachViewAndRefusesOtherRanges(t *testing.T) {
	u := newUsageRig(t)

	for i, tab := range usageTabs {
		if rec := call(u.session, http.MethodGet, "/v1/admin/usage/"+tab+"?days=30", "dev-admin"); rec.Code != 200 {
			t.Fatalf("%s: %d", tab, rec.Code)
		}

		var n int
		if err := u.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM admin_audit WHERE action = 'usage.view' AND details_json->>'tab' = $1
			   AND (details_json->>'days')::int = 30`, tab).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: %d audit rows with {tab, days=30} (%v), want 1", tab, n, err)
		}

		if got := u.auditRows(t); got != i+1 {
			t.Errorf("after %d views there are %d audit rows", i+1, got)
		}
	}

	before := u.auditRows(t)

	for _, q := range []string{"?days=14", "?days=0", "?days=91", "", "?days=-7"} {
		rec := call(u.session, http.MethodGet, "/v1/admin/usage/operations"+q, "dev-admin")
		if rec.Code != http.StatusBadRequest || decodeError(t, rec.Body.Bytes()).Error.Code != "invalid_range" {
			t.Errorf("operations%s = %d %s, want 400 invalid_range", q, rec.Code, rec.Body)
		}
	}

	if got := u.auditRows(t); got != before {
		t.Errorf("refused ranges wrote %d audit rows", got-before)
	}
}

// The bodies match the generated contract types exactly (no field the contract does not name, none missing), hold no
// account, and an admin's and the test account's activity changes nothing in them.
func TestAdminUsage_BodiesMatchTheContractAndHoldNoAccount(t *testing.T) {
	u := newUsageRig(t)
	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	normal, tester := uuid.New(), uuid.New()

	call(u.session, http.MethodGet, "/v1/admin/usage/operations?days=7", "dev-admin") // signs the dev admin in

	for id, email := range map[uuid.UUID]string{normal: "normal-person@example.test", tester: usageTester} {
		u.exec(t, "INSERT INTO users (id, email, created_at) VALUES ($1, $2, $3::timestamptz)", id, email, now)
	}

	u.exec(t, "INSERT INTO user_active_days (user_id, day) SELECT id, (now() AT TIME ZONE 'UTC')::date FROM users")

	var admin uuid.UUID
	if err := u.pool.QueryRow(context.Background(), "SELECT id FROM users WHERE email = $1", auth.DevAdminEmail).
		Scan(&admin); err != nil {
		t.Fatal(err)
	}

	out := map[string]any{"operations": &UsageOperations{}, "traffic": &UsageTraffic{}, "product": &UsageProduct{}}

	for tab, typed := range out {
		rec := call(u.session, http.MethodGet, "/v1/admin/usage/"+tab+"?days=7", "dev-admin")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d: %s", tab, rec.Code, rec.Body)
		}

		dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
		dec.DisallowUnknownFields()

		if err := dec.Decode(typed); err != nil {
			t.Errorf("%s: the body does not fit the contract type: %v", tab, err)
		}

		// The other direction: every field the contract requires is in the body (decoding alone accepts a body with
		// fields missing).
		var body any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}

		component := map[string]string{
			"operations": "UsageOperations", "traffic": "UsageTraffic", "product": "UsageProduct",
		}[tab]
		root := map[string]any{"$ref": "#/components/schemas/" + component}

		if missing := missingFields(loadOpenAPIDoc(t), root, body, tab); len(missing) > 0 {
			t.Errorf("%s: the body lacks fields the contract requires: %v", tab, missing)
		}

		raw := strings.ToLower(rec.Body.String())
		for _, needle := range []string{
			normal.String(), admin.String(), tester.String(), "example.test", "normal-person",
		} {
			if strings.Contains(raw, needle) {
				t.Errorf("%s: the body contains %q", tab, needle)
			}
		}

		for _, key := range []string{`"user"`, `"email"`, `"id"`, `"user_id"`} {
			if strings.Contains(raw, key+":") {
				t.Errorf("%s: the body has a %s key", tab, key)
			}
		}
	}

	// Of the three accounts active today only the normal one counts: the dev admin and the test account are left out.
	rec := call(u.session, http.MethodGet, "/v1/admin/usage/operations?days=7", "dev-admin")

	var ops UsageOperations
	if err := json.Unmarshal(rec.Body.Bytes(), &ops); err != nil {
		t.Fatal(err)
	}

	// current_date is UTC in the test database
	if cellText(t, ops.Today.ActiveUsers) != "1" || cellText(t, ops.Today.Signups) != "1" {
		t.Errorf("today = %+v, want 1 active and 1 sign-up (the normal account alone)", ops.Today)
	}
}

// missingFields lists the fields api/openapi.yaml requires (following $ref, allOf, properties and array items) that the
// JSON value v does not carry, as dotted paths. A null where the schema is nullable is present; a cell (oneOf) is not
// walked.
func missingFields(doc map[string]any, schema map[string]any, v any, path string) []string {
	if ref, ok := schema["$ref"].(string); ok {
		name := ref[strings.LastIndex(ref, "/")+1:]
		resolved, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)[name].(map[string]any)

		return missingFields(doc, resolved, v, path)
	}

	var out []string

	if all, ok := schema["allOf"].([]any); ok {
		for _, part := range all {
			sub, _ := part.(map[string]any)
			out = append(out, missingFields(doc, sub, v, path)...)
		}
	}

	switch val := v.(type) {
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)

		for _, raw := range required {
			name, _ := raw.(string)
			if _, present := val[name]; !present {
				out = append(out, path+"."+name)
			}
		}

		for name, raw := range props {
			if child, ok := val[name]; ok {
				sub, _ := raw.(map[string]any)
				out = append(out, missingFields(doc, sub, child, path+"."+name)...)
			}
		}
	case []any:
		if items, ok := schema["items"].(map[string]any); ok {
			for i, el := range val {
				out = append(out, missingFields(doc, items, el, fmt.Sprintf("%s[%d]", path, i))...)
			}
		}
	}

	return out
}

// The usage tabs are on the pause allowlist, like the overview.
func TestAdminUsage_StaysOpenWhilePaused(t *testing.T) {
	for _, tab := range usageTabs {
		if !pauseAllowlist["GET /v1/admin/usage/"+tab] {
			t.Errorf("GET /v1/admin/usage/%s is not on the pause allowlist", tab)
		}
	}

	if pauseAllowlist["POST /v1/usage/screen"] {
		t.Error("the screen beacon must not be on the pause allowlist")
	}
}
