// Package gem adapts Gem's public job-board API into source.RawJob values
// (https://help.gem.com, "The Job Board API": keyless, documented, JSON). It
// translates one company's reply and does nothing else: no database write,
// no interpretation of any field. The places, work mode and department Gem
// sends go to RawJob.Facts as sent.
package gem

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the settings.
const sourceKey = "gem"

// publisherName is this adapter's Attribution.Name: the publisher, never the
// employer (schemas/source.v1.json).
const publisherName = "Gem"

// endpointTemplate is Gem's job-board endpoint for one vanity path. It
// replies with every published posting in one JSON array.
const endpointTemplate = "https://api.gem.com/job_board/v0/%s/job_posts/"

// employerPageDomain is the domain (or a subdomain of it) a posting's
// absolute_url must sit on to be stored as is: applicants apply on
// jobs.gem.com.
const employerPageDomain = "gem.com"

// canonicalURLTemplate is Gem's own page for one posting (vanity path,
// posting id). A posting whose absolute_url is off gem.com is linked here
// instead, so no host the reply chose is ever stored.
const canonicalURLTemplate = "https://jobs.gem.com/%s/%s"

// Adapter is Gem's source.Source.
type Adapter struct {
	client *source.Client
}

// job is the subset of one Gem posting this adapter consumes.
type job struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	AbsoluteURL      string `json:"absolute_url"`
	Content          string `json:"content"`
	ContentPlain     string `json:"content_plain"`
	FirstPublishedAt string `json:"first_published_at"`

	// Facts, kept raw so one wrongly typed value cannot fail the whole reply.
	Location     json.RawMessage `json:"location"`
	Offices      json.RawMessage `json:"offices"`
	LocationType json.RawMessage `json:"location_type"`
	Departments  json.RawMessage `json:"departments"`
	EmpType      json.RawMessage `json:"employment_type"`
}

// New builds Gem's source.Source from the one client every source task
// shares.
func New(c *source.Client) *Adapter {
	return &Adapter{client: c}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List fetches target's board in one request and translates it. A reply that
// is not a JSON array (including null) is an error, never an empty slice; an
// empty array is an empty slice and a nil error.
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	body, err := a.client.Get(ctx, sourceKey, fmt.Sprintf(endpointTemplate, url.PathEscape(target)))
	if err != nil {
		return nil, nil, fmt.Errorf("gem %q: %w", target, err)
	}
	var posts *[]job
	if err := json.Unmarshal(body, &posts); err != nil {
		return nil, nil, fmt.Errorf("gem %q: decode reply: %w", target, err)
	}
	if posts == nil {
		return nil, nil, fmt.Errorf("gem %q: reply is null, not an array of job posts", target)
	}
	jobs, rejections := translate(*posts, target)
	return jobs, rejections, nil
}

// translate converts raw into RawJob and Rejection values, collapsing a
// posting repeated inside the same reply (by its link) to one.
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

// translateOne converts one posting, or reports why it cannot be: a missing
// link or id is a Rejection. A link off gem.com is replaced by the canonical
// posting page.
func translateOne(j job, board string, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	if j.AbsoluteURL == "" || j.ID == "" {
		return nil, &source.Rejection{ExternalID: j.ID, Reason: "posting has no absolute_url or no id"}
	}
	link := j.AbsoluteURL
	if !isEmployerPage(link) {
		link = fmt.Sprintf(canonicalURLTemplate, url.PathEscape(board), url.PathEscape(j.ID))
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     j.ID,
		URL:            link,
		Title:          source.ClipTitle(j.Title),
		RawDescription: description(j),
		PostedAt:       parseDate(j.FirstPublishedAt),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        "ats",
			URL:         link,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// facts passes on what Gem sends: location.name and each office's
// location.name as places, location_type as the work mode, and the first
// department's name. Gem sends no salary field and no language.
func facts(j job) source.Facts {
	var p source.Places
	p.Location(j.Location, "name")
	offices, err := source.Items(j.Offices)
	if err != nil {
		p.Bad()
	}
	for _, o := range offices {
		p.Location(o, "location", "name")
	}
	locations, codes := p.Result()
	departments, _ := source.Items(j.Departments)
	var department string
	if len(departments) > 0 {
		department = source.Department(source.Field(departments[0], "name"))
	}
	return source.Facts{
		Locations:    locations,
		CountryCodes: codes,
		WorkMode:     source.WorkMode(j.LocationType),
		Department:   department,

		EmploymentType: source.EmploymentType(j.EmpType),
	}
}

// description passes the HTML content through untouched, falling back to
// the plain-text content.
func description(j job) string {
	if j.Content != "" {
		return j.Content
	}
	return j.ContentPlain
}

// isEmployerPage reports whether rawURL is https on employerPageDomain or a
// subdomain of it -- never a domain that merely ends with the same letters.
func isEmployerPage(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	return host == employerPageDomain || strings.HasSuffix(host, "."+employerPageDomain)
}

// parseDate parses first_published_at (RFC 3339). Absent or unreadable is the
// zero time: "the source states no date", never the moment of collection.
func parseDate(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
