// Package jobs reads open jobs for one signed-in user and ranks them with the scorer (internal/match).
// Nothing is stored: scores are computed on every read from the user's profile and the parsed job data.
// The HTTP handlers and the MCP tools both call this package, so they return the same results.
package jobs

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Sort orders of List.
// ProfileLocale as a Locale means "write the why in the user's own language"; the MCP tools use it.
const ProfileLocale = "profile"

const (
	SortMatch  = "match"
	SortNewest = "newest"
	SortSalary = "salary"
)

// Status filters of List (the three Today tabs).
const (
	StatusNew   = "new"
	StatusSaved = "saved"

	// StatusDiscarded is the user_jobs.status that hides a job from the feed; an application_status filter naming it
	// lists it.
	StatusDiscarded = "discarded"
)

// Paging.
const (
	DefaultLimit = 25
	MaxLimit     = 100

	unknownSalaryKey = -1.0 // sorts after every real salary, which is never negative
)

// Limits of the stored application questions (spec NFR-002); a stored value over them is cut when read.
const (
	MaxQuestions     = 30
	MaxQuestionRunes = 300
)

// ErrProfileRequired means the user has no profile, so nothing can be ranked.
var ErrProfileRequired = errors.New("jobs: profile required")

// ErrNotFound means the job does not exist, is closed, or has not been parsed.
var ErrNotFound = errors.New("jobs: not found")

// ErrBadCursor means the cursor is not one this service gave out for this sort order.
var ErrBadCursor = errors.New("jobs: bad cursor")

// ErrScoringUnavailable means the active settings set has no usable scoring file (none active, or one in an older
// format), so no job can be ranked until valid settings are loaded.
var ErrScoringUnavailable = errors.New("jobs: scoring unavailable")

// ProfileReader is the one thing the service needs from the profile service.
type ProfileReader interface {
	Get(ctx context.Context, userID uuid.UUID) (profile.Result, error)
}

// Query is a request for a page of jobs. Zero values mean "no filter" and the defaults.
type Query struct {
	Limit  int
	Cursor string
	Sort   string // match (default), newest or salary
	// Filters. A job whose value is unknown is kept: an unknown value never excludes. (The profile's own filters in
	// match.Rank differ: unknown eligibility excludes from the feed for a user with a country; v0-33.)
	WorkModes, Seniorities []string
	RoleFamilies           []string
	MinSalary              *int // yearly, in USD (2.0.0), converted with the latest ECB rates; no pay or no rate: kept
	HasSalary              bool // only jobs that publish a salary (has_salary=true); MinSalary alone keeps unknown pay
	Q                      string
	Status                 string // new, saved or all ("" = all)
	// ApplicationStatuses keeps only jobs whose stored status is listed; listing discarded returns discarded jobs.
	ApplicationStatuses []string
	OnlyNew             bool // jobs the user has no user_jobs row for; same as Status new
	MinScore            int
	// Locale is the language of analysis.why (en, es, pt; anything else gives en). ProfileLocale picks the
	// first language of the user's profile that the templates cover other than en.
	Locale string
}

// Item is one ranked job.
type Item struct {
	ID       uuid.UUID
	Title    string
	Company  string
	Summary  string
	Location string          // the source's own place text, "" when none
	Source   json.RawMessage // the source.v1 object, as stored
	Analysis match.Analysis
	Status   *string // the user's own status for the job, nil when none
	Reason   string  // the user's own discard reason, "" when none
	// Facts of the stored parse, for the API's job facts.
	Features    parse.Features
	Eligibility string // eligible, restricted or unknown
	// EligibilityJSON is the stored eligibility.v1 object (countries, regions, reasons), for a report's snapshot.
	EligibilityJSON json.RawMessage
	PostedAt        *time.Time // jobs.posted_at; nil when the source gave none
	// Questions are the application questions the source published; only Get fills them (a list does not need them).
	// Third-party text: data only.
	Questions []Question
	// ReportedAt is when the user reported the job (F14), nil when they have not; only Get fills it.
	ReportedAt *time.Time
	// Converted is the job's published pay in the currency of the user's minimum salary, with the rate date; only Get
	// fills it, and only when both currencies have a current rate. Computed per request, never stored.
	Converted *Converted

	// slim is true on a page item read from the cached shared set until fillDetails has completed it.
	slim bool
}

// Converted is a published salary range in another currency, rounded to whole units, in the job's own period.
type Converted struct {
	Currency string
	Min, Max *float64
	Period   string
	RateDate time.Time
}

// Question is one application question of a posting: plain text, at most MaxQuestionRunes, and whether the
// source marks it required.
type Question struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// Page is a page of items and the cursor for the next one ("" at the end).
type Page struct {
	Items      []Item
	NextCursor string
	// Total is the matches for the query across all pages; Counts are the Today tabs with the query's other
	// filters applied. UpdatedAt is when the jobs were last refreshed (nil before the first run); Country is the
	// profile's.
	Total     int
	Counts    Counts
	UpdatedAt *time.Time
	Country   string
}

// Counts are the Today tab sizes.
type Counts struct{ New, Saved, All int }

// Service ranks jobs for a user.
type Service struct {
	q        *store.Queries
	profiles ProfileReader
	scoring  ScoringSource
	now      func() time.Time // a test moves it; the exchange rates' age is read against it
	shared   *sharedSet       // the shared job set, read again only when it changes
	// cacheNow is the clock of the per-process caches (the shared set's change mark, the exchange rates, the last
	// refresh); a test moves it. Kept apart from now, which the rates' age is read against.
	cacheNow  func() time.Time
	rates     ttlCache[rateSet]
	refreshed ttlCache[pgtype.Timestamptz]
}

// ScoringSource returns the scoring configuration for a request: (*settings.Scoring).Config reads it from
// the active settings set; tests pass FixedScoring.
type ScoringSource func(ctx context.Context) (*match.Config, error)

// ranked is a job with everything the filters, the sort and the cursor read.
type ranked struct {
	item        Item
	features    parse.Features
	postedAt    time.Time
	hasUserRow  bool
	added       bool    // one of the user's own added jobs (F18): never dropped by the feed's filters
	salaryYear  float64 // yearly maximum in USD, unknownSalaryKey when unknown (no pay, or no rate)
	salaryKnown bool
	slim        bool // a job of the cached shared set: fillDetails completes its item if it reaches a page
}

// rankResult is rank's answer for one row.
type rankResult struct {
	job ranked
	ok  bool
}

// cursor is what an opaque cursor holds: where in the order the last item of the page was.
type cursor struct {
	Sort string    `json:"s"`
	Key  float64   `json:"k"`
	ID   uuid.UUID `json:"i"`
}

// NewService builds a Service.
func NewService(q *store.Queries, profiles ProfileReader, scoring ScoringSource) *Service {
	return &Service{q: q, profiles: profiles, scoring: scoring, now: time.Now, cacheNow: time.Now, shared: &sharedSet{}}
}

// FixedScoring is a ScoringSource that always returns cfg.
func FixedScoring(cfg *match.Config) ScoringSource {
	return func(context.Context) (*match.Config, error) { return cfg, nil }
}

// List returns the user's eligible open jobs, ranked, one page at a time. Total and Counts are taken before
// paging, with every filter but the Today tab (for Counts) and every filter (for Total).
func (s *Service) List(ctx context.Context, userID uuid.UUID, qry Query) (Page, error) {
	states, err := s.q.ListUserJobStates(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	if err != nil {
		return Page{}, fmt.Errorf("jobs: list: %w", err)
	}

	prof, cfg, doc, err := s.profileAndConfig(ctx, userID, qry.Locale, discardCountsOf(states))
	if err != nil {
		return Page{}, err
	}

	rows, err := s.candidates(ctx, userID, states)
	if err != nil {
		return Page{}, fmt.Errorf("jobs: list: %w", err)
	}

	kept, counts := s.tally(rows, cfg, prof, qry, doc.IncludeNoSalary != nil && !*doc.IncludeNoSalary)

	page, err := paginate(kept, qry)
	if err != nil {
		return Page{}, err
	}

	if err = s.fillDetails(ctx, &page); err != nil {
		return Page{}, fmt.Errorf("jobs: list: %w", err)
	}

	page.Total, page.Counts, page.Country = len(kept), counts, prof.Country

	refreshed, err := s.refreshed.get(s.cacheNow(), dataTTL, func() (pgtype.Timestamptz, error) {
		return s.q.LastJobsRefresh(ctx)
	})
	if err != nil {
		return Page{}, fmt.Errorf("jobs: list: %w", err)
	}

	if refreshed.Valid {
		page.UpdatedAt = &refreshed.Time
	}

	return page, nil
}

// tally ranks the rows, drops the ones the filters remove, counts the Today tabs and keeps the jobs of the
// requested tab.
func (s *Service) tally(
	rows []candidate, cfg *match.Config, prof match.Profile, qry Query, hideNoSalary bool,
) (kept []ranked, counts Counts) {
	for i, res := range rankAll(rows, cfg, prof) {
		r := res.job
		r.added = rows[i].added

		if !res.ok || !s.keep(r, qry) || feedFiltered(r, qry, hideNoSalary) {
			continue
		}

		counts.All++
		counts.New += btoi(!r.hasUserRow)
		counts.Saved += btoi(isSaved(r))

		if matchesStatus(r, qry) {
			kept = append(kept, r)
		}
	}

	return kept, counts
}

// rankAll ranks every row, in chunks on all CPUs: scoring dominates a listing of thousands of jobs, and rank is pure,
// so the results are the ones ranking the rows one by one gives, in the same order.
func rankAll(rows []candidate, cfg *match.Config, prof match.Profile) []rankResult {
	out := make([]rankResult, len(rows))
	chunk := max(1, (len(rows)+runtime.GOMAXPROCS(0)-1)/runtime.GOMAXPROCS(0))

	var wg sync.WaitGroup

	for start := 0; start < len(rows); start += chunk {
		wg.Go(func() {
			for i := start; i < min(start+chunk, len(rows)); i++ {
				out[i].job, out[i].ok = rank(cfg, prof, rows[i].row, rows[i].slim)
			}
		})
	}

	wg.Wait()

	return out
}

// feedFiltered says whether the feed's own filters remove the job: the scorer's exclusions and the no-salary
// preference. My applications (an application_status query) skips both, so every job the user has a status on is
// listed (maintainer, 2026-12-05).
func feedFiltered(r ranked, q Query, hideNoSalary bool) bool {
	if len(q.ApplicationStatuses) > 0 {
		return false
	}

	// An added job is always shown to its owner, whatever its eligibility or fit: the analysis reports the mismatch
	// (maintainer, 2026-12-05). Only the owner's own discard hides it.
	if r.added {
		return r.item.Analysis.Excluded == match.FilterDiscarded
	}

	return r.item.Analysis.Excluded != "" || (hideNoSalary && !hasSalary(r.features))
}

// hasSalary says whether the job publishes a minimum or a maximum.
func hasSalary(f parse.Features) bool { return f.Salary.Min != nil || f.Salary.Max != nil }

func btoi(b bool) int {
	if b {
		return 1
	}

	return 0
}

// Get returns one job with the same analysis List gives it. A job that is filtered out for this user is
// still returned, with score 0 and a why that names the filter.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, jobID uuid.UUID, locale string) (Item, error) {
	prof, cfg, _, err := s.loadProfileAndConfig(ctx, userID, locale)
	if err != nil {
		return Item{}, err
	}

	row, extras, err := s.rankableRow(ctx, userID, jobID)
	if err != nil {
		return Item{}, err
	}

	r, ok := rank(cfg, prof, row, false)
	if !ok {
		return Item{}, fmt.Errorf("jobs: stored data of job %s is unreadable", jobID)
	}

	r.item.Converted = converted(cfg, prof, r.features.Salary)
	r.item.Questions = decodeQuestions(extras.questions)
	if extras.reportedAt.Valid {
		r.item.ReportedAt = &extras.reportedAt.Time
	}

	return r.item, nil
}

// decodeQuestions reads the stored questions; NULL, an invalid value or a wrong shape gives an empty list, and
// the list and each label are cut to their limits.
func decodeQuestions(raw []byte) []Question {
	var all []Question
	if len(raw) == 0 || json.Unmarshal(raw, &all) != nil {
		return []Question{}
	}

	out := make([]Question, 0, min(len(all), MaxQuestions))

	for _, q := range all[:min(len(all), MaxQuestions)] {
		if label := strings.TrimSpace(truncateRunes(q.Label, MaxQuestionRunes)); label != "" {
			out = append(out, Question{Label: label, Required: q.Required})
		}
	}

	return out
}

// loadProfileAndConfig returns the user's profile, with the language of the why line chosen, and the scoring data.
func (s *Service) loadProfileAndConfig(
	ctx context.Context, userID uuid.UUID, locale string,
) (match.Profile, *match.Config, profile.Document, error) {
	discards, err := s.discardCounts(ctx, userID)
	if err != nil {
		return match.Profile{}, nil, profile.Document{}, err
	}

	return s.profileAndConfig(ctx, userID, locale, discards)
}

// profileAndConfig is loadProfileAndConfig with the user's discard counts already read.
func (s *Service) profileAndConfig(
	ctx context.Context, userID uuid.UUID, locale string, discards map[string]int,
) (match.Profile, *match.Config, profile.Document, error) {
	res, err := s.profiles.Get(ctx, userID)
	if errors.Is(err, profile.ErrNotFound) {
		return match.Profile{}, nil, profile.Document{}, ErrProfileRequired
	}

	if err != nil {
		return match.Profile{}, nil, profile.Document{}, fmt.Errorf("jobs: profile: %w", err)
	}

	cfg, err := s.scoring(ctx)
	if err != nil {
		return match.Profile{}, nil, profile.Document{}, fmt.Errorf("%w: %w", ErrScoringUnavailable, err)
	}

	cfg = s.withRates(ctx, cfg)

	prof := MatchProfile(res.Profile)
	prof.Locale, prof.DiscardCounts = locale, discards

	if locale == ProfileLocale {
		prof.Locale = profileLocale(cfg, res.Profile.Languages)
	}

	return prof, cfg, res.Profile, nil
}

// withRates returns the scoring data with the stored exchange rates of this request. The shared Config is never
// changed: a shallow copy carries them. With no usable rates (none stored, too old, or no fx_max_age_days in the
// data) it returns cfg itself, so every cross-currency comparison stays unknown.
func (s *Service) withRates(ctx context.Context, cfg *match.Config) *match.Config {
	maxAge := 0
	if cfg.Params.FxMaxAgeDays != nil {
		maxAge = *cfg.Params.FxMaxAgeDays
	}

	// The rates change once a day: read them at most once per dataTTL per process. The one read is made for the maxAge
	// of the moment; a change of the setting is seen within the TTL. The map is only read after this.
	cached, _ := s.rates.get(s.cacheNow(), dataTTL, func() (rateSet, error) {
		r, ok := fx.LoadRates(ctx, s.q, s.now(), maxAge)

		return rateSet{rates: r, ok: ok}, nil
	})
	if !cached.ok {
		return cfg
	}

	rates := cached.rates

	withRates := *cfg
	withRates.Rates = rates

	return &withRates
}

// converted is the job's published range in the currency of the profile's minimum salary. It is nil unless the user
// has a minimum, the job publishes pay, the currencies differ and the current rates convert both.
func converted(cfg *match.Config, p match.Profile, pay parse.Salary) *Converted {
	minimum := p.MinSalary
	if minimum == nil || (pay.Min == nil && pay.Max == nil) ||
		strings.EqualFold(strings.TrimSpace(minimum.Currency), pay.Currency) {
		return nil
	}

	out := Converted{
		Currency: strings.ToUpper(strings.TrimSpace(minimum.Currency)),
		Period:   pay.Period,
		RateDate: cfg.Rates.Date,
	}

	for _, b := range []struct{ in, out **float64 }{{&pay.Min, &out.Min}, {&pay.Max, &out.Max}} {
		if *b.in == nil {
			continue
		}

		v, ok := cfg.Rates.Convert(**b.in, pay.Currency, minimum.Currency)
		if !ok {
			return nil
		}

		v = math.Round(v)
		*b.out = &v
	}

	return &out
}

// profileLocale is the first of the profile's languages that the why templates cover other than English.
func profileLocale(cfg *match.Config, languages []profile.Language) string {
	for _, l := range languages {
		if _, ok := cfg.Why[l.Code]; ok && l.Code != "en" {
			return l.Code
		}
	}

	return "en"
}

// MatchProfile gives the scorer what it reads of a profile: no contact details, no protected attribute. The
// discard counts are the user's, not the profile's, and are added by the service.
func MatchProfile(d profile.Document) match.Profile {
	p := match.Profile{
		RoleFamilies: d.RoleFamilies, TargetTitles: d.TargetTitles, WorkModes: d.WorkModes,
		ExcludeKeywords: d.ExcludeKeywords, Seniority: d.Seniority, EmploymentTypes: d.EmploymentTypes,
	}

	for _, sk := range d.Skills {
		p.Skills = append(p.Skills, sk.Name)

		if sk.Years != nil {
			if p.SkillYears == nil {
				p.SkillYears = map[string]int{}
			}

			p.SkillYears[sk.Name] = *sk.Years
		}
	}

	for _, l := range d.Languages {
		p.Languages = append(p.Languages, match.Language{Code: l.Code, Level: l.Level})
	}

	if d.Location != nil && d.Location.Country != nil {
		p.Country = *d.Location.Country
	}

	if m := d.MinSalary; m != nil {
		p.MinSalary = &match.Salary{Amount: m.Amount, Currency: m.Currency, Period: m.Period, Basis: m.Basis}
	}

	return p
}

// discardCounts is how many jobs the user discarded per reason, read once per request for personalization.
func (s *Service) discardCounts(ctx context.Context, userID uuid.UUID) (map[string]int, error) {
	rows, err := s.q.CountDiscardsByReason(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("jobs: discard counts: %w", err)
	}

	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		counts[r.Reason] = int(r.Discards)
	}

	return counts, nil
}

// discardCountsOf is discardCounts from the user's rows already read: the discarded jobs that have a reason, per
// reason (what CountDiscardsByReason counts).
func discardCountsOf(states []store.ListUserJobStatesRow) map[string]int {
	counts := map[string]int{}

	for _, st := range states {
		if st.Status.Valid && st.Status.String == StatusDiscarded && st.DiscardReason.Valid {
			counts[st.DiscardReason.String]++
		}
	}

	return counts
}

// rank decodes one stored job and scores it. ok is false when its stored data cannot be read; List skips
// such a job rather than failing the whole page.
func rank(cfg *match.Config, prof match.Profile, row store.ListRankableJobsRow, slim bool) (ranked, bool) {
	r, job, ok := decodeRow(row, slim)
	if !ok {
		return ranked{}, false
	}

	r.item.Analysis = cfg.Rank(prof, job)

	high, ok := cfg.YearlyHighUSD(job.Features.Salary)
	r.salaryYear, r.salaryKnown = unknownSalaryKey, ok

	if ok {
		r.salaryYear = high
	}

	return r, true
}

// decodeRow reads one stored job into everything but its analysis and salary key. ok is false when its stored data
// cannot be read. A slim row (a job of the cached shared set) has no sources document to check, as
// job_features.sources_json is NOT NULL, and leaves the item's place, company, source and the origins of its features
// to fillDetails.
func decodeRow(row store.ListRankableJobsRow, slim bool) (ranked, match.Job, bool) {
	job := match.Job{
		ID: row.ID.Bytes, Title: row.Title, Summary: row.Summary,
		Discarded: row.UserStatus.String == StatusDiscarded,
	}

	if !decode(row.FeaturesJson, &job.Features) || !decode(row.EligibilityJson, &job.Eligibility) ||
		(!slim && len(row.SourcesJson) == 0) {
		return ranked{}, match.Job{}, false
	}

	r := ranked{
		features: job.Features, hasUserRow: row.HasUserRow, postedAt: row.FirstSeenAt.Time,
		item: Item{
			ID: row.ID.Bytes, Title: row.Title, Company: row.CompanyName, Summary: row.Summary, Location: row.Location,
			Source: row.SourcesJson, Features: job.Features, Eligibility: job.Eligibility.Status,
		},
		slim: slim,
	}

	if row.PostedAt.Valid {
		r.postedAt = row.PostedAt.Time
		r.item.PostedAt = &row.PostedAt.Time
	}

	if row.UserStatus.Valid {
		r.item.Status = &row.UserStatus.String
		r.item.Reason = row.DiscardReason.String
	}

	return r, job, true
}

// decode reads a stored JSON column; an empty column is the zero value.
func decode(raw []byte, into any) bool {
	return len(raw) == 0 || json.Unmarshal(raw, into) == nil
}

// keep applies the query's filters. A job whose value is unknown is kept. (The scorer's exclusions are applied
// separately, by feedFiltered.)
func (s *Service) keep(r ranked, q Query) bool {
	if r.item.Analysis.Score < q.MinScore || !hasApplicationStatus(r, q.ApplicationStatuses) {
		return false
	}

	if !salaryKept(r, q) {
		return false
	}

	if strings.TrimSpace(q.Q) != "" && !match.ContainsAll(r.item.Title, r.item.Summary, q.Q) {
		return false
	}

	return filterValue(r.features.WorkMode.Value, q.WorkModes) &&
		filterValue(r.features.Seniority.Value, q.Seniorities) &&
		filterValue(r.features.RoleFamily.Value, q.RoleFamilies)
}

// salaryKept applies has_salary (drops a job that publishes none) and min_salary (keeps a job with no salary or no
// rate).
func salaryKept(r ranked, q Query) bool {
	if q.HasSalary && !hasSalary(r.features) {
		return false
	}

	return q.MinSalary == nil || !r.salaryKnown || r.salaryYear >= float64(*q.MinSalary)
}

// matchesStatus applies the Today tab: new (no status row yet), saved, or all.
func matchesStatus(r ranked, q Query) bool {
	switch {
	case q.OnlyNew || q.Status == StatusNew:
		return !r.hasUserRow
	case q.Status == StatusSaved:
		return isSaved(r)
	}

	return true
}

func hasApplicationStatus(r ranked, wanted []string) bool {
	return len(wanted) == 0 || (r.item.Status != nil && slices.Contains(wanted, *r.item.Status))
}

func isSaved(r ranked) bool { return r.item.Status != nil && *r.item.Status == StatusSaved }

// filterValue keeps a job whose value is unknown or one of the wanted values.
func filterValue(value string, wanted []string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(wanted) == 0 || value == "" || value == "unknown" {
		return true
	}

	return slices.ContainsFunc(wanted, func(w string) bool { return strings.ToLower(strings.TrimSpace(w)) == value })
}

// key is the value a sort order puts first when it is larger.
func key(r ranked, sort string) float64 {
	switch sort {
	case SortNewest:
		return float64(r.postedAt.UnixMicro())
	case SortSalary:
		return r.salaryYear
	}

	return float64(r.item.Analysis.Score)
}

// paginate sorts the kept jobs (key descending, id ascending) and cuts one page after the cursor.
func paginate(kept []ranked, q Query) (Page, error) {
	sortBy := cmp.Or(q.Sort, SortMatch)
	if !slices.Contains([]string{SortMatch, SortNewest, SortSalary}, sortBy) {
		sortBy = SortMatch
	}

	slices.SortFunc(kept, func(a, b ranked) int {
		return cmp.Or(
			cmp.Compare(key(b, sortBy), key(a, sortBy)),
			strings.Compare(a.item.ID.String(), b.item.ID.String()),
		)
	})

	if q.Cursor != "" {
		after, err := decodeCursor(q.Cursor, sortBy)
		if err != nil {
			return Page{}, err
		}

		kept = slices.DeleteFunc(kept, func(r ranked) bool { return !comesAfter(r, after, sortBy) })
	}

	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}

	limit = min(limit, MaxLimit)

	page := Page{}
	for _, r := range kept[:min(limit, len(kept))] {
		r.item.slim = r.slim
		page.Items = append(page.Items, r.item)
	}

	if len(kept) > limit {
		last := kept[limit-1]
		page.NextCursor = encodeCursor(cursor{Sort: sortBy, Key: key(last, sortBy), ID: last.item.ID})
	}

	return page, nil
}

func comesAfter(r ranked, c cursor, sortBy string) bool {
	k := key(r, sortBy)

	return k < c.Key || (k == c.Key && strings.Compare(r.item.ID.String(), c.ID.String()) > 0)
}

func encodeCursor(c cursor) string {
	raw, err := json.Marshal(c)
	if err != nil {
		panic("jobs: marshal cursor: " + err.Error()) // unreachable: a string, a float and a uuid
	}

	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(s, sortBy string) (cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)

	var c cursor
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Sort != sortBy {
		return cursor{}, ErrBadCursor
	}

	return c, nil
}
