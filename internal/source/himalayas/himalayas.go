// Package himalayas adapts Himalayas' public remote-jobs browse API
// (GET himalayas.app/jobs/api, no key; docs and terms checked 2026-12-09)
// into source.RawJob values. Himalayas is a board (kind: board): every job
// links to its applicationLink, the Himalayas page its API terms require
// every Apply action to use, carries the site's credit wording, and names
// its employer, never Himalayas. Its jobs are shown only on our own pages:
// the website never emits JobPosting structured data (PRD §8.3, F19).
//
// The feed is cursor-paged, 20 jobs a page, most recently updated first.
// locationRestrictions lists country names; the API documents an empty list
// as "worldwide", so a sent, empty list is passed on as the place
// "worldwide". Nothing else is interpreted: seniority, timezones and
// categories are not read.
package himalayas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

const (
	sourceKey       = "himalayas"
	publisherName   = "Himalayas"
	attributionType = "job_board"
	host            = "himalayas.app"
	// pageSize is the API's own maximum (20).
	pageSize = 20
	// endpoint is the browse feed; a later page adds &cursor=<nextCursor>.
	// Never the search endpoint: its pages use page=, which robots.txt
	// disallows (checked 2026-12-09).
	endpoint = "https://himalayas.app/jobs/api?limit=%d"
	// jobPathPrefix is the path of a Himalayas job page,
	// /companies/<company>/jobs/<slug>.
	jobPathPrefix = "/companies/"
	// worldwide is the place a sent, empty locationRestrictions stands for.
	worldwide = "worldwide"
)

// Adapter is Himalayas' source.Board.
type Adapter struct {
	client *source.Client
	credit string
}

type reply struct {
	Jobs       *[]job `json:"jobs"`
	NextCursor string `json:"nextCursor"`
}

type job struct {
	Title           string          `json:"title"`
	CompanyName     string          `json:"companyName"`
	CompanySlug     string          `json:"companySlug"`
	Description     string          `json:"description"`
	ApplicationLink string          `json:"applicationLink"`
	GUID            string          `json:"guid"`
	PubDate         json.RawMessage `json:"pubDate"`
	Locations       json.RawMessage `json:"locationRestrictions"`
	EmploymentType  json.RawMessage `json:"employmentType"`
	MinSalary       json.RawMessage `json:"minSalary"`
	MaxSalary       json.RawMessage `json:"maxSalary"`
	Currency        json.RawMessage `json:"currency"`
	SalaryPeriod    json.RawMessage `json:"salaryPeriod"`
}

// New builds Himalayas' adapter; credit is the site's attribution setting.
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
	u := fmt.Sprintf(endpoint, pageSize)
	if target != source.FirstPage {
		u += "&cursor=" + url.QueryEscape(target)
	}
	body, err := a.client.Get(ctx, sourceKey, u)
	if err != nil {
		return source.Page{}, fmt.Errorf("himalayas %q: %w", target, err)
	}
	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return source.Page{}, fmt.Errorf("himalayas %q: decode reply: %w", target, err)
	}
	if r.Jobs == nil {
		return source.Page{}, fmt.Errorf("himalayas %q: reply has no \"jobs\" array", target)
	}
	p := a.translate(*r.Jobs)
	if r.NextCursor != "" && len(*r.Jobs) > 0 {
		p.NextTarget, p.HasNext = r.NextCursor, true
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

// translateOne refuses a job without a Himalayas applicationLink: that link
// is the job's identity and the only apply link its terms allow.
func (a *Adapter) translateOne(j job, now time.Time) (*source.RawJob, *source.Rejection) {
	link := j.ApplicationLink
	if link == "" {
		return nil, &source.Rejection{ExternalID: j.GUID, Reason: "job has no applicationLink"}
	}
	if !source.IsBoardPage(link, host, jobPathPrefix) {
		return nil, &source.Rejection{ExternalID: j.GUID, URL: link,
			Reason: "applicationLink is not a Himalayas job page"}
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     j.GUID,
		URL:            link,
		Title:          source.ClipTitle(j.Title),
		RawDescription: j.Description,
		PostedAt:       unixDate(source.Int(j.PubDate)),
		EmployerName:   source.ClipName(j.CompanyName),
		EmployerID:     source.ClipName(j.CompanySlug),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name: publisherName, Type: attributionType, URL: link, Credit: a.credit, RetrievedAt: now,
		},
	}, nil
}

func facts(j job) source.Facts {
	var places source.Places
	items, err := source.Items(j.Locations)
	switch {
	case err != nil:
		places.Bad()
	case source.Sent(j.Locations) && len(items) == 0:
		places.Location(json.RawMessage(`"` + worldwide + `"`))
	}
	for _, it := range items {
		places.Location(it)
	}
	locations, codes := places.Result()
	return source.Facts{
		Locations:      locations,
		CountryCodes:   codes,
		Salary:         source.NewSalary(j.MinSalary, j.MaxSalary, j.Currency, j.SalaryPeriod),
		EmploymentType: source.EmploymentType(j.EmploymentType),
	}
}

// unixDate is the zero time (unknown) for a missing or non-positive count.
func unixDate(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}
