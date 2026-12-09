package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// siteURL is techlatam's own site, named in every outbound request's
// User-Agent alongside the operator contact (docs/ARCHITECTURE.md §6.1
// "polite client"). It is fixed product identity -- like productID below
// -- never a per-deployment setting, so it lives here rather than in
// Limits; only the contact varies by deployment, and that comes from
// Limits.Run.UserAgentContact.
const siteURL = "https://techlatam.dev"

// productID names this client in every User-Agent header.
const productID = "TechLatam/1.0"

// maxResponseBytes bounds how much of any single response this client
// ever reads, regardless of what a source claims or sends. It is a
// memory-safety ceiling against a hostile or broken source, not a
// business rule, so -- unlike every timeout, attempt count and rate in
// this file -- it has no counterpart in Limits to be read from.
//
// 16 MiB: Greenhouse boards with content=true reply with up to ~5 MB
// (dev ingest, 2026-12-05), and ingest's Lambda has 512 MB.
const maxResponseBytes = 16 << 20 // 16 MiB

// maxRedirects mirrors net/http's own built-in default (the cap that
// applies when CheckRedirect is left unset); replacing CheckRedirect to
// add the allowlist check must not silently drop that existing bound.
const maxRedirects = 10

// backoffUnit is the growth step between retry attempts (attempt 1 waits
// ~1*backoffUnit, attempt 2 ~2*backoffUnit, ...), with jitter layered on
// top so parallel tasks retrying together do not re-converge. It shapes
// politeness between attempts, not a compliance promise to a source --
// those are max_attempts, request_timeout and each source's published
// rate, all of which do come from Limits -- so it is kept small and
// local rather than added to the curated data file.
const backoffUnit = 200 * time.Millisecond

// ErrChallenge is wrapped in the error of a reply that is a bot-challenge
// page (isChallenge), so a caller can name it without reading error text.
var ErrChallenge = errors.New("bot challenge page, not retried")

// ErrTooLarge is a 2xx reply longer than maxResponseBytes: an error of its
// own, never a truncated body that would fail later as bad JSON or XML.
var ErrTooLarge = errors.New("reply over the size cap")

// Client is techlatam's one outbound HTTP client for every source adapter
// (docs/source-adapter-contract.md: "the client is supplied; an adapter never
// constructs its own, never changes its limits, and never requests a URL
// found inside a posting"). Every field is unexported and NewClient is
// the only constructor: there is no exported way to reach the
// *http.Client, its Transport, or any limit. Any such path would let an
// adapter bypass the allowlist, the rate limiter or a concurrency gate --
// and this file is the one place every compliance promise this mission
// makes to a source operator is kept (FR-019, FR-020, FR-021, FR-024).
type Client struct {
	limits Limits
	// allowlist maps a configured, enabled source's key to the hosts a
	// request named with that key may reach: its own host, plus its enabled
	// companies' hosts for a company_hosts site.
	allowlist map[string]map[string]bool
	// limiters holds one token-bucket rate limiter per source key, built
	// from that source's published rate and drained of its initial burst
	// (see buildLimiters) so it bounds every window from the first one.
	limiters map[string]*rate.Limiter
	// hostGates holds one counting semaphore per configured host, sized
	// at Limits.Run.PerHostConcurrency -- the cap that matters most, since
	// many companies share one ATS host.
	hostGates map[string]chan struct{}
	// globalGate is the one run-wide counting semaphore, sized at
	// Limits.Run.GlobalConcurrency.
	globalGate chan struct{}
	// robots holds each configured host's robots.txt, read once per run
	// (this Client's lifetime) on that host's first request.
	robots     map[string]*robotsHost
	httpClient *http.Client
}

// attemptResult is one HTTP attempt's outcome: exactly one of body (on a
// 2xx) or err (on anything else, including a transport failure, where
// statusCode stays zero) is populated.
type attemptResult struct {
	body       []byte
	statusCode int
	retryAfter time.Duration
	err        error
	// challenge marks a bot-challenge page: never retried (see isChallenge).
	challenge bool
}

// StatusError is a non-2xx reply's status, wrapped in Get's and JSON's
// error, so an adapter can tell a posting gone (404) from a failure.
type StatusError struct{ Code int }

// request is one outbound call: a GET, or with jsonAPI a JSON API call (a
// POST when body is set, else a GET) sending Accept: application/json.
type request struct {
	url     string
	body    []byte
	jsonAPI bool
}

func (e *StatusError) Error() string { return fmt.Sprintf("status %d", e.Code) }

// NewClient builds the one polite client every source task shares,
// wholly from l: no default timeout, no default attempt count, no
// fallback rate lives here. The three gates it installs -- the host
// allowlist, the per-source rate limiter, and the per-host and global
// concurrency gates -- are exactly the controls FR-019/020/021/024
// require, and nothing a caller does after this call can change any of
// them.
func NewClient(l Limits) *Client {
	c := &Client{
		limits:     l,
		allowlist:  buildAllowlist(l),
		limiters:   buildLimiters(l),
		hostGates:  buildHostGates(l),
		globalGate: make(chan struct{}, l.Run.GlobalConcurrency),
	}
	c.robots = buildRobots(c.hostGates)
	c.httpClient = &http.Client{CheckRedirect: c.checkRedirect}
	return c
}

// HostConcurrency is how many requests sourceKey may have in flight to one
// host at once (run.per_host_concurrency, or the site's lower concurrency):
// how many of its own calls an adapter may overlap. Read-only; the gates
// still hold whatever an adapter does.
func (c *Client) HostConcurrency(sourceKey string) int {
	return hostConcurrency(c.limits, sourceKey)
}

// hostConcurrency is the size of sourceKey's per-host gates.
func hostConcurrency(l Limits, sourceKey string) int {
	s, _ := l.Lookup(sourceKey)
	if s.Concurrency > 0 {
		return min(l.Run.PerHostConcurrency, s.Concurrency)
	}
	return l.Run.PerHostConcurrency
}

// buildAllowlist collects each enabled source's hosts, and nothing else
// (contracts/sources-limits.md's "Loader obligations": a disabled source
// produces no tasks). A key absent here -- because it is unconfigured or
// disabled -- can never pass checkAllowed.
func buildAllowlist(l Limits) map[string]map[string]bool {
	out := make(map[string]map[string]bool)
	for _, s := range l.Sources() {
		if s.Enabled {
			out[s.Key] = make(map[string]bool)
			for _, h := range s.hosts() {
				out[s.Key][h] = true
			}
		}
	}
	return out
}

// hosts is every host s may call: its own, then its companies'.
func (s SourceLimit) hosts() []string {
	if s.Host == "" { // a site may rely on company_hosts alone
		return s.CompanyHosts
	}
	return append([]string{s.Host}, s.CompanyHosts...)
}

// buildLimiters gives every enabled source its own token-bucket limiter at its published rate, with a bucket of
// one token, then drains that token. A bucket of one spaces requests evenly, so no window of the published length
// ever sees more than the published requests: a bucket the size of the rate refilled during an idle pause and then
// let that many through at once on top of the refill, double the rate in one window. Draining the starting token
// makes the first request wait one interval too, so the first window is bounded the same way.
func buildLimiters(l Limits) map[string]*rate.Limiter {
	out := make(map[string]*rate.Limiter)
	for _, s := range l.Sources() {
		if !s.Enabled {
			continue
		}
		lim := rate.NewLimiter(rate.Limit(float64(s.Rate.Requests)/s.Rate.Per.Seconds()), 1)
		lim.AllowN(time.Now(), 1)
		out[s.Key] = lim
	}
	return out
}

// buildHostGates gives every enabled source's hosts a counting semaphore
// (a buffered channel used as a semaphore: send to acquire, receive to
// release) sized at the run-wide per-host cap, or the site's own concurrency
// when it is lower.
func buildHostGates(l Limits) map[string]chan struct{} {
	out := make(map[string]chan struct{})
	for _, s := range l.Sources() {
		if !s.Enabled {
			continue
		}
		size := hostConcurrency(l, s.Key)
		for _, h := range s.hosts() {
			if out[h] == nil {
				out[h] = make(chan struct{}, size)
			}
		}
	}
	return out
}

// Get fetches rawURL on behalf of sourceKey: an adapter names what it
// wants, never how the request is made (docs/source-adapter-contract.md).
// The allowlist is checked before anything else -- before any gate is
// acquired and before any DNS lookup or dial -- and every wait inside
// respects ctx, so a cancelled run releases every waiter promptly.
func (c *Client) Get(ctx context.Context, sourceKey, rawURL string) ([]byte, error) {
	return c.send(ctx, sourceKey, request{url: rawURL})
}

// JSON calls a JSON API on behalf of sourceKey, behind the same allowlist,
// gates, rate limit and retries as Get: a POST of body as
// application/json when body is set, else a GET, accepting JSON either way.
func (c *Client) JSON(ctx context.Context, sourceKey, rawURL string, body []byte) ([]byte, error) {
	return c.send(ctx, sourceKey, request{url: rawURL, body: body, jsonAPI: true})
}

func (c *Client) send(ctx context.Context, sourceKey string, r request) ([]byte, error) {
	host, err := c.checkAllowed(sourceKey, r.url)
	if err != nil {
		return nil, err
	}
	if err := c.checkRobots(ctx, sourceKey, host, r.url); err != nil {
		return nil, err
	}
	return c.fetch(ctx, sourceKey, host, r)
}

// fetch makes r, already allowed, under the gates, rate limit and retries.
func (c *Client) fetch(ctx context.Context, sourceKey, host string, r request) ([]byte, error) {
	release, err := c.acquireGates(ctx, sourceKey, host)
	if err != nil {
		return nil, err
	}
	defer release()

	return c.doWithRetry(ctx, sourceKey, r)
}

// checkAllowed requires rawURL's host to be a configured host for the
// caller's own sourceKey -- not merely any configured host, which would
// let a Greenhouse call reach Lever's host just because Lever is also
// configured. It runs before any gate, any DNS lookup or any dial.
func (c *Client) checkAllowed(sourceKey, rawURL string) (string, error) {
	host, err := allowedHost(rawURL)
	if err != nil {
		return "", fmt.Errorf("source %q: %s: %w", sourceKey, rawURL, err)
	}
	want, ok := c.allowlist[sourceKey]
	if !ok {
		return "", fmt.Errorf("source %q: not a configured, enabled source", sourceKey)
	}
	if !want[host] {
		return "", fmt.Errorf("source %q: host %q is not one of its configured hosts", sourceKey, host)
	}
	return host, nil
}

// allowedHost extracts and validates rawURL's host without resolving it:
// url.Parse is pure text parsing, so a malformed, non-https, or hostless
// URL is rejected before any network activity of any kind.
func allowedHost(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse url: %w", err)
	}
	if u.Scheme != httpsScheme {
		return "", fmt.Errorf("scheme %q is not https", u.Scheme)
	}
	if u.Hostname() == "" {
		return "", errors.New("url has no host")
	}
	return u.Hostname(), nil
}

// checkRedirect re-applies allowedHost's scheme check to every redirect
// target, and additionally requires it to stay on the host the original
// request was allowed to reach -- a redirect is followed only within the
// boundary already proven safe, never blindly.
func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if req.URL.Scheme != httpsScheme {
		return fmt.Errorf("redirect to %s: scheme is not https", req.URL)
	}
	if req.URL.Hostname() != via[0].URL.Hostname() {
		return fmt.Errorf("redirect from %s to %s: leaves the allowed host", via[0].URL, req.URL)
	}
	return nil
}

// acquireGates reserves, in order, the global slot and the host's slot,
// and returns a release function that undoes exactly what was acquired,
// in reverse order. It does not take the source's rate-limiter turn --
// see doWithRetry, which takes one before every attempt, retries
// included.
//
// That split is deliberate: the limiter is the compliance promise to the
// source operator (NFR-004, "0 requests exceed a source's published
// rate"), so it must cover every request this Client ever makes,
// including a retry after a 5xx or 429 -- a request a source still
// receives and still counts. The two gates here are techlatam's own
// resource budget, not a promise to anyone outside it, and stay held
// across every attempt of one Get call rather than being released and
// re-acquired per attempt: doing that would let a retrying task lose its
// slot to a freshly started one, and would make the documented
// global -> per-host -> rate acquisition order below harder to reason
// about across retries.
//
// The order is fixed and matters: acquiring the narrower resource first
// invites deadlock in a run that mixes hosts -- a task holding a host
// slot while waiting on the scarcer global slot can block a task that
// already holds the global slot and is waiting on a different host's
// slot. Acquiring the widest resource (global) first rules that out,
// because no task ever waits on a narrower gate while holding a wider
// one that another task needs.
func (c *Client) acquireGates(ctx context.Context, sourceKey, host string) (func(), error) {
	if err := acquireSlot(ctx, c.globalGate); err != nil {
		return nil, fmt.Errorf("source %q: global concurrency gate: %w", sourceKey, err)
	}
	if err := acquireSlot(ctx, c.hostGates[host]); err != nil {
		releaseSlot(c.globalGate)
		return nil, fmt.Errorf("source %q: host concurrency gate: %w", sourceKey, err)
	}
	return func() {
		releaseSlot(c.hostGates[host])
		releaseSlot(c.globalGate)
	}, nil
}

// acquireSlot blocks for one slot on gate, a channel-based counting
// semaphore, honouring ctx so a cancelled task never waits past its
// deadline.
func acquireSlot(ctx context.Context, gate chan struct{}) error {
	select {
	case gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// releaseSlot returns one slot to gate.
func releaseSlot(gate chan struct{}) {
	<-gate
}

// userAgent names this client, techlatam's site, and the operator
// contact Limits carries -- a request with no contact in its User-Agent
// is impossible, because the contact comes from the same Limits every
// Client is built from.
func (c *Client) userAgent() string {
	return fmt.Sprintf("%s (+%s; %s)", productID, siteURL, c.limits.Run.UserAgentContact)
}

// doWithRetry attempts rawURL up to Limits.Run.MaxAttempts times (the
// first attempt included), retrying only a transport error, a 5xx or a
// 429 -- never another 4xx, which names a dead target rather than a
// transient fault, and retrying it would only waste the source's budget.
//
// Every attempt, including a retry, takes one turn from the source's
// rate limiter first (see acquireGates for why that check lives here
// rather than once before this loop): a retried request still reaches
// the source and still counts against its published rate, so a run that
// retries through a bad patch of 5xx or 429 must not be allowed to burst
// past that rate just because the requests are retries.
func (c *Client) doWithRetry(ctx context.Context, sourceKey string, r request) ([]byte, error) {
	rawURL := r.url
	var last attemptResult
	// attempt is declared outside the loop (rather than in its init
	// clause) so the real count made -- not Limits.Run.MaxAttempts -- is
	// still in scope for the exhaustion error below; a non-retried 4xx
	// stops after one attempt, and the error must say so.
	var attempt int
	for attempt = 1; attempt <= c.limits.Run.MaxAttempts; attempt++ {
		if waitErr := c.limiters[sourceKey].Wait(ctx); waitErr != nil {
			return nil, fmt.Errorf("source %q: %s: rate limiter: %w", sourceKey, rawURL, waitErr)
		}
		last = c.attempt(ctx, r)
		if last.err == nil {
			return last.body, nil
		}
		if last.challenge || !retryable(last.statusCode) || attempt == c.limits.Run.MaxAttempts {
			break
		}
		if waitErr := c.waitBeforeRetry(ctx, attempt, last); waitErr != nil {
			return nil, fmt.Errorf("source %q: %s: %w", sourceKey, rawURL, waitErr)
		}
	}
	return nil, fmt.Errorf("source %q: %s: exhausted after %d attempt(s), last status %d: %w",
		sourceKey, rawURL, attempt, last.statusCode, last.err)
}

// attempt makes one HTTP request (a GET, or a POST of r.body), bounded by Limits.Run.RequestTimeout
// via a context deadline so a slow source can never hold a run open past
// that bound (NFR-008).
func (c *Client) attempt(ctx context.Context, r request) attemptResult {
	reqCtx, cancel := context.WithTimeout(ctx, c.limits.Run.RequestTimeout)
	defer cancel()

	method, body := http.MethodGet, io.Reader(nil)
	if r.body != nil {
		method, body = http.MethodPost, bytes.NewReader(r.body)
	}
	req, buildErr := http.NewRequestWithContext(reqCtx, method, r.url, body)
	if buildErr != nil {
		return attemptResult{err: fmt.Errorf("build request: %w", buildErr)}
	}
	req.Header.Set("User-Agent", c.userAgent())
	if r.jsonAPI {
		req.Header.Set("Accept", "application/json")
	}
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// rawURL is validated by checkAllowed (scheme, host, source key)
	// before Get ever reaches doWithRetry, which is the sole caller of
	// attempt.
	resp, doErr := c.httpClient.Do(req)
	if doErr != nil {
		return attemptResult{err: fmt.Errorf("request: %w", doErr)}
	}
	defer func() { _ = resp.Body.Close() }()

	return classifyResponse(resp, r.jsonAPI)
}

// classifyResponse reads resp's body, capped at maxResponseBytes, and
// turns the result into an attemptResult: a 2xx carries the body and no
// error; anything else carries no body, an error naming the status, and
// -- for a 429 -- the stated wait, if any.
func classifyResponse(resp *http.Response, jsonAPI bool) attemptResult {
	body, readErr := readCapped(resp.Body)
	if readErr != nil {
		return attemptResult{statusCode: resp.StatusCode, err: fmt.Errorf("read body: %w", readErr)}
	}
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		if len(body) > maxResponseBytes {
			return attemptResult{statusCode: resp.StatusCode, err: ErrTooLarge}
		}
		return attemptResult{body: body, statusCode: resp.StatusCode}
	}

	if isChallenge(resp, body, jsonAPI) {
		return attemptResult{
			statusCode: resp.StatusCode, challenge: true,
			err: fmt.Errorf("status %d: %w", resp.StatusCode, ErrChallenge),
		}
	}
	result := attemptResult{statusCode: resp.StatusCode, err: &StatusError{Code: resp.StatusCode}}
	if resp.StatusCode == http.StatusTooManyRequests {
		result.retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
	}
	return result
}

// isChallenge reports whether an error reply is a bot-challenge page: one
// asking to enable JavaScript, or an HTML 403 or 429 to a JSON API call (a
// plain web host may send an HTML 429 that is a real, retryable rate limit).
// Passing a challenge would need a browser, which no source task uses, and
// asking again only hammers the site, so it fails the task at once
// (AGENTS.md: no CAPTCHA bypass).
func isChallenge(resp *http.Response, body []byte, jsonAPI bool) bool {
	html := strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html")
	blocked := resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests
	return jsonAPI && blocked && html || bytes.Contains(bytes.ToLower(body), []byte("enable javascript"))
}

// readCapped reads at most maxResponseBytes+1 of r, so a hostile or broken
// source cannot exhaust memory and a caller can tell an over-long body (one
// byte past the cap) from one that fits.
func readCapped(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
}

// retryable reports whether status justifies another attempt: a
// transport error (status stays zero, since no response arrived), a 429,
// or a 5xx. Any other 4xx -- a dead board identifier, for instance -- is
// not transient and is never retried.
func retryable(status int) bool {
	return status == 0 || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// waitBeforeRetry pauses between attempt and the next one. A 429's
// stated wait (res.retryAfter) is honoured in full rather than
// shortened -- except when it would outlive ctx's own deadline, in which
// case the task fails now rather than sleeping past its budget. Absent a
// stated wait, the pause grows with attempt and carries jitter so many
// parallel tasks retrying together do not re-converge on the same
// instant.
func (c *Client) waitBeforeRetry(ctx context.Context, attempt int, res attemptResult) error {
	wait := res.retryAfter
	switch wait {
	case 0:
		wait = backoff(attempt)
	default:
		if remaining, ok := remainingBudget(ctx); ok && wait > remaining {
			return fmt.Errorf("retry-after %s exceeds the remaining task budget of %s", wait, remaining)
		}
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// backoff grows with attempt and adds up to 25% jitter.
func backoff(attempt int) time.Duration {
	base := time.Duration(attempt) * backoffUnit
	// Backoff jitter, not a security value: the result is a wait
	// duration, never a token, nonce or key, and no adversary gains
	// anything by predicting when a retry fires. Semgrep does not
	// honour the nolint below, so the rule is named explicitly here --
	// naming it keeps the suppression to this rule and nothing else.
	// nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	jitter := time.Duration(mathrand.Int64N(int64(base)/4 + 1)) //nolint:gosec // jitter timing, not a security value
	return base + jitter
}

// remainingBudget reports how long ctx has left, if it carries a
// deadline at all (a context with no deadline has no budget to exceed).
func remainingBudget(ctx context.Context) (time.Duration, bool) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 0, false
	}
	return time.Until(deadline), true
}

// parseRetryAfter reads a 429's Retry-After header, in either of its two
// HTTP-permitted forms: a count of seconds, or an HTTP date. An absent or
// unparseable header yields zero, which doWithRetry treats as "no stated
// wait" and falls back to backoff.
func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}
