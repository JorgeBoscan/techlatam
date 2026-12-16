// Package oauth is techlatam's OAuth 2.1 authorization server for MCP clients (mission v0-23). Clients register
// themselves (RFC 7591), the signed-in user approves on the website, and the client exchanges the one-time code
// (PKCE, S256 only) for a short-lived access token and a rotating refresh token. Each grant is one api_tokens
// row, so listing, revoking, deleting and exporting a connection reuse the personal-token paths.
//
// Nothing here makes an outbound request: every address comes from configuration or from a registered client,
// and a client's address is only ever put in a redirect for the user's browser to follow. Codes, tokens, verifiers
// and state are never logged; only hashes are stored.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Scope is the one scope there is: access to the MCP tools.
const Scope = auth.OAuthScope

// RefreshPrefix starts every refresh token, so a secret scanner can tell it from an access token (tlk_).
const RefreshPrefix = "tlr_"

// OAuth error codes (RFC 6749 §5.2, RFC 7591 §3.2.2, RFC 8707).
const (
	CodeInvalidRequest          = "invalid_request"
	CodeInvalidClient           = "invalid_client"
	CodeInvalidGrant            = "invalid_grant"
	CodeUnsupportedGrantType    = "unsupported_grant_type"
	CodeUnsupportedResponseType = "unsupported_response_type"
	CodeInvalidScope            = "invalid_scope"
	CodeInvalidTarget           = "invalid_target"
	CodeInvalidRedirectURI      = "invalid_redirect_uri"
	CodeInvalidClientMetadata   = "invalid_client_metadata"
	CodeTemporarilyUnavailable  = "temporarily_unavailable"
	CodeAccessDenied            = "access_denied"
)

const (
	maxRedirectLen = 2000
	maxState       = 1000
	maxClientName  = 100
	defaultName    = "MCP client"
	maxRedirects   = 5
	codeBytes      = 32
	clientIDBytes  = 16
	codeKey        = "code" // the response type, and the name of the authorization code parameter
	tokenKind      = "authorization_code"
	refreshKind    = "refresh_token"
)

// ErrNotFound means the request is unknown, expired, already decided or already used (one answer for all).
var ErrNotFound = errors.New("oauth: request not found")

// ErrInactive means the account is not active (waitlisted, paused or deleted), so it cannot approve.
var ErrInactive = errors.New("oauth: account not active")

// ErrNotSession means the caller did not sign in on the website: a personal token can never approve.
var ErrNotSession = errors.New("oauth: a website session is required")

// Error is an RFC 6749 error: the code is what the client sees, the description is for people.
type Error struct{ Code, Description string }

// Config holds the addresses and lifetimes. Every field is required (internal/config supplies the defaults).
type Config struct {
	APIURL, SiteURL, MCPURL                                     string
	AccessTTL, RefreshTTL, CodeTTL, RequestTTL, UnusedClientTTL time.Duration
	RegistrationsPerHour                                        int
}

// Service is the authorization server's logic. The HTTP layer in internal/httpapi is thin over it.
type Service struct {
	db  DB
	q   *store.Queries
	cfg Config
	now func() time.Time
	// factors reads the approving admin's second-factor state. Nil: an approval is never recorded as verified.
	factors auth.FactorStates
}

// DB is what the service needs from the database; *pgxpool.Pool implements it.
type DB interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// RegisterRequest is the RFC 7591 client metadata this server reads.
type RegisterRequest struct {
	ClientName    string
	RedirectURIs  []string
	AuthMethod    string
	GrantTypes    []string
	ResponseTypes []string
}

// Client is a registered client.
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	IssuedAt     time.Time
}

// AuthorizeParams are the authorize request's query values, as sent.
type AuthorizeParams struct {
	ResponseType, ClientID, RedirectURI, CodeChallenge, CodeChallengeMethod, State, Scope, Resource string
}

// RequestInfo is what the consent page shows.
type RequestInfo struct {
	ClientName   string
	RedirectHost string
	Loopback     bool
	Scope        string
	ExpiresAt    time.Time
}

func (e *Error) Error() string { return "oauth: " + e.Code }

func fail(code, description string) *Error { return &Error{Code: code, Description: description} }

// New builds a Service over the database.
func New(db DB, cfg Config) *Service {
	cfg.APIURL = strings.TrimRight(cfg.APIURL, "/")
	cfg.SiteURL = strings.TrimRight(cfg.SiteURL, "/")

	return &Service{db: db, q: store.New(db), cfg: cfg, now: time.Now}
}

// WithSecondFactor sets where Approve reads the approving admin's second-factor state, so an approval from a
// code-verified website session is recorded as such. Without it no approval is.
func (s *Service) WithSecondFactor(f auth.FactorStates) *Service {
	s.factors = f

	return s
}

// secondFactorVerified is whether who is an admin whose website session has presented a current code right now. A
// state that cannot be read is an error, never a yes.
func (s *Service) secondFactorVerified(ctx context.Context, who auth.Identity) (bool, error) {
	if !who.Admin || s.factors == nil {
		return false, nil
	}

	st, err := s.factors.State(ctx, who.UserID, who.SessionID)
	if err != nil {
		return false, fmt.Errorf("oauth: second-factor state: %w", err)
	}

	return st.State == auth.FactorVerified, nil
}

// Issuer is the authorization server's identifier: API_URL without a trailing slash.
func (s *Service) Issuer() string { return s.cfg.APIURL }

// AccessTTL is how long an access token lives, for the token response.
func (s *Service) accessSeconds() int { return int(s.cfg.AccessTTL / time.Second) }

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func randomString(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("oauth: random: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// isLoopbackHost reports whether host is the user's own computer: the only place a plain http address is allowed.
func isLoopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// validRedirect applies the redirect rules (FR-003): absolute, no fragment, no user info, at most 2000 characters,
// and https, or http only on the user's own computer. Custom schemes (some desktop apps use them) are refused in v0.
func validRedirect(raw string) bool {
	if len(raw) > maxRedirectLen || strings.Contains(raw, "#") {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.User != nil || u.Hostname() == "" {
		return false
	}

	switch u.Scheme {
	case "https":
		return true
	case "http":
		return isLoopbackHost(u.Hostname())
	default:
		return false
	}
}

// unreserved reports whether r is in the RFC 3986 unreserved set, the only characters a PKCE verifier may use.
func unreserved(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r)
}

// verifyPKCE checks an S256 challenge (RFC 7636): the verifier is 43 to 128 characters of the unreserved set.
func verifyPKCE(verifier, challenge string) bool {
	if n := len(
		verifier,
	); n < 43 || n > 128 ||
		strings.IndexFunc(verifier, func(r rune) bool { return !unreserved(r) }) >= 0 {
		return false
	}

	sum := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(sum[:])

	return subtle.ConstantTimeCompare([]byte(want), []byte(challenge)) == 1
}

// cleanName trims a client-controlled name, drops control, format and bidirectional characters, and caps it.
func cleanName(raw string) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}

		return r
	}, raw))

	if utf8.RuneCountInString(name) > maxClientName {
		name = string([]rune(name)[:maxClientName])
	}

	if name = strings.TrimSpace(name); name == "" {
		return defaultName
	}

	return name
}

func subsetOf(got []string, allowed ...string) bool {
	for _, g := range got {
		if !slices.Contains(allowed, g) {
			return false
		}
	}

	return true
}

func (r RegisterRequest) validate() *Error {
	if n := len(r.RedirectURIs); n < 1 || n > maxRedirects {
		return fail(CodeInvalidRedirectURI, "Give between 1 and 5 redirect addresses.")
	}

	for _, u := range r.RedirectURIs {
		if !validRedirect(u) {
			return fail(
				CodeInvalidRedirectURI,
				"A redirect address must be https, or http on localhost, with no fragment.",
			)
		}
	}

	if r.AuthMethod != "" && r.AuthMethod != "none" {
		return fail(CodeInvalidClientMetadata, "Only public clients are supported (token_endpoint_auth_method none).")
	}

	if !subsetOf(r.GrantTypes, tokenKind, refreshKind) || !subsetOf(r.ResponseTypes, codeKey) {
		return fail(
			CodeInvalidClientMetadata,
			"Only the authorization_code and refresh_token grants with response type code are supported.",
		)
	}

	return nil
}

// Register stores a new public client (RFC 7591), after pruning clients nobody used and refusing past the hourly cap.
func (s *Service) Register(ctx context.Context, req RegisterRequest) (Client, error) {
	if err := req.validate(); err != nil {
		return Client{}, err
	}

	now := s.now()
	cutoff := ts(now.Add(-s.cfg.UnusedClientTTL))

	if _, err := s.q.PruneUnusedOAuthClients(ctx, cutoff); err != nil {
		return Client{}, fmt.Errorf("oauth: prune clients: %w", err)
	}

	if err := s.q.PruneExpiredOAuthRequests(ctx, cutoff); err != nil {
		return Client{}, fmt.Errorf("oauth: prune requests: %w", err)
	}

	n, err := s.q.CountOAuthClientsSince(ctx, ts(now.Add(-time.Hour)))
	if err != nil {
		return Client{}, fmt.Errorf("oauth: count clients: %w", err)
	}

	if int(n) >= s.cfg.RegistrationsPerHour {
		return Client{}, fail(CodeTemporarilyUnavailable, "Too many registrations. Try again later.")
	}

	suffix, err := randomString(clientIDBytes)
	if err != nil {
		return Client{}, err
	}

	row, err := s.q.CreateOAuthClient(ctx, store.CreateOAuthClientParams{
		ID: "tlc_" + suffix, Name: cleanName(req.ClientName), RedirectUris: req.RedirectURIs,
	})
	if err != nil {
		return Client{}, fmt.Errorf("oauth: create client: %w", err)
	}

	return Client{ID: row.ID, Name: row.Name, RedirectURIs: row.RedirectUris, IssuedAt: row.CreatedAt.Time}, nil
}

// withQuery adds values to base, keeping the query it already has.
func withQuery(base string, add url.Values) string {
	u, err := url.Parse(base)
	if err != nil {
		return base // base is the client's registered address, validated at registration
	}

	q := u.Query()
	for k, v := range add {
		q[k] = v
	}

	u.RawQuery = q.Encode()

	return u.String()
}

func (s *Service) siteError(code string) string {
	return withQuery(s.cfg.SiteURL+"/oauth", url.Values{"error": {code}})
}

// clientError is the redirect for an error found after the client and its address are known to be genuine.
func (s *Service) clientError(redirectURI, state, code string) string {
	v := url.Values{"error": {code}, "iss": {s.cfg.APIURL}}
	if state != "" {
		v.Set("state", state)
	}

	return withQuery(redirectURI, v)
}

// paramsError names the first thing wrong with the parameters other than the client and its address, or "".
func (s *Service) paramsError(p AuthorizeParams) string {
	switch {
	case p.ResponseType != codeKey:
		return CodeUnsupportedResponseType
	case p.CodeChallenge == "" || p.CodeChallengeMethod != "S256" || len(p.State) > maxState:
		return CodeInvalidRequest
	case p.Scope != "" && p.Scope != Scope:
		return CodeInvalidScope
	case p.Resource != "" && p.Resource != s.cfg.MCPURL:
		return CodeInvalidTarget
	default:
		return ""
	}
}

// Authorize answers where to send the browser, always (research R4). An unknown client or an address that is not
// exactly one the client registered goes to the website's error page and never to the client; any other problem
// goes to the registered address with error, state and iss; a valid request goes to the consent page.
func (s *Service) Authorize(ctx context.Context, p AuthorizeParams) string {
	client, err := s.q.GetOAuthClient(ctx, p.ClientID)
	if err != nil || !slices.Contains(client.RedirectUris, p.RedirectURI) {
		return s.siteError(CodeInvalidRequest)
	}

	if code := s.paramsError(p); code != "" {
		return s.clientError(p.RedirectURI, p.State, code)
	}

	id := uuid.New()

	err = s.q.CreateOAuthRequest(ctx, store.CreateOAuthRequestParams{
		ID: pgUUID(id), ClientID: client.ID, RedirectUri: p.RedirectURI, CodeChallenge: p.CodeChallenge,
		State: text(p.State), Scope: Scope, Resource: s.cfg.MCPURL, ExpiresAt: ts(s.now().Add(s.cfg.RequestTTL)),
	})
	if err != nil {
		return s.siteError("server_error")
	}

	return withQuery(s.cfg.SiteURL+"/oauth", url.Values{"request": {id.String()}})
}

// requireActiveSession refuses anyone but an active account signed in on the website.
func requireActiveSession(id auth.Identity) error {
	if id.Method != auth.MethodSession {
		return ErrNotSession
	}

	if id.Status != auth.StatusActive {
		return ErrInactive
	}

	return nil
}

// GetRequest returns what the consent page shows for a pending request.
func (s *Service) GetRequest(ctx context.Context, id uuid.UUID, who auth.Identity) (RequestInfo, error) {
	if err := requireActiveSession(who); err != nil {
		return RequestInfo{}, err
	}

	row, err := s.q.GetPendingOAuthRequest(ctx, store.GetPendingOAuthRequestParams{
		ID: pgUUID(id), ExpiresAt: ts(s.now()),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return RequestInfo{}, ErrNotFound
	}

	if err != nil {
		return RequestInfo{}, fmt.Errorf("oauth: get request: %w", err)
	}

	host := ""
	if u, perr := url.Parse(row.RedirectUri); perr == nil {
		host = u.Hostname()
	}

	return RequestInfo{
		ClientName: row.ClientName, RedirectHost: host, Loopback: isLoopbackHost(host), Scope: row.Scope,
		ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

// Approve records the user's yes and returns the client's redirect with a one-time code. A request is decided once.
func (s *Service) Approve(ctx context.Context, id uuid.UUID, who auth.Identity) (string, error) {
	if err := requireActiveSession(who); err != nil {
		return "", err
	}

	code, err := randomString(codeBytes)
	if err != nil {
		return "", err
	}

	verified, err := s.secondFactorVerified(ctx, who)
	if err != nil {
		return "", err
	}

	now := s.now()

	row, err := s.q.ApproveOAuthRequest(ctx, store.ApproveOAuthRequestParams{
		ID: pgUUID(id), UserID: pgUUID(who.UserID), CodeHash: text(auth.HashToken(code)),
		CodeExpiresAt: ts(now.Add(s.cfg.CodeTTL)), ExpiresAt: ts(now), SecondFactorVerified: verified,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("oauth: approve: %w", err)
	}

	v := url.Values{codeKey: {code}, "iss": {s.cfg.APIURL}}
	if row.State.Valid {
		v.Set("state", row.State.String)
	}

	return withQuery(row.RedirectUri, v), nil
}

// Deny records the user's no and returns the client's redirect with access_denied.
func (s *Service) Deny(ctx context.Context, id uuid.UUID, who auth.Identity) (string, error) {
	if err := requireActiveSession(who); err != nil {
		return "", err
	}

	row, err := s.q.DenyOAuthRequest(ctx, store.DenyOAuthRequestParams{ID: pgUUID(id), DeniedAt: ts(s.now())})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("oauth: deny: %w", err)
	}

	return s.clientError(row.RedirectUri, row.State.String, CodeAccessDenied), nil
}
