// Package teamtailor adapts a Teamtailor career site's public RSS feed
// (https://<career site>/jobs.rss, documented by Teamtailor's "RSS feed
// how-to guide") into source.RawJob values. It never uses Teamtailor's API or
// any key: the terms make API keys company-confidential. A career site may be
// on the company's own domain, so the target is the configured career-site
// host, and only postings linked on that host are kept.
package teamtailor

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the settings.
const sourceKey = "teamtailor"

// publisherName is this adapter's Attribution.Name (the publisher, never the
// employer).
const publisherName = "Teamtailor"

// perPage is the feed's documented page size ceiling; a page shorter than it
// is the last one.
const perPage = 100

// maxPages bounds one career site's walk (10,000 postings). A site still
// sending full pages past it is an error, with what was read so far.
const maxPages = 100

// Adapter is Teamtailor's source.Source.
type Adapter struct {
	client *source.Client
	// countryFallback reports, per career site, whether a location's country
	// counts only when the location has no name (location_country: fallback).
	countryFallback func(target string) bool
}

// feed is the subset of the RSS document this adapter consumes. Channel is a
// pointer so a document with no <channel> is an error, not "no jobs".
type feed struct {
	XMLName xml.Name `xml:"rss"`
	Channel *struct {
		Items []item `xml:"item"`
	} `xml:"channel"`
}

// item is one posting. The tt: elements match by local name.
type item struct {
	Title        string     `xml:"title"`
	Description  string     `xml:"description"`
	PubDate      string     `xml:"pubDate"`
	Link         string     `xml:"link"`
	GUID         string     `xml:"guid"`
	RemoteStatus string     `xml:"remoteStatus"`
	Department   string     `xml:"department"`
	Locations    []location `xml:"locations>location"`
}

type location struct {
	Name    string `xml:"name"`
	City    string `xml:"city"`
	Country string `xml:"country"`
}

// New builds Teamtailor's source.Source from the one client every source task
// shares. countryFallback says, per career site, whether a location's country
// is only a fallback for a location with no name; nil means never.
func New(c *source.Client, countryFallback func(target string) bool) *Adapter {
	if countryFallback == nil {
		countryFallback = func(string) bool { return false }
	}
	return &Adapter{client: c, countryFallback: countryFallback}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List reads target's feed page by page until a short page. A page that is
// not an RSS document is an error, never an empty slice; when a later page
// fails, the postings already read come back with the error, so the run
// stores them but trusts nothing about what the site no longer publishes.
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	retrievedAt := time.Now().UTC()
	seen := map[string]bool{}
	var jobs []source.RawJob
	var rejections []source.Rejection
	fallback := a.countryFallback(target)
	for page := range maxPages {
		items, err := a.page(ctx, target, page*perPage)
		if err != nil {
			return jobs, rejections, fmt.Errorf("teamtailor %q: %w", target, err)
		}
		for _, it := range items {
			rj, rejection := translateOne(it, target, fallback, retrievedAt)
			switch {
			case rejection != nil:
				rejections = append(rejections, *rejection)
			case !seen[rj.URL]:
				seen[rj.URL] = true
				jobs = append(jobs, *rj)
			}
		}
		if len(items) < perPage {
			return jobs, rejections, nil
		}
	}
	return jobs, rejections, fmt.Errorf("teamtailor %q: still full pages after %d pages", target, maxPages)
}

// page fetches and decodes the feed page starting at offset.
func (a *Adapter) page(ctx context.Context, host string, offset int) ([]item, error) {
	u := url.URL{Scheme: "https", Host: host, Path: "/jobs.rss", RawQuery: fmt.Sprintf("per_page=%d", perPage)}
	if offset > 0 {
		u.RawQuery += fmt.Sprintf("&offset=%d", offset)
	}
	body, err := a.client.Get(ctx, sourceKey, u.String())
	if err != nil {
		return nil, err
	}
	var f feed
	if err := xml.Unmarshal(body, &f); err != nil {
		return nil, fmt.Errorf("decode feed: %w", err)
	}
	if f.Channel == nil {
		return nil, errors.New("feed has no <channel>")
	}
	return f.Channel.Items, nil
}

// translateOne converts one posting, or reports why it cannot be: a missing
// id or link, or a link off the configured career-site host, is a Rejection.
func translateOne(it item, host string, fallback bool, retrievedAt time.Time) (*source.RawJob, *source.Rejection) {
	id, link := strings.TrimSpace(it.GUID), strings.TrimSpace(it.Link)
	if id == "" || link == "" {
		return nil, &source.Rejection{ExternalID: id, URL: link, Reason: "posting has no guid or no link"}
	}
	if !onHost(link, host) {
		return nil, &source.Rejection{ExternalID: id, URL: link, Reason: "link is not on the career site " + host}
	}
	return &source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     id,
		URL:            link,
		Title:          source.ClipTitle(strings.TrimSpace(it.Title)),
		RawDescription: it.Description,
		PostedAt:       parseDate(it.PubDate),
		Facts:          facts(it, fallback),
		Attribution: source.Attribution{
			Name:        publisherName,
			Type:        "ats",
			URL:         link,
			RetrievedAt: retrievedAt,
		},
	}, nil
}

// facts passes on what the feed sends: each location's name and country as
// places (names, never codes), remoteStatus as the work mode, and the
// department. With fallback, a location's country is passed only when it has
// no name. The feed has no salary and no language.
func facts(it item, fallback bool) source.Facts {
	var p source.Places
	for _, l := range it.Locations {
		name, country := strings.TrimSpace(l.Name), strings.TrimSpace(l.Country)
		if fallback && name != "" {
			country = ""
		}
		p.Location(jsonString(name))
		p.Location(jsonString(country))
	}
	locations, codes := p.Result()
	return source.Facts{
		Locations:    locations,
		CountryCodes: codes,
		WorkMode:     source.WorkMode(jsonString(strings.TrimSpace(it.RemoteStatus))),
		Department:   source.Department(jsonString(it.Department)),
	}
}

// jsonString hands an XML text to the JSON-based fact helpers, so the feed's
// facts get the same limits as every other source's.
func jsonString(s string) json.RawMessage {
	b, _ := json.Marshal(s) //nolint:errchkjson // marshalling a string cannot fail
	return b
}

// onHost reports whether rawURL is https on exactly host.
func onHost(rawURL, host string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), host)
}

// parseDate parses pubDate (RFC 1123 with a numeric zone, as RSS sends it).
// Absent or unreadable is the zero time: "the source states no date".
func parseDate(s string) time.Time {
	for _, layout := range []string{time.RFC1123Z, time.RFC1123} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t
		}
	}
	return time.Time{}
}
