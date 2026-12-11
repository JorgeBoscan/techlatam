package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const (
	// maxGrantNoteChars is the longest note on a grant or a revoke, as in the contract.
	maxGrantNoteChars = 200
	// maxGrantBody holds a 200-character note in any script, with room for the JSON around it.
	maxGrantBody = 4 << 10
)

// AIGrantService grants and revokes an account's pass through the AI run eligibility gate. The service writes the
// admin_audit row (who, which account, the note) in the same transaction as the change, and answers
// account.ErrUserNotFound for an unknown account. Granting an account that has the grant, and revoking one that has
// none, change nothing.
type AIGrantService interface {
	Grant(ctx context.Context, actor auth.Identity, userID uuid.UUID, note string) error
	Revoke(ctx context.Context, actor auth.Identity, userID uuid.UUID, note string) error
}

type grantFunc func(ctx context.Context, actor auth.Identity, userID uuid.UUID, note string) error

// WithAIGrants turns on PUT and DELETE /v1/admin/users/{id}/ai-grant.
func WithAIGrants(svc AIGrantService) ServerOption {
	return func(s *Server) { s.grants = svc }
}

// AdminGrantAIRun lets an account past the eligibility gate.
func (s *Server) AdminGrantAIRun(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	s.changeGrant(w, r, target, func(a AIGrantService) grantFunc { return a.Grant })
}

// AdminRevokeAIRun takes the pass away.
func (s *Server) AdminRevokeAIRun(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	s.changeGrant(w, r, target, func(a AIGrantService) grantFunc { return a.Revoke })
}

// changeGrant is the shared body of the two routes: 501 without a service, 400 for a bad note, then the change.
func (s *Server) changeGrant(
	w http.ResponseWriter,
	r *http.Request,
	target uuid.UUID,
	pick func(AIGrantService) grantFunc,
) {
	if s.grants == nil {
		notImplemented(w)

		return
	}

	note, ok := readGrantNote(w, r)
	if !ok {
		return
	}

	actor, _ := auth.FromContext(r.Context())

	if err := pick(s.grants)(r.Context(), actor, target, note); err != nil {
		writeUsersError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// readGrantNote decodes the optional {"note": "..."} body (no other field; none at all is no note) and writes the 400
// itself when it cannot or the note is over 200 characters.
func readGrantNote(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body AdminAIGrantRequest

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxGrantBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeBadRequest(w, "The request body is not valid.")

		return "", false
	}

	var note string
	if body.Note != nil {
		note = strings.TrimSpace(*body.Note)
	}

	if utf8.RuneCountInString(note) > maxGrantNoteChars {
		writeBadRequest(w, "The note is too long: 200 characters at most.")

		return "", false
	}

	return note, true
}
