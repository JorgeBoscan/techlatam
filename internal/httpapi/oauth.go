package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
)

// maxOAuthBody caps the OAuth request bodies (registration JSON, token and revoke forms).
const maxOAuthBody = 16 << 10

// WithOAuth turns on the OAuth endpoints (*oauth.Service). Without it they answer 501.
func WithOAuth(o *oauth.Service) ServerOption { return func(s *Server) { s.oauth = o } }

// oauthJSON writes an OAuth response. Everything the OAuth endpoints answer is never cached.
func oauthJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // headers are sent; nothing safe left on failure
}

// writeOAuthError answers an *oauth.Error as an RFC 6749 body. Anything else is a server fault: it is logged without
// its text (nothing from the request is in it) and the client sees only server_error.
func writeOAuthError(w http.ResponseWriter, r *http.Request, err error) {
	var oe *oauth.Error
	if !errors.As(err, &oe) {
		slog.ErrorContext(r.Context(), "oauth request failed", "err", err)
		oauthJSON(w, http.StatusInternalServerError, OAuthError{Error: "server_error"})

		return
	}

	status := http.StatusBadRequest
	if oe.Code == oauth.CodeTemporarilyUnavailable {
		status = http.StatusTooManyRequests
	}

	body := OAuthError{Error: oe.Code}
	if oe.Description != "" {
		body.ErrorDescription = &oe.Description
	}

	oauthJSON(w, status, body)
}

// readForm reads a small urlencoded body. The values in the URL's query are ignored on purpose.
func readForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxOAuthBody)

	if err := r.ParseForm(); err != nil {
		status := http.StatusBadRequest

		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}

		oauthJSON(w, status, OAuthError{Error: oauth.CodeInvalidRequest})

		return false
	}

	if !validUTF8(r.PostForm) {
		oauthJSON(w, http.StatusBadRequest, OAuthError{Error: oauth.CodeInvalidRequest})

		return false
	}

	return true
}

func (s *Server) oauthReady(w http.ResponseWriter) bool {
	if s.oauth == nil {
		notImplemented(w)
	}

	return s.oauth != nil
}

// GetOauthServerMetadata serves the RFC 8414 document, built from API_URL.
func (s *Server) GetOauthServerMetadata(w http.ResponseWriter, _ *http.Request) {
	if !s.oauthReady(w) {
		return
	}

	iss := s.oauth.Issuer()
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(OAuthServerMetadata{
		Issuer:                                     iss,
		AuthorizationEndpoint:                      iss + "/v1/oauth/authorize",
		TokenEndpoint:                              iss + "/v1/oauth/token",
		RegistrationEndpoint:                       iss + "/v1/oauth/register",
		RevocationEndpoint:                         iss + "/v1/oauth/revoke",
		ResponseTypesSupported:                     []string{"code"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported:              []string{"S256"},
		TokenEndpointAuthMethodsSupported:          []string{"none"},
		RevocationEndpointAuthMethodsSupported:     []string{"none"},
		ScopesSupported:                            []string{oauth.Scope},
		AuthorizationResponseIssParameterSupported: true,
	})
}

// RegisterOauthClient registers a public client (RFC 7591).
func (s *Server) RegisterOauthClient(w http.ResponseWriter, r *http.Request) {
	if !s.oauthReady(w) {
		return
	}

	var body OAuthClientRegistration

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOAuthBody)).Decode(&body); err != nil {
		status := http.StatusBadRequest

		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}

		oauthJSON(w, status, OAuthError{Error: oauth.CodeInvalidClientMetadata})

		return
	}

	c, err := s.oauth.Register(r.Context(), oauth.RegisterRequest{
		ClientName: deref(
			body.ClientName,
		),
		RedirectURIs:  body.RedirectUris,
		AuthMethod:    deref(body.TokenEndpointAuthMethod),
		GrantTypes:    deref2(body.GrantTypes),
		ResponseTypes: deref2(body.ResponseTypes),
	})
	if err != nil {
		writeOAuthError(w, r, err)

		return
	}

	oauthJSON(w, http.StatusCreated, OAuthClient{
		ClientId:                c.ID,
		ClientIdIssuedAt:        int(c.IssuedAt.Unix()),
		ClientName:              c.Name,
		RedirectUris:            c.RedirectURIs,
		TokenEndpointAuthMethod: OAuthClientTokenEndpointAuthMethodNone,
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
	})
}

// OauthAuthorize always answers 302: to the consent page, to the client with an error, or to the website's error page.
func (s *Server) OauthAuthorize(w http.ResponseWriter, r *http.Request, p OauthAuthorizeParams) {
	if !s.oauthReady(w) {
		return
	}

	loc := s.oauth.Authorize(r.Context(), oauth.AuthorizeParams{
		ResponseType: deref(p.ResponseType), ClientID: deref(p.ClientId), RedirectURI: deref(p.RedirectUri),
		CodeChallenge: deref(p.CodeChallenge), CodeChallengeMethod: deref(p.CodeChallengeMethod),
		State: deref(p.State), Scope: deref(p.Scope), Resource: deref(p.Resource),
	})

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", loc)
	w.WriteHeader(http.StatusFound)
}

// OauthToken is the token endpoint: a code or a refresh token for a new pair of tokens.
func (s *Server) OauthToken(w http.ResponseWriter, r *http.Request) {
	if !s.oauthReady(w) || !readForm(w, r) {
		return
	}

	f := r.PostForm
	tokens, err := s.oauth.Exchange(r.Context(), oauth.TokenRequest{
		GrantType: f.Get("grant_type"), Code: f.Get("code"), RedirectURI: f.Get("redirect_uri"),
		ClientID: f.Get("client_id"), CodeVerifier: f.Get("code_verifier"), RefreshToken: f.Get("refresh_token"),
		Scope: f.Get("scope"), Resource: f.Get("resource"),
	})
	if err != nil {
		writeOAuthError(w, r, err)

		return
	}

	oauthJSON(w, http.StatusOK, OAuthTokenResponse{
		AccessToken: tokens.AccessToken, TokenType: "Bearer", ExpiresIn: tokens.ExpiresIn,
		RefreshToken: tokens.RefreshToken, Scope: oauth.Scope,
	})
}

// OauthRevoke is RFC 7009: 200 for every token, known or not.
func (s *Server) OauthRevoke(w http.ResponseWriter, r *http.Request) {
	if !s.oauthReady(w) || !readForm(w, r) {
		return
	}

	if err := s.oauth.Revoke(r.Context(), r.PostForm.Get("token"), r.PostForm.Get("client_id")); err != nil {
		slog.ErrorContext(r.Context(), "oauth revoke failed", "err", err)
		oauthJSON(w, http.StatusServiceUnavailable, OAuthError{Error: oauth.CodeTemporarilyUnavailable})

		return
	}

	oauthJSON(w, http.StatusOK, struct{}{})
}

// oauthSession is the signed-in website user behind the consent routes.
func (s *Server) oauthSession(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	if !s.oauthReady(w) {
		return auth.Identity{}, false
	}

	return tokenCaller(w, r, true)
}

// writeConsentError maps the consent operations' failures to the project's error body.
func writeConsentError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, oauth.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no such request.")
	case errors.Is(err, oauth.ErrInactive):
		writeError(w, http.StatusForbidden, "account_inactive", "This account is not active.")
	case errors.Is(err, oauth.ErrNotSession):
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")
	default:
		slog.ErrorContext(r.Context(), "oauth consent failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// GetOauthRequest tells the consent page who is asking.
func (s *Server) GetOauthRequest(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	who, ok := s.oauthSession(w, r)
	if !ok {
		return
	}

	info, err := s.oauth.GetRequest(r.Context(), id, who)
	if err != nil {
		writeConsentError(w, r, err)

		return
	}

	writeTokenJSON(w, http.StatusOK, OAuthRequestInfo{
		ClientName: info.ClientName, RedirectHost: info.RedirectHost, Loopback: info.Loopback,
		Scope: OAuthRequestInfoScopeMcp, ExpiresAt: info.ExpiresAt.UTC().Truncate(time.Second),
	})
}

// ApproveOauthRequest records the user's yes; the page then sends the browser to redirect_to.
func (s *Server) ApproveOauthRequest(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	s.decide(w, r, id, s.approve)
}

// DenyOauthRequest records the user's no.
func (s *Server) DenyOauthRequest(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	s.decide(w, r, id, s.deny)
}

func (s *Server) approve(r *http.Request, id openapi_types.UUID, who auth.Identity) (string, error) {
	return s.oauth.Approve(r.Context(), id, who)
}

func (s *Server) deny(r *http.Request, id openapi_types.UUID, who auth.Identity) (string, error) {
	return s.oauth.Deny(r.Context(), id, who)
}

func (s *Server) decide(
	w http.ResponseWriter, r *http.Request, id openapi_types.UUID,
	do func(*http.Request, openapi_types.UUID, auth.Identity) (string, error),
) {
	who, ok := s.oauthSession(w, r)
	if !ok {
		return
	}

	to, err := do(r, id, who)
	if err != nil {
		writeConsentError(w, r, err)

		return
	}

	writeTokenJSON(w, http.StatusOK, OAuthRedirect{RedirectTo: to})
}
