package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// metadataPath is where the protected-resource metadata (RFC 9728) lives; the resource's own path is appended.
const metadataPath = "/.well-known/oauth-protected-resource"

type resourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
	ResourceName           string   `json:"resource_name"`
}

// MetadataPaths are the paths that serve the protected-resource metadata for mcpURL: the bare one, and the one with
// the MCP address's path appended (the one the 401 challenge names). cmd/mcp serves exactly these without sign-in.
func MetadataPaths(mcpURL string) []string {
	paths := []string{metadataPath}

	if u, err := url.Parse(mcpURL); err == nil && u.Path != "" && u.Path != "/" {
		paths = append(paths, metadataPath+"/"+strings.Trim(u.Path, "/"))
	}

	return paths
}

// MetadataURL is the address the 401 challenge points a client to: the MCP origin plus the metadata path.
func MetadataURL(mcpURL string) string {
	u, err := url.Parse(mcpURL)
	if err != nil {
		return ""
	}

	paths := MetadataPaths(mcpURL)

	return u.Scheme + "://" + u.Host + paths[len(paths)-1]
}

// ProtectedResourceMetadata serves the RFC 9728 document for the MCP resource: where its authorization server is.
// GET and HEAD only. Both addresses come from configuration, never from the request.
func ProtectedResourceMetadata(mcpURL, issuer string) http.Handler {
	body, _ := json.Marshal(resourceMetadata{ // a fixed struct of strings: marshalling cannot fail
		Resource: mcpURL, AuthorizationServers: []string{issuer}, ScopesSupported: []string{auth.OAuthScope},
		BearerMethodsSupported: []string{"header"}, ResourceName: "techlatam",
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}
