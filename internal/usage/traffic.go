package usage

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxReferrers is how many referring hosts the Traffic tab names; the rest are folded into "other".
const maxReferrers = 20

// referrerOverflow is the key suffix the site summary writes the hosts beyond its daily top under (a leading
// underscore, so no real host can collide); the response names that bucket referrerOther.
const (
	referrerOverflow = "_other"
	referrerOther    = "other"
)

// The key prefixes the site summary writes its totals under.
const (
	pagePrefix    = "site:page:"
	countryPrefix = "site:country:"
	refPrefix     = "site:ref:"
)

// Traffic is the Traffic tab.
type Traffic struct {
	Days           int           `json:"days"`
	GeneratedAt    time.Time     `json:"generated_at"`
	Visits         Series        `json:"visits"`
	UniqueVisitors Series        `json:"unique_visitors"`
	ByPage         []PageRow     `json:"by_page"`
	ByCountry      []CountryRow  `json:"by_country"`
	ByReferrer     []ReferrerRow `json:"by_referrer"`
	APIRequests    Series        `json:"api_requests"`
	MCPRequests    Series        `json:"mcp_requests"`
}

// PageRow is the visits of one page group, and of the range before.
type PageRow struct {
	Group    string `json:"group"`
	Visits   int    `json:"visits"`
	Previous *int   `json:"previous"`
}

// CountryRow is the visits from one country.
type CountryRow struct {
	Country  string `json:"country"`
	Visits   int    `json:"visits"`
	Previous *int   `json:"previous"`
}

// ReferrerRow is the visits that came from one referring host ("other" for the rest).
type ReferrerRow struct {
	Host     string `json:"host"`
	Visits   int    `json:"visits"`
	Previous *int   `json:"previous"`
}

// Traffic returns the Traffic tab for the last days days. It writes the audit row first.
func (s *Service) Traffic(ctx context.Context, admin uuid.UUID, days int) (Traffic, error) {
	v, err := s.begin(ctx, admin, TabTraffic, days)
	if err != nil {
		return Traffic{}, err
	}

	api, _, _ := requestKeys("api")
	mcp, _, _ := requestKeys("mcp")

	c, err := s.counters(
		ctx,
		v,
		[]string{siteVisits, siteUniques, api, mcp},
		[]string{pagePrefix, countryPrefix, refPrefix},
	)
	if err != nil {
		return Traffic{}, err
	}

	first, err := s.firstDays(ctx, siteVisits, api, mcp)
	if err != nil {
		return Traffic{}, err
	}

	site, series := first[siteVisits], func(key string, start *time.Time) Series {
		return figure{values: c[key], first: start}.series(v.w)
	}

	return Traffic{
		Days: days, GeneratedAt: v.now,
		Visits: series(siteVisits, site), UniqueVisitors: series(siteUniques, site),
		ByPage:      pages(c, v.w, site),
		ByCountry:   countries(c, v.w, site),
		ByReferrer:  referrers(c, v.w, site),
		APIRequests: series(api, first[api]), MCPRequests: series(mcp, first[mcp]),
	}, nil
}

// totals is each key with the given prefix, with its sum over days (the prefix cut off), skipping keys with no visit.
func totals(c map[string]byDay, prefix string, days []time.Time) map[string]int {
	out := map[string]int{}

	for key, vals := range c {
		name, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}

		// A key with visits only in the other range has no row here, as the comment says (and a zero would be a row).
		if n, _ := sum(vals, &always, days); math.Round(n) > 0 {
			out[name] = int(math.Round(n))
		}
	}

	return out
}

// hasPrevious reports whether the range before w has data to compare with: the counters had started by its last day.
func hasPrevious(first *time.Time, w window) bool {
	return first != nil && !first.After(w.previous()[w.days-1])
}

// previousOf is a row's total over the previous range: null when that range has no data, 0 when the row had no visit.
func previousOf(prev map[string]int, name string, has bool) *int {
	if !has {
		return nil
	}

	p := prev[name]

	return &p
}

func pages(c map[string]byDay, w window, siteStart *time.Time) []PageRow {
	cur, prev := totals(c, pagePrefix, w.current()), totals(c, pagePrefix, w.previous())
	has := hasPrevious(siteStart, w)
	out := make([]PageRow, 0, len(cur))

	for group, n := range cur {
		out = append(out, PageRow{Group: group, Visits: n, Previous: previousOf(prev, group, has)})
	}

	slices.SortFunc(out, func(a, b PageRow) int {
		return cmp.Or(cmp.Compare(b.Visits, a.Visits), strings.Compare(a.Group, b.Group))
	})

	return out
}

func countries(c map[string]byDay, w window, siteStart *time.Time) []CountryRow {
	cur, prev := totals(c, countryPrefix, w.current()), totals(c, countryPrefix, w.previous())
	has := hasPrevious(siteStart, w)
	out := make([]CountryRow, 0, len(cur))

	for country, n := range cur {
		out = append(out, CountryRow{Country: country, Visits: n, Previous: previousOf(prev, country, has)})
	}

	slices.SortFunc(out, func(a, b CountryRow) int {
		return cmp.Or(cmp.Compare(b.Visits, a.Visits), strings.Compare(a.Country, b.Country))
	})

	return out
}

// referrers are the top hosts, the rest folded into "other" with the summary's own "other" row. The previous of "other"
// is everything the previous range had from hosts that are not named in this one.
func referrers(c map[string]byDay, w window, siteStart *time.Time) []ReferrerRow {
	cur, prev := totals(c, refPrefix, w.current()), totals(c, refPrefix, w.previous())
	has := hasPrevious(siteStart, w)
	other := cur[referrerOverflow]
	hosts := make([]ReferrerRow, 0, len(cur))

	for host, n := range cur {
		if host != referrerOverflow {
			hosts = append(hosts, ReferrerRow{Host: host, Visits: n})
		}
	}

	slices.SortFunc(hosts, func(a, b ReferrerRow) int {
		return cmp.Or(cmp.Compare(b.Visits, a.Visits), strings.Compare(a.Host, b.Host))
	})

	if len(hosts) > maxReferrers {
		for _, h := range hosts[maxReferrers:] {
			other += h.Visits
		}

		hosts = hosts[:maxReferrers]
	}

	named := make(map[string]bool, len(hosts))

	for i := range hosts {
		hosts[i].Previous = previousOf(prev, hosts[i].Host, has)
		named[hosts[i].Host] = true
	}

	if other > 0 {
		hosts = append(
			hosts,
			ReferrerRow{Host: referrerOther, Visits: other, Previous: previousOther(prev, named, has)},
		)
	}

	return hosts
}

// previousOther sums the previous range's referrers that the current range does not name.
func previousOther(prev map[string]int, named map[string]bool, has bool) *int {
	if !has {
		return nil
	}

	var n int

	for host, visits := range prev {
		if !named[host] {
			n += visits
		}
	}

	return &n
}
