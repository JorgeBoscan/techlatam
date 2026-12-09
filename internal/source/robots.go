package source

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// robotsAgent is the product token robots.txt groups are matched against:
// the name part of productID, the same User-Agent every request sends.
var robotsAgent = strings.ToLower(strings.SplitN(productID, "/", 2)[0])

// ErrRobotsDisallowed is wrapped in every *DisallowedError, so a caller can
// tell a request robots.txt refused from one that failed.
var ErrRobotsDisallowed = errors.New("disallowed by robots.txt")

// DisallowedError is a request the client never sent because the host's
// robots.txt disallows its path for our user agent, or because the host's
// robots.txt could not be read this run (5xx or network error: fail closed).
type DisallowedError struct {
	Host string
	Path string // escaped path and query, as matched
}

// robotsHost is one host's robots.txt for this run, read at most once
// (sem is a one-slot semaphore held while it is read and consulted). The
// Client lives for one ingest run, so the cache does too.
type robotsHost struct {
	sem    chan struct{}
	done   bool
	failed bool // 5xx or network error: every path disallowed this run
	rules  robotsRules
}

// robotsRule is one Allow or Disallow line.
type robotsRule struct {
	allow  bool
	length int // the pattern's length: the longest match wins
	re     *regexp.Regexp
}

// robotsRules is the rule set that applies to us; empty allows everything.
type robotsRules []robotsRule

// robotsGroup is one or more User-agent lines and the rules after them.
type robotsGroup struct {
	agents []string
	rules  robotsRules
}

func (e *DisallowedError) Error() string {
	return fmt.Sprintf("%s%s: %v", e.Host, e.Path, ErrRobotsDisallowed)
}

func (e *DisallowedError) Unwrap() error { return ErrRobotsDisallowed }

// buildRobots gives every configured host an empty cache entry, so the map
// itself is never written after NewClient.
func buildRobots(hosts map[string]chan struct{}) map[string]*robotsHost {
	out := make(map[string]*robotsHost, len(hosts))
	for h := range hosts {
		out[h] = &robotsHost{sem: make(chan struct{}, 1)}
	}
	return out
}

// checkRobots returns a *DisallowedError when robots.txt refuses rawURL,
// reading host's robots.txt first if this run has not yet. rawURL has
// already passed checkAllowed.
func (c *Client) checkRobots(ctx context.Context, sourceKey, host, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("source %q: parse url: %w", sourceKey, err)
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	h := c.robots[host]
	if err := acquireSlot(ctx, h.sem); err != nil {
		return fmt.Errorf("source %q: robots.txt: %w", sourceKey, err)
	}
	defer releaseSlot(h.sem)
	if !h.done {
		if err := c.loadRobots(ctx, sourceKey, host, h); err != nil {
			return err
		}
	}
	if h.failed || !h.rules.allows(path) {
		return &DisallowedError{Host: host, Path: path}
	}
	return nil
}

// loadRobots reads host's robots.txt through the same gates, rate limit,
// timeouts and retries as any request. A 4xx means no rules (everything
// allowed); a 5xx or network error disallows the whole host for this run.
// The caller's own deadline or cancellation is returned without caching,
// since it says nothing about the host.
func (c *Client) loadRobots(ctx context.Context, sourceKey, host string, h *robotsHost) error {
	body, err := c.fetch(ctx, sourceKey, host, request{url: "https://" + host + "/robots.txt"})
	var status *StatusError
	switch {
	case err == nil:
		h.rules = parseRobots(string(body), robotsAgent)
	case errors.As(err, &status) && status.Code < http.StatusInternalServerError:
		// 4xx: no robots.txt, nothing disallowed.
	case ctx.Err() != nil:
		return err
	default:
		h.failed = true
		code := 0
		if status != nil {
			code = status.Code
		}
		slog.Warn("source: robots.txt unreadable, host disallowed for this run",
			"source", sourceKey, "host", host, "status", code)
	}
	h.done = true
	return nil
}

// allows applies RFC 9309: the matching rule with the longest pattern
// wins, Allow wins a tie, and no match allows. /robots.txt is always allowed.
func (rs robotsRules) allows(path string) bool {
	if path == "/robots.txt" {
		return true
	}
	best, allow := -1, true
	for _, r := range rs {
		if r.re.MatchString(path) && (r.length > best || r.length == best && r.allow) {
			best, allow = r.length, r.allow
		}
	}
	return allow
}

// parseRobots returns the rules for agent (a lowercase product token): every
// group naming it, merged, or else every `*` group, merged (RFC 9309 §2.2.1).
// Lines it does not know (Sitemap, Crawl-delay, junk) are ignored.
func parseRobots(body, agent string) robotsRules {
	groups := parseGroups(body)
	for _, want := range []string{agent, "*"} {
		var out robotsRules
		matched := false
		for _, g := range groups {
			if hasAgent(g.agents, want) {
				matched = true
				out = append(out, g.rules...)
			}
		}
		if matched {
			return out
		}
	}
	return nil
}

func hasAgent(agents []string, want string) bool {
	for _, a := range agents {
		// "TechLatam/1.0" and "techlatam" both name us: compare the product token only.
		if strings.ToLower(strings.SplitN(a, "/", 2)[0]) == want {
			return true
		}
	}
	return false
}

// parseGroups splits body into groups: consecutive User-agent lines open a
// group, and Allow and Disallow lines belong to the group above them.
func parseGroups(body string) []*robotsGroup {
	var groups []*robotsGroup
	var cur *robotsGroup
	inAgents := false
	for _, line := range strings.Split(body, "\n") {
		key, value, ok := robotsLine(line)
		if !ok {
			continue
		}
		switch key {
		case "user-agent":
			if cur == nil || !inAgents {
				cur = &robotsGroup{}
				groups = append(groups, cur)
			}
			cur.agents = append(cur.agents, value)
			inAgents = true
		case "allow", "disallow":
			inAgents = false
			if cur != nil && value != "" { // an empty Disallow disallows nothing
				cur.rules = append(cur.rules, newRobotsRule(key == "allow", value))
			}
		}
	}
	return groups
}

// robotsLine splits one line into a lowercase key and its value, without
// the comment.
func robotsLine(line string) (key, value string, ok bool) {
	if i := strings.IndexByte(line, '#'); i >= 0 {
		line = line[:i]
	}
	key, value, ok = strings.Cut(line, ":")
	return strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value), ok
}

// newRobotsRule compiles pattern: `*` matches any run of characters and a
// final `$` anchors the end; everything else is literal and matched from
// the start of the path. Go's regexp runs in linear time, so a hostile
// pattern cannot stall the run.
func newRobotsRule(allow bool, pattern string) robotsRule {
	body, anchored := strings.CutSuffix(pattern, "$")
	parts := strings.Split(body, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	expr := "^" + strings.Join(parts, ".*")
	if anchored {
		expr += "$"
	}
	return robotsRule{allow: allow, length: len(pattern), re: regexp.MustCompile(expr)}
}
