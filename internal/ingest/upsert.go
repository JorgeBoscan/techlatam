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
//
// Mission v0-03 adds a second meaning of "changed" (plan.md, Design 1). The
// fingerprint covers what the source sent: the old fields, and, when a parser
// is configured, the facts and a hash of the full text. The rule set version
// covers the rules. The same fingerprint with another version writes only the
// features row and marks the job seen, and the outcome stays "unchanged".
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
	"github.com/JorgeBoscan/techlatam/internal/settings"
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
	// Crashed is true when the job was stored with unknown features because
	// its parse crashed or gave a result that does not fit its schema. It is
	// stored with no rule set version, so the next run tries it again.
	Crashed bool
	// Skipped is true when a setting removed the job: it is stored with its
	// reason, hidden from users, and still counted by Outcome (stored,
	// updated, unchanged) and seen for closure. SkipReason is that reason.
	Skipped    bool
	SkipReason *settings.Reason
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
	// Location is the stored place text; absent when the source gave none, so such a job keeps its
	// fingerprint. Adding it rewrote every job with a place once, after deploy.
	Location string `json:"location,omitempty"`
	// Facts is left out entirely when no parser is configured, so a run
	// without one computes the same fingerprint as v0-02 and rewrites nothing.
	Facts *factsInput `json:"facts,omitempty"`
}

// preparedPosting is everything Upsert needs to decide and write, derived
// once up front so the decision (unchanged vs. write) and the write itself
// never recompute it.
type preparedPosting struct {
	url         string
	title       string
	summary     string
	location    string // jobs.location_text; empty when the source gave no place
	text        string // the full text; empty when no parser is configured
	fingerprint string
	attribution SourceV1
}

// posting is one write: which job, what it says, and which parts of it to
// write.
type posting struct {
	companyID     pgtype.UUID
	raw           source.RawJob
	p             preparedPosting
	writeFeatures bool        // false for a second source: UpsertJobByURL keeps the first jobs.source
	versionOnly   bool        // the fingerprint is unchanged: write the features row and mark the job seen
	existingID    pgtype.UUID // set with versionOnly
	knownID       pgtype.UUID // the job's id when it is already stored, for any outcome
	cfg           upsertConfig
}

// preparePosting validates raw's URL, builds its attribution and computes
// its fingerprint. ok is false when the posting is refused (result then
// carries the rejection) or when the call itself cannot proceed (err then
// names why, e.g. an unconfigured source).
func preparePosting(
	v *schema.Validator, raw source.RawJob, lim source.Limits, parsing Parsing,
) (prepared preparedPosting, result Result, ok bool, err error) {
	rawURL := strings.TrimSpace(raw.URL)
	if rawURL == "" {
		return preparedPosting{}, reject(raw, "posting has no url"), false, nil
	}
	if _, parseErr := url.ParseRequestURI(rawURL); parseErr != nil {
		// parseErr's text quotes the link: the reason says the error type only.
		return preparedPosting{}, reject(raw, "url is unparseable ("+errType(parseErr)+")"), false, nil
	}

	sourceLimit, found := lim.Lookup(raw.SourceKey)
	if !found {
		return preparedPosting{}, Result{}, false, fmt.Errorf(
			"ingest: upsert %s: source %q is not configured in the site settings", rawURL, raw.SourceKey)
	}

	attribution, buildErr := BuildAttribution(v, raw, sourceLimit)
	if buildErr != nil {
		return preparedPosting{}, reject(raw, buildErr.Error()), false, nil
	}

	title := CapTitle(strings.TrimSpace(raw.Title), source.MaxTitleChars)
	summary := Excerpt(raw.RawDescription, lim.Run.ExcerptMaxChars)
	var text string
	var facts *factsInput
	if parsing.active() {
		text = fullText(raw)
		facts = newFactsInput(raw.Facts, text)
	}
	location := locationText(raw.Facts.Locations)
	fp := fingerprint(title, summary, location, raw.PostedAt, raw.ExternalID, attribution, facts)
	return preparedPosting{
		url: rawURL, title: title, summary: summary, location: location, text: text, fingerprint: fp,
		attribution: attribution,
	}, Result{}, true, nil
}

// lookupExisting reads a posting by URL, reporting absence as (zero value,
// false, nil) rather than an error -- "no row yet" is the normal case for a
// posting never seen before, not a failure.
func lookupExisting(ctx context.Context, q *store.Queries, rawURL string) (store.Job, bool, error) {
	row, err := q.GetJobForUpsertByURL(ctx, rawURL)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return store.Job{}, false, nil
		}
		return store.Job{}, false, fmt.Errorf("ingest: upsert %s: read existing: %w", rawURL, err)
	}
	// only the columns the decision reads; the rest of the row stays in the database
	return store.Job{
		ID: row.ID, CompanyID: row.CompanyID, Source: row.Source, Url: row.Url, ContentHash: row.ContentHash,
		Status: row.Status, PostedAt: row.PostedAt, SkipReason: row.SkipReason, SettingsSetID: row.SettingsSetID,
	}, true, nil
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
//
// parsing is the zero value for a run that reads nothing (the v0-02
// behaviour). Otherwise the job's features and eligibility are written with
// it, and an unchanged job whose stored rule set version is out of date is
// written again, for its features only.
//
// opts carry the run's settings (WithSettings): with them every job is judged
// against the skip settings and stored with its verdict.
func Upsert(
	ctx context.Context, db DB, v *schema.Validator, companyID pgtype.UUID, raw source.RawJob, lim source.Limits,
	parsing Parsing, opts ...UpsertOption,
) (Result, error) {
	cfg := newUpsertConfig(opts)
	if err := parsing.check(); err != nil {
		return Result{}, err
	}
	raw = sanitizeRaw(raw)
	p, rejected, ok, err := preparePosting(v, raw, lim, parsing)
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

	w, firstSource := newPosting(companyID, raw, p, existing, exists, cfg)
	if isUnchanged(existing, exists, p.fingerprint) {
		if !firstSource || !parsing.active() || !versionStale(ctx, q, existing.ID, parsing.versionFor(cfg.setID)) {
			return markUnchanged(ctx, q, cfg, existing, raw, p)
		}
		w.versionOnly, w.existingID = true, existing.ID
	}
	return w.write(ctx, db, v, parsing)
}

// newPosting is the write plan for one posting. Only a job's first source writes
// its features (T046 step 2b); firstSource says whether this is it.
func newPosting(
	companyID pgtype.UUID, raw source.RawJob, p preparedPosting, existing store.Job, exists bool, cfg upsertConfig,
) (w posting, firstSource bool) {
	firstSource = !exists || existing.Source == raw.SourceKey
	w = posting{companyID: companyID, raw: raw, p: p, writeFeatures: firstSource, cfg: cfg}
	if exists {
		w.knownID = existing.ID
	}

	return w, firstSource
}

// markUnchanged is the unchanged-posting path: MarkJobSeen, and, only when the
// run has settings and the verdict may have moved, a rewrite of the verdict.
func markUnchanged(
	ctx context.Context, q *store.Queries, cfg upsertConfig, existing store.Job, raw source.RawJob, p preparedPosting,
) (Result, error) {
	res, err := markSeen(ctx, q, p.url, existing.ID)
	if err != nil || !cfg.active() || !cfg.needsRejudge(existing) {
		return res, err
	}
	return cfg.rejudgeUnchanged(ctx, q, existing, raw, p.title)
}

// markSeen is the unchanged-posting path: MarkJobSeen and nothing else.
func markSeen(ctx context.Context, q *store.Queries, rawURL string, id pgtype.UUID) (Result, error) {
	if err := q.MarkJobSeen(ctx, rawURL); err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: mark seen: %w", rawURL, err)
	}
	return Result{URL: rawURL, JobID: id, Outcome: OutcomeUnchanged}, nil
}

// versionStale reports whether the job's stored rule set version differs
// from current. No row, a null version (a crashed parse) and a read that
// fails all count as stale: writing again is the safe side.
func versionStale(ctx context.Context, q *store.Queries, jobID pgtype.UUID, current string) bool {
	stored, err := q.GetJobRulesVersion(ctx, jobID)
	return err != nil || !stored.Valid || stored.String != current
}

// effective resolves the posting's settings, or nil when the run has none.
func (w posting) effective(ctx context.Context, db DB) (*settings.Effective, error) {
	if !w.cfg.active() {
		return nil, nil //nolint:nilnil // nil means the run has no settings
	}
	e, err := w.cfg.effective(ctx, store.New(db), w.companyID, w.raw)
	if err != nil {
		return nil, fmt.Errorf("ingest: upsert %s: %w", w.p.url, err)
	}

	return &e, nil
}

// interpretPosting reads the posting with the job's settings and stamps the
// version that includes the settings set.
func (w posting) interpretPosting(v *schema.Validator, parsing Parsing, eff *settings.Effective) *interpreted {
	r := parsing.interpret(v, w.p.title, w.p.text, w.cfg.company, w.raw.Facts, settingsFor(eff)...)
	if r.version.Valid { // a crashed parse has none, so the next run tries it again
		r.version.String = parsing.versionFor(w.cfg.setID)
	}

	return &r
}

// write performs the write in one transaction, so a failure between the job
// row and its features row leaves no posting without attribution (T046 step
// 3; C-007), and the features and the places counted with them are never
// stored apart. The job is read before the transaction opens.
func (w posting) write(ctx context.Context, db DB, v *schema.Validator, parsing Parsing) (Result, error) {
	eff, err := w.effective(ctx, db)
	if err != nil {
		return Result{}, err
	}
	var read *interpreted
	if w.writeFeatures && parsing.active() {
		read = w.interpretPosting(v, parsing, eff)
	}
	vd, err := w.judge(ctx, db, eff, read)
	if err != nil {
		return Result{}, err
	}

	return w.commit(ctx, db, vd, read)
}

// commit writes the job, and its features row when this source owns it, in one transaction.
func (w posting) commit(ctx context.Context, db DB, vd verdict, read *interpreted) (Result, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: begin: %w", w.p.url, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once Commit has succeeded

	txq := store.New(tx) // tx itself satisfies store.DBTX; no pool-wrapping needed
	jobID, outcome := w.existingID, OutcomeUnchanged
	if w.versionOnly {
		err = w.markSeenWithVerdict(ctx, txq, vd)
	} else {
		jobID, outcome, err = w.writeJob(ctx, txq, vd)
	}
	if err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: write job: %w", w.p.url, err)
	}
	if w.writeFeatures {
		if err := writeFeaturesRow(ctx, txq, jobID, w.p.url, w.p.attribution, read); err != nil {
			return Result{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("ingest: upsert %s: commit: %w", w.p.url, err)
	}
	return Result{
		URL: w.p.url, JobID: jobID, Outcome: outcome, Crashed: read != nil && read.crashed,
		Skipped: vd.reason != nil, SkipReason: vd.reason,
	}, nil
}

// judge decides whether the settings skip this job. With no settings nothing is
// skipped. The eligibility is the one just read, or, when this write reads none
// (a second source, or no parser), the one already stored for the job.
func (w posting) judge(ctx context.Context, db DB, eff *settings.Effective, read *interpreted) (verdict, error) {
	if eff == nil {
		return verdict{}, nil
	}
	if read != nil {
		return w.cfg.judge(*eff, w.raw, w.p.title, read.facts)
	}
	var el eligibilityFacts
	if w.knownID.Valid {
		var err error
		if el, err = storedEligibility(ctx, store.New(db), w.knownID); err != nil {
			return verdict{}, err
		}
	}
	return w.cfg.judge(*eff, w.raw, w.p.title, el)
}

// markSeenWithVerdict is the versionOnly write: the job is marked seen, and its
// verdict is rewritten when the run has settings.
func (w posting) markSeenWithVerdict(ctx context.Context, txq *store.Queries, v verdict) error {
	if err := txq.MarkJobSeen(ctx, w.p.url); err != nil {
		return err
	}
	if !w.cfg.active() {
		return nil
	}
	return txq.SetJobSkip(ctx, store.SetJobSkipParams{ID: w.existingID, SettingsSetID: w.cfg.setID, SkipReason: v.json})
}

// writeJob writes the job row of a new, changed or reopened posting.
func (w posting) writeJob(ctx context.Context, txq *store.Queries, v verdict) (pgtype.UUID, Outcome, error) {
	row, err := txq.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
		ID:           newJobID(),
		CompanyID:    w.companyID,
		Source:       w.raw.SourceKey,
		ExternalID:   optionalText(w.raw.ExternalID),
		Url:          w.p.url,
		Title:        optionalText(w.p.title),
		Summary:      optionalText(w.p.summary),
		LocationText: optionalText(w.p.location),
		ContentHash:  optionalText(w.p.fingerprint),
		PostedAt:     optionalTimestamp(w.raw.PostedAt),
		SkipReason:   v.json, SettingsSetID: w.cfg.setID,
		Department: optionalText(w.raw.Facts.Department), Language: optionalText(w.raw.Facts.Language),
		EmployerID: optionalText(w.raw.EmployerID),
	})
	return row.ID, writeOutcome(row), err
}

// writeFeaturesRow writes the job's features row inside the caller's
// transaction. read is nil when no parser is configured: only the source
// object is written, as in v0-02. Otherwise everything one parse produced is
// written with it, and the places it could not resolve are counted in the
// same transaction.
func writeFeaturesRow(
	ctx context.Context, txq *store.Queries, jobID pgtype.UUID, rawURL string, attribution SourceV1, read *interpreted,
) error {
	sourcesJSON, err := json.Marshal(attribution)
	if err != nil {
		return fmt.Errorf("ingest: upsert %s: marshal attribution: %w", rawURL, err)
	}
	if read == nil {
		err = txq.UpsertJobFeatures(ctx, store.UpsertJobFeaturesParams{JobID: jobID, SourcesJson: sourcesJSON})
	} else {
		err = txq.UpsertJobFeaturesParsed(ctx, store.UpsertJobFeaturesParsedParams{
			JobID: jobID, FeaturesJson: read.features, EligibilityJson: read.eligibility,
			SourcesJson: sourcesJSON, RulesVersion: read.version,
		})
	}
	if err != nil {
		return fmt.Errorf("ingest: upsert %s: write features: %w", rawURL, err)
	}
	if read != nil && len(read.unresolved) > 0 {
		if err := txq.CountUnresolvedPlaces(ctx, read.unresolved); err != nil {
			return fmt.Errorf("ingest: upsert %s: count places: %w", rawURL, err)
		}
	}
	if read != nil && len(read.unknownSkills) > 0 {
		if err := txq.CountUnknownSkillTerms(ctx, read.unknownSkills); err != nil {
			return fmt.Errorf("ingest: upsert %s: count skill terms: %w", rawURL, err)
		}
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
		"source", r.Source, "external_id", logID(r.ExternalID), "url", logLink(r.URL), "reason", r.Reason)
}

// fingerprint hashes a deterministic serialisation of in's fields with
// SHA-256, returning a hex string stable for identical input (T045 step 2;
// never hashing a Go map directly, whose key order is not guaranteed).
func fingerprint(
	title, summary, location string, postedAt time.Time, externalID string, attribution SourceV1, facts *factsInput,
) string {
	in := fingerprintInput{
		Title:             title,
		Summary:           summary,
		Location:          location,
		PostedAt:          formatPostedAt(postedAt),
		ExternalID:        externalID,
		AttributionName:   attribution.Name,
		AttributionType:   attribution.Type,
		AttributionURL:    attribution.URL,
		AttributionCredit: attribution.Attribution,
		Facts:             facts,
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
