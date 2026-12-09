// Package jobicy adapts Jobicy's public jobs API (GET jobicy.com/api/jobs,
// no key; docs, terms and robots.txt checked 2026-12-09) into source.RawJob
// values. Jobicy is a board (kind: board): every job links to its own Jobicy
// page, where its terms require applications to go, and carries the
// "Jobicy" credit; it is never presented as our own listing.
//
// The request asks only for jobs Jobicy files under Latin America
// (geo=latam), which includes its "Anywhere" jobs. The feed covers the last
// seven days, newest first, and is cursor-paged. jobGeo is a comma-separated
// list of places ("LATAM,  Canada,  USA"), passed on one place per item.
package jobicy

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

const (
	sourceKey       = "jobicy"
	publisherName   = "Jobicy"
	attributionType = "job_board"
	host            = "jobicy.com"
	// endpoint is the unified jobs API at its largest page (100), Latin
	// America only; a later page adds &cursor=<nextCursor>.
	endpoint      = "https://jobicy.com/api/jobs?count=100&geo=latam"
	jobPathPrefix = "/jobs/"
)

// Adapter is Jobicy's source.Board.
type Adapter struct {
	client *source.Client
	credit string
}

type reply struct {
	Jobs       *[]job  `json:"jobs"`
	NextCursor *string `json:"nextCursor"`
	HasMore    bool    `json:"hasMore"`
}

type job struct {
	ID          json.RawMessage `json:"id"`
	URL         string          `json:"url"`
	Title       string          `json:"jobTitle"`
	CompanyName string          `json:"companyName"`
	CompanySlug string          `json:"companySlug"`
	Description string          `json:"jobDescription"`
	Geo         json.RawMessage `json:"jobGeo"`
	JobType     json.RawMessage `json:"jobType"`
	PubDate     json.RawMessage `json:"pubDate"`
	SalaryMin   json.RawMessage `json:"salaryMin"`
	SalaryMax   json.RawMessage `json:"salaryMax"`
	Currency    json.RawMessage `json:"salaryCurrency"`
	Period      json.RawMessage `json:"salaryPeriod"`
}

// New builds Jobicy's adapter; credit is the site's attribution setting.
func New(c *source.Client, credit string) *Adapter { return &Adapter{client: c, credit: credit} }

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List returns the one page target names (source.Source).
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	p, err := a.ListPage(ctx, target)
	return p.Jobs, p.Rejections, err
}

// ListPage fetches one page: source.FirstPage for the newest, else the
// cursor the previous page returned.
func (a *Adapter) ListPage(ctx context.Context, target string) (source.Page, error) {
	u := endpoint
	if target != source.FirstPage {
		u += "&cursor=" + url.QueryEscape(target)
	}
	body, err := a.client.Get(ctx, sourceKey, u)
	if err != nil {
		return source.Page{}, fmt.Errorf("jobicy %q: %w", target, err)
	}
	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return source.Page{}, fmt.Errorf("jobicy %q: decode reply: %w", target, err)
	}
	if r.Jobs == nil {
		return source.Page{}, fmt.Errorf("jobicy %q: reply has no \"jobs\" array", target)
	}
	p := a.translate(*r.Jobs)
	if r.HasMore && r.NextCursor != nil && *r.NextCursor != "" && len(*r.Jobs) > 0 {
		p.NextTarget, p.HasNext = *r.NextCursor, true
	}
	return p, nil
}

func (a *Adapter) translate(raw []job) source.Page {
	now := time.Now().UTC()
	seen := map[string]bool{}
	var p source.Page
	for _, j := range raw {
		rj, rej := a.translateOne(j, now)
		switch {
		case rej != nil:
			p.Rejections = append(p.Rejections, *rej)
		case !seen[rj.URL]:
			seen[rj.URL] = true
			p.Jobs = append(p.Jobs, *rj)
		}
	}
	return p
}

func (a *Adapter) translateOne(j job, now time.Time) (*source.RawJob, *source.Rejection) {
	id := externalID(j.ID)
	if j.URL == "" {
		return nil, &source.Rejection{ExternalID: id, Reason: "job has no url"}
	}
	if !source.IsBoardPage(j.URL, host, jobPathPrefix) {
		return nil, &source.Rejection{ExternalID: id, URL: j.URL, Reason: "url is not a Jobicy job page"}
	}
	posted, _ := time.Parse(time.RFC3339, source.Text(j.PubDate)) // unparseable stays zero: unknown
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     id,
		URL:            j.URL,
		Title:          source.ClipTitle(j.Title),
		RawDescription: j.Description,
		PostedAt:       posted.UTC(),
		EmployerName:   source.ClipName(j.CompanyName),
		EmployerID:     source.ClipName(j.CompanySlug),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name: publisherName, Type: attributionType, URL: j.URL, Credit: a.credit, RetrievedAt: now,
		},
	}, nil
}

// externalID reads id, a number in the reply, or a string.
func externalID(raw json.RawMessage) string {
	if n := source.Int(raw); n > 0 {
		return strconv.FormatInt(n, 10)
	}
	return source.Text(raw)
}

func facts(j job) source.Facts {
	var places source.Places
	if source.Sent(j.Geo) && !isString(j.Geo) {
		places.Bad()
	}
	for item := range strings.SplitSeq(source.Text(j.Geo), ",") {
		if item = strings.TrimSpace(item); item != "" {
			b, _ := json.Marshal(item)
			places.Location(b)
		}
	}
	locations, codes := places.Result()
	var employment json.RawMessage
	if items, err := source.Items(j.JobType); err == nil && len(items) > 0 {
		employment = items[0]
	}
	return source.Facts{
		Locations:      locations,
		CountryCodes:   codes,
		Salary:         source.NewSalary(j.SalaryMin, j.SalaryMax, j.Currency, j.Period),
		EmploymentType: source.EmploymentType(employment),
	}
}

func isString(raw json.RawMessage) bool {
	var s string
	return json.Unmarshal(raw, &s) == nil
}
