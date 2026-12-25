package settings

// The refresh service (FR-017, FR-018, FR-021): read the token, fetch the
// settings files of the one configured data repo, then activate them. The CLI
// and the admin endpoint both call Run, so they cannot differ.
//
// Nothing here names an HTTP client: the fetch is github.New's, which holds the
// outbound allowlist (internal/settings/github).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/settings/github"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// RefreshTimeout is the whole refresh's limit (NFR-002); the fetch has its own, shorter one.
	RefreshTimeout = 30 * time.Second
	// FailureAuditTimeout bounds the write of a failure row, which must happen after the refresh's own deadline
	// passed. A caller that sets Refresher.Timeout leaves room for it.
	FailureAuditTimeout = 5 * time.Second
	refreshAction       = "settings.refresh"
)

var (
	// ErrFetch means the settings files could not be read from the data repo. Errors that wrap it carry a fixed
	// class (the github package's) and nothing from the request, the response or the token.
	ErrFetch = errors.New("settings: the data repository could not be read")
	// ErrTokenMissing means there is no token to read the repo with (a local one or a parameter name).
	ErrTokenMissing = fmt.Errorf("%w: the settings token is missing", ErrFetch)
)

// FetchFunc reads ref of repo with token and returns its settings files and the commit they came from.
type FetchFunc func(ctx context.Context, token, repo, ref string) (files fs.FS, commit string, err error)

// Actor is who started a refresh: a signed-in admin (UserID) or an operator at
// a terminal (CLI, the operating-system user).
type Actor struct {
	UserID string
	CLI    string
}

// Refresher runs refreshes. Token, when set, is used as it is (local runs);
// otherwise ReadParam reads TokenParam on every run, with no caching (R-4).
type Refresher struct {
	Store      *Store
	Pool       *pgxpool.Pool // for the audit row of a failure before activation
	Repo, Ref  string
	Token      string
	TokenParam string
	ReadParam  func(ctx context.Context, name string) (string, error)
	Fetch      FetchFunc     // nil: the GitHub fetch
	Timeout    time.Duration // zero: RefreshTimeout
}

// String is the audit actor: "user:<id>" or "cli:<name>".
func (a Actor) String() string {
	if a.UserID != "" {
		return "user:" + a.UserID
	}
	return "cli:" + a.CLI
}

// Run fetches and activates. A failure before the set is in hand is audited here
// as outcome failed; a bad set is audited by the store. The old set stays
// active on every failure.
func (r *Refresher) Run(ctx context.Context, actor Actor) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, cmpOr(r.Timeout, RefreshTimeout))
	defer cancel()

	token, err := r.token(ctx)
	if err != nil {
		return r.fail(ctx, actor, err)
	}
	fetch := r.Fetch
	if fetch == nil {
		fetch = func(ctx context.Context, token, repo, ref string) (fs.FS, string, error) {
			return github.New(token).Fetch(ctx, repo, ref)
		}
	}
	files, commit, err := fetch(ctx, token, r.Repo, r.Ref)
	if err != nil {
		return r.fail(ctx, actor, fetchClass(ctx, err))
	}
	return r.Store.Activate(ctx, files, "github:"+commit, actor.String(), refreshAction)
}

func cmpOr(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}

// token is the local token, or the parameter's value read now. The cause of a
// failed read is dropped: it can quote the parameter's value.
func (r *Refresher) token(ctx context.Context) (string, error) {
	if t := strings.TrimSpace(r.Token); t != "" {
		return t, nil
	}
	if r.TokenParam == "" || r.ReadParam == nil {
		return "", ErrTokenMissing
	}
	value, err := r.ReadParam(ctx, r.TokenParam)
	if t := strings.TrimSpace(value); err != nil || t == "" {
		return "", ErrTokenMissing
	}
	return strings.TrimSpace(value), nil
}

// fetchClass reduces any fetch error to one of the fixed classes, so that
// nothing the error says (a URL, the token) goes any further.
func fetchClass(ctx context.Context, err error) error {
	for _, class := range []error{
		github.ErrUnreachable, github.ErrAuth, github.ErrTimeout, github.ErrTooLarge, github.ErrUpstream,
	} {
		if errors.Is(err, class) {
			return fmt.Errorf("%w: %w", ErrFetch, class)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrFetch, github.ErrTimeout)
	}
	return ErrFetch
}

// fail writes the audit row of an attempt that never reached validation, on a
// context of its own (the refresh's may have run out), and returns cause. Like
// the store's rows it carries the actor text only: an HTTP actor reads "user:<id>".
func (r *Refresher) fail(ctx context.Context, actor Actor, cause error) (Result, error) {
	res := Result{Outcome: OutcomeFailed, Origin: "github:" + r.Ref, UnusedJobIDs: []string{}}
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), FailureAuditTimeout)
	defer cancel()
	if err := r.writeFailure(actx, actor, res, cause.Error()); err != nil {
		return res, fmt.Errorf("%w\nthe refresh also failed: %w", err, cause)
	}
	return res, cause
}

func (r *Refresher) writeFailure(ctx context.Context, actor Actor, res Result, summary string) error {
	detail, err := json.Marshal(
		auditDetail{Outcome: res.Outcome, UnusedJobIDs: res.UnusedJobIDs, ErrorSummary: summary},
	)
	if err != nil {
		return fmt.Errorf("settings: encoding the audit details: %w", err)
	}
	_, err = store.New(r.Pool).InsertSettingsAudit(ctx, store.InsertSettingsAuditParams{
		AdminUserID: actorUserID(actor.String()), Actor: actor.String(), Action: refreshAction,
		TargetID: pgtype.Text{String: res.Origin, Valid: true}, Reason: res.Outcome, DetailsJson: detail,
	})
	if err != nil {
		return fmt.Errorf("settings: writing the audit row: %w", err)
	}
	return nil
}
