package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// identityWords are the words that make a field name identify a person. A review field named with one of them (split
// on "_") would tie a review to who wrote it (F12: reviews stay private).
var identityWords = map[string]bool{
	"id": true, "user": true, "email": true, "author": true, "owner": true, "name": true, "subject": true,
	"reviewer": true, "sub": true, "username": true, "account": true,
}

type fakeAdminReviews struct {
	out AdminReviews
	err error
}

// schemaFieldNames is every property name reachable from a components.schemas entry, following $ref, array items and
// nested objects.
func schemaFieldNames(t *testing.T, doc map[string]any, name string) []string {
	t.Helper()

	var names []string

	var walk func(node map[string]any, depth int)
	walk = func(node map[string]any, depth int) {
		if depth > 12 {
			t.Fatalf("schema %s nests deeper than 12 levels", name)
		}

		if ref, ok := node["$ref"].(string); ok {
			walk(schemaNode(t, doc, strings.TrimPrefix(ref, "#/components/schemas/")), depth+1)

			return
		}

		if props, ok := node["properties"].(map[string]any); ok {
			for field, raw := range props {
				names = append(names, field)

				if child, ok := raw.(map[string]any); ok {
					walk(child, depth+1)
				}
			}
		}

		if items, ok := node["items"].(map[string]any); ok {
			walk(items, depth+1)
		}
	}

	walk(schemaNode(t, doc, name), 0)

	return names
}

func identityFields(names []string) []string {
	var found []string

	for _, n := range names {
		for _, word := range strings.Split(strings.ToLower(n), "_") {
			if identityWords[word] {
				found = append(found, n)
			}
		}
	}

	return found
}

// jsonKeys is every key of a decoded JSON value, at any depth.
func jsonKeys(v any) []string {
	var keys []string

	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			keys = append(keys, k)
			keys = append(keys, jsonKeys(child)...)
		}
	case []any:
		for _, child := range x {
			keys = append(keys, jsonKeys(child)...)
		}
	}

	return keys
}

// goFieldTags is every json tag reachable from a Go type.
func goFieldTags(typ reflect.Type) []string {
	var tags []string

	switch typ.Kind() { //nolint:exhaustive // only the kinds a JSON body is built from matter here
	case reflect.Struct:
		for i := range typ.NumField() {
			f := typ.Field(i)
			if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag != "" && tag != "-" {
				tags = append(tags, tag)
			}

			if f.Type != reflect.TypeOf(time.Time{}) && f.Type != reflect.TypeOf(openapi_types.Date{}) {
				tags = append(tags, goFieldTags(f.Type)...)
			}
		}
	case reflect.Slice, reflect.Pointer:
		tags = goFieldTags(typ.Elem())
	}

	return tags
}

// The reviews contract and its Go type carry no field that could name who wrote a review (C-002). The same check on
// AdminUserRow, which has an id and an email, is the positive control: it proves the check sees such fields.
func TestAdminReviews_SchemaHasNoIdentityField(t *testing.T) {
	doc := loadOpenAPIDoc(t)

	names := schemaFieldNames(t, doc, "AdminReviews")
	if len(names) < 8 {
		t.Fatalf("AdminReviews has %d fields (%v); the walk is not reading the schema", len(names), names)
	}

	if bad := identityFields(names); len(bad) > 0 {
		t.Errorf("AdminReviews schema has identity fields %v", bad)
	}

	if bad := identityFields(goFieldTags(reflect.TypeOf(AdminReviews{}))); len(bad) > 0 {
		t.Errorf("the generated AdminReviews type has identity fields %v", bad)
	}

	if control := identityFields(schemaFieldNames(t, doc, "AdminUserRow")); len(control) < 2 {
		t.Errorf("positive control: the AdminUserRow schema gave %v, want its id and email flagged", control)
	}
}

func (f fakeAdminReviews) AdminReviews(context.Context) (AdminReviews, error) { return f.out, f.err }

func serveAdminReviews(t *testing.T, svc AdminReviewsService, id auth.Identity) (int, []byte) {
	t.Helper()

	var opts []ServerOption
	if svc != nil {
		opts = append(opts, WithAdminReviews(svc))
	}

	h, _ := NewHandler(NewServer(nil, opts...), MiddlewaresWithPause(identityAuth(id), nil, verifiedStates{})...)
	rec := call(h, http.MethodGet, "/v1/admin/reviews", "")

	return rec.Code, rec.Body.Bytes()
}

func TestAdminReviews_NoServiceIs501AndAnErrorIs500(t *testing.T) {
	if code, _ := serveAdminReviews(t, nil, adminSession); code != http.StatusNotImplemented {
		t.Errorf("no service: %d, want 501", code)
	}

	code, body := serveAdminReviews(t, fakeAdminReviews{err: errors.New("db down")}, adminSession)
	if code != http.StatusInternalServerError || decodeError(t, body).Error.Code != "internal" {
		t.Errorf("service error: %d %s, want the standard 500", code, body)
	}
}

// The body that reaches the admin is the service's aggregates and nothing else.
func TestAdminReviews_ResponseHoldsNoIdentityKey(t *testing.T) {
	var out AdminReviews

	const aggregates = `{"all_time":{"average":4,"count":2},"this_month":{"average":4,"count":2},"with_comment_pct":50,
		"distribution":{"1":0,"2":0,"3":0,"4":1,"5":1},"latest":[{"stars":5,"comment":"great","date":"2026-12-10"}]}`
	if err := json.Unmarshal([]byte(aggregates), &out); err != nil {
		t.Fatal(err)
	}

	code, body := serveAdminReviews(t, fakeAdminReviews{out: out}, adminSession)
	if code != http.StatusOK {
		t.Fatalf("status %d %s", code, body)
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}

	keys := jsonKeys(decoded)
	if len(keys) < 8 {
		t.Fatalf("keys %v: the body is not the aggregates", keys)
	}

	if bad := identityFields(keys); len(bad) > 0 {
		t.Errorf("the reviews response has identity keys %v", bad)
	}
}

// The three new admin routes refuse a user session and a personal token even with a service behind them, so only the
// admin guard stands between them and the data; the admin session is the control that the services are reachable.
func TestNewAdminRoutes_RefuseUserSessionAndPersonalToken(t *testing.T) {
	routes := []Route{
		{http.MethodGet, "/v1/admin/reviews"},
		{http.MethodPut, "/v1/admin/users/{id}/ai-grant"},
		{http.MethodDelete, "/v1/admin/users/{id}/ai-grant"},
	}

	srv := NewServer(nil, WithAdminReviews(fakeAdminReviews{}), WithAIGrants(&recordingGrants{}))

	for _, tc := range []struct {
		who  string
		id   auth.Identity
		want func(int) bool
	}{
		{"user session", userSession, is403},
		{"personal token", tokenIdentity, is403},
		{"admin session", adminSession, func(c int) bool { return c == http.StatusOK || c == http.StatusNoContent }},
	} {
		h, table := NewHandler(srv, MiddlewaresWithPause(identityAuth(tc.id), nil, verifiedStates{})...)

		for _, r := range routes {
			if !routeExists(table, r.Method+" "+r.Path) {
				t.Fatalf("%s %s is not in the route table", r.Method, r.Path)
			}

			if rec := call(h, r.Method, dummyPathParams(r.Path), ""); !tc.want(rec.Code) {
				t.Errorf("%s %s as %s: status %d", r.Method, r.Path, tc.who, rec.Code)
			}
		}
	}
}
