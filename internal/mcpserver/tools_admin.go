package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// ToolListUnknownTerms is the one admin tool (v1-02). It is registered only on the admin server, which the HTTP
// handler serves only to an admin connected by OAuth (see wrap), and its handler checks the same rule again.
const ToolListUnknownTerms = "list_unknown_terms"

const (
	forbiddenMessage = "Forbidden."

	defaultTermsLimit = 50
	termsTimeout      = "5s" // statement timeout of the sample query
	maxTermRunes      = 120
	maxContextRunes   = 160
)

// emailMemoTTL is how long a user's stored email is remembered by the admin rule. Nothing in the code changes a stored
// email; the limit only keeps a manual change from being missed for long.
const emailMemoTTL = 10 * time.Minute

// maxEmailMemo bounds the memo; past it, expired entries go first and a full memo of live ones remembers nothing more.
const maxEmailMemo = 1000

// AdminCheck says whether the identity is an admin right now. A nil check means nobody is.
type AdminCheck func(ctx context.Context, id auth.Identity) bool

// AdminTermsService reads the queue of unknown terms with their samples. NewTermsReader implements it.
type AdminTermsService interface {
	// ListUnknownTerms returns up to limit terms (most frequent first), of one kind or, when kind is empty, of both.
	ListUnknownTerms(ctx context.Context, kind string, limit int) ([]UnknownTerm, error)
}

// UnknownTerm is one queued term. Its text and its samples are third-party text, as stored.
type UnknownTerm struct {
	Term     string
	Kind     string
	Count    int
	LastSeen time.Time
	Samples  []TermSample
}

// TermSample is one open job that contains a term: its id, its stored source object and a raw text window.
type TermSample struct {
	JobID   uuid.UUID
	Source  json.RawMessage
	Context string
}

// termOut and sampleOut are list_unknown_terms' answer (contracts/list_unknown_terms.md).
type termOut struct {
	Term     string      `json:"term"`
	Kind     string      `json:"kind"`
	Count    int         `json:"count"`
	LastSeen string      `json:"last_seen"`
	Samples  []sampleOut `json:"samples"`
}

type sampleOut struct {
	JobID   uuid.UUID `json:"job_id"`
	Source  sourceOut `json:"source"`
	Context string    `json:"context"`
}

type termsReader struct{ pool *pgxpool.Pool }

// AdminAccount is what the admin rule reads about an OAuth connection and its owner, in one read.
type AdminAccount struct {
	// Email is the owner's stored email.
	Email string
	// FactorConfirmed is whether the owner still has a confirmed second factor (a maintainer reset removes it).
	FactorConfirmed bool
	// GrantVerified is whether this connection was approved from a website session that had presented a current code.
	GrantVerified bool
}

// emailMemo remembers each user's stored email for the admin rule. The email only ever reaches the admin source,
// never a log.
type emailMemo struct {
	mu  sync.Mutex
	m   map[uuid.UUID]memoEmail
	now func() time.Time
}

type memoEmail struct {
	email string
	at    time.Time
}

// AdminToolNames lists the tools only the admin server registers. They are not in ToolNames.
func AdminToolNames() []string { return []string{ToolListUnknownTerms} }

func (e *emailMemo) get(id uuid.UUID) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	v, ok := e.m[id]

	return v.email, ok && e.now().Sub(v.at) < emailMemoTTL
}

func (e *emailMemo) put(id uuid.UUID, email string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := e.now()
	if len(e.m) >= maxEmailMemo {
		for k, v := range e.m {
			if now.Sub(v.at) >= emailMemoTTL {
				delete(e.m, k)
			}
		}
	}

	if _, known := e.m[id]; known || len(e.m) < maxEmailMemo {
		e.m[id] = memoEmail{email: email, at: now}
	}
}

// AdminOnOAuth builds Config.IsAdmin: true only for an active account connected by OAuth (never a personal access
// token) whose stored email the admin source accepts right now, whose connection was approved from a code-verified
// website session, and who still has a confirmed second factor. An MCP client has nowhere to type a code, so the factor
// is proved at approval and re-checked on every call. A users row exists only for a verified email, so the claims say
// so. Any failure answers false; the log never holds the email.
//
// The rule runs on every request, so it asks the database as little as it can without changing an answer (v1-76):
// once a user's stored email is known, a call whose email the admin source does not accept right now is false at once,
// the answer it would have reached after the database read. A listed admin still reads the account on every call, so a
// removed grant or second factor ends the access at once, and a removal from the admin list ends it with the source's
// own refresh, as before.
func AdminOnOAuth(
	admins auth.AdminSource,
	account func(ctx context.Context, id auth.Identity) (AdminAccount, error),
) func(ctx context.Context, id auth.Identity) bool {
	memo := &emailMemo{m: map[uuid.UUID]memoEmail{}, now: time.Now}

	return func(ctx context.Context, id auth.Identity) bool {
		if admins == nil || account == nil || !activeOAuth(id) {
			return false
		}

		if email, known := memo.get(id.UserID); known && !listed(ctx, admins, email) {
			return false
		}

		acct, err := account(ctx, id)
		if err != nil {
			slog.ErrorContext(ctx, "mcp admin check: reading the account failed", "err", err)

			return false
		}

		memo.put(id.UserID, acct.Email)

		return acct.GrantVerified && acct.FactorConfirmed && listed(ctx, admins, acct.Email)
	}
}

// activeOAuth is an active account's OAuth connection with a known owner: the only caller the rule can accept.
func activeOAuth(id auth.Identity) bool {
	return id.OAuth && id.Status == auth.StatusActive && id.UserID != uuid.Nil
}

// listed asks the admin source about a stored email; a source error is no, with a log that has no email.
func listed(ctx context.Context, admins auth.AdminSource, email string) bool {
	ok, err := admins.IsAdmin(ctx, auth.Claims{Email: email, EmailVerified: true})
	if err != nil {
		slog.ErrorContext(ctx, "mcp admin check failed", "err", err)

		return false
	}

	return ok
}

// registerAdminTools adds the admin tools to server. Without a terms service there is nothing to register.
func registerAdminTools(server *mcp.Server, svc *Services, isAdmin AdminCheck) {
	if svc == nil || svc.AdminTerms == nil {
		return
	}

	raw, err := advertisedSchema("mcp/list_unknown_terms.input")
	if err != nil {
		// unreachable: a test lists every tool
		panic("mcpserver: embedded input schema is unusable: list_unknown_terms")
	}

	t := &tools{svc: *svc, now: time.Now, isAdmin: isAdmin}

	server.AddTool(&mcp.Tool{
		Name: ToolListUnknownTerms, InputSchema: raw, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Admin only. List terms the parser could not resolve (unknown locations and skill terms), most " +
			"frequent first, each with up to 3 sample contexts from open jobs." + untrustedNote,
	}, requireAdmin(isAdmin, t.wrap(ToolListUnknownTerms, t.listUnknownTerms)))
}

// requireAdmin runs next only when the caller is an admin right now, checked on this call, before anything else
// (arguments, services): the tool list is per request, but a call is refused on its own account.
func requireAdmin(isAdmin AdminCheck, next mcp.ToolHandler) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, ok := auth.FromContext(ctx)
		if !ok || isAdmin == nil || !isAdmin(ctx, id) {
			return failure(forbiddenMessage), nil
		}

		return next(ctx, req)
	}
}

func (t *tools) listUnknownTerms(ctx context.Context, _ uuid.UUID, args json.RawMessage) (result, error) {
	var in struct {
		Kind  string `json:"kind"`
		Limit int    `json:"limit"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return result{}, &toolError{invalidArgsMessage}
	}

	if in.Limit == 0 {
		in.Limit = defaultTermsLimit
	}

	terms, err := t.svc.AdminTerms.ListUnknownTerms(ctx, in.Kind, in.Limit)
	if err != nil {
		return result{}, fmt.Errorf("list unknown terms: %w", err)
	}

	out := make([]termOut, 0, len(terms))

	for _, term := range terms {
		out = append(out, toTermOut(term))
	}

	return result{data: struct {
		Terms []termOut `json:"terms"`
	}{out}}, nil
}

// toTermOut cleans and bounds the third-party text of a term and its samples, and drops a sample whose source is
// not complete (the rule of every job-shaped answer).
func toTermOut(term UnknownTerm) termOut {
	out := termOut{
		Term: truncateRunes(cleanText(term.Term), maxTermRunes), Kind: term.Kind, Count: term.Count,
		LastSeen: term.LastSeen.UTC().Format(time.RFC3339), Samples: []sampleOut{},
	}

	for _, s := range term.Samples {
		if src, ok := completeSource(s.Source); ok {
			out.Samples = append(out.Samples, sampleOut{
				JobID: s.JobID, Source: src, Context: truncateRunes(cleanText(s.Context), maxContextRunes),
			})
		}
	}

	return out
}

// cleanText turns every control character (newlines and NUL included) into a space and collapses whitespace runs, so
// job text cannot carry a line of its own into the answer.
func cleanText(s string) string {
	s = strings.ToValidUTF8(s, "")

	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, s)), " ")
}

// NewTermsReader reads the unknown terms and their samples from the database: one read-only transaction under a
// short statement timeout, so the lookup over job text cannot hold the database.
func NewTermsReader(pool *pgxpool.Pool) AdminTermsService { return termsReader{pool: pool} }

func (r termsReader) ListUnknownTerms(ctx context.Context, kind string, limit int) ([]UnknownTerm, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // read-only: nothing to commit

	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout = '"+termsTimeout+"'"); err != nil {
		return nil, fmt.Errorf("set timeout: %w", err)
	}

	rows, err := store.New(tx).ListUnknownTermsWithSamples(ctx, store.ListUnknownTermsWithSamplesParams{
		Kind: pgtype.Text{
			String: kind,
			Valid:  kind != "",
		},
		Lim: int32(limit), //nolint:gosec // the schema bounds it to 1..100
	})
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}

	return groupTerms(rows), nil
}

// groupTerms folds the one-row-per-sample result back into terms, in the query's order.
func groupTerms(rows []store.ListUnknownTermsWithSamplesRow) []UnknownTerm {
	var terms []UnknownTerm

	for _, row := range rows {
		if n := len(terms); n == 0 || terms[n-1].Term != row.Term || terms[n-1].Kind != row.Kind {
			terms = append(terms, UnknownTerm{
				Term: row.Term, Kind: row.Kind, Count: int(row.Count), LastSeen: row.LastSeenAt.Time,
			})
		}

		if row.JobID.Valid {
			last := &terms[len(terms)-1]
			last.Samples = append(
				last.Samples,
				TermSample{JobID: row.JobID.Bytes, Source: row.Source, Context: row.Context},
			)
		}
	}

	return terms
}
