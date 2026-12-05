// Package greenhouse adapts Greenhouse's public job-board API into
// source.RawJob values. See docs/ARCHITECTURE.md §6.1 and
// docs/source-adapter-contract.md. It translates one company's reply and does
// nothing else: no database write, no interpretation of any field.
package greenhouse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the limits file.
const sourceKey = "greenhouse"

// publisherName is this adapter's Attribution.Name: schemas/source.v1.json
// documents "name" as the publisher (its own example is literally
// "Greenhouse"), with the employer carried separately by the job's own
// company field, not by this attribution object (C-009: reuse source.v1,
// never redefine it). An earlier reading of T022 step 4 put the employer
// here instead; the WP04 review corrected it (docs/DECISIONS.md).
const publisherName = "Greenhouse"

// endpointTemplate is Greenhouse's job-board endpoint (ARCHITECTURE §6.1).
// content=true includes each posting's HTML description, which this
// adapter passes through untouched on RawJob.RawDescription.
const endpointTemplate = "https://boards-api.greenhouse.io/v1/boards/%s/jobs?content=true"

// employerPageDomain is the domain (or its subdomain) a posting's
// absolute_url must sit on to count as the employer's own posting page.
// ARCHITECTURE §6.2's company discovery names "job-boards.greenhouse.io"
// as the pattern, but Greenhouse also serves the identical shape from its
// legacy host (boards.greenhouse.io) and its EU data-residency boards
// (job-boards.eu.greenhouse.io): pinning to one exact host would reject
// those legitimate postings with no error at all. A posting whose
// absolute_url sits on neither greenhouse.io itself nor one of its
// subdomains is not trusted: the posting is linked through
// canonicalURLTemplate instead (maintainer, 2026-12-05).
const employerPageDomain = "greenhouse.io"

// canonicalURLTemplate is Greenhouse's own board page for one posting
// (board token, posting id). Most large employers put their careers site
// in absolute_url; this page redirects there, and its host is fixed here,
// never chosen by the reply.
const canonicalURLTemplate = "https://job-boards.greenhouse.io/%s/jobs/%d"

// Adapter is Greenhouse's source.Source.
type Adapter struct {
	client *source.Client
}

// reply is the subset of Greenhouse's job-board response this adapter
// consumes; everything else in a real reply is ignored. Jobs is a
// pointer so List can tell "jobs": [] (a genuine, empty reply) apart from
// a "jobs" key that is absent, null, or renamed -- json.Unmarshal leaves
// a plain []job field at its zero value (nil) in every one of those
// cases too, which is exactly how an unexpected envelope shape used to
// read as "publishes nothing" instead of an error (FR-014).
type reply struct {
	Jobs *[]job `json:"jobs"`
}

// job is the subset of one Greenhouse posting this adapter consumes.
type job struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	AbsoluteURL string `json:"absolute_url"`
	Content     string `json:"content"`

	// FirstPublished and Location are kept raw, so one wrongly typed value
	// cannot fail the whole reply (source.Text and source.Places read them).
	FirstPublished json.RawMessage `json:"first_published"`
	Location       json.RawMessage `json:"location"`
	Departments    json.RawMessage `json:"departments"`
}

// New builds Greenhouse's source.Source from the one client every source
// task shares. It never constructs its own client and never reads the
// limits file itself (docs/source-adapter-contract.md).
func New(c *source.Client) *Adapter {
	return &Adapter{client: c}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List fetches target's board in one request (FR-003) and translates it.
// A reply this adapter cannot decode is an error, never an empty slice
// (FR-014); a reply with nothing published is an empty slice and a nil
// error.
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	body, err := a.client.Get(ctx, sourceKey, fmt.Sprintf(endpointTemplate, url.PathEscape(target)))
	if err != nil {
		return nil, nil, fmt.Errorf("greenhouse %q: %w", target, err)
	}

	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, nil, fmt.Errorf("greenhouse %q: decode reply: %w", target, err)
	}
	if r.Jobs == nil {
		return nil, nil, fmt.Errorf(
			"greenhouse %q: reply has no \"jobs\" array (absent, null, or an unexpected top-level shape)", target)
	}

	jobs, rejections := translate(*r.Jobs, target)
	return jobs, rejections, nil
}

// translate converts raw into RawJob and Rejection values, collapsing a
// posting repeated inside the same reply (by its absolute_url) to one.
func translate(raw []job, board string) ([]source.RawJob, []source.Rejection) {
	retrievedAt := time.Now().UTC()
	seen := make(map[string]bool, len(raw))
	out := make([]source.RawJob, 0, len(raw))
	var rejections []source.Rejection

	for _, j := range raw {
		rj, rejection := translateOne(j, board, retrievedAt)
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
// missing link is a Rejection, never a RawJob and never a whole-board
// error. A link off Greenhouse's hosts is replaced by the canonical board
// page (canonicalURLTemplate), so no host the reply chose is ever stored.
func translateOne(j job, board string, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	id := strconv.FormatInt(j.ID, 10)
	if j.AbsoluteURL == "" {
		return nil, &source.Rejection{ExternalID: id, Reason: "posting has no absolute_url"}
	}
	link := j.AbsoluteURL
	if !isEmployerPage(link) {
		link = fmt.Sprintf(canonicalURLTemplate, url.PathEscape(board), j.ID)
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     id,
		URL:            link,
		Title:          source.ClipTitle(j.Title),
		RawDescription: j.Content,
		PostedAt:       parseDate(source.Text(j.FirstPublished)),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        "ats",
			URL:         link,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// facts passes on what Greenhouse sends: location.name, as sent, and the
// department. Its reply has no work mode, salary or language (research.md).
// The department is departments[0].name, which the same ?content=true call
// already returns; a posting in several departments reports the first.
func facts(j job) source.Facts {
	var p source.Places
	p.Location(j.Location, "name")
	locations, countryCodes := p.Result()
	departments, _ := source.Items(j.Departments)
	var department string
	if len(departments) > 0 {
		department = source.Department(source.Field(departments[0], "name"))
	}
	return source.Facts{Locations: locations, CountryCodes: countryCodes, Department: department}
}

// isEmployerPage reports whether rawURL's host is employerPageDomain
// itself or one of its subdomains -- never any other domain, including
// one that merely ends with the same letters (e.g. "notgreenhouse.io").
func isEmployerPage(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == employerPageDomain || strings.HasSuffix(host, "."+employerPageDomain)
}

// parseDate parses Greenhouse's first_published, an RFC 3339 timestamp.
// An absent value leaves PostedAt at its zero value, which means "the
// source states no date" -- never replaced by the moment this run
// collected the posting. A value that is present but fails to parse is
// treated the same as absent (zero), as is a first_published of another type
// than text, a deliberate choice: an unreadable date is a data-quality defect in that one field, not evidence the
// posting itself is unusable, so it does not go through Rejection the
// way a missing link does.
func parseDate(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
