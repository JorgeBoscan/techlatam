// Package workday adapts a Workday career site's job list into source.RawJob
// values, through the JSON calls the career site itself makes
// (/wday/cxs/<tenant>/<site>/jobs, then one detail call per posting for its
// description). The calls are undocumented, so the adapter is strict: a reply
// of any other shape fails the task, never reads as "no jobs". A bot-challenge
// page fails it too, at once (source.Client never retries one).
package workday

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceKey is this adapter's Name() and its key in the settings.
const sourceKey = "workday"

// publisherName is this adapter's Attribution.Name (the publisher, never the
// employer).
const publisherName = "Workday"

// pageSize is the list call's page size; Workday serves at most 20.
const pageSize = 20

// maxPages bounds one company's list walk: 2,000 postings, the most Workday
// lists for one search (a tenant with more reports a total of 2,000).
const maxPages = 100

// targetPattern is a company id: "<tenant>.wd<N>.myworkdayjobs.com/<site>",
// the same shape schemas/data/settings/company.json requires.
var targetPattern = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)\.wd[0-9]{1,3}\.myworkdayjobs\.com/([A-Za-z0-9_-]+)$`)

// pathPattern is a posting's externalPath: "/job/..." with no query,
// fragment or host of its own (isJobPath also refuses a ".." segment).
var pathPattern = regexp.MustCompile(`^/job/[A-Za-z0-9_.\-/]+$`)

// Adapter is Workday's source.Source.
type Adapter struct {
	client *source.Client
}

// listReply is one list page. Both fields are pointers so a reply missing
// either is an error. Workday states the total on the first page only.
type listReply struct {
	Total       *int       `json:"total"`
	JobPostings *[]posting `json:"jobPostings"`
}

type posting struct {
	Title        string `json:"title"`
	ExternalPath string `json:"externalPath"`
}

// detailReply is one posting's detail; JobPostingInfo must be present.
type detailReply struct {
	JobPostingInfo *struct {
		Title          string `json:"title"`
		JobDescription string `json:"jobDescription"`
		StartDate      string `json:"startDate"`

		// Facts, kept raw so one wrongly typed value cannot fail the reply.
		Location               json.RawMessage `json:"location"`
		AdditionalLocations    json.RawMessage `json:"additionalLocations"`
		Country                json.RawMessage `json:"country"`
		JobRequisitionLocation json.RawMessage `json:"jobRequisitionLocation"`
		RemoteType             json.RawMessage `json:"remoteType"`
		TimeType               json.RawMessage `json:"timeType"`
	} `json:"jobPostingInfo"`
}

// site is one parsed company id.
type site struct {
	host, tenant, name string
}

// detailResult is one posting's detail call, in list order.
type detailResult struct {
	job  source.RawJob
	err  error
	done bool
}

// isJobPath reports whether p is a plain job path: pathPattern, and no ".."
// segment.
func isJobPath(p string) bool {
	return pathPattern.MatchString(p) && !strings.Contains(p, "..")
}

// New builds Workday's source.Source from the one client every source task
// shares.
func New(c *source.Client) *Adapter {
	return &Adapter{client: c}
}

// Name is this adapter's source key.
func (a *Adapter) Name() string { return sourceKey }

// List walks target's job list and reads each posting's detail. A later
// failure returns what was read so far with the error, so the run stores it
// as partial and closes nothing.
func (a *Adapter) List(ctx context.Context, target string) ([]source.RawJob, []source.Rejection, error) {
	s, err := parseTarget(target)
	if err != nil {
		return nil, nil, err
	}
	postings, rejections, listErr := a.listAll(ctx, s)
	// A challenge ends the task at once: no further call to the site.
	if listErr != nil && (len(postings) == 0 || errors.Is(listErr, source.ErrChallenge)) {
		return nil, nil, fmt.Errorf("workday %q: %w", target, listErr)
	}
	jobs, gone, err := a.details(ctx, s, postings)
	rejections = append(rejections, gone...)
	if err = cmp.Or(err, listErr); err != nil {
		return jobs, rejections, fmt.Errorf("workday %q: %w", target, err)
	}
	return jobs, rejections, nil
}

// details reads each posting's detail, up to the client's per-host
// concurrency at once (the shared rate limit still holds). A posting gone
// between list and detail (404 or 410) is rejected and the rest go on; any
// other failure stops the rest, returning what was read.
func (a *Adapter) details(
	ctx context.Context,
	s site,
	postings []posting,
) ([]source.RawJob, []source.Rejection, error) {
	retrievedAt := time.Now().UTC()
	results := make([]detailResult, len(postings))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(a.client.HostConcurrency(sourceKey))
	for i, p := range postings {
		g.Go(func() error {
			j, err := a.detail(gctx, s, p, retrievedAt)
			results[i] = detailResult{job: j, err: err, done: true}
			if err != nil && !isGone(err) {
				return fmt.Errorf("%s: %w", p.ExternalPath, err)
			}
			return nil
		})
	}
	err := g.Wait()
	jobs := make([]source.RawJob, 0, len(postings))
	var rejections []source.Rejection
	for i, r := range results {
		switch {
		case r.done && r.err == nil:
			jobs = append(jobs, r.job)
		case r.done && isGone(r.err):
			rejections = append(rejections, source.Rejection{
				ExternalID: postings[i].ExternalPath,
				Reason:     fmt.Sprintf("posting gone between list and detail (%v)", r.err),
			})
		}
	}
	return jobs, rejections, err
}

// isGone reports whether err is a posting removed between list and detail.
func isGone(err error) bool {
	var status *source.StatusError
	return errors.As(err, &status) && (status.Code == http.StatusNotFound || status.Code == http.StatusGone)
}

func parseTarget(target string) (site, error) {
	m := targetPattern.FindStringSubmatch(target)
	if m == nil {
		return site{}, fmt.Errorf("workday %q: not <tenant>.wd<N>.myworkdayjobs.com/<site>", target)
	}
	host, _, _ := strings.Cut(target, "/")
	return site{host: host, tenant: m[1], name: m[2]}, nil
}

// listAll walks the list pages until the first page's total is reached or a
// page comes back empty. It returns each posting once (by externalPath), and
// rejects a posting whose externalPath is missing or not a plain job path.
// A later page's failure, the page bound, or a total at Workday's own cap
// (postings past it can't be listed) returns what was read with an error, so
// the run stores it as partial and closes nothing.
func (a *Adapter) listAll(ctx context.Context, s site) ([]posting, []source.Rejection, error) {
	endpoint := fmt.Sprintf("https://%s/wday/cxs/%s/%s/jobs", s.host, url.PathEscape(s.tenant), url.PathEscape(s.name))
	seen := map[string]bool{}
	var out []posting
	var rejections []source.Rejection
	total := -1
	for page := range maxPages {
		r, err := a.listPage(ctx, endpoint, page*pageSize)
		if err != nil {
			return out, rejections, err
		}
		if total < 0 {
			total = *r.Total
		}
		for _, p := range *r.JobPostings {
			switch {
			case !isJobPath(p.ExternalPath):
				rejections = append(rejections, source.Rejection{
					ExternalID: p.ExternalPath, Reason: "externalPath is missing or not a /job/ path",
				})
			case !seen[p.ExternalPath]:
				seen[p.ExternalPath] = true
				out = append(out, p)
			}
		}
		if len(*r.JobPostings) == 0 || (page+1)*pageSize >= total {
			return out, rejections, capped(total)
		}
	}
	return out, rejections, fmt.Errorf("list still has postings after %d pages", maxPages)
}

// capped is an error when total is at Workday's list cap: the list shows at
// most maxPages*pageSize postings, and a company with more has some unseen.
func capped(total int) error {
	if total >= maxPages*pageSize {
		return fmt.Errorf("list reports %d postings, Workday's cap: postings past it can't be listed", total)
	}
	return nil
}

func (a *Adapter) listPage(ctx context.Context, endpoint string, offset int) (listReply, error) {
	req, _ := json.Marshal(map[string]any{ //nolint:errchkjson // a fixed map of plain values cannot fail
		"appliedFacets": map[string]any{}, "limit": pageSize, "offset": offset, "searchText": "",
	})
	body, err := a.client.JSON(ctx, sourceKey, endpoint, req)
	if err != nil {
		return listReply{}, err
	}
	var r listReply
	if err := json.Unmarshal(body, &r); err != nil {
		return listReply{}, fmt.Errorf("decode list at offset %d: %w", offset, err)
	}
	if r.JobPostings == nil || (offset == 0 && r.Total == nil) {
		return listReply{}, fmt.Errorf("list at offset %d has no \"jobPostings\" array or no \"total\"", offset)
	}
	return r, nil
}

// detail reads one posting's detail. Its link is built from the configured
// host and site and the posting's checked externalPath: no host from a reply
// is ever stored.
func (a *Adapter) detail(ctx context.Context, s site, p posting, retrievedAt time.Time) (source.RawJob, error) {
	base := fmt.Sprintf("https://%s/wday/cxs/%s/%s", s.host, url.PathEscape(s.tenant), url.PathEscape(s.name))
	body, err := a.client.JSON(ctx, sourceKey, base+p.ExternalPath, nil)
	if err != nil {
		return source.RawJob{}, err
	}
	var d detailReply
	if err := json.Unmarshal(body, &d); err != nil {
		return source.RawJob{}, fmt.Errorf("decode detail: %w", err)
	}
	info := d.JobPostingInfo
	if info == nil {
		return source.RawJob{}, errors.New("detail has no \"jobPostingInfo\" object")
	}
	link := fmt.Sprintf("https://%s/%s%s", s.host, s.name, p.ExternalPath)
	title := info.Title
	if title == "" {
		title = p.Title
	}
	var places source.Places
	places.Location(info.Location)
	places.LocationList(info.AdditionalLocations)
	places.Location(info.Country, "descriptor")
	places.Code(info.JobRequisitionLocation, "country", "alpha2Code")
	locations, codes := places.Result()
	return source.RawJob{
		SourceKey:      sourceKey,
		ExternalID:     p.ExternalPath,
		URL:            link,
		Title:          source.ClipTitle(title),
		RawDescription: info.JobDescription,
		PostedAt:       parseDate(info.StartDate),
		Facts: source.Facts{
			Locations: locations, CountryCodes: codes, WorkMode: source.WorkMode(info.RemoteType),
			EmploymentType: source.EmploymentType(info.TimeType),
		},
		Attribution: source.Attribution{Name: publisherName, Type: "ats", URL: link, RetrievedAt: retrievedAt},
	}, nil
}

// parseDate parses startDate, the day the posting opened (YYYY-MM-DD).
// Absent or unreadable is the zero time: "the source states no date".
func parseDate(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
