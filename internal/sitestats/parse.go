// Package sitestats turns one UTC day of the public site's CloudFront access logs into daily totals in metrics_daily
// (site:* keys), storing nothing that identifies a visitor (v1-24; spec User Story 2).
//
// Log layout. CloudFront standard logging v2 writes gzip W3C files to the one configured bucket. The Terraform
// delivery uses the S3 suffix path {DistributionId}/{yyyy}/{MM}/{dd} under the configured prefix, so a day's files
// are the keys under Config.Prefix that contain the path segment yyyy/MM/dd/ (see DayPartition). The delivery selects
// the fields; the order is whatever the file's #Fields header says and is never assumed.
//
// Privacy. Lines are read once, in memory. An address and a user agent only ever feed a keyed hash (summary.go) whose
// salt is drawn per summarised day and discarded; a referrer is reduced to its host. Nothing else of a line survives
// a function return, and nothing of a line is logged.
package sitestats

import (
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// maxLineBytes caps one log line; a longer line is skipped, never parsed (log lines are untrusted).
const maxLineBytes = 8 << 10

const (
	unknownCountry = "unknown"
	otherGroup     = "other"
	groupCountry   = "country"
	groupLegal     = "legal"
	// maxHostLen is the longest DNS name.
	maxHostLen = 253
)

// BotTokens are the substrings (case-insensitive) of a user agent that declares a bot, crawler or tool; such lines are
// not visits. One table, one test.
var BotTokens = []string{"bot", "crawler", "spider", "preview", "curl", "wget", "python-requests", "headless"}

// Locales are the locale prefixes stripped from a path before it is grouped.
var Locales = []string{"en", "es", "pt"}

// NonPagePrefixes are path prefixes that are never pages.
var NonPagePrefixes = []string{"/_next/", "/fonts/", "/third-party/"}

// NonPageNames are base-name prefixes (lower case) that are never pages: favicons, robots, sitemaps, social images.
var NonPageNames = []string{"favicon", "robots.txt", "sitemap", "opengraph-image"}

// NonPageExtensions are extensions that are never pages whatever the content type says.
var NonPageExtensions = []string{".xml", ".txt"}

// PageGroups maps the first path segment (after the locale prefix) to a page group; the empty segment is the landing
// page, and anything not listed is "other" (signed-in app paths are other here; signed-in use is counted by the
// screen beacon). Every public route folder under web/src/app/[locale]/(public) must appear here (test).
var PageGroups = map[string]string{
	"":                   "landing",
	"countries":          groupCountry,
	"country":            groupCountry,
	"country-role":       groupCountry, // helper folder of the country by job type pages (no route of its own)
	"empleos-tecnologia": groupCountry,
	"tech-jobs":          groupCountry,
	"vagas-tecnologia":   groupCountry,
	"sources":            "sources",
	"coverage":           "coverage",
	"quality":            "quality",
	"faq":                "faq",
	"privacy":            groupLegal,
	"terms":              groupLegal,
	"legal":              groupLegal,
	"how-it-works":       "how_it_works",
	"sign-in":            "sign_in",
}

// Record is the part of one log line a visit needs. Ip and UserAgent are held only until the line is hashed.
type Record struct {
	Date        string
	IP          string
	UserAgent   string
	Method      string
	Path        string
	Status      int
	Referer     string
	Country     string
	ContentType string
}

// columns holds the position of each field in the current file, from its #Fields header (-1 when absent).
type columns struct {
	date, ip, method, stem, status, referer, ua, country, ctype int
	n                                                           int
}

// parseHeader reads a "#Fields: a b c" line. ok is false when a field every visit needs is missing.
func parseHeader(line string) (c columns, ok bool) {
	names := strings.Fields(strings.TrimPrefix(line, "#Fields:"))
	c = columns{-1, -1, -1, -1, -1, -1, -1, -1, -1, len(names)}
	slots := map[string]*int{
		"date": &c.date, "c-ip": &c.ip, "cs-method": &c.method, "cs-uri-stem": &c.stem, "sc-status": &c.status,
		"cs(Referer)": &c.referer, "cs(User-Agent)": &c.ua, "c-country": &c.country, "sc-content-type": &c.ctype,
	}
	for i, name := range names {
		if slot, found := slots[name]; found {
			*slot = i
		}
	}
	ok = c.date >= 0 && c.ip >= 0 && c.method >= 0 && c.stem >= 0 && c.status >= 0

	return c, ok
}

// field returns column i of values, or "" when the column is absent or the log's "-" (empty).
func field(values []string, i int) string {
	if i < 0 || i >= len(values) || values[i] == "-" {
		return ""
	}

	return values[i]
}

// parseLine reads one data line against the header's columns. ok is false for a line with the wrong number of
// values or a status that is not a number.
func (c columns) parseLine(line string, buf *[]string) (Record, bool) {
	values := splitTabs(line, (*buf)[:0])
	*buf = values
	if len(values) != c.n {
		return Record{}, false
	}
	status, err := strconv.Atoi(field(values, c.status))
	if err != nil {
		return Record{}, false
	}

	return Record{
		Date: field(values, c.date), IP: field(values, c.ip), UserAgent: field(values, c.ua),
		Method: field(values, c.method), Path: field(values, c.stem), Status: status,
		Referer: field(values, c.referer), Country: field(values, c.country), ContentType: field(values, c.ctype),
	}, true
}

// splitTabs is strings.Split(line, "\t") into a reused slice.
func splitTabs(line string, into []string) []string {
	for {
		i := strings.IndexByte(line, '\t')
		if i < 0 {
			return append(into, line)
		}
		into = append(into, line[:i])
		line = line[i+1:]
	}
}

// IsVisit reports whether the record is a page visit: a GET answered 2xx or 3xx for a page, not from a declared bot.
func (r Record) IsVisit() bool {
	return r.Method == "GET" && r.Status >= 200 && r.Status < 400 && IsPage(r.Path, r.ContentType) &&
		!IsBot(r.UserAgent)
}

// IsBot reports whether a user agent declares itself a bot, crawler or command-line tool.
func IsBot(userAgent string) bool {
	ua := strings.ToLower(userAgent)
	for _, token := range BotTokens {
		if strings.Contains(ua, token) {
			return true
		}
	}

	return false
}

// IsPage reports whether a request path is an HTML page rather than an asset: no extension other than .html (or a
// text/html content type), and none of the NonPage* tables.
func IsPage(p, contentType string) bool {
	p = strings.ToLower(p)
	for _, prefix := range NonPagePrefixes {
		if strings.HasPrefix(p, prefix) {
			return false
		}
	}
	base := path.Base(p)
	for _, name := range NonPageNames {
		if strings.HasPrefix(base, name) {
			return false
		}
	}
	ext := path.Ext(base)
	for _, bad := range NonPageExtensions {
		if ext == bad {
			return false
		}
	}
	if ext == "" || ext == ".html" {
		return true
	}

	return strings.HasPrefix(strings.ToLower(contentType), "text/html")
}

// PageGroup maps a request path to its page group: the locale prefix, the trailing slash and index.html are dropped,
// then the first segment is looked up in PageGroups.
func PageGroup(p string) string {
	p = strings.ToLower(p)
	p = strings.TrimSuffix(strings.TrimSuffix(p, ".html"), "/index")
	segments := strings.Split(strings.Trim(p, "/"), "/")
	for _, l := range Locales {
		if segments[0] == l {
			segments = segments[1:]
			break
		}
	}
	first := ""
	if len(segments) > 0 {
		first = segments[0]
	}
	if group, ok := PageGroups[first]; ok {
		return group
	}

	return otherGroup
}

// ReferrerHost reduces a Referer header to the registrable host: lower case, "www." stripped, no path, query or port.
// It returns "" (direct traffic, nothing stored) for an empty or unparseable value, a non-web scheme, an address
// instead of a name, a host with characters a DNS name cannot have, and the site's own host.
func ReferrerHost(referer, siteHost string) string {
	u, err := url.Parse(referer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == strings.TrimPrefix(strings.ToLower(siteHost), "www.") || !isDNSName(host) {
		return ""
	}

	return host
}

// isDNSName is true for a name of lower-case letters, digits, dots and hyphens that is not an IP address.
func isDNSName(host string) bool {
	if host == "" || len(host) > maxHostLen {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}

	return !strings.ContainsFunc(host, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '-'
	})
}

// CountryCode is the visitor's country: two upper-case letters, otherwise "unknown".
func CountryCode(c string) string {
	if len(c) == 2 && c[0] >= 'A' && c[0] <= 'Z' && c[1] >= 'A' && c[1] <= 'Z' {
		return c
	}

	return unknownCountry
}
