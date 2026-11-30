package httpapi

import "net/http"

// notImplemented writes the project's standard 501 response.
// One helper for every declared-but-unbuilt route (FR-006, research.md
// R10): the owning mission deletes the call, never edits a response body.
// This is what lets SC-007 be checked by one test iterating the generated
// route table rather than by reading each handler.
func notImplemented(w http.ResponseWriter) {
	writeError(w, http.StatusNotImplemented, "not_implemented",
		"This endpoint is declared but not implemented yet.")
}
