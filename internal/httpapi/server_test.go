package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// openAPIPath is the fixed, repo-relative location of the contract this WP
// owns; it is never derived from external input.
const openAPIPath = "../../api/openapi.yaml"

// pathParamPattern matches an OpenAPI path-template segment such as "{id}".
var pathParamPattern = regexp.MustCompile(`\{[^}]+\}`)

// httpMethods lists the OpenAPI keys under a path item that are HTTP
// methods, as opposed to sibling keys like "parameters" or "summary".
var httpMethods = map[string]bool{
	"get": true, "put": true, "post": true, "delete": true,
	"options": true, "head": true, "patch": true, "trace": true,
}

// contractOperation is one "METHOD PATH" and its operation object from the
// parsed document.
type contractOperation struct {
	method string
	path   string
	node   map[string]any
}

// dummyPathParams substitutes every "{name}" path-template segment with a
// fixed, syntactically valid UUID, so a request built from the generated
// route table reaches the handler instead of failing path-param binding.
func dummyPathParams(path string) string {
	return pathParamPattern.ReplaceAllString(path, "00000000-0000-0000-0000-000000000000")
}

func newTestRequest(method, target string) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), method, target, nil)
}

func decodeError(t *testing.T, body []byte) Error {
	t.Helper()
	var e Error
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("response body is not the standard error shape: %v (body: %s)", err, body)
	}
	return e
}

// TestHealth_ReturnsOKWithNoCredentials is also the positive control for
// TestRouteTable_EveryOtherOperationReturns501: without it, a server that
// answered every route with 501 — including /healthz — would pass that
// sweep too.
func TestHealth_ReturnsOKWithNoCredentials(t *testing.T) {
	handler, _ := NewHandler(NewServer(nil))

	req := newTestRequest(http.MethodGet, "/healthz")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz with no credentials: got status %d, want 200", rec.Code)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding /healthz body: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("GET /healthz status field = %q, want \"ok\"", body.Status)
	}
}

// TestRouteTable_EveryOtherOperationReturns501 iterates the route table the
// generated code itself registered (NewHandler's second return value), so a
// route the contract adds later cannot silently escape this sweep
// (FR-006, SC-007).
func TestRouteTable_EveryOtherOperationReturns501(t *testing.T) {
	handler, routes := NewHandler(NewServer(nil))
	if len(routes) != 16 {
		t.Fatalf("generated route table has %d routes, want 16 (the approved v0 surface)", len(routes))
	}

	tested := 0
	for _, route := range routes {
		if route.Method == http.MethodGet && route.Path == "/healthz" {
			continue
		}
		tested++

		path := dummyPathParams(route.Path)
		req := newTestRequest(route.Method, path)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotImplemented {
			t.Errorf("%s %s: got status %d, want 501", route.Method, route.Path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s %s: Content-Type = %q, want application/json", route.Method, route.Path, ct)
		}
		// SC-007: no route may return a misleading empty 2xx success.
		if rec.Code >= 200 && rec.Code < 300 {
			t.Errorf("%s %s: returned 2xx (%d) instead of 501", route.Method, route.Path, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s %s: empty response body", route.Method, route.Path)
		}
		got := decodeError(t, rec.Body.Bytes())
		if got.Error.Code != "not_implemented" {
			t.Errorf("%s %s: error.code = %q, want \"not_implemented\"", route.Method, route.Path, got.Error.Code)
		}
	}

	if tested != 15 {
		t.Fatalf("swept %d non-health routes, want 15", tested)
	}
}

// TestHealth_ReturnsServiceUnavailableWhenCheckFails exercises /healthz's
// other declared status: a failing HealthChecker must produce the standard
// error body at 503, not the 200 success body.
func TestHealth_ReturnsServiceUnavailableWhenCheckFails(t *testing.T) {
	handler, _ := NewHandler(NewServer(func(context.Context) error {
		return errors.New("database unreachable")
	}))

	req := newTestRequest(http.MethodGet, "/healthz")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /healthz with a failing check: got status %d, want 503", rec.Code)
	}
	got := decodeError(t, rec.Body.Bytes())
	if got.Error.Code != "service_unavailable" {
		t.Fatalf("GET /healthz with a failing check: error.code = %q, want \"service_unavailable\"", got.Error.Code)
	}
}

// TestParameterBindingError_UsesStandardShapeWithoutEchoingRequestValue
// pins NewHandler's ErrorHandlerFunc wiring: oapi-codegen's default handler
// returns a text/plain body that echoes the rejected request value, which
// violates schemas/error.v1.json ("must never contain a value from the
// request"). sentinelBadUUID is distinctive enough that its absence from
// the body is a meaningful assertion, not an accident of a short string.
func TestParameterBindingError_UsesStandardShapeWithoutEchoingRequestValue(t *testing.T) {
	const sentinelBadUUID = "not-a-uuid-sentinel-zzyzx"

	handler, _ := NewHandler(NewServer(nil))
	req := newTestRequest(http.MethodGet, "/v1/jobs/"+sentinelBadUUID)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /v1/jobs/%s: got status %d, want 400", sentinelBadUUID, rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("GET /v1/jobs/%s: Content-Type = %q, want application/json", sentinelBadUUID, ct)
	}
	got := decodeError(t, rec.Body.Bytes())
	if got.Error.Code != "bad_request" {
		t.Fatalf("GET /v1/jobs/%s: error.code = %q, want \"bad_request\"", sentinelBadUUID, got.Error.Code)
	}
	if strings.Contains(rec.Body.String(), sentinelBadUUID) {
		t.Fatalf("GET /v1/jobs/%s: response body echoes the submitted value: %s", sentinelBadUUID, rec.Body.String())
	}
}

// --- Contract-level tests: these catch a regression in api/openapi.yaml
// itself, which a handler test cannot see (the contract can be wrong while
// every handler still behaves).

func loadOpenAPIDoc(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(openAPIPath))
	if err != nil {
		t.Fatalf("reading %s: %v", openAPIPath, err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parsing %s: %v", openAPIPath, err)
	}
	return doc
}

func contractOperations(t *testing.T, doc map[string]any) []contractOperation {
	t.Helper()
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatalf("api/openapi.yaml has no paths object")
	}

	var ops []contractOperation
	for path, rawItem := range paths {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		for method, rawOp := range item {
			if !httpMethods[method] {
				continue
			}
			op, ok := rawOp.(map[string]any)
			if !ok {
				continue
			}
			ops = append(ops, contractOperation{method: method, path: path, node: op})
		}
	}
	return ops
}

func isEmptySecurityList(node map[string]any) bool {
	sec, ok := node["security"]
	if !ok {
		return false // absent: inherits the document-level default, not empty.
	}
	list, ok := sec.([]any)
	return ok && len(list) == 0
}

func TestContract_ExactlyOneOperationHasEmptySecurity(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	ops := contractOperations(t, doc)
	if len(ops) != 16 {
		t.Fatalf("api/openapi.yaml declares %d operations, want 16 (the approved v0 surface)", len(ops))
	}

	var withEmptySecurity []string
	for _, op := range ops {
		if isEmptySecurityList(op.node) {
			withEmptySecurity = append(withEmptySecurity, op.method+" "+op.path)
		}
	}

	if len(withEmptySecurity) != 1 {
		t.Fatalf("operations with empty security: %v, want exactly one", withEmptySecurity)
	}
	if withEmptySecurity[0] != "get /healthz" {
		t.Fatalf("the operation with empty security is %q, want \"get /healthz\"", withEmptySecurity[0])
	}
}

// TestContract_NoAdminOperationListsPersonalToken is FR-021 made concrete at
// the contract level: a personal access token must never be an acceptable
// credential for an admin operation, and the session scheme must. Negative
// and positive halves read the same op.node["security"] list for the same
// set of operations, so they cannot drift apart (acceptance-criteria-
// non-vacuity) — a contract that dropped cognitoSession from an admin route
// without adding personalToken would still fail here.
func TestContract_NoAdminOperationListsPersonalToken(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	ops := contractOperations(t, doc)

	checked := 0
	for _, op := range ops {
		if !strings.HasPrefix(op.path, "/v1/admin/") {
			continue
		}
		checked++

		sec, _ := op.node["security"].([]any)
		hasPersonalToken := false
		hasCognitoSession := false
		for _, rawRequirement := range sec {
			requirement, ok := rawRequirement.(map[string]any)
			if !ok {
				continue
			}
			if _, listed := requirement["personalToken"]; listed {
				hasPersonalToken = true
			}
			if _, listed := requirement["cognitoSession"]; listed {
				hasCognitoSession = true
			}
		}
		if hasPersonalToken {
			t.Errorf("%s %s lists personalToken in its security requirement", op.method, op.path)
		}
		if !hasCognitoSession {
			t.Errorf("%s %s does not list cognitoSession in its security requirement", op.method, op.path)
		}
	}

	if checked == 0 {
		t.Fatal("no /v1/admin/ operation found — this test would pass vacuously if the admin route disappeared")
	}
}
