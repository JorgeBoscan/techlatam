// source.go defines the Source interface every adapter in this package
// satisfies, plus the RawJob, Attribution and Rejection types a List call
// reports through. See doc.go for the package-level overview.

package source

import (
	"context"
	"strings"
	"time"
)

// MaxTitleChars bounds a posting's title at the same limit every job
// payload downstream is validated against
// (schemas/mcp/list_new_jobs.output.json's job.title). An adapter clips at
// this boundary rather than storing an untrusted, unbounded string from a
// third-party reply (docs/source-adapter-contract.md obligation 6: "treat the
// reply as untrusted").
const MaxTitleChars = 300

// Source lists the postings a single source publishes right now. An
// implementation translates one source's reply and does nothing else: no
// database access, no interpretation of any field, and no request other
// than to its own configured source (docs/source-adapter-contract.md).
type Source interface {
	// Name is the source key used in jobs.source and source_runs.source:
	// "greenhouse", "lever", "ashby", "gem",
	// "teamtailor", "workday" or "getonbrd".
	Name() string

	// List returns every posting currently published at target, split
	// into postings that translated cleanly and postings rejected for a
	// stated reason -- never silently dropped (FR-025).
	//
	// target is deliberately not called "board": spec.md's Domain
	// Language reserves "ATS board" for a company's board identifier and
	// "job board" for a multi-employer site, and warns against the bare
	// word; this one parameter carries both meanings. For an applicant
	// tracking system, target is the company's board identifier; for a
	// job board, target identifies the page to fetch.
	//
	// A reply that answers with nothing published today returns an empty
	// (or nil) jobs slice and a nil error: that is a genuine "nothing
	// today", never represented as an error. A reply this adapter cannot
	// parse -- malformed, truncated, or an unexpected shape -- is always
	// an error, never an empty slice: an empty slice here would tell the
	// run every previously known posting from this source is now gone
	// (FR-014, the mission's worst failure mode). An HTTP error (a dead
	// target, an exhausted retry budget, a cancelled context) is the
	// *Client's error, propagated unchanged.
	List(ctx context.Context, target string) ([]RawJob, []Rejection, error)
}

// RawJob is one posting translated from a source's reply, with nothing
// interpreted: no seniority, role, skills, eligibility or currency
// conversion. Those are derived later, from RawDescription and Facts, the
// structured fields a source already provides (C-002). Facts holds them as
// the source sent them.
type RawJob struct {
	// SourceKey is the adapter's Name().
	SourceKey string

	// ExternalID is the source's own identifier for this posting, when it
	// has one.
	ExternalID string

	// URL is the posting's link: its identity. For an ATS source this is
	// always the employer's own posting page, never a redirect or an
	// aggregator link (FR-007).
	URL string

	// Title is as published, clipped at MaxTitleChars.
	Title string

	// RawDescription is the description exactly as the source returned
	// it -- HTML or plain text -- untouched. It is never stored as-is; a
	// later stage extracts a short excerpt from it.
	RawDescription string

	// PostedAt is the source's stated publish date. It stays the zero
	// time.Time when the source states no date: the zero value means
	// "unknown", and nothing may replace it with the moment this run
	// collected the posting.
	PostedAt time.Time

	// EmployerName is set by a job-board adapter only, naming the
	// employer a posting is for so a later stage can record a
	// `discovered` company (D-1). An ATS adapter leaves this empty: for
	// an ATS source the employer is already a known, configured company,
	// never something discovered from the posting text.
	EmployerName string

	// EmployerID is set by a job-board adapter only: the source's own id of the
	// employer (Get on Board's attributes.company.data.id), kept as an opaque
	// string so a settings company entry can match it (`getonbrd: 1234`). It is
	// an id, not posting text, and is never derived from the name. Empty for an
	// ATS adapter and when the board gives none.
	EmployerID string

	// Attribution carries the fields the source.v1 object
	// (schemas/source.v1.json) needs, including the per-source credit
	// wording its terms require.
	Attribution Attribution

	// Facts are the places, work mode, salary and extra text the source
	// sent, as sent and within the limits in facts.go.
	Facts Facts
}

// Facts are a source's own structured statements about a posting. An adapter
// copies them and interprets nothing: a place stays the text the source
// sent, a work mode keeps the source's own word, a salary is never
// converted. A fact the source did not send, or sent in a shape this package
// cannot read, is empty (nil for the salary and its bounds, never 0), and
// the posting is kept.
type Facts struct {
	// Locations are the place names the source sent, in the order sent.
	Locations []string

	// CountryCodes are two-letter codes, only where the source sends codes.
	// A country name belongs in Locations.
	CountryCodes []string

	// WorkMode is the source's own word, e.g. "remote_local".
	WorkMode string

	// Salary is nil when the source sent none.
	Salary *Salary

	// ExtraText is text a source keeps outside its description (lists,
	// benefits and the like), in the order sent.
	ExtraText []string

	// Department is the department the source says the job belongs to:
	// trimmed, at most MaxDepartmentChars characters, "" when the source sends
	// none. Set it with the Department helper.
	Department string

	// EmploymentType is the source's own word for the contract kind (e.g.
	// "Full-time"): trimmed, at most MaxDepartmentChars characters, "" when
	// the source sends none. Set it with the EmploymentType helper.
	// TODO(FR-009): the one-line wiring (EmploymentType: facts.EmploymentType)
	// in internal/ingest/interpret.go, where parse.Input is built, is still to do.
	EmploymentType string

	// Tags are the skill or tag values the source sent, each trimmed and cut
	// to MaxTagChars, at most MaxTags of them. Set them with the Tags helper.
	// No adapter fills them yet: no recorded fixture shows such a field.
	// TODO(FR-009): after v0-20 merges, append the source's Tags that taxonomy.Vocabulary.Canonical does not
	// resolve to read.unknownSkills (deduplicated, sorted) so CountUnknownSkillTerms records them
	Tags []string

	// Language is an ISO 639-1 code in lower case, only where the source sends
	// one; "" means unknown (never guessed from the text). Set it with the
	// Language helper.
	Language string
}

// Salary is a source's pay range as sent. A nil bound was not sent.
type Salary struct {
	Min, Max           *float64
	Currency, Interval string
}

// Attribution carries the facts schemas/source.v1.json requires, named to
// mirror its fields one-to-one except where "Attribution" would collide
// with this struct's own name, so the required credit-wording field is
// named Credit here, mapping to source.v1's "attribution".
type Attribution struct {
	// Name is source.v1.name: the publisher.
	Name string

	// Type is source.v1.type: "ats", "job_board" or "user_added".
	Type string

	// URL is source.v1.url: the original posting link, the same value as
	// the enclosing RawJob.URL.
	URL string

	// Credit is source.v1.attribution: the credit wording the source's
	// terms require. Empty for an ATS source, which owes no board
	// credit; a job-board source always sets it (e.g. "Get on Board").
	Credit string

	// RetrievedAt is source.v1.retrieved_at: when this posting was
	// fetched. One List call uses the same moment for every posting it
	// returns.
	RetrievedAt time.Time
}

// Rejection names one posting a source's reply contained but that could
// not be translated into a RawJob -- most commonly, no usable link --
// carrying whatever identity is known of it and why it was refused. A
// rejection is counted and explained, never a silent drop and never an
// error for the whole reply (FR-025).
type Rejection struct {
	// ExternalID is the source's own identifier, when known.
	ExternalID string

	// URL is the posting's link, when known (e.g. present but
	// unusable -- the wrong shape for this source).
	URL string

	// Reason names what made the posting unusable.
	Reason string
}

// ClipTitle trims surrounding whitespace and truncates s to MaxTitleChars,
// on a rune boundary, so a title of unbounded length from an untrusted
// reply never reaches a RawJob uncapped (docs/source-adapter-contract.md
// obligation 6).
func ClipTitle(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= MaxTitleChars {
		return s
	}
	return string(r[:MaxTitleChars])
}
