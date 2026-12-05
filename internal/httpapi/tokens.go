package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// maxTokenBody caps the create request: it holds one name of at most 100 characters.
const maxTokenBody = 4 << 10

// TokenService is what the token routes call. *auth.Tokens implements it.
type TokenService interface {
	Create(ctx context.Context, userID uuid.UUID, name string) (auth.CreatedToken, error)
	List(ctx context.Context, userID uuid.UUID) ([]auth.TokenInfo, error)
	Revoke(ctx context.Context, userID, tokenID uuid.UUID) error
}

// ListMyTokens lists the caller's live tokens: name, dates, never the value.
func (s *Server) ListMyTokens(w http.ResponseWriter, r *http.Request) {
	id, ok := tokenCaller(w, r, false)
	if !ok {
		return
	}

	list, err := s.tokens.List(r.Context(), id.UserID)
	if err != nil {
		writeTokenError(w, r, err)

		return
	}

	out := struct {
		Tokens []PersonalToken `json:"tokens"`
	}{Tokens: make([]PersonalToken, 0, len(list))}

	for _, t := range list {
		out.Tokens = append(out.Tokens, PersonalToken{
			Id: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
		})
	}

	writeTokenJSON(w, http.StatusOK, out)
}

// CreateMyToken makes a token and returns its value this once. A request signed in with a personal token
// cannot create one: a leaked token must not mint more (FR-025).
func (s *Server) CreateMyToken(w http.ResponseWriter, r *http.Request) {
	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	var body CreateMyTokenJSONBody

	dec := json.NewDecoder(io.LimitReader(r.Body, maxTokenBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")

		return
	}

	created, err := s.tokens.Create(r.Context(), id.UserID, body.Name)
	if err != nil {
		writeTokenError(w, r, err)

		return
	}

	writeTokenJSON(w, http.StatusCreated, PersonalTokenCreated{
		Id: created.ID, Name: created.Name, CreatedAt: created.CreatedAt, Token: created.Token,
	})
}

// RevokeMyToken ends one of the caller's tokens. A token that is not theirs, unknown or already revoked
// answers the same 404.
func (s *Server) RevokeMyToken(w http.ResponseWriter, r *http.Request, tokenID openapi_types.UUID) {
	id, ok := tokenCaller(w, r, false)
	if !ok {
		return
	}

	if err := s.tokens.Revoke(r.Context(), id.UserID, tokenID); err != nil {
		writeTokenError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// tokenCaller identifies the caller. Every answer is no-store: the create response holds a secret. With
// sessionOnly, a personal-token caller is refused.
func tokenCaller(w http.ResponseWriter, r *http.Request, sessionOnly bool) (auth.Identity, bool) {
	w.Header().Set("Cache-Control", "no-store")

	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return auth.Identity{}, false
	}

	if sessionOnly && id.Method != auth.MethodSession {
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")

		return auth.Identity{}, false
	}

	return id, true
}

func writeTokenError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrTokenNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no such token.")
	case errors.Is(err, auth.ErrInvalidTokenName):
		writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")
	default:
		// The error comes from the database driver; it never holds a token value.
		slog.ErrorContext(r.Context(), "token request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func writeTokenJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // headers are sent; nothing safe left on failure
}
