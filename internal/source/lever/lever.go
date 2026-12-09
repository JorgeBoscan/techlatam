// Package lever adapts Lever's public postings API into source.RawJob
// values. See docs/ARCHITECTURE.md §6.1 and docs/source-adapter-contract.md.
// It translates one company's reply and does nothing else: no database
// write, no interpretation of any field.
package lever

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the limits file.
const sourceKey = "lever"

// publisherName is this adapter's Attribution.Name: schemas/source.v1.json
// documents "name" as the publisher, with the employer carried
// separately by the job's own company field, not by this attribution
// object (C-009: reuse source.v1, never redefine it). An earlier reading
// of T023's own obligations (mirroring Greenhouse's T022 step 4) put the
// employer here instead; the WP04 review corrected it (docs/DECISIONS.md).
const publisherName = "Lever"

// endpointTemplate is Lever's postings endpoint (ARCHITECTURE §6.1).
// mode=json returns every one of target's postings in one request
// (FR-003).
const endpointTemplate = "https://api.lever.co/v0/postings/%s?mode=json"

// employerPageDomain is the domain (or its subdomain) a posting's
// hostedUrl must sit on to count as the employer's own posting page --
// the pattern ARCHITECTURE §6.2's company discovery names for Lever.
// Lever also serves the identical shape from its EU data-residency
// boards (jobs.eu.lever.co): pinning to one exact host would reject
// those legitimate postings with no error at all. A posting whose
// hostedUrl sits on neither lever.co itself nor one of its subdomains is
// rejected rather than trusted at face value (FR-007).
const employerPageDomain = "lever.co"

// Adapter is Lever's source.Source.
type Adapter struct {
	client *source.Client
}

// posting is the subset of one Lever posting this adapter consumes. Lever
// returns a bare JSON array of these, not a wrapper object.
type posting struct {
	ID               string `json:"id"`
	Text             string `json:"text"`
	HostedURL        string `json:"hostedUrl"`
	Description      string `json:"description"`
	DescriptionPlain string `json:"descriptionPlain"`

	// The members below are kept raw, so one wrongly typed value cannot fail
	// the whole reply (see facts.go in package source).
	CreatedAt       json.RawMessage `json:"createdAt"`
	Country         json.RawMessage `json:"country"`
	Categories      json.RawMessage `json:"categories"`
	WorkplaceType   json.RawMessage `json:"workplaceType"`
	SalaryRange     json.RawMessage `json:"salaryRange"`
	Lists           json.RawMessage `json:"lists"`
	Additional      json.RawMessage `json:"additional"`
	AdditionalPlain json.RawMessage `json:"additionalPlain"`
}

// New builds Lever's source.Source from the one client every source task
// shares. It never constructs its own client and never reads the limits
// file itself (docs/source-adapter-contract.md).
func New(c *source.Client) *Adapter {
	return &Adapter{client: c}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List fetches target's postings in one request (FR-003) and translates
// them. A reply this adapter cannot decode is an error, never an empty
// slice (FR-014); a reply with nothing published is an empty slice and a
// nil error.
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	body, err := a.client.Get(ctx, sourceKey, fmt.Sprintf(endpointTemplate, url.PathEscape(target)))
	if err != nil {
		return nil, nil, fmt.Errorf("lever %q: %w", target, err)
	}

	// raw stays nil both before Unmarshal runs and after decoding a
	// top-level JSON null -- the only two cases that leave it nil, since
	// decoding "[]" allocates a non-nil, empty slice (see the Go
	// encoding/json behaviour for nil vs. empty-array targets) and any
	// other top-level shape (an object, a bare scalar) fails to decode
	// into []posting with an error already. A bare null body is this
	// source's one way to report an unexpected top-level shape silently,
	// so it must be an error too (FR-014), never an empty slice.
	var raw []posting
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, nil, fmt.Errorf("lever %q: decode reply: %w", target, err)
	}
	if raw == nil {
		return nil, nil, fmt.Errorf("lever %q: reply is a top-level null, not a postings array", target)
	}

	jobs, rejections := translate(raw)
	return jobs, rejections, nil
}

// translate converts raw into RawJob and Rejection values, collapsing a
// posting repeated inside the same reply (by its hostedUrl) to one.
func translate(raw []posting) ([]source.RawJob, []source.Rejection) {
	retrievedAt := time.Now().UTC()
	seen := make(map[string]bool, len(raw))
	out := make([]source.RawJob, 0, len(raw))
	var rejections []source.Rejection

	for _, p := range raw {
		rj, rejection := translateOne(p, retrievedAt)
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
// missing link, or a link that is not Lever's own employer-page host
// (FR-007), is a Rejection, never a RawJob and never a whole-reply error.
func translateOne(p posting, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	if p.HostedURL == "" {
		return nil, &source.Rejection{ExternalID: p.ID, Reason: "posting has no hostedUrl"}
	}
	if !isEmployerPage(p.HostedURL) {
		return nil, &source.Rejection{
			ExternalID: p.ID,
			URL:        p.HostedURL,
			Reason:     "hostedUrl is not on " + employerPageDomain + " or a subdomain of it",
		}
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     p.ID,
		URL:            p.HostedURL,
		Title:          source.ClipTitle(p.Text),
		RawDescription: description(p),
		PostedAt:       postedAt(source.Int(p.CreatedAt)),
		Facts:          facts(p),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        "ats",
			URL:         p.HostedURL,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// description passes p's description through untouched, whichever of
// Lever's two description fields is present: HTML (description) when
// set, otherwise plain text (descriptionPlain). Neither is reformatted.
func description(p posting) string {
	if p.Description != "" {
		return p.Description
	}
	return p.DescriptionPlain
}

// facts passes on what Lever sends beyond the description, as sent: the
// places and the two-letter country, the work mode, the salary range and the
// text kept outside the description, and the department.
func facts(p posting) source.Facts {
	var places source.Places
	places.Location(p.Categories, "location")
	places.LocationList(p.Categories, "allLocations")
	places.Code(p.Country)
	locations, countryCodes := places.Result()

	return source.Facts{
		Locations:    locations,
		CountryCodes: countryCodes,
		WorkMode:     source.WorkMode(p.WorkplaceType),
		Salary: source.NewSalary(
			source.Field(p.SalaryRange, "min"), source.Field(p.SalaryRange, "max"),
			source.Field(p.SalaryRange, "currency"), source.Field(p.SalaryRange, "interval")),
		ExtraText:  source.ExtraText(extraText(p)),
		Department: department(p),

		EmploymentType: source.EmploymentType(source.Field(p.Categories, "commitment")),
	}
}

// department is categories.department, or categories.team when Lever sent no
// department (a posting may carry either). Lever sends no language.
func department(p posting) string {
	if d := source.Department(source.Field(p.Categories, "department")); d != "" {
		return d
	}
	return source.Department(source.Field(p.Categories, "team"))
}

// extraText lists the text outside the description in the order Lever sends
// it: each list's text then content, then additional, or additionalPlain
// when there is no additional (the same HTML-or-plain choice as the
// description). Anything that is not a string is left out, and only it.
func extraText(p posting) []string {
	var pieces []string
	lists, _ := source.Items(p.Lists)
	for _, list := range lists {
		pieces = append(pieces, source.Text(source.Field(list, "text")), source.Text(source.Field(list, "content")))
	}
	if more := source.Text(p.Additional); more != "" {
		return append(pieces, more)
	}
	return append(pieces, source.Text(p.AdditionalPlain))
}

// isEmployerPage reports whether rawURL's host is employerPageDomain
// itself or one of its subdomains -- never any other domain, including
// one that merely ends with the same letters (e.g. "notlever.co").
func isEmployerPage(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == employerPageDomain || strings.HasSuffix(host, "."+employerPageDomain)
}

// postedAt converts Lever's createdAt, milliseconds since the Unix
// epoch, to a time.Time. A zero, negative or absent value leaves PostedAt
// at its zero value -- "the source states no date" -- rather than
// producing the year-1970 timestamp a literal epoch-zero would otherwise
// yield.
func postedAt(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}
