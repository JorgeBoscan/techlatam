// Package httpapi wires the generated OpenAPI server (ServerInterface in
// openapi.gen.go) onto a standard net/http.Handler.
package httpapi

import (
	"encoding/json"
	"net/http"
)

// writeError is the only place that serialises the project's standard error
// body (research.md R10, api/openapi.yaml's Error schema, which $refs
// schemas/error.v1.json). Every error response in this package goes through
// it, so the shape and the Content-Type can never drift between handlers.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	body := Error{}
	body.Error.Code = code
	body.Error.Message = message

	// Encoding a fixed, hand-built value never fails; if it somehow did,
	// the status and headers are already written and there is nothing
	// safe left to do but drop it (writing a second body would corrupt
	// the response).
	_ = json.NewEncoder(w).Encode(body)
}
