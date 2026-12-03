// Package ingest turns adapter output and curated data into the fields the
// store persists. This file (upsert.go, WP08 T045-T047) owns the write
// path: deciding whether a posting is new, unchanged or changed, writing
// it and its attribution together, and counting and explaining whatever it
// refuses to store.
//
// Two properties matter more than anything else here (FR-010, NFR-009,
// C-007):
//
//   - A second run changes nothing that has not changed at the source. The
//     unchanged path calls store.Queries.MarkJobSeen and NOTHING else --
//     never UpsertJobByURL, even when the values it would write happen to
//     be identical, because that call is still a write every consumer of
//     "what changed today" would have to discount (WP01's own comment on
//     MarkJobSeen).
//   - No posting is ever stored without complete attribution. The job row
//     and its job_features row are written in one transaction, so a
//     failure between them leaves neither, never a posting with no
//     attribution at all.
package ingest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Outcome values describe what happened to one posting, reported back so
// a caller (WP09's run loop) can accumulate the run record's counts
// without re-deriving them from the stored row (T045 step 4).
const (
	// OutcomeStored is a posting never seen at this URL before.
	OutcomeStored Outcome = "stored"
	// OutcomeUpdated is an existing, open posting whose fingerprint
	// changed.
	OutcomeUpdated Outcome = "updated"
	// OutcomeReopened is an existing, CLOSED posting republished at the
	// same URL -- reported distinctly from OutcomeUpdated because WP01's
	// UpsertJobByURL performs the actual reopen and this is where that
	// behaviour reaches the rest of the system (FR-013 scenario 6).
	OutcomeReopened Outcome = "reopened"
	// OutcomeUnchanged is an existing, open posting whose fingerprint
	// matches: only its last-seen moment and miss count advanced.
	OutcomeUnchanged Outcome = "unchanged"
	// OutcomeRejected is a posting that never reached the database --
	// counted and explained, never a silent drop (FR-025).
	OutcomeRejected Outcome = "rejected"
)

// DB is the narrow interface Upsert needs: able to run the read-only
// lookup directly, and to open a transaction for the write pair. A
// *pgxpool.Pool (and a *pgx.Conn) both satisfy it already -- this package
// never adds a query of its own, so it never needs more of either
// (internal/store/** is WP01's).
type DB interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Outcome is what happened to one posting; see the OutcomeXxx constants.
type Outcome string

// Rejection names one posting refused storage, and why -- built either by
// this package (T045 step 5, T046 step 4) or by an adapter's own List call
// (via RejectAdapter), so a caller treats both sources of rejection
// identically.
type Rejection struct {
	Source     string
	ExternalID string
	URL        string
	Reason     string
}

// Result is one posting's outcome.
type Result struct {
	URL       string
	JobID     pgtype.UUID
	Outcome   Outcome
	Rejection *Rejection // non-nil only when Outcome == OutcomeRejected
}

// fingerprintInput is the canonical, deterministic payload content_hash is
// computed over: every source-derived field that, if it changed, means the
// posting itself changed (T045 step 1).
//
// retrieved_at is deliberately EXCLUDED even though it lives on the stored
// attribution object: it is this run's own clock, never the source's, and
// every run sets a new one even when nothing at the source moved.
// Including it would make an unchanged posting's fingerprint differ on
// every single run, which is precisely the "upsert that rewrites every row"
// failure this file exists to prevent (FR-010, NFR-009) -- so changing this
// struct's field set is a decision that silently changes what "unchanged"
// means, and must not be made without re-reading this comment.
type fingerprintInput struct {
	Title             string `json:"title"`
	Summary           string `json:"summary"`
	PostedAt          string `json:"posted_at"`
	ExternalID        string `json:"external_id"`
	AttributionName   string `json:"attribution_name"`
	AttributionType   string `json:"attribution_type"`
	AttributionURL    string `json:"attribution_url"`
	AttributionCredit string `json:"attribution_credit"`
}

// preparedPosting is everything Upsert needs to decide and write, derived
// once up front so the decision (unchanged vs. write) and the write itself
// never recompute it.
type preparedPosting struct {
	url         string
	title       string
	summary     string
	fingerprint string
	attribution SourceV1
}

// preparePosting validates raw's URL, builds its attribution and computes
// its fingerprint. ok is false when the posting is refused (result then
// carries the rejection) or when the call itself cannot proceed (err then
// names why, e.g. an unconfigured source).
func preparePosting(
	v *schema.Validator, raw source.RawJob, lim source.Limits,
) (prepared preparedPosting, result Result, ok bool, err error) {
	rawURL := strings.TrimSpace(raw.URL)
	if rawURL == "" {
		return preparedPosting{}, reject(raw, "posting has no url"), false, nil
	}
	if _, parseErr := url.ParseRequestURI(rawURL); parseErr != nil {
		return preparedPosting{}, reject(raw, fmt.Sprintf("url is unparseable: %v", parseErr)), false, nil
	}

	sourceLimit, found := lim.Lookup(raw.SourceKey)
	if !found {
		return preparedPosting{}, Result{}, false, fmt.Errorf(
			"ingest: upsert %s: source %q is not configured in sources/limits.yaml", rawURL, raw.SourceKey)
	}

	attribution, buildErr := BuildAttribution(v, raw, sourceLimit)
	if buildErr != nil {
		return preparedPosting{}, reject(raw, buildErr.Error()), false, nil
	}

	title := CapTitle(strings.TrimSpace(raw.Title), source.MaxTitleChars)
	summary := Excerpt(raw.RawDescription, lim.Run.ExcerptMaxChars)
	fp := fingerprint(title, summary, raw.PostedAt, raw.ExternalID, attribution)
	return preparedPosting{url: rawURL, title: title, summary: summary, fingerprint: fp, attribution: attribution},
		Result{}, true, nil
}

// lookupExisting reads a posting by URL, reporting absence as (zero value,
// false, nil) rather than an error -- "no row yet" is the normal case for a
// posting never seen before, not a failure.
func lookupExisting(ctx context.Context, q *store.Queries, rawURL string) (store.Job, bool, error) {
	existing, err := q.GetJobByURL(ctx, rawURL)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return store.Job{}, false, nil
		}
		return store.Job{}, false, fmt.Errorf("ingest: upsert %s: read existing: %w", rawURL, err)
	}
	return existing, true, nil
}

// isUnchanged reports whether existing is open with a fingerprint matching
// fp -- the only condition under which Upsert may take the MarkJobSeen-only
// path (FR-010). A closed posting at the same fingerprint is NOT unchanged:
// it still needs the write path to reopen (T048 point 6).
func isUnchanged(existing store.Job, exists bool, fp string) bool {
	return exists && existing.Status == "open" && existing.ContentHash.Valid && existing.ContentHash.String == fp
}

// Upsert stores one posting: new, unchanged, changed or reopened, with its
// complete attribution, or refuses it with a named reason. companyID is the
// posting's company -- for an ATS source, the curated company the caller
// already fetched; for a job board, the discovered employer -- computed by
// the caller via CompanyID or RecordBoardEmployer (WP07); this function
// never derives or invents one (data-model.md "jobs").
func Upsert(
	ctx context.Context, db DB, v *schema.Validator, companyID pgtype.UUID, raw source.RawJob, lim source.Limits,
) (Result, error) {
	p, rejected, ok, err := preparePosting(v, raw, lim)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return rejected, nil
	}

	q := store.New(db)
	existing, exists, err := lookupExisting(ctx, q, p.url)
	if err != nil {
		return Result{}, err
	}

	if isUnchanged(existing, exists, p.fingerprint) {
		if err := q.MarkJobSeen(ctx, p.url); err != nil {
			return Result{}, fmt.Errorf("ingest: upsert %s: mark seen: %w", p.url, err)
		}
		return Result{URL: p.url, JobID: existing.ID, Outcome: OutcomeUnchanged}, nil
	}

	writeFeatures := !exists || existing.Source == raw.SourceKey
	return writeChanged(ctx, db, companyID, raw, p.url, p.title, p.summary, p.fingerprint, p.attribution, writeFeatures)
}

// writeChanged performs the new-or-changed-or-reopened write: the job row
// and its features row, in one transaction, so a failure between them
// leaves no posting without attribution (T046 step 3; C-007). writeFeatures
// is false only when an existing row's stored source differs from this
// reply's -- UpsertJobFeatures replaces sources_json wholesale, while
// UpsertJobByURL keeps the first-seen jobs.source, so writing it here would
// make the two disagree (T046 step 2b, found during WP01's review).
func writeChanged(
	ctx context.Context, db DB, companyID pgtype.UUID, raw source.RawJob, rawURL, title, summary, fp string,
	attribution SourceV1, writeFeatures bool,
) (Result, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: begin: %w", rawURL, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once Commit has succeeded

	txq := store.New(tx) // tx itself satisfies store.DBTX; no pool-wrapping needed
	row, err := txq.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
		ID:          newJobID(),
		CompanyID:   companyID,
		Source:      raw.SourceKey,
		ExternalID:  optionalText(raw.ExternalID),
		Url:         rawURL,
		Title:       optionalText(title),
		Summary:     optionalText(summary),
		ContentHash: optionalText(fp),
		PostedAt:    optionalTimestamp(raw.PostedAt),
	})
	if err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: write job: %w", rawURL, err)
	}

	if writeFeatures {
		if err := writeFeaturesRow(ctx, txq, row.ID, rawURL, attribution); err != nil {
			return Result{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: commit: %w", rawURL, err)
	}
	return Result{URL: rawURL, JobID: row.ID, Outcome: writeOutcome(row)}, nil
}

// writeFeaturesRow marshals attribution and writes it as the job's
// sources_json, inside the caller's transaction.
func writeFeaturesRow(
	ctx context.Context, txq *store.Queries, jobID pgtype.UUID, rawURL string, attribution SourceV1,
) error {
	sourcesJSON, err := json.Marshal(attribution)
	if err != nil {
		return fmt.Errorf("ingest: upsert %s: marshal attribution: %w", rawURL, err)
	}
	if err := txq.UpsertJobFeatures(ctx, store.UpsertJobFeaturesParams{
		JobID: jobID, SourcesJson: sourcesJSON,
	}); err != nil {
		return fmt.Errorf("ingest: upsert %s: write features: %w", rawURL, err)
	}
	return nil
}

// writeOutcome classifies a completed write by what WP01's UpsertJobByURL
// reported: a fresh insert, a closed posting coming back, or an ordinary
// update to an already-open row.
func writeOutcome(row store.UpsertJobByURLRow) Outcome {
	switch {
	case row.Inserted:
		return OutcomeStored
	case row.Reopened:
		return OutcomeReopened
	default:
		return OutcomeUpdated
	}
}

// RejectAdapter converts one of an adapter's own Rejection values --
// reported by Source.List, never silently dropped (FR-025) -- into this
// package's Rejection, and logs it exactly the way a rejection this package
// raises itself is logged, so a caller (WP09's run loop) treats both
// sources of rejection identically (T047 step 1).
func RejectAdapter(sourceKey string, r source.Rejection) Rejection {
	rej := Rejection{Source: sourceKey, ExternalID: r.ExternalID, URL: r.URL, Reason: r.Reason}
	logRejection(rej)
	return rej
}

// reject builds a Result for a posting this package itself refuses, and
// logs it (T045 step 5, T046 step 4, T047).
func reject(raw source.RawJob, reason string) Result {
	rej := Rejection{Source: raw.SourceKey, ExternalID: raw.ExternalID, URL: raw.URL, Reason: reason}
	logRejection(rej)
	return Result{URL: raw.URL, Outcome: OutcomeRejected, Rejection: &rej}
}

// logRejection logs r once, naming the source, the posting's identity as
// far as it is known, and the reason -- never its description, title or
// any other untrusted content (C-006; T047 step 4).
func logRejection(r Rejection) {
	slog.Warn("ingest: posting rejected",
		"source", r.Source, "external_id", r.ExternalID, "url", r.URL, "reason", r.Reason)
}

// fingerprint hashes a deterministic serialisation of in's fields with
// SHA-256, returning a hex string stable for identical input (T045 step 2;
// never hashing a Go map directly, whose key order is not guaranteed).
func fingerprint(title, summary string, postedAt time.Time, externalID string, attribution SourceV1) string {
	in := fingerprintInput{
		Title:             title,
		Summary:           summary,
		PostedAt:          formatPostedAt(postedAt),
		ExternalID:        externalID,
		AttributionName:   attribution.Name,
		AttributionType:   attribution.Type,
		AttributionURL:    attribution.URL,
		AttributionCredit: attribution.Attribution,
	}
	// in is a struct of plain strings; Marshal cannot fail on it.
	b, _ := json.Marshal(in)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// formatPostedAt renders t as RFC 3339, or the empty string when t is the
// zero value -- "the source states no date" -- never substituting the
// collection moment.
func formatPostedAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// optionalText converts s to a valid pgtype.Text, or an explicitly invalid
// (NULL) one when s is empty, so an absent value is stored as SQL NULL
// rather than an empty string.
func optionalText(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

// optionalTimestamp converts t to a valid pgtype.Timestamptz, or an
// explicitly invalid (NULL) one when t is the zero value -- "the source
// states no date" -- never the moment this run collected the posting.
func optionalTimestamp(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t, Valid: true}
}

// newJobID returns a fresh random id for a posting that may turn out to be
// an insert or a conflict: WP01's UpsertJobByURL ignores this value on
// conflict (ON CONFLICT does not SET id), so passing a new one every call
// is always safe.
//
// Built from crypto/rand rather than github.com/google/uuid on purpose:
// that module is an indirect dependency, and importing it here would
// promote it to direct on the next `go mod tidy` -- editing go.mod, which
// WP03 owns as the mission's single writer of that file (the same
// reasoning internal/store/jobs_ingest_test.go's own newUUID documents,
// and internal/ingest/company.go's CompanyID). The version/variant bits
// are set only so a tool displaying the value sees something UUID-shaped;
// nothing depends on it.
func newJobID() pgtype.UUID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return pgtype.UUID{Bytes: b, Valid: true}
}
