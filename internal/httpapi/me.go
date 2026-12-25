package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// MeStore is what GET /v1/me reads, and the one write of the caller's own pause and resume (POST /v1/me/pause,
// /v1/me/resume). *store.Queries implements it.
type MeStore interface {
	SetOwnStatus(ctx context.Context, arg store.SetOwnStatusParams) (string, error)
	GetUserByID(ctx context.Context, id pgtype.UUID) (store.User, error)
	GetProfile(ctx context.Context, userID pgtype.UUID) (store.GetProfileRow, error)
	WaitlistPosition(ctx context.Context, arg store.WaitlistPositionParams) (int32, error)
	ListMyConsents(ctx context.Context, userID pgtype.UUID) ([]store.ListMyConsentsRow, error)
}

// GetMe returns the caller's own session: the one place their email goes back
// to them. It answers from the Identity the auth middleware set, so it can
// never describe anyone else.
func (s *Server) GetMe(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return
	}

	session, err := s.session(r.Context(), id)
	if err != nil {
		status, code, msg := http.StatusInternalServerError, "internal", "Something went wrong."
		if errors.Is(err, pgx.ErrNoRows) { // the account vanished after sign-in
			status, code, msg = http.StatusUnauthorized, "unauthorized", "Sign in to continue."
		} else {
			slog.ErrorContext(r.Context(), "load session failed", "err", err)
		}

		writeError(w, status, code, msg)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // holds the owner's email and name
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(session) // headers are sent; nothing safe left on failure
}

// markAdmin gives an admin session its role and its second-factor state. The same test the admin guard applies: an
// admin needs a session, whatever the Admin flag says. A state that cannot be read leaves the field out (the website
// then shows its retry state); the admin guard still refuses every admin route, so nothing opens. The warning carries
// no id.
func (s *Server) markAdmin(ctx context.Context, id auth.Identity, out *Session) {
	if !id.Admin || id.Method != auth.MethodSession {
		return
	}

	out.Role = Admin

	state, err := s.factorState(ctx, id)
	if err != nil {
		slog.WarnContext(ctx, "second-factor state unreadable; left out of GET /v1/me")

		return
	}

	out.AdminSecondFactor = state
}

func (s *Server) session(ctx context.Context, id auth.Identity) (Session, error) {
	pgID := pgtype.UUID{Bytes: id.UserID, Valid: true}

	u, err := s.me.GetUserByID(ctx, pgID)
	if err != nil {
		return Session{}, err
	}

	p, err := s.me.GetProfile(ctx, pgID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Session{}, err
	}

	out := Session{
		Id:     id.UserID,
		Email:  openapi_types.Email(u.Email),
		Role:   User,
		Status: SessionStatus(id.Status),
		Locale: SessionLocale(u.Locale),
		Theme:  SessionTheme(u.Theme),
	}
	s.markAdmin(ctx, id, &out)

	// The name is a website session's own; a token never gets it, whatever the identity holds.
	if id.Method == auth.MethodSession && id.DisplayName != "" {
		out.DisplayName = &id.DisplayName
	}

	// Only a waitlisted caller gets a place, and only its own: a bare number computed from the caller's own row.
	if id.Status == auth.StatusWaitlist {
		pos, err := s.me.WaitlistPosition(ctx, store.WaitlistPositionParams{CreatedAt: u.CreatedAt, ID: u.ID})
		if err != nil {
			return Session{}, err
		}

		place := int(pos)
		out.WaitlistPosition = &place
	}

	out.Onboarding.HasProfile = filled(p.CvJson)
	out.Onboarding.HasPreferences = filled(p.PrefsJson)
	out.Onboarding.ProfileComplete = profile.Complete(p.CvJson, p.PrefsJson)

	if p.UserID.Valid { // a row exists; one saved before the column existed reads as the website form
		src := string(profile.SourceForm)
		if p.Source.Valid {
			src = p.Source.String
		}

		out.Onboarding.ProfileSource = &src
	}

	return out, nil
}

// filled says whether a jsonb column holds anything beyond null or {}.
func filled(b []byte) bool {
	s := string(b)

	return s != "" && s != "null" && s != "{}"
}
