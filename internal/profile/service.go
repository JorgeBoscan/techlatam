package profile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	maxFields        = 50  // error.v1 allows this many pointers
	maxPointerLength = 200 // and this long each
)

// ErrNotFound means the user has no profile yet.
var ErrNotFound = errors.New("profile: not found")

// ErrInvalid means the request does not fit profile.v1. Fields holds JSON pointers, never values.
type ErrInvalid struct {
	Fields []string
	// Hint is a plain sentence that helps fix the fields (the allowed values), never request data. Often empty.
	Hint string
}

// ErrIncomplete means the profile that would be stored lacks required fields (RequiredPointers). Fields holds
// their JSON pointers, never values. Nothing was stored.
type ErrIncomplete struct{ Fields []string }

// ErrBlocked means the CV part differs while the cooldown runs and the correction window is closed.
type ErrBlocked struct{ NextAllowed time.Time }

// DB is what the service needs from the database: queries, and transactions for writes.
// *pgxpool.Pool implements it.
type DB interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Dates are the dates of the 30-day rule. They are nil until a CV part has been saved.
type Dates struct {
	UploadedAt, CorrectionUntil, NextAllowed *time.Time
}

// Result is a stored profile with its dates. CVBlocked is set only by SetProfile, when the CV
// part it carried differed and was left unchanged (preferences were still saved).
type Result struct {
	Profile   Document
	Dates     Dates
	CVBlocked bool
}

// Service reads and writes profiles. Every method acts on one user's profile only.
type Service struct {
	db       DB
	v        *schema.Validator
	clock    func() time.Time
	cooldown time.Duration
	window   time.Duration
	vocab    Vocabulary // nil: role families and seniority are not checked (WithVocabulary)
}

// limitsKey is the context key of WithLimits.
type limitsKey struct{}

// stored is a profile row as read, decoded.
type stored struct {
	cv        CV
	prefs     Prefs
	cvRaw     []byte
	prefsRaw  []byte
	state     State
	dates     Dates
	hasRow    bool
	updatedAt time.Time
}

// edit turns the stored profile into the one to save. It may refuse with ErrInvalid.
type edit func(cv CV, pr Prefs) (CV, Prefs, error)

// outcome is what the 30-day rule decided for one save.
type outcome struct {
	cv      CV     // the CV part to keep
	cvRaw   []byte // as stored
	dates   Dates
	changed bool // the CV part differs from the stored one and is accepted: history gets an entry
	blocked bool // the CV part differs and is refused; the stored one stays (only with keepOnBlock)
}

// saveOpts says how one save behaves.
type saveOpts struct {
	keepOnBlock bool   // a blocked CV part is left as stored instead of failing the call
	source      Source // recorded in profiles.source; empty keeps the stored one
	check       bool   // refuse a result that lacks required fields
	wire        bool   // the caller sent the preferences wire shape: name bad fields as it did
}

func (e *ErrInvalid) Error() string { return "profile: invalid request" }

func (e *ErrIncomplete) Error() string { return "profile: required fields are missing" }

func (e *ErrBlocked) Error() string { return "profile: CV change not allowed yet" }

// WithLimits makes the service apply the caller's CV cooldown and correction window (limits.Policy, ARCHITECTURE §16)
// instead of its configured ones. Only CVExempt exempts the caller (a zero cooldown alone does not): stored dates are
// ignored too. Callers that attach nothing get the configured values.
func WithLimits(ctx context.Context, l limits.Limits) context.Context {
	return context.WithValue(ctx, limitsKey{}, l)
}

// NewService builds a Service. cooldown and window come from configuration.
func NewService(db DB, v *schema.Validator, cooldown, window time.Duration) *Service {
	return &Service{db: db, v: v, clock: time.Now, cooldown: cooldown, window: window}
}

func readRow(row store.Profile) (stored, error) {
	st := stored{
		cvRaw: row.CvJson, prefsRaw: row.PrefsJson, hasRow: true, updatedAt: row.UpdatedAt.Time,
		dates: Dates{timeOf(row.CvUploadedAt), timeOf(row.CorrectionUntil), timeOf(row.NextCvUploadAt)},
	}
	st.state = State{
		HasCV: st.dates.UploadedAt != nil, UploadedAt: st.dates.UploadedAt,
		CorrectionUntil: st.dates.CorrectionUntil, NextAllowed: st.dates.NextAllowed,
	}

	if err := json.Unmarshal(row.CvJson, &st.cv); err != nil {
		return stored{}, errors.New("profile: stored CV part is unreadable")
	}

	if err := json.Unmarshal(row.PrefsJson, &st.prefs); err != nil {
		return stored{}, errors.New("profile: stored preferences are unreadable")
	}

	st.cv.Schema = SchemaVersion

	return st, nil
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}

	return &t.Time
}

func tsOf(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// load reads the profile row; with forUpdate it locks it for the transaction. No row is an empty profile.
func load(ctx context.Context, q *store.Queries, userID uuid.UUID, forUpdate bool) (stored, error) {
	id := pgtype.UUID{Bytes: userID, Valid: true}
	get := q.GetProfileState

	if forUpdate {
		get = q.GetProfileStateForUpdate
	}

	row, err := get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return stored{cv: CV{Schema: SchemaVersion}, cvRaw: []byte("{}"), prefsRaw: []byte("{}")}, nil
	}

	if err != nil {
		return stored{}, fmt.Errorf("profile: read: %w", err)
	}

	return readRow(row)
}

// Read returns the stored profile of one user, and false when there is none (an empty document then). It is the
// read the admin support view runs inside its own transaction (v1-61); it locks nothing.
func Read(ctx context.Context, q *store.Queries, userID uuid.UUID) (Document, bool, error) {
	st, err := load(ctx, q, userID, false)
	if err != nil {
		return Document{}, false, err
	}

	return st.result().Profile, st.hasRow, nil
}

func (st stored) result() Result {
	return Result{Profile: Document{CV: st.cv, Prefs: st.prefs}, Dates: st.dates}
}

// Get returns the user's profile and dates, or ErrNotFound when there is none.
func (s *Service) Get(ctx context.Context, userID uuid.UUID) (Result, error) {
	st, err := load(ctx, store.New(s.db), userID, false)
	if err != nil {
		return Result{}, err
	}

	if !st.hasRow {
		return Result{}, ErrNotFound
	}

	return st.result(), nil
}

// PutCV saves a profile.v1 document. Its CV part replaces the stored one, under the 30-day rule: a
// part that differs while blocked refuses the whole request, preferences included, and stores nothing.
// Preference fields in the body are saved; those it leaves out keep their stored values. The source is
// recorded; SourcePaste also refuses a result that lacks required fields (ErrIncomplete). SourceForm and an
// empty source do not, because the short form saves its first step alone; an empty source also leaves the stored
// source as it is (the Profile page's own save).
func (s *Service) PutCV(ctx context.Context, userID uuid.UUID, body json.RawMessage, src Source) (Result, error) {
	doc, sent, err := s.parse(body)
	if err != nil {
		return Result{}, err
	}

	return s.write(ctx, userID, saveOpts{source: src, check: src == SourcePaste},
		func(_ CV, pr Prefs) (CV, Prefs, error) { return doc.CV, pr.overlay(doc.Prefs, sent), nil })
}

// PreviewCV is the CV part a save of body would store: validated, in canonical form and with the role families and
// seniority outside the vocabulary dropped, as for a model's answer (WithVocabularyDrop). It reads and writes nothing,
// so a CV read that must not save (onboarding, F12) can answer with the part it would have saved.
func (s *Service) PreviewCV(ctx context.Context, body json.RawMessage) (CV, error) {
	doc, _, err := s.parse(body)
	if err != nil {
		return CV{}, err
	}

	cv, _ := canonicalizeClosedLists(doc.CV, doc.Prefs)
	cv.Schema = SchemaVersion

	return s.applyVocabulary(WithVocabularyDrop(ctx), stored{}, cv, identity)
}

// PutPreferences merges the body, in the preferences wire shape, over the stored profile. CV-part
// fields it carries count as a CV change only when they differ from the stored ones; a blocked
// change refuses the whole request.
func (s *Service) PutPreferences(ctx context.Context, userID uuid.UUID, body json.RawMessage) (Result, error) {
	wire, err := ParsePreferences(body)
	if err != nil {
		return Result{}, err
	}

	return s.write(ctx, userID, saveOpts{wire: true}, func(cv CV, pr Prefs) (CV, Prefs, error) {
		cv, pr, bad := wire.apply(cv, pr)
		if len(bad) > 0 {
			return cv, pr, &ErrInvalid{Fields: bad}
		}

		return cv, pr, s.validateWire(Document{CV: cv, Prefs: pr})
	})
}

// SetProfile saves a profile.v1 document the assistant sent. Like PutCV it replaces the CV part and
// overlays the preferences it carries on the stored ones, so a CV-only call keeps the saved preferences.
// The result must hold every required field (ErrIncomplete otherwise, nothing stored). The CV part
// follows the 30-day rule, but a blocked change does not fail the call: the CV part is left unchanged
// and Result.CVBlocked says so. The source is recorded as mcp.
func (s *Service) SetProfile(ctx context.Context, userID uuid.UUID, body json.RawMessage) (Result, error) {
	doc, sent, err := s.parse(body)
	if err != nil {
		return Result{}, err
	}

	return s.write(ctx, userID, saveOpts{keepOnBlock: true, source: SourceMCP, check: true},
		func(_ CV, pr Prefs) (CV, Prefs, error) { return doc.CV, pr.overlay(doc.Prefs, sent), nil })
}

// write runs one save in one transaction: the profile row and its history entry are stored together
// or not at all.
func (s *Service) write(ctx context.Context, userID uuid.UUID, o saveOpts, e edit) (Result, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("profile: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q := store.New(tx)

	st, err := load(ctx, q, userID, true)
	if err != nil {
		return Result{}, err
	}

	cv, pr, err := e(st.cv, st.prefs)
	if err != nil {
		return Result{}, err
	}

	cv, pr = canonicalizeClosedLists(cv, pr) // every write path, once, before the check and the store

	rename := identity
	if o.wire {
		rename = wirePointer
	}

	st.cv.RoleFamilies = canonicalRoleFamilies(st.cv.RoleFamilies) // compared in canonical form, never rewritten alone

	if cv, err = s.applyVocabulary(ctx, st, cv, rename); err != nil {
		return Result{}, err
	}

	res, err := s.save(ctx, q, userID, st, cv, pr, o)
	if err != nil {
		return Result{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("profile: commit: %w", err)
	}

	return res, nil
}

// canonicalizeClosedLists puts the work modes, the role families, the seniority and the salary period in their
// canonical form.
func canonicalizeClosedLists(cv CV, pr Prefs) (CV, Prefs) {
	pr.WorkModes = canonicalizeWorkModes(pr.WorkModes)
	cv.Seniority = CanonicalSeniority(cv.Seniority)
	cv.RoleFamilies = canonicalRoleFamilies(cv.RoleFamilies)

	if pr.MinSalary != nil {
		ms := *pr.MinSalary // a copy: the caller's value is never changed in place
		ms.Period = CanonicalPeriod(ms.Period)
		pr.MinSalary = &ms
	}

	return cv, pr
}

// decide applies the 30-day rule to the CV part the caller wants to save.
func (s *Service) decide(ctx context.Context, st stored, cv CV, keepOnBlock bool) (outcome, error) {
	cv.Schema = SchemaVersion
	out := outcome{cv: cv, cvRaw: st.cvRaw, dates: st.dates}

	if equalCV(st.cv, cv) {
		return out, nil
	}

	now := s.now()

	// A stored profile missing a required field counts as no CV yet: the save that completes it starts the window
	// and the cooldown, whatever the stored dates say (v0-36, maintainer).
	state := st.state
	if len(Missing(Document{CV: st.cv, Prefs: st.prefs})) > 0 {
		state = State{}
	}

	cooldown, window := s.cooldown, s.window

	if l, ok := ctx.Value(limitsKey{}).(limits.Limits); ok {
		cooldown, window = l.CVCooldown, l.CVCorrectionWindow

		if l.CVExempt { // exempt (limits.Policy): the stored dates do not apply
			state = State{}
		}
	}

	d := Decide(now, state, cooldown, window)

	switch {
	case !d.Allowed && !keepOnBlock:
		return outcome{}, &ErrBlocked{NextAllowed: d.NextAllowed.UTC()}
	case !d.Allowed:
		out.cv, out.blocked = st.cv, true
	default:
		out.changed, out.cvRaw = true, mustJSON(cv)

		if d.StartsCooldown {
			out.dates = Dates{UploadedAt: &now, CorrectionUntil: &d.CorrectionUntil, NextAllowed: &d.NextAllowed}
		}
	}

	return out, nil
}

// save applies the 30-day rule to the CV part and stores the outcome through q.
func (s *Service) save(
	ctx context.Context, q *store.Queries, userID uuid.UUID, st stored, cv CV, pr Prefs, o saveOpts,
) (Result, error) {
	out, err := s.decide(ctx, st, cv, o.keepOnBlock)
	if err != nil {
		return Result{}, err
	}

	// The check is on what would be stored (a blocked CV part stays the stored one), before any write.
	// A complete stored profile never becomes incomplete, whatever the path; a write over an incomplete one is checked
	// only when the path asks (paste, set_profile), so the form's step 1 and step 2 can save their halves.
	if o.check || len(Missing(Document{CV: st.cv, Prefs: st.prefs})) == 0 {
		if missing := Missing(Document{CV: out.cv, Prefs: pr}); len(missing) > 0 {
			return Result{}, &ErrIncomplete{Fields: missing}
		}
	}

	id := pgtype.UUID{Bytes: userID, Valid: true}

	err = q.UpsertProfile(ctx, store.UpsertProfileParams{
		UserID:          id,
		CvJson:          out.cvRaw,
		PrefsJson:       mustJSON(pr),
		SchemaVersion:   SchemaVersion,
		CvUploadedAt:    tsOf(out.dates.UploadedAt),
		CorrectionUntil: tsOf(out.dates.CorrectionUntil),
		NextCvUploadAt: tsOf(
			out.dates.NextAllowed,
		),
		Source: pgtype.Text{String: string(o.source), Valid: o.source != ""},
	})
	if err != nil {
		return Result{}, fmt.Errorf("profile: save: %w", err)
	}

	if out.changed {
		err = q.InsertProfileHistory(ctx, store.InsertProfileHistoryParams{
			ID: pgtype.UUID{
				Bytes: uuid.New(),
				Valid: true,
			},
			UserID:        id,
			CvJson:        out.cvRaw,
			SchemaVersion: SchemaVersion,
		})
		if err != nil {
			return Result{}, fmt.Errorf("profile: history: %w", err)
		}
	}

	return Result{Profile: Document{CV: out.cv, Prefs: pr}, Dates: out.dates, CVBlocked: out.blocked}, nil
}

// now is the clock at the precision the database keeps, so a stored date compares equal to the one used.
func (s *Service) now() time.Time { return s.clock().UTC().Truncate(time.Microsecond) }

// equalCV compares two CV parts as the typed value they decode to, so key order and empty-versus-missing
// lists do not count as a change.
func equalCV(a, b CV) bool {
	a.Schema, b.Schema = SchemaVersion, SchemaVersion

	return bytes.Equal(mustJSON(a), mustJSON(b))
}

// mustJSON marshals a plain struct of strings, numbers and slices, which cannot fail.
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("profile: marshal: " + err.Error()) // unreachable: no channel, func or cyclic value in these types
	}

	return b
}

// parse validates a profile.v1 body and decodes it. It also returns the body's top-level fields, so a
// caller can tell a field that was sent empty from one that was left out.
func (s *Service) parse(body []byte) (Document, map[string]any, error) {
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return Document{}, nil, &ErrInvalid{Fields: []string{""}}
	}

	sent, ok := payload.(map[string]any)
	if !ok {
		return Document{}, nil, &ErrInvalid{Fields: []string{""}}
	}

	// A top-level "$defs" is the schema's own definitions block, not profile data: website builds up to 0.6.3
	// sent it on every save (their generated type turned the keyword into a property). Dropped, not refused, so a
	// cached old client can still save; Document has no such field, so it is never stored.
	delete(sent, "$defs")

	fields, err := s.schemaFields(payload, identity)
	if err != nil {
		return Document{}, nil, err
	}

	if len(fields) > 0 {
		return Document{}, nil, invalid(fields)
	}

	var doc Document
	if err = json.Unmarshal(body, &doc); err != nil {
		return Document{}, nil, &ErrInvalid{Fields: []string{""}}
	}

	return doc, sent, nil
}

// validateWire checks a merged profile against profile.v1 and names bad fields as the client sent them.
func (s *Service) validateWire(d Document) error {
	var payload any
	if err := json.Unmarshal(mustJSON(d), &payload); err != nil {
		return fmt.Errorf("profile: %w", err)
	}

	fields, err := s.schemaFields(payload, wirePointer)
	if err != nil {
		return err
	}

	if len(fields) > 0 {
		return invalid(fields)
	}

	return nil
}

func identity(p string) string { return p }

// schemaFields validates payload against profile.v1 and returns the JSON pointers of its bad fields.
func (s *Service) schemaFields(payload any, rename func(string) string) ([]string, error) {
	err := s.v.Validate("profile.v1", payload)
	if err == nil {
		return nil, nil
	}

	var verr *schema.ValidationError
	if !errors.As(err, &verr) {
		return nil, fmt.Errorf("profile: validate: %w", err)
	}

	fields := make([]string, 0, len(verr.Fields))
	for _, f := range verr.Fields {
		fields = append(fields, rename(f.Pointer))
	}

	return fields, nil
}

// invalid builds an ErrInvalid from pointers: no repeats, within the error contract's limits.
func invalid(fields []string) *ErrInvalid {
	out := make([]string, 0, len(fields))

	for _, f := range fields {
		if len(f) > maxPointerLength {
			f = f[:maxPointerLength]
		}

		if !slices.Contains(out, f) && len(out) < maxFields {
			out = append(out, f)
		}
	}

	return &ErrInvalid{Fields: out}
}
