package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

const (
	testMCPURL   = "https://mcp.example.test/mcp"
	testIssuer   = "https://api.example.test"
	wantMetadata = "https://mcp.example.test/.well-known/oauth-protected-resource/mcp"
	prm          = "/.well-known/oauth-protected-resource"
)

func TestMetadataPathsAndURL(t *testing.T) {
	for mcpURL, tc := range map[string]struct {
		paths []string
		url   string
	}{
		testMCPURL: {
			[]string{prm, prm + "/mcp"}, wantMetadata,
		},
		"https://mcp.example.test": {
			[]string{prm}, "https://mcp.example.test" + prm,
		},
		"https://mcp.example.test:8443/a/b/": {
			[]string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/a/b"},
			"https://mcp.example.test:8443/.well-known/oauth-protected-resource/a/b",
		},
	} {
		if got := MetadataPaths(mcpURL); !slices.Equal(got, tc.paths) {
			t.Errorf("MetadataPaths(%q) = %v, want %v", mcpURL, got, tc.paths)
		}

		if got := MetadataURL(mcpURL); got != tc.url {
			t.Errorf("MetadataURL(%q) = %q, want %q", mcpURL, got, tc.url)
		}
	}
}

func TestProtectedResourceMetadata_ServesTheDocumentForGetAndHead(t *testing.T) {
	h := ProtectedResourceMetadata(testMCPURL, testIssuer)

	rec := httptest.NewRecorder()
	h.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/.well-known/oauth-protected-resource",
			nil,
		),
	)

	var doc struct {
		Resource, ResourceName string
		AuthorizationServers   []string `json:"authorization_servers"`
		ScopesSupported        []string `json:"scopes_supported"`
		BearerMethods          []string `json:"bearer_methods_supported"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("not JSON: %v: %s", err, rec.Body)
	}

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" ||
		rec.Header().Get("Cache-Control") != "public, max-age=3600" ||
		!json.Valid(rec.Body.Bytes()) || !slices.Equal(doc.AuthorizationServers, []string{testIssuer}) ||
		!slices.Equal(doc.ScopesSupported, []string{"mcp"}) || !slices.Equal(doc.BearerMethods, []string{"header"}) {
		t.Errorf("metadata = %d %v %+v", rec.Code, rec.Header(), doc)
	}

	var raw map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)

	if raw["resource"] != testMCPURL || raw["resource_name"] != "techlatam" {
		t.Errorf("document = %v, want resource %s and resource_name techlatam", raw, testMCPURL)
	}

	head := httptest.NewRecorder()
	h.ServeHTTP(head, httptest.NewRequestWithContext(context.Background(), http.MethodHead, "/", nil))

	if head.Code != http.StatusOK {
		t.Errorf("HEAD = %d, want 200", head.Code)
	}

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, "/", nil))

		if rec.Code != http.StatusMethodNotAllowed || rec.Body.Len() != 0 {
			t.Errorf("%s = %d with %d bytes, want 405 and no body", method, rec.Code, rec.Body.Len())
		}
	}
}

// FR-001: every refused request names the metadata; one that carried a token also says the token is invalid.
func TestAuthenticate_ChallengeNamesTheMetadata(t *testing.T) {
	h := Authenticate("aws", rejectAll{}, http.NotFoundHandler(), WithMetadataURL(wantMetadata))
	bare := `Bearer resource_metadata="` + wantMetadata + `", scope="mcp"`

	for authz, want := range map[string]string{
		"":                bare,
		"Basic dXNlcjpw":  bare,
		"Bearer x":        bare + `, error="invalid_token"`,
		"bearer tlk_gone": bare + `, error="invalid_token"`,
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != want {
			t.Errorf(
				"Authorization %q: %d %q, want 401 %q",
				authz,
				rec.Code,
				rec.Header().Get("WWW-Authenticate"),
				want,
			)
		}
	}

	// A misconfigured mode refuses everything with the same challenge.
	rec := httptest.NewRecorder()
	Authenticate("", rejectAll{}, http.NotFoundHandler(), WithMetadataURL(wantMetadata)).ServeHTTP(
		rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", nil))

	if rec.Header().Get("WWW-Authenticate") != bare {
		t.Errorf("misconfigured mode: %q", rec.Header().Get("WWW-Authenticate"))
	}
}
