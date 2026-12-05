// Package getonbrd adapts Get on Board's public jobs search API into
// source.RawJob values. See docs/ARCHITECTURE.md §6.1,
// contracts/source-adapter.md, PRD §8.3, and this mission's WP05 prompt
// section "Get on Board's real wire shape" (verified 2026-12-01) for the
// envelope this file decodes. Get on Board is this mission's one
// job-board source (kind: board): every posting links to its own page
// here, carries the credit wording its terms require, and names the
// employer it is for -- never Get on Board itself -- on
// RawJob.EmployerName (D-1). This adapter never follows, inspects or
// stores an apply link a posting carries (C-004). It passes countries,
// remote_modality, the country, region and city names, remote_zone, min_salary,
// max_salary and the text sections to RawJob.Facts as sent. A bare work-mode
// word ("Remote") in countries or remote_zone is not a place: the work mode
// is remote_modality. It maps lang to Facts.Language (only a two-letter code;
// lang_not_specified is unknown) and category_name to Facts.Department (the
// area Get on Board files the job under, such as Programming or Sales). It
// decodes none of seniority, remote or tags: it must not interpret them, and
// the job struct below has no field to receive them. A posting's attributes.company
// names its employer by id only, with no name and no "included" block
// (verified live, 2026-12-02), so this adapter makes one further request
// per distinct company, through the same client every job-list request
// goes through, to resolveCompanyName's own endpoint.
package getonbrd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the limits file.
const sourceKey = "getonbrd"

// publisherName is this adapter's Attribution.Name: schemas/source.v1.json
// documents "name" as the publisher. It is Get on Board's own brand name,
// not a business term that varies by deployment, so it is a constant
// here -- unlike Credit (below), which comes from configuration.
const publisherName = "Get on Board"

// attributionType is this adapter's Attribution.Type: source.v1's three
// closed values name this one "job_board" (never "ats", which an
// employer's own ATS posting carries instead).
const attributionType = "job_board"

// endpointTemplate is Get on Board's real, verified listing endpoint
// (WP05 prompt, "Get on Board's real wire shape", 2026-12-01):
// /api/v0/search/jobs, public, no API key. /api/v0/jobs 401s; that path
// is credentialed and unrelated to this one. query, page and per_page
// are substituted, in that order, matching the documented param order. The
// last parameter, expand (its % signs doubled for Sprintf), asks in the same
// request for the country, region and city tags to carry their names: without
// it each tag is an id and a type only (verified live, 2026-12-03; the cities
// 2026-12-04). The published API description does not list these values; if
// they stop working, tags arrive without names and the jobs are unknown.
const endpointTemplate = "https://www.getonbrd.com/api/v0/search/jobs?query=%s&page=%s&per_page=%d" +
	"&expand=%%5B%%22location_tenants%%22%%2C%%22location_regions%%22%%2C%%22location_cities%%22%%5D"

// remoteWord is the one bare work-mode word Get on Board sends where a place
// is expected (countries: ["Remote"]). It says how the job is worked, which
// remote_modality already carries, so it is never a place.
const remoteWord = "remote"

// searchQuery is this adapter's query parameter value. The endpoint 422s
// when query is omitted entirely, but whether an empty-but-present value
// returns every posting unfiltered (as opposed to a parameter whose
// *content*, not just presence, must be non-empty) was not something the
// one sampled request confirmed. An empty value is this adapter's own
// choice, not a verified fact -- flagged in docs/DECISIONS.md for
// confirmation against the live endpoint before this source collects
// for real. sources/limits.yaml has no field for a per-source query
// (schemas/data/sources/limits.json closes additionalProperties), so
// this is a documented literal rather than curated configuration.
const searchQuery = ""

// perPage is this adapter's page size. Nothing in the verified shape
// bounds it; the sampled response used per_page=2, which is almost
// certainly just what that one request happened to pass, not a limit.
// Chosen to keep the page count (and so the request count) reasonably
// small without any evidence for a "right" value.
const perPage = 50

// ownPagePrefix is the shape of Get on Board's own posting page: the
// link every RawJob from this adapter carries (FR-007), never an
// employer's page and never an apply endpoint.
const ownPagePrefix = "https://www.getonbrd.com/jobs/"

// companyEndpointTemplate is Get on Board's company endpoint (verified
// live, 2026-12-02: id 4161 -> data.attributes.name "Improving"): the
// only place a posting's employer name can be read, since
// attributes.company (below) carries the employer's id only. id is
// substituted.
const companyEndpointTemplate = "https://www.getonbrd.com/api/v0/companies/%d"

// maxEmployerNameChars bounds a posting's employer name at the same
// limit the stored job's company field is validated against
// (schemas/mcp/list_new_jobs.output.json's job.company and
// schemas/source.v1.json's own name field), mirroring
// source.MaxTitleChars's rationale for Title: an untrusted, unbounded
// string from a third-party reply is clipped at the boundary it will be
// validated against, never stored uncapped.
const maxEmployerNameChars = 200

// Adapter is Get on Board's source.Source.
type Adapter struct {
	client *source.Client
	credit string

	// companyNamesMu guards companyNames. translate and translateOne run
	// strictly one page at a time within one adapter (ListPage's own
	// doc below), but PrimeCompanyName -- a different call path, test
	// support only -- also writes it, so this is a real guard against
	// that caller, not a precaution against a concurrency production
	// code never has here.
	companyNamesMu sync.Mutex
	// companyNames caches resolveCompanyName's outcome -- a name, or the
	// error that fetching or decoding it produced -- by company id, for
	// this Adapter's lifetime (one run). Caching the error too means a
	// company whose endpoint fails is asked for once per run, never once
	// per posting that names it (Cycle 2, T077).
	companyNames map[int64]companyLookup
}

// companyLookup is one resolveCompanyName outcome, cached either way.
type companyLookup struct {
	name string
	err  error
}

// Page is one page's result from ListPage: the postings and rejections
// this adapter translated from the one page requested, plus where the
// walk continues.
type Page struct {
	Jobs       []source.RawJob
	Rejections []source.Rejection
	// NextTarget is the target to pass to the following ListPage call,
	// valid only when HasNext is true.
	NextTarget string
	// HasNext reports whether the page just requested stated a further
	// page exists.
	HasNext bool
}

// reply is the subset of Get on Board's JSON:API search response this
// adapter consumes. Data and Meta are both pointers, mirroring
// Greenhouse's and Lever's own envelope guards, so a renamed, absent or
// null top-level key is an observable error rather than reading as
// "publishes nothing" (FR-014) or, for Meta specifically, as "no
// further page" over a reply that is really just missing its
// pagination block.
type reply struct {
	Data *[]job `json:"data"`
	Meta *meta  `json:"meta"`
}

// meta carries this reply's pagination state: a further page exists
// while Page < TotalPages. The verified shape has no next_page field;
// the top-level "links" key the real API also returns was empty in the
// one observed response, so this adapter does not depend on it.
type meta struct {
	Page       int `json:"page"`
	TotalPages int `json:"total_pages"`
}

// job is one JSON:API element this adapter consumes: an id (a slug
// string, not a number), and the subset of attributes and links fields
// this adapter maps onto RawJob. category_name is decoded and used as
// Facts.Department (the maintainer's decision, 2026-12-05: the board's
// category is its department). It has no field for seniority, remote, tags or
// any apply link: this adapter derives nothing from the first three (C-002)
// and never reads, follows or stores an apply link (C-004) -- there is no
// field here to decode either into.
type job struct {
	ID         string     `json:"id"`
	Attributes attributes `json:"attributes"`
	Links      links      `json:"links"`
}

// attributes is the subset of a posting's attributes object this
// adapter consumes. PublishedAt is an integer count of seconds since the
// Unix epoch (verified directly against the live endpoint, 2026-12-02:
// published_at: 1796069238, JSON type number) -- never a quoted RFC 3339
// string, despite every fixture in testdata/ having carried one until
// this field's type caught up with the live reply. Company is a
// JSON:API relationship object naming the employer by id only (verified
// live, 2026-12-02: {"data": {"id": 4161, "type": "company"}} in 100 of
// 100 sampled postings) -- never a bare string either, despite every
// fixture having carried one until this field's type, too, caught up
// with the live reply.
type attributes struct {
	Title       string     `json:"title"`
	Company     companyRef `json:"company"`
	Description string     `json:"description"`
	PublishedAt int64      `json:"published_at"`

	// The members below are facts. They are kept raw, so one wrongly typed
	// value cannot fail the whole reply (see facts.go in package source).
	Countries      json.RawMessage `json:"countries"`
	RemoteModality json.RawMessage `json:"remote_modality"`
	MinSalary      json.RawMessage `json:"min_salary"`
	MaxSalary      json.RawMessage `json:"max_salary"`
	Projects       json.RawMessage `json:"projects"`
	Functions      json.RawMessage `json:"functions"`
	Benefits       json.RawMessage `json:"benefits"`
	Desirable      json.RawMessage `json:"desirable"`

	// The country, region and city tags (expanded by endpointTemplate), read by
	// addTags. RemoteZone was null in every job seen (2026-12-04), so its shape
	// is unknown: it is read as a string and any other shape is ignored.
	LocationTenants json.RawMessage `json:"location_tenants"`
	LocationRegions json.RawMessage `json:"location_regions"`
	LocationCities  json.RawMessage `json:"location_cities"`
	RemoteZone      json.RawMessage `json:"remote_zone"`

	// Lang and CategoryName are the language and the department.
	Lang         json.RawMessage `json:"lang"`
	CategoryName json.RawMessage `json:"category_name"`
}

// tagList is one expanded tag list, {"data": [{"attributes": {"name": ...}}]}.
// Name stays raw so a wrongly typed one is seen, not a decode failure. A
// city tag also has a country name, which is not read: countries lists it.
type tagList struct {
	Data []*struct {
		Attributes *struct {
			Name json.RawMessage `json:"name"`
		} `json:"attributes"`
	} `json:"data"`
}

// companyRef is attributes.company's shape: a JSON:API relationship
// object. The reply carries no "included" block for it and
// &include=company is ignored (verified live, 2026-12-02), so this
// adapter never gets the employer's name from the job-list reply itself
// -- only resolveCompanyName, against Get on Board's own company
// endpoint, can supply it.
type companyRef struct {
	Data companyRefData `json:"data"`
}

// companyRefData is companyRef's one field this adapter reads: the
// company's id, the key resolveCompanyName's request names. type (e.g.
// "company") carries nothing this adapter needs.
type companyRefData struct {
	ID int64 `json:"id"`
}

// companyReply is the subset of Get on Board's company endpoint reply
// (GET /api/v0/companies/<id>) this adapter consumes: the one field it
// needs, data.attributes.name (verified live, 2026-12-02: id 4161 ->
// "Improving"). Data is a pointer, mirroring reply's own envelope guard
// above, so an absent, null or error-shaped reply (Get on Board's
// JSON:API errors carry an "errors" array instead of "data") is an
// observable decode failure, never an empty name read as success.
type companyReply struct {
	Data *companyReplyData `json:"data"`
}

// companyReplyData is companyReply's one nested field this adapter
// reads.
type companyReplyData struct {
	Attributes companyReplyAttributes `json:"attributes"`
}

// companyReplyAttributes is companyReplyData's one field this adapter
// reads: the employer's name.
type companyReplyAttributes struct {
	Name string `json:"name"`
}

// links is the subset of a posting's links object this adapter
// consumes: public_url is the posting's page on Get on Board itself,
// the link PRD §8.3 requires (FR-007) -- never an attribute, despite
// looking like ordinary posting data.
type links struct {
	PublicURL string `json:"public_url"`
}

// New builds Get on Board's source.Source from the client every source
// task shares, plus credit: the credit wording its terms require
// (PRD §8.3), read from sources/limits.yaml's attribution field by
// whatever builds this adapter -- never a string literal in this
// package, so the wording tracks the curated data file rather than
// drifting from it (contracts/source-adapter.md, T030).
func New(c *source.Client, credit string) *Adapter {
	return &Adapter{client: c, credit: credit, companyNames: make(map[int64]companyLookup)}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List satisfies source.Source by fetching exactly the one page target
// names and discarding the further-page indicator ListPage also reports;
// a caller walking a multi-page board calls ListPage directly instead
// (T028).
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	page, err := a.ListPage(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	return page.Jobs, page.Rejections, nil
}

// ListPage fetches exactly the one page target names, in one request,
// and additionally reports the next page's target and whether one
// exists, so a run can walk every page of a board one task at a time,
// strictly in order (T028): this method drives no loop of its own and
// spawns no goroutine -- the caller decides whether, and when, to ask
// for the next page, and nothing here ever requests two pages
// concurrently. A page this adapter cannot decode is an error for that
// page alone, never an empty Page (FR-014); it carries no pagination
// state a caller could mistake for "no further page".
func (a *Adapter) ListPage(ctx context.Context, target string) (Page, error) {
	endpoint := fmt.Sprintf(endpointTemplate, url.QueryEscape(searchQuery), url.QueryEscape(target), perPage)
	body, err := a.client.Get(ctx, sourceKey, endpoint)
	if err != nil {
		return Page{}, fmt.Errorf("getonbrd %q: %w", target, err)
	}

	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return Page{}, fmt.Errorf("getonbrd %q: decode reply: %w", target, err)
	}
	if r.Data == nil {
		return Page{}, fmt.Errorf(
			"getonbrd %q: reply has no \"data\" array (absent, null, or an unexpected top-level shape)", target)
	}
	if r.Meta == nil {
		return Page{}, fmt.Errorf(
			"getonbrd %q: reply has no \"meta\" object (absent, null, or an unexpected top-level shape)", target)
	}
	if r.Meta.Page < 1 {
		return Page{}, fmt.Errorf("getonbrd %q: reply's meta.page is %d, want a positive page number",
			target, r.Meta.Page)
	}

	jobs, rejections := a.translate(ctx, *r.Data)
	if r.Meta.Page >= r.Meta.TotalPages {
		return Page{Jobs: jobs, Rejections: rejections}, nil
	}
	return Page{
		Jobs:       jobs,
		Rejections: rejections,
		NextTarget: strconv.Itoa(r.Meta.Page + 1),
		HasNext:    true,
	}, nil
}

// translate converts raw into RawJob and Rejection values, collapsing a
// posting repeated inside the same reply (by its public_url) to one.
func (a *Adapter) translate(ctx context.Context, raw []job) ([]source.RawJob, []source.Rejection) {
	retrievedAt := time.Now().UTC()
	seen := make(map[string]bool, len(raw))
	out := make([]source.RawJob, 0, len(raw))
	var rejections []source.Rejection

	for _, j := range raw {
		rj, rejection := a.translateOne(ctx, j, retrievedAt)
		if rejection != nil {
			rejections = append(rejections, *rejection)
			continue
		}
		if seen[rj.URL] {
			continue
		}
		seen[rj.URL] = true
		out = append(out, *rj)
	}
	return out, rejections
}

// translateOne converts one posting, or reports why it cannot be: a
// missing link, a link that is not Get on Board's own page (FR-007), a
// missing company id, or a failed company-name resolution (Cycle 2,
// T077) is a Rejection, never a RawJob and never a whole-page error.
func (a *Adapter) translateOne(ctx context.Context, j job, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	publicURL := j.Links.PublicURL
	if publicURL == "" {
		return nil, &source.Rejection{ExternalID: j.ID, Reason: "posting has no links.public_url"}
	}
	if !isOwnPage(publicURL) {
		return nil, &source.Rejection{
			ExternalID: j.ID,
			URL:        publicURL,
			Reason:     "links.public_url is not Get on Board's own posting page",
		}
	}
	employer, rejectReason := a.resolveEmployer(ctx, j.Attributes.Company.Data.ID)
	if rejectReason != "" {
		return nil, &source.Rejection{ExternalID: j.ID, URL: publicURL, Reason: rejectReason}
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     j.ID,
		URL:            publicURL,
		Title:          source.ClipTitle(j.Attributes.Title),
		RawDescription: j.Attributes.Description,
		PostedAt:       parseDate(j.Attributes.PublishedAt),
		Facts:          facts(j.Attributes),
		EmployerName:   employer,
		EmployerID:     strconv.FormatInt(j.Attributes.Company.Data.ID, 10),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        attributionType,
			URL:         publicURL,
			Credit:      a.credit,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// facts passes on what Get on Board sends beyond the description, as sent:
// the places (countries, then country, region and city tags, then remote_zone,
// every one a name: the reply sends no country code), remote_modality as the
// work mode (remote is not read), the salary bounds, the four text sections,
// the language and the department. It sends no currency and no interval, since
// the source has neither.
func facts(a attributes) source.Facts {
	var places source.Places
	items, err := source.Items(a.Countries)
	if err != nil {
		places.Bad()
	}
	for _, item := range items {
		if !isWorkModeWord(item) {
			places.Location(item)
		}
	}
	addTags(&places, a.LocationTenants)
	addTags(&places, a.LocationRegions)
	addTags(&places, a.LocationCities)
	if zone := source.Text(a.RemoteZone); !isWorkModeWord(a.RemoteZone) && strings.TrimSpace(zone) != "" {
		places.Location(a.RemoteZone)
	}
	locations, countryCodes := places.Result()

	return source.Facts{
		Locations:    locations,
		CountryCodes: countryCodes,
		WorkMode:     source.WorkMode(a.RemoteModality),
		Salary:       source.NewSalary(a.MinSalary, a.MaxSalary, nil, nil),
		ExtraText: source.ExtraText([]string{
			source.Text(a.Projects), source.Text(a.Functions), source.Text(a.Benefits), source.Text(a.Desirable),
		}),
		Department: source.Department(a.CategoryName),
		Language:   source.Language(a.Lang),
	}
}

// isWorkModeWord reports whether raw is the bare word "Remote" (any case, any
// surrounding space), and nothing more: "Remote - Chile" is a place name.
func isWorkModeWord(raw json.RawMessage) bool {
	return strings.EqualFold(strings.TrimSpace(source.Text(raw)), remoteWord)
}

// addTags adds each tag's name as a place, as sent. A list or item that is not
// sent (missing or null) is skipped; a tag without a usable name (attributes
// or name missing or null, wrongly typed, empty or blank, as when only ids
// arrive) or a list of the wrong shape marks the places unusable, so the job
// is unknown and the run goes on. Never an id as a place.
func addTags(p *source.Places, raw json.RawMessage) {
	if !source.Sent(raw) {
		return
	}
	var l tagList
	if json.Unmarshal(raw, &l) != nil {
		p.Bad()
		return
	}
	for _, t := range l.Data {
		if t == nil {
			continue
		}
		if t.Attributes == nil || strings.TrimSpace(source.Text(t.Attributes.Name)) == "" {
			p.Bad()
			return
		}
		p.Location(t.Attributes.Name)
	}
}

// resolveEmployer returns the posting's employer name for companyID, or
// the Rejection reason naming why it could not: no company id at all, or
// resolveCompanyName's own error, naming the company id -- a failed
// company fetch rejects and counts the posting, never a silent drop and
// never a posting attributed to the board (Cycle 2, T077).
func (a *Adapter) resolveEmployer(ctx context.Context, companyID int64) (string, string) {
	if companyID <= 0 {
		return "", "posting has no company id"
	}
	name, err := a.resolveCompanyName(ctx, companyID)
	if err != nil {
		return "", failureReason(ctx, companyID, err)
	}
	return clipEmployerName(name), ""
}

// failureReason is the Rejection reason for a failed company lookup. It is
// built only from fixed words, the company id, the Go type of each error in
// err's chain and, when the context ended, the context's own (fixed) error:
// never err's message nor any wrapped error's, which can quote the reply
// (a redirect's Location header, a body), and ingestion logs the reason.
func failureReason(ctx context.Context, companyID int64, err error) string {
	var types []string
	for e := err; e != nil; e = errors.Unwrap(e) {
		types = append(types, fmt.Sprintf("%T", e))
	}
	reason := fmt.Sprintf("company %d: lookup failed (%s)", companyID, strings.Join(types, " > "))
	if ctxErr := ctx.Err(); ctxErr != nil {
		reason += "; " + ctxErr.Error()
	}
	return reason
}

// resolveCompanyName returns the employer name for a Get on Board
// company id, fetched once per run and cached for every later posting
// naming the same id -- including a failed fetch, so a company whose
// endpoint errors is asked for at most once per run, never once per
// posting that names it (Cycle 2, T077).
func (a *Adapter) resolveCompanyName(ctx context.Context, id int64) (string, error) {
	a.companyNamesMu.Lock()
	if cached, ok := a.companyNames[id]; ok {
		a.companyNamesMu.Unlock()
		return cached.name, cached.err
	}
	a.companyNamesMu.Unlock()

	name, err := a.fetchCompanyName(ctx, id)

	a.companyNamesMu.Lock()
	a.companyNames[id] = companyLookup{name: name, err: err}
	a.companyNamesMu.Unlock()
	return name, err
}

// fetchCompanyName makes the one request resolveCompanyName's cache
// spares every later call for the same id. It goes through a.client,
// never a client of its own, so the allowlist, rate limiter and
// concurrency gates this run already applies to the job-list request
// apply here too.
func (a *Adapter) fetchCompanyName(ctx context.Context, id int64) (string, error) {
	endpoint := fmt.Sprintf(companyEndpointTemplate, id)
	body, err := a.client.Get(ctx, sourceKey, endpoint)
	if err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}
	var r companyReply
	if err := json.Unmarshal(body, &r); err != nil {
		return "", fmt.Errorf("decode reply: %w", err)
	}
	if r.Data == nil {
		return "", fmt.Errorf("reply has no %q object (absent, null, or an error-shaped reply)", "data")
	}
	name := strings.TrimSpace(r.Data.Attributes.Name)
	if name == "" {
		return "", fmt.Errorf("reply's data.attributes.name is empty")
	}
	return name, nil
}

// PrimeCompanyName seeds a's run-lifetime company-name cache for id, so
// resolveCompanyName returns name without a request. It exists only for
// contracts/source-adapter.md's shared contract-test harness, whose one
// fixture body answers every request to a source's host regardless of
// path: a test that needs a posting's company fetch to succeed cannot
// shape a second, different reply for the company endpoint through that
// harness, so it seeds the outcome here instead. Production code never
// calls this -- every real posting's name comes from
// resolveCompanyName's own request, exactly as Cycle 2's T077 asks.
func (a *Adapter) PrimeCompanyName(id int64, name string) {
	a.companyNamesMu.Lock()
	a.companyNames[id] = companyLookup{name: name}
	a.companyNamesMu.Unlock()
}

// isOwnPage reports whether rawURL is shaped like Get on Board's own
// posting page -- never an employer's page and never an apply endpoint
// (FR-007, C-004).
func isOwnPage(rawURL string) bool {
	return strings.HasPrefix(rawURL, ownPagePrefix)
}

// clipEmployerName trims surrounding whitespace and truncates s to
// maxEmployerNameChars on a rune boundary. It normalises only whitespace
// and length -- never case, legal suffixes or any other canonicalisation,
// which is the maintainer's deduplication work, not this adapter's
// (C-011, T029).
func clipEmployerName(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= maxEmployerNameChars {
		return s
	}
	return string(r[:maxEmployerNameChars])
}

// parseDate converts Get on Board's published_at, an integer count of
// seconds since the Unix epoch, to a time.Time. An absent value decodes
// to Go's int64 zero value, and that -- along with any other zero or
// negative value -- leaves PostedAt at its own zero value, which means
// "the source states no date" -- never replaced by the moment this run
// collected the posting, and never the year-1970 instant a literal
// epoch-zero would otherwise produce (mirrors Lever's postedAt,
// internal/source/lever/lever.go, which converts the same kind of value).
func parseDate(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}
