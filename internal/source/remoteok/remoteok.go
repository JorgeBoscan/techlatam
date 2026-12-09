// Package remoteok adapts Remote OK's public JSON feed (GET remoteok.com/api,
// no key; its notice and robots.txt checked 2026-12-09) into source.RawJob
// values. Remote OK is a board (kind: board): every job links to its own
// Remote OK page and carries the "Remote OK" credit its API notice requires;
// no Remote OK logo is ever read or shown (the logo fields are not decoded),
// and apply_url is never read.
//
// The feed is one array, newest first, with no pages: its first element is
// the legal notice, not a job. location is a free-text place ("US Only",
// "Latin America", "Worldwide"), passed on as sent; an empty one or a bare
// "Remote" is no place.
package remoteok

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

const (
	sourceKey       = "remoteok"
	publisherName   = "Remote OK"
	attributionType = "job_board"
	host            = "remoteok.com" // the feed's links say "remoteOK.com"; hosts ignore case
	endpoint        = "https://remoteok.com/api"
	jobPathPrefix   = "/remote-jobs/"
	remoteWord      = "remote"
)

// Adapter is Remote OK's source.Board.
type Adapter struct {
	client *source.Client
	credit string
}

type job struct {
	ID          string          `json:"id"`
	URL         string          `json:"url"`
	Position    string          `json:"position"`
	Company     string          `json:"company"`
	Description string          `json:"description"`
	Location    json.RawMessage `json:"location"`
	Tags        json.RawMessage `json:"tags"`
	Epoch       json.RawMessage `json:"epoch"`
	SalaryMin   json.RawMessage `json:"salary_min"`
	SalaryMax   json.RawMessage `json:"salary_max"`
	Legal       *string         `json:"legal"`
}

// New builds Remote OK's adapter; credit is the site's attribution setting.
func New(c *source.Client, credit string) *Adapter { return &Adapter{client: c, credit: credit} }

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List returns the feed (source.Source).
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	p, err := a.ListPage(ctx, target)
	return p.Jobs, p.Rejections, err
}

// ListPage fetches the whole feed, one request; there is never a next page.
func (a *Adapter) ListPage(ctx context.Context, _ string) (source.Page, error) {
	body, err := a.client.Get(ctx, sourceKey, endpoint)
	if err != nil {
		return source.Page{}, fmt.Errorf("remoteok: %w", err)
	}
	if t := bytes.TrimSpace(body); len(t) == 0 || t[0] != '[' {
		return source.Page{}, fmt.Errorf("remoteok: reply is not the feed's array")
	}
	var raw []job
	if err := json.Unmarshal(body, &raw); err != nil {
		return source.Page{}, fmt.Errorf("remoteok: decode reply: %w", err)
	}
	now := time.Now().UTC()
	seen := map[string]bool{}
	var p source.Page
	for _, j := range raw {
		if j.Legal != nil && j.ID == "" {
			continue // the legal notice, not a job
		}
		rj, rej := a.translateOne(j, now)
		switch {
		case rej != nil:
			p.Rejections = append(p.Rejections, *rej)
		case !seen[rj.URL]:
			seen[rj.URL] = true
			p.Jobs = append(p.Jobs, *rj)
		}
	}
	return p, nil
}

func (a *Adapter) translateOne(j job, now time.Time) (*source.RawJob, *source.Rejection) {
	if j.URL == "" {
		return nil, &source.Rejection{ExternalID: j.ID, Reason: "job has no url"}
	}
	if !source.IsBoardPage(j.URL, host, jobPathPrefix) {
		return nil, &source.Rejection{ExternalID: j.ID, URL: j.URL, Reason: "url is not a Remote OK job page"}
	}
	var posted time.Time
	if sec := source.Int(j.Epoch); sec > 0 {
		posted = time.Unix(sec, 0).UTC()
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     j.ID,
		URL:            j.URL,
		Title:          source.ClipTitle(j.Position),
		RawDescription: j.Description,
		PostedAt:       posted,
		EmployerName:   source.ClipName(j.Company),
		Facts:          facts(j),
		Attribution: source.Attribution{
			Name: publisherName, Type: attributionType, URL: j.URL, Credit: a.credit, RetrievedAt: now,
		},
	}, nil
}

func facts(j job) source.Facts {
	var places source.Places
	if loc := strings.TrimSpace(source.Text(j.Location)); loc != "" && !strings.EqualFold(loc, remoteWord) {
		places.Location(j.Location)
	}
	locations, codes := places.Result()
	return source.Facts{
		Locations:    locations,
		CountryCodes: codes,
		Salary:       source.NewSalary(positive(j.SalaryMin), positive(j.SalaryMax), nil, nil),
		Tags:         source.Tags(j.Tags),
	}
}

// positive drops a salary bound of 0 or less: the feed sends 0 for "not
// stated", never a real pay of nothing.
func positive(raw json.RawMessage) json.RawMessage {
	var f float64
	if json.Unmarshal(raw, &f) != nil || f <= 0 {
		return nil
	}
	return raw
}
