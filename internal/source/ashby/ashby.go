// Package ashby adapts Ashby's public job-board API into source.RawJob
// values. See docs/ARCHITECTURE.md §6.1 and docs/source-adapter-contract.md.
// It translates one company's reply and does nothing else: no database
// write, no interpretation of any field. The places, work mode and salary
// Ashby sends (includeCompensation=true adds the salary) go to RawJob.Facts
// as sent; deriving anything from them is the parsing mission's work
// (C-002, C-003).
package ashby

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the limits file.
const sourceKey = "ashby"

// publisherName is this adapter's Attribution.Name: schemas/source.v1.json
// documents "name" as the publisher, with the employer carried
// separately -- here, by nothing at all, since Ashby is an ATS source and
// RawJob.EmployerName is a board-only field (C-009: reuse source.v1,
// never redefine it).
const publisherName = "Ashby"

// endpointTemplate is Ashby's job-board endpoint (ARCHITECTURE §6.1).
// includeCompensation=true adds a "compensation" key to the reply, which
// facts reads the salary from.
const endpointTemplate = "https://api.ashbyhq.com/posting-api/job-board/%s?includeCompensation=true"

// employerPageDomain is the domain (or its subdomain) a posting's jobUrl
// must sit on to count as the employer's own posting page.
// ARCHITECTURE §6.2's company discovery names "jobs.ashbyhq.com/{board}/…"
// as the pattern; Greenhouse and Lever both also serve identical-shaped
// postings from EU data-residency subdomains, and pinning to one exact
// host would reject a legitimate subdomain variant with no error at all.
// A posting whose jobUrl sits on neither ashbyhq.com itself nor one of
// its subdomains is rejected rather than trusted at face value (FR-007).
const employerPageDomain = "ashbyhq.com"

// Adapter is Ashby's source.Source.
type Adapter struct {
	client *source.Client
}

// reply is the subset of Ashby's job-board response this adapter
// consumes. Jobs is a pointer, mirroring Greenhouse's and Lever's own
// envelope guards, so a renamed, absent or null top-level key is an
// observable error rather than reading as "publishes nothing" (FR-014).
type reply struct {
	Jobs *[]job `json:"jobs"`
}

// job is the subset of one Ashby posting this adapter consumes.
type job struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	JobURL           string `json:"jobUrl"`
	DescriptionHTML  string `json:"descriptionHtml"`
	DescriptionPlain string `json:"descriptionPlain"`

	// The members below are kept raw, so one wrongly typed value cannot fail
	// the whole reply (see facts.go in package source).
	PublishedAt        json.RawMessage `json:"publishedAt"`
	Location           json.RawMessage `json:"location"`
	SecondaryLocations json.RawMessage `json:"secondaryLocations"`
	Address            json.RawMessage `json:"address"`
	WorkplaceType      json.RawMessage `json:"workplaceType"`
	Compensation       json.RawMessage `json:"compensation"`
	Department         json.RawMessage `json:"department"`
}

// New builds Ashby's source.Source from the one client every source task
// shares. It never constructs its own client and never reads the limits
// file itself (docs/source-adapter-contract.md).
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
		return nil, nil, fmt.Errorf("ashby %q: %w", target, err)
	}

	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, nil, fmt.Errorf("ashby %q: decode reply: %w", target, err)
	}
	if r.Jobs == nil {
		return nil, nil, fmt.Errorf(
			"ashby %q: reply has no \"jobs\" array (absent, null, or an unexpected top-level shape)", target)
	}

	jobs, rejections := translate(*r.Jobs)
	return jobs, rejections, nil
}

// translate converts raw into RawJob and Rejection values, collapsing a
// posting repeated inside the same reply (by its jobUrl) to one.
func translate(raw []job) ([]source.RawJob, []source.Rejection) {
	retrievedAt := time.Now().UTC()
	seen := make(map[string]bool, len(raw))
	out := make([]source.RawJob, 0, len(raw))
	var rejections []source.Rejection

	for _, j := range raw {
		rj, rejection := translateOne(j, retrievedAt)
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
// missing link, or a link that is not Ashby's own employer-page host
// (FR-007), is a Rejection, never a RawJob and never a whole-board error.
func translateOne(j job, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	if j.JobURL == "" {
		return nil, &source.Rejection{ExternalID: j.ID, Reason: "posting has no jobUrl"}
	}
	if !isEmployerPage(j.JobURL) {
		return nil, &source.Rejection{
			ExternalID: j.ID,
			URL:        j.JobURL,
			Reason:     "jobUrl is not on " + employerPageDomain + " or a subdomain of it",
		}
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     j.ID,
		URL:            j.JobURL,
		Title:          source.ClipTitle(j.Title),
		RawDescription: description(j),
		PostedAt:       parseDate(source.Text(j.PublishedAt)),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        "ats",
			URL:         j.JobURL,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// facts passes on what Ashby sends beyond the description, as sent. Every
// place is a name, including address.postalAddress.addressCountry, which
// Ashby sends as a country name and not a code, so no country code is
// produced. The work mode is workplaceType; isRemote is not read. The
// department is the posting's department; its team and any language are not
// read (Ashby sends no language).
func facts(j job) source.Facts {
	var places source.Places
	places.Location(j.Location)
	secondary, err := source.Items(j.SecondaryLocations)
	if err != nil {
		places.Bad()
	}
	for _, item := range secondary {
		places.Location(item, "location")
	}
	places.Location(j.Address, "postalAddress", "addressCountry")
	names, codes := places.Result()

	return source.Facts{
		Locations:    names,
		CountryCodes: codes,
		WorkMode:     source.WorkMode(j.WorkplaceType),
		Salary:       salary(j.Compensation),
		Department:   source.Department(j.Department),
	}
}

// salary returns the pay of the compensation parts of type "Salary" and no
// other: bonus, equity and the like are not salary. A Salary part that sent
// none of its four values is skipped. A part that sent something unreadable
// still counts as a statement: if another Salary part differs from it in
// anything, the posting states no single salary and none is sent.
func salary(compensation json.RawMessage) *source.Salary {
	parts, _ := source.Items(source.Field(compensation, "summaryComponents"))
	var found *source.Salary
	for _, part := range parts {
		if source.Text(source.Field(part, "compensationType")) != "Salary" {
			continue
		}
		values := []json.RawMessage{
			source.Field(part, "minValue"), source.Field(part, "maxValue"),
			source.Field(part, "currencyCode"), source.Field(part, "interval"),
		}
		if !slices.ContainsFunc(values, source.Sent) {
			continue
		}
		s := source.NewSalary(values[0], values[1], values[2], values[3])
		if s == nil {
			s = &source.Salary{} // sent, but nothing in it was readable
		}
		if found != nil && !reflect.DeepEqual(found, s) {
			return nil
		}
		found = s
	}
	if found == nil || *found == (source.Salary{}) {
		return nil
	}
	return found
}

// description passes j's description through untouched, preferring
// Ashby's HTML field when present, otherwise its plain-text field.
// Neither is reformatted.
func description(j job) string {
	if j.DescriptionHTML != "" {
		return j.DescriptionHTML
	}
	return j.DescriptionPlain
}

// isEmployerPage reports whether rawURL's host is employerPageDomain
// itself or one of its subdomains -- never any other domain, including
// one that merely ends with the same letters (e.g. "notashbyhq.com").
func isEmployerPage(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == employerPageDomain || strings.HasSuffix(host, "."+employerPageDomain)
}

// parseDate parses Ashby's publishedAt, an RFC 3339 timestamp. An absent
// value leaves PostedAt at its zero value, which means "the source states
// no date" -- never replaced by the moment this run collected the
// posting. A value that is present but fails to parse is treated the
// same as absent (zero): an unparseable date is a data-quality defect in
// that one field, not evidence the posting itself is unusable.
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
