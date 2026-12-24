package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam"

	"gopkg.in/yaml.v3"
)

// openAPIPath is the fixed, repo-relative location of the contract this WP
// owns; it is never derived from external input.
const openAPIPath = "../../api/openapi.yaml"

// approvedV0Operations is the size of the approved v0 HTTP surface, asserted
// both against the generated route table and against api/openapi.yaml itself.
// It exists to stop the surface growing silently: an operation added without
// the maintainer's approval fails these tests, and raising this number is the
// deliberate act of recording that approval.
//
// Provenance:
//   - 16 — derived from PRD §12.1 and approved during v0-01 planning
//     (docs/DECISIONS.md, 2026-11-29; DM-01M8M3R6FNDPWQNENE6MWC1HZH).
//   - 18 — maintainer-approved on 2026-12-02, adding the two read operations
//     that close a write-without-read asymmetry in the 16-operation surface:
//     GET /v1/me/preferences (c6b8e6d, the read side of PUT
//     /v1/me/preferences; consumed by web/src/lib/queries/me.ts's
//     usePreferences) and GET /v1/me/settings (7a3b25b, the read side of
//     PATCH /v1/me/settings; consumed by web/src/i18n/locale-env.ts and
//     web/src/i18n/theme.ts). Reasons recorded in docs/DECISIONS.md rows
//     dated 2026-11-30.
//   - 19 — POST /v1/admin/settings/refresh, the settings refresh the v0-09
//     mission specifies (FR-017) and the maintainer approved with its spec;
//     see docs/DECISIONS.md.
//   - 20 — GET /v1/admin/metrics, the admin overview of mission v0-21 (PRD F11, "see costs and usage"),
//     maintainer-approved with that mission's spec.
//   - 24 — mission v0-22 (contracts/http.md): GET /v1/jobs/{id}/apply-kit, POST /v1/jobs/{id}/reports,
//     GET /v1/admin/reports and POST /v1/admin/reports/{job_id}/resolve. R-04 scope approved by the maintainer
//     2026-12-05 (apply kit, reports, admin reports API and page), relayed by the workspace session.
//   - 26 — POST /v1/me/added-jobs and GET /v1/me/added-jobs/usage, "add a job from anywhere" of mission v0-24
//     (PRD F18), maintainer-approved with that mission's spec.
//   - 34 — the eight OAuth operations of mission v0-23 (authorization server metadata, client registration,
//     authorize, token, revoke, and the three consent-request operations), maintainer-approved with that
//     mission's spec. Five of them (all but the consent-request ones) are public: they carry their own checks.
//   - 37 — GET /v1/admin/users/suggest, POST /v1/admin/users/{id}/ban and POST /v1/admin/users/{id}/unban, the
//     ban-a-user mission v0-25, three operations on top of v0-23's 34 (PRD F11, admin tools), approved with the
//     maintainer's decisions of 2026-12-07.
//     GET /v1/admin/users, the long-standing stub, becomes real in the same mission.
//   - 38 — POST /v1/admin/users/{id}/reset, the admin reset-account mission v0-30 (PRD F11, admin tools), approved
//     with that mission's spec (maintainer brief of 2026-12-09).
//   - 45 — the seven /v1/ai-run* operations, the AI ranking mission v0-42 (PRD F12), approved with that mission's
//     spec; website session only.
//   - 51 — the six operations of mission v1-01 (service reviews and AI run abuse controls): GET, PUT and
//     POST-dismiss under /v1/ai-run/{id}/review, GET /v1/admin/reviews, and PUT and DELETE
//     /v1/admin/users/{id}/ai-grant, approved with that mission's spec.
//   - 55 — POST /v1/admin/users/{id}/let-in, the waitlist let-in mission v1-18 (PRD F1 and F11), approved with that
//     mission's spec; website session only.
//   - 57 — GET /v1/admin/sources and POST /v1/admin/sources/{source}/rerun, the admin Sources mission v1-21
//     (PRD F11), approved with that mission's spec (maintainer, 2026-12-16); website session only.
//   - 61 — the three GET /v1/admin/usage/* tabs and POST /v1/usage/screen, the operations dashboard data mission v1-24
//     (PRD F15), approved with that mission's spec (maintainer, 2026-12-16); website session only.
//   - 62 — GET /v1/admin/sources/{source}/failures, the failed targets of a source's latest run, mission v1-25
//     (PRD F11), approved with that mission's spec (maintainer, 2026-12-16); website session only.
//   - 63 — GET /v1/me/consents, the caller's consent history, mission v1-33 (PRD F21), approved with that mission's
//     spec; website session only.
//   - 67 — GET /v1/tailor, POST and DELETE /v1/tailor/consent and POST /v1/tailor/{job_id}, CV tailoring of mission
//     v1-37 (PRD F22), approved with that mission's spec; website session only.
//   - 69 — POST /v1/me/resume and POST /v1/admin/service/resume, the automatic pause at the cost ceiling and Pause my
//     account, mission v1-39 (PRD §11 and F21), approved with that mission's spec; website session only.
//   - 76 — GET and POST /v1/admin/companies, GET /v1/admin/companies/export, POST /v1/admin/companies/{source}/{board}/
//     activate, disable and check, and PUT /v1/admin/sources/{source}/enabled, the admin Companies and sources page of
//     mission v1-41 (PRD F11), approved with that mission's spec (maintainer, 2026-12-18); website session only.
//   - 80 — GET, POST and DELETE /v1/cv-statistics/consent and GET /v1/admin/usage/cv-statistics, CV statistics
//     (PRD F15) of mission v1-45 (maintainer, 2026-12-20); the consent is website session only, the figures admin
//     session only.
//   - 81 — POST /v1/admin/users/{id}/profile, the audited support read of a profile, mission v1-61 (PRD F11),
//     approved with that mission's spec and its route in PRD F11; admin session only.
//   - 82 — GET /v1/public/countries, the live country-page figures, mission v1-64 (PRD F19), public, aggregates only,
//     approved with that mission's spec (maintainer, 2026-12-24).
//   - 83 — GET /v1/public/coverage, the live Coverage page figures, mission v1-67 (PRD F9 and F19), public, aggregates
//     only, approved with that mission's spec (maintainer, 2026-12-24).
const approvedV0Operations = 83

// publicOperations are the operations that need no sign-in: the health check, the public country figures (aggregates
// only), and the OAuth endpoints an MCP client calls before it has any token (each carries its own checks).
var publicOperations = []string{
	"get /.well-known/oauth-authorization-server",
	"get /healthz",
	"get /v1/oauth/authorize",
	"get /v1/public/countries",
	"get /v1/public/coverage",
	"post /v1/oauth/register",
	"post /v1/oauth/revoke",
	"post /v1/oauth/token",
}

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
		Status  string `json:"status"`
		Version string `json:"version"`
		Commit  string `json:"commit"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding /healthz body: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("GET /healthz status field = %q, want \"ok\"", body.Status)
	}
	if body.Version != techlatam.Version || body.Commit != "unknown" { // a test binary carries no VCS stamp
		t.Errorf(
			"GET /healthz version, commit = %q, %q, want %q, \"unknown\"",
			body.Version,
			body.Commit,
			techlatam.Version,
		)
	}
}

// TestRouteTable_EveryOtherOperationReturns501 iterates the route table the
// generated code itself registered (NewHandler's second return value), so a
// route the contract adds later cannot silently escape this sweep
// (FR-006, SC-007).
func TestRouteTable_EveryOtherOperationReturns501(t *testing.T) {
	handler, routes := NewHandler(NewServer(nil))
	if len(routes) != approvedV0Operations {
		t.Fatalf(
			"generated route table has %d routes, want %d (the approved v0 surface)",
			len(routes), approvedV0Operations,
		)
	}

	// These routes are built (me, profile, jobs, tokens and account tests), so they no longer answer 501.
	built := map[string]bool{
		"GET /healthz":                                true,
		"GET /v1/me":                                  true,
		"GET /v1/me/profile":                          true,
		"PUT /v1/me/profile":                          true,
		"GET /v1/me/preferences":                      true,
		"PUT /v1/me/preferences":                      true,
		"GET /v1/jobs":                                true,
		"GET /v1/jobs/{id}":                           true,
		"PATCH /v1/jobs/{id}/status":                  true,
		"GET /v1/me/tokens":                           true,
		"POST /v1/me/tokens":                          true,
		"DELETE /v1/me/tokens/{id}":                   true,
		"DELETE /v1/me":                               true,
		"GET /v1/me/export":                           true,
		"GET /v1/me/consents":                         true,
		"POST /v1/me/pause":                           true,
		"POST /v1/me/resume":                          true,
		"POST /v1/admin/service/resume":               true,
		"GET /v1/me/settings":                         true,
		"PATCH /v1/me/settings":                       true,
		"GET /.well-known/oauth-authorization-server": true,
		"POST /v1/oauth/register":                     true,
		"GET /v1/oauth/authorize":                     true,
		"POST /v1/oauth/token":                        true,
		"POST /v1/oauth/revoke":                       true,
		"GET /v1/oauth/requests/{id}":                 true,
		"POST /v1/oauth/requests/{id}/approve":        true,
		"POST /v1/oauth/requests/{id}/deny":           true,
	}
	tested := 0
	for _, route := range routes {
		if built[route.Method+" "+route.Path] {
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

	if tested != approvedV0Operations-len(built) {
		t.Fatalf("swept %d unbuilt routes, want %d", tested, approvedV0Operations-len(built))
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

func TestContract_OnlyTheHealthCheckAndTheOAuthEndpointsHaveEmptySecurity(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	ops := contractOperations(t, doc)
	if len(ops) != approvedV0Operations {
		t.Fatalf(
			"api/openapi.yaml declares %d operations, want %d (the approved v0 surface)",
			len(ops), approvedV0Operations,
		)
	}

	var withEmptySecurity []string
	for _, op := range ops {
		if isEmptySecurityList(op.node) {
			withEmptySecurity = append(withEmptySecurity, op.method+" "+op.path)
		}
	}

	slices.Sort(withEmptySecurity)
	if !slices.Equal(withEmptySecurity, publicOperations) {
		t.Fatalf("operations with empty security: %v, want exactly %v", withEmptySecurity, publicOperations)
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

// schemaNode returns the named components.schemas.<name> node, failing the
// test if it is missing or not an object — the guardrail below is
// meaningless against a schema that silently stopped existing.
func schemaNode(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()
	components, ok := doc["components"].(map[string]any)
	if !ok {
		t.Fatalf("api/openapi.yaml has no components object")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		t.Fatalf("api/openapi.yaml has no components.schemas object")
	}
	node, ok := schemas[name].(map[string]any)
	if !ok {
		t.Fatalf("components.schemas.%s is missing or not an object", name)
	}
	return node
}

// TestContract_JobSourceIsRequired pins the charter's disclosure guardrail
// (ARCHITECTURE §11, "always disclose the source") at the one place it is
// enforced for every route the website calls: the contract. WP03 (T014)
// only had to confirm this still holds; it is asserted here so a later
// edit to Job cannot drop it silently.
func TestContract_JobSourceIsRequired(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	job := schemaNode(t, doc, "Job")

	required, ok := job["required"].([]any)
	if !ok {
		t.Fatalf("components.schemas.Job has no required list")
	}
	for _, field := range required {
		if field == "source" {
			return
		}
	}
	t.Fatalf("components.schemas.Job.required = %v, want it to include \"source\"", required)
}

// TestContract_TokenListSchemaHasNoTokenValue pins WP03's hardest
// guardrail: "the token is shown exactly once" is a property of the
// contract, not a UI convention. PersonalToken (the GET /v1/me/tokens list
// item) must declare no "token" property and close the object with
// additionalProperties: false, so a field added to it later cannot leak a
// value into the list — only PersonalTokenCreated, a distinct schema, may
// carry one.
func TestContract_TokenListSchemaHasNoTokenValue(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	listItem := schemaNode(t, doc, "PersonalToken")

	if additionalProps, ok := listItem["additionalProperties"]; !ok || additionalProps != false {
		t.Fatalf("components.schemas.PersonalToken.additionalProperties = %v, want false", additionalProps)
	}

	properties, ok := listItem["properties"].(map[string]any)
	if !ok {
		t.Fatalf("components.schemas.PersonalToken has no properties object")
	}
	if _, hasToken := properties["token"]; hasToken {
		t.Fatal("components.schemas.PersonalToken declares a \"token\" property, want none")
	}

	// Positive control: PersonalTokenCreated is the one schema allowed to
	// carry the value, and it must not be built by extending the list item
	// (an allOf of PersonalToken would make a future shared field leak into
	// the list).
	created := schemaNode(t, doc, "PersonalTokenCreated")
	if _, hasAllOf := created["allOf"]; hasAllOf {
		t.Fatal("components.schemas.PersonalTokenCreated uses allOf, want an explicit, standalone schema")
	}
	createdProperties, ok := created["properties"].(map[string]any)
	if !ok {
		t.Fatalf("components.schemas.PersonalTokenCreated has no properties object")
	}
	if _, hasToken := createdProperties["token"]; !hasToken {
		t.Fatal("components.schemas.PersonalTokenCreated has no \"token\" property, want one")
	}
}

// /healthz says only that the app is running, so 200 is its only answer; the
// ServicePaused response stays in the contract for the later kill switch.
func TestContract_HealthDeclaresOnly200AndServicePausedStaysDefined(t *testing.T) {
	doc := loadOpenAPIDoc(t)
	paths, _ := doc["paths"].(map[string]any)
	health, _ := paths["/healthz"].(map[string]any)
	get, _ := health["get"].(map[string]any)
	responses, _ := get["responses"].(map[string]any)
	if len(responses) != 1 || responses["200"] == nil {
		t.Errorf("/healthz declares %v, want only 200", responses)
	}
	components, _ := doc["components"].(map[string]any)
	defined, _ := components["responses"].(map[string]any)
	if defined["ServicePaused"] == nil {
		t.Error("components.responses.ServicePaused was removed; the kill switch needs it")
	}
}

// TestInvalidUTF8Query_Is400 sweeps every route: a query value (or key) that is not valid UTF-8 never reaches a
// handler or the database (Postgres rejects it, which was a 500); it is a 400 in the standard shape.
func TestInvalidUTF8Query_Is400(t *testing.T) {
	handler, routes := NewHandler(NewServer(nil))
	for _, rt := range routes {
		for _, query := range []string{"q=%FF", "%C3=x"} {
			req := newTestRequest(rt.Method, dummyPathParams(rt.Path)+"?"+query)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest || decodeError(t, rec.Body.Bytes()).Error.Code != "bad_request" {
				t.Errorf("%s %s?%s: got %d %s, want 400 bad_request", rt.Method, rt.Path, query, rec.Code, rec.Body)
			}
		}
	}
}
