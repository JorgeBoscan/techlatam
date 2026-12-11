package deploy_test

// Tests of check-services.sh against local servers only. The scripts get the
// three values that addresses.sh prints (the MCP one already ends in /mcp) and
// the build folder; the site check compares two pages with that folder.

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// slack is what a run may take beyond its limit: starting bash and curl.
const slack = 500 * time.Millisecond

// shortRoundTotal is the total of the two short-round tests: the 5 seconds the
// MCP stall takes plus CHECK_ROUND_MIN_SECONDS (9). So no second round can
// start (at least 5 seconds are counted, leaving at most 9, which is not more
// than the minimum after any wait), and the site's turn comes with about 9
// seconds left. It needs 4, and the clock counts whole seconds, so up to about
// 4 seconds of slowness in starting bash, python and curl are absorbed; the
// old total of 8 absorbed about 1, and a loaded CI runner took 1.6.
const shortRoundTotal = 14

type hit struct{ Path, AcceptEncoding string }

// localSvc is one local server whose answers a test can replace, and which
// remembers what it was asked.
type localSvc struct {
	srv     *httptest.Server
	mu      sync.Mutex
	hits    []hit
	handler http.HandlerFunc
}

// stack is the three healthy services and a build folder to compare with.
type stack struct {
	t         testing.TB
	api, mcp  *localSvc
	site      *localSvc
	build     string
	home, faq string
	notFound  string
	bin       string // a folder put first on PATH, when a test needs a stand-in tool
}

type variation struct {
	service string
	name    string
	apply   func(s *stack)
}

func (s *localSvc) setHandler(h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handler = h
}

func newSvc(t testing.TB, h http.HandlerFunc) *localSvc {
	t.Helper()
	s := &localSvc{handler: h}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hits = append(s.hits, hit{r.URL.Path, r.Header.Get("Accept-Encoding")})
		h := s.handler
		s.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *localSvc) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.hits))
	for _, h := range s.hits {
		out = append(out, h.Path)
	}
	return out
}

func (s *localSvc) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hits)
}

func (s *localSvc) sawAcceptEncoding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.hits {
		if h.AcceptEncoding != "" {
			return true
		}
	}
	return false
}

func apiOK(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/healthz" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"status":"ok"}`)
}

func mcpOK(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusUnauthorized)
}

// sitePages serves each path with the given body as text/html; charset=utf-8.
// Any other path answers 404: with the body of the "/404" entry when the map
// has one (as the real site serves its 404 page), bare otherwise.
func sitePages(pages map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			notFound, has := pages["/404"]
			if !has {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, notFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, body)
	}
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

// withStatus answers with the given status and then what h writes.
func withStatus(code int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		h(rec, r)
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(code)
		_, _ = w.Write(rec.Body.Bytes())
	}
}

func htmlBody(content string) http.HandlerFunc { return body("text/html; charset=utf-8", content) }

func redirectTo(location string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, location, http.StatusFound) }
}

func body(contentType, content string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		_, _ = io.WriteString(w, content)
	}
}

func newStack(t testing.TB) *stack {
	t.Helper()
	files := sampleBuild("v1")
	build := filepath.Join(t.TempDir(), "out")
	writeTree(t, build, files)
	s := &stack{t: t, build: build, home: files["index.html"], faq: files["en/faq.html"], notFound: files["404.html"]}
	s.api = newSvc(t, apiOK)
	s.mcp = newSvc(t, mcpOK)
	s.site = newSvc(t, sitePages(s.pages()))
	return s
}

// pages is what a healthy site answers: the home page, the FAQ with and without
// a trailing slash, and the 404 page for anything else.
func (s *stack) pages() map[string]string {
	return map[string]string{"/": s.home, "/en/faq": s.faq, "/en/faq/": s.faq, "/404": s.notFound}
}

// addresses are what addresses.sh prints: the MCP one already ends in /mcp.
func (s *stack) args() []string {
	return []string{s.api.srv.URL, s.site.srv.URL, s.mcp.srv.URL + "/mcp", s.build}
}

func (s *stack) check(env map[string]string, args ...string) result {
	s.t.Helper()
	if len(args) == 0 {
		args = s.args()
	}
	return runBash(s.t, s.bin, env, filepath.Join(repoRoot(s.t), "scripts/deploy/check-services.sh"), args...)
}

func shortRun(total int) map[string]string {
	return map[string]string{
		"CHECK_TOTAL_SECONDS":    strconv.Itoa(total),
		"CHECK_INTERVAL_SECONDS": "1",
		"CHECK_REQUEST_SECONDS":  "2",
	}
}

// verdicts reads the one line per service: "ok <name> ..." or "FAIL <name> ...".
func verdicts(r result) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(r.Out+r.Err, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && (f[0] == "ok" || f[0] == "FAIL") && (f[1] == "api" || f[1] == "mcp" || f[1] == "site") {
			out[f[1]] = f[0]
		}
	}
	return out
}

// wantOnlyDown fails unless exactly the named services failed, each named,
// and every other service was reported ok.
func wantOnlyDown(t testing.TB, r result, down ...string) {
	t.Helper()
	if r.Code == 0 {
		t.Fatalf("passed with %v down\n%s%s", down, r.Out, r.Err)
	}
	v := verdicts(r)
	for _, name := range []string{"api", "mcp", "site"} {
		want := "ok"
		if contains(down, name) {
			want = "FAIL"
		}
		if v[name] != want {
			t.Errorf("%s: want %s, got %q\nstdout: %sstderr: %s", name, want, v[name], r.Out, r.Err)
		}
	}
	if !strings.Contains(r.Err, "deploy check failed") {
		t.Errorf("no closing line naming what failed: %q", r.Err)
	}
	last := r.Err[strings.LastIndex(strings.TrimSpace(r.Err), "\n")+1:]
	for _, name := range down {
		if !strings.Contains(last, name) {
			t.Errorf("the closing line %q does not name %s", last, name)
		}
	}
}

func TestCheckPassesWhenAllThreeAnswer(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	r := s.check(shortRun(6))
	mustPass(t, r)
	v := verdicts(r)
	for _, name := range []string{"api", "mcp", "site"} {
		if v[name] != "ok" {
			t.Errorf("%s not reported ok: %s", name, r.Out)
		}
	}
	if p := s.mcp.paths(); len(p) != 1 || p[0] != "/mcp" {
		t.Errorf("MCP was asked for %v; the address already ends in /mcp, so it must be asked for /mcp only", p)
	}
	if p := s.site.paths(); !slices.Equal(p, []string{"/", "/en/faq", "/en/faq/", "/en/nope"}) {
		t.Errorf("site was asked for %v, want /, /en/faq, /en/faq/ then /en/nope", p)
	}
	for name, svc := range map[string]*localSvc{"api": s.api, "mcp": s.mcp, "site": s.site} {
		if svc.sawAcceptEncoding() {
			t.Errorf("%s was sent an Accept-Encoding header; the page must be compared as the build has it", name)
		}
	}
}

func TestCheckDefaultTotalIsOneTwentySeconds(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	r := s.check(nil)
	mustPass(t, r)
	if !strings.Contains(r.Out, "up to 120 seconds") {
		t.Errorf("the check does not say it uses 120 seconds by default: %q", r.Out)
	}
}

func siteWith(path string, h http.HandlerFunc) func(s *stack) {
	return func(s *stack) {
		pages := s.pages()
		ok := sitePages(pages)
		s.site.setHandler(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == path {
				h(w, r)
				return
			}
			ok(w, r)
		})
	}
}

func oneServiceDown() []variation {
	vs := []variation{
		{"api", "500", func(s *stack) { s.api.setHandler(status(500)) }},
		{"api", "404", func(s *stack) { s.api.setHandler(status(404)) }},
		{"api", "500 with an ok body", func(s *stack) { s.api.setHandler(withStatus(500, apiOK)) }},
		{"api", "404 with an ok body", func(s *stack) { s.api.setHandler(withStatus(404, apiOK)) }},
		{
			"api",
			"status degraded",
			func(s *stack) { s.api.setHandler(body("application/json", `{"status":"degraded"}`)) },
		},
		{
			"api",
			"status OK in capitals",
			func(s *stack) { s.api.setHandler(body("application/json", `{"status":"OK"}`)) },
		},
		{
			"api",
			"status inside a list",
			func(s *stack) { s.api.setHandler(body("application/json", `{"status":["ok"]}`)) },
		},
		{"api", "no status", func(s *stack) { s.api.setHandler(body("application/json", `{"ok":true}`)) }},
		{"api", "not JSON", func(s *stack) { s.api.setHandler(body("text/plain", "ok")) }},
		{"api", "empty 200", func(s *stack) { s.api.setHandler(status(200)) }},
		{"api", "a list, not an object", func(s *stack) { s.api.setHandler(body("application/json", `["ok"]`)) }},
		{"api", "redirect to a good answer", func(s *stack) {
			s.api.setHandler(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/healthz" {
					http.Redirect(w, r, "/good", http.StatusFound)
					return
				}
				body("application/json", `{"status":"ok"}`)(w, r)
			})
		}},
		{"api", "refused", func(s *stack) { s.api.srv.Close() }},
		{"mcp", "200", func(s *stack) { s.mcp.setHandler(status(200)) }},
		{"mcp", "302", func(s *stack) { s.mcp.setHandler(redirectTo("/elsewhere")) }},
		{"mcp", "403", func(s *stack) { s.mcp.setHandler(status(403)) }},
		{"mcp", "404", func(s *stack) { s.mcp.setHandler(status(404)) }},
		{"mcp", "500", func(s *stack) { s.mcp.setHandler(status(500)) }},
		{"mcp", "refused", func(s *stack) { s.mcp.srv.Close() }},
	}
	for _, path := range []string{"/", "/en/faq", "/en/faq/"} {
		// Each variation is wrong in one way only: the rest is the right page.
		right := func(s *stack) string { return s.pages()[path] }
		page := func(h func(string) http.HandlerFunc) func(*stack) {
			return func(s *stack) { siteWith(path, h(right(s)))(s) }
		}
		vs = append(
			vs,
			variation{
				"site",
				path + " 403",
				page(func(b string) http.HandlerFunc { return withStatus(403, htmlBody(b)) }),
			},
			variation{
				"site",
				path + " 404",
				page(func(b string) http.HandlerFunc { return withStatus(404, htmlBody(b)) }),
			},
			variation{
				"site",
				path + " 500",
				page(func(b string) http.HandlerFunc { return withStatus(500, htmlBody(b)) }),
			},
			variation{"site", path + " redirect to a good page", page(func(b string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Location", "/good")
					withStatus(302, htmlBody(b))(w, r)
				}
			})},
			variation{
				"site",
				path + " text/plain",
				page(func(b string) http.HandlerFunc { return body("text/plain", b) }),
			},
			variation{"site", path + " no content type", page(func(b string) http.HandlerFunc {
				return func(w http.ResponseWriter, _ *http.Request) {
					w.Header()["Content-Type"] = nil
					_, _ = io.WriteString(w, b)
				}
			})},
			variation{
				"site",
				path + " text/htmlx",
				page(func(b string) http.HandlerFunc { return body("text/htmlx", b) }),
			},
			variation{
				"site",
				path + " old content",
				page(func(b string) http.HandlerFunc { return htmlBody(b + "<!-- old -->") }),
			},
			variation{
				"site",
				path + " first byte changed",
				page(func(b string) http.HandlerFunc { return htmlBody("X" + b[1:]) }),
			},
			variation{
				"site",
				path + " one byte less",
				page(func(b string) http.HandlerFunc { return htmlBody(b[:len(b)-1]) }),
			},
			variation{
				"site",
				path + " last byte changed",
				page(func(b string) http.HandlerFunc { return htmlBody(b[:len(b)-1] + "X") }),
			},
			variation{
				"site",
				path + " 404.html with status 200",
				page(func(string) http.HandlerFunc { return htmlBody("not found v1") }),
			},
			variation{"site", path + " empty 200", page(func(string) http.HandlerFunc { return htmlBody("") })},
		)
	}
	// A missing page must be the build's 404 page with status 404: not a 200
	// (a soft 404), not S3's bare 403, not a bare 404.
	vs = append(vs,
		variation{"site", "/en/nope 200", siteWith("/en/nope", htmlBody("not found v1"))},
		variation{"site", "/en/nope 403", siteWith("/en/nope", status(403))},
		variation{"site", "/en/nope bare 404", siteWith("/en/nope", status(404))},
		variation{"site", "/en/nope 404 with another page", siteWith("/en/nope", withStatus(404, htmlBody("home v1")))},
	)
	return append(vs, variation{"site", "refused", func(s *stack) { s.site.srv.Close() }})
}

func TestCheckFailsWhenExactlyOneServiceIsDown(t *testing.T) {
	for _, v := range oneServiceDown() {
		t.Run(v.service+" "+v.name, func(t *testing.T) {
			t.Parallel()
			s := newStack(t)
			v.apply(s)
			wantOnlyDown(t, s.check(shortRun(10)), v.service)
		})
	}
}

func TestCheckAcceptsWhatIsStillHealthy(t *testing.T) {
	healthy := map[string]func(s *stack){
		"api with more fields": func(s *stack) {
			s.api.setHandler(body("application/json; charset=utf-8", `{"status":"ok","version":"1"}`))
		},
		"site with text/html alone": func(s *stack) {
			pages := s.pages()
			s.site.setHandler(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				body, ok := pages[r.URL.Path]
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					body = pages["/404"]
				}
				_, _ = io.WriteString(w, body)
			})
		},
		"mcp that also sends a header": func(s *stack) {
			s.mcp.setHandler(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				w.WriteHeader(http.StatusUnauthorized)
			})
		},
	}
	for name, apply := range healthy {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStack(t)
			apply(s)
			mustPass(t, s.check(shortRun(10)))
		})
	}
}

func TestCheckNamesEveryServiceThatFails(t *testing.T) {
	t.Run("two down", func(t *testing.T) {
		t.Parallel()
		s := newStack(t)
		s.api.setHandler(status(500))
		s.mcp.setHandler(status(200))
		wantOnlyDown(t, s.check(shortRun(10)), "api", "mcp")
	})
	t.Run("all three down", func(t *testing.T) {
		t.Parallel()
		s := newStack(t)
		s.api.setHandler(status(500))
		s.site.setHandler(status(500))
		s.mcp.setHandler(status(500))
		wantOnlyDown(t, s.check(shortRun(10)), "api", "mcp", "site")
	})
}

// The total is 30, not 10: a round starts only if CHECK_ROUND_MIN_SECONDS (9)
// are left after the wait, so a total of 10 allowed 3 seconds of rounds and a
// slow runner (2.5 seconds for two rounds) ran out before the third. With 30,
// 21 seconds are available for rounds that need about 3 seconds on a quiet
// machine, so the run stays as fast as before and survives a runner several
// times slower.
func TestCheckRetriesUntilTheServiceIsReady(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	var mu sync.Mutex
	calls := 0
	s.api.setHandler(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		apiOK(w, r)
	})
	r := s.check(shortRun(30))
	mustPass(t, r)
	if s.api.count() < 3 {
		t.Errorf("api asked %d times; the check gave up before the service was ready", s.api.count())
	}
	if v := verdicts(r); v["api"] != "ok" {
		t.Errorf("api not reported ok after it became ready: %s", r.Out)
	}
}

// hang accepts connections and never answers.
func hang(t testing.TB) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return "http://" + l.Addr().String()
}

func TestCheckStopsAtTheLimitAndStillAnswersForTheOthers(t *testing.T) {
	const total = 8
	for _, which := range []string{"api", "mcp", "site"} {
		t.Run("hanging "+which, func(t *testing.T) {
			t.Parallel()
			s := newStack(t)
			args := s.args()
			addr := hang(t)
			switch which {
			case "api":
				args[0] = addr
			case "site":
				args[1] = addr
			case "mcp":
				args[2] = addr + "/mcp"
			}
			env := shortRun(total)
			env["CHECK_REQUEST_SECONDS"] = "60" // a request limit above the total must not matter
			r := s.check(env, args...)
			wantOnlyDown(t, r, which)
			if r.Elapsed > total*time.Second+slack {
				t.Errorf("took %v with a limit of %d seconds", r.Elapsed, total)
			}
		})
	}
}

// TestCheckNeverStartsARequestItHasNoTimeFor: with the whole total used by the
// first request, the services not yet asked get no request and are reported,
// and the run still ends within the total.
func TestCheckNeverStartsARequestItHasNoTimeFor(t *testing.T) {
	t.Parallel()
	const total = 2
	s := newStack(t)
	addr := hang(t)
	env := shortRun(total)
	env["CHECK_REQUEST_SECONDS"] = "60"
	r := s.check(env, addr, addr, addr+"/mcp", s.build)
	wantOnlyDown(t, r, "api", "mcp", "site")
	if r.Elapsed > total*time.Second+slack {
		t.Errorf("took %v with a limit of %d seconds", r.Elapsed, total)
	}
}

// TestCheckSiteRequestsShareOneAllowance: the site check makes four requests.
// With a slow "/" and a hanging "/en/faq" they must still end inside the total,
// not each take the whole allowance.
func TestCheckSiteRequestsShareOneAllowance(t *testing.T) {
	t.Parallel()
	const total = 6
	s := newStack(t)
	pages := sitePages(s.pages())
	s.site.setHandler(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			time.Sleep(2 * time.Second)
		case "/en/faq":
			select {
			case <-r.Context().Done():
			case <-time.After(30 * time.Second):
			}
			return
		}
		pages(w, r)
	})
	env := shortRun(total)
	env["CHECK_REQUEST_SECONDS"] = "5"
	r := s.check(env)
	wantOnlyDown(t, r, "site")
	if r.Elapsed > total*time.Second+slack {
		t.Errorf(
			"took %v with a limit of %d seconds: the site requests each got the whole allowance",
			r.Elapsed,
			total,
		)
	}
}

// TestCheckWaitBetweenRoundsNeverPassesTheLimit: with a 60 second wait and a
// total of 12, the wait is cut to what is left over, so a second round still
// happens and the run still ends inside the total.
func TestCheckWaitBetweenRoundsNeverPassesTheLimit(t *testing.T) {
	t.Parallel()
	const total = 12
	s := newStack(t)
	s.api.setHandler(status(500))
	env := shortRun(total)
	env["CHECK_INTERVAL_SECONDS"] = "60"
	r := s.check(env)
	wantOnlyDown(t, r, "api")
	if r.Elapsed > total*time.Second+slack {
		t.Errorf("took %v with a limit of %d seconds and a 60 second wait", r.Elapsed, total)
	}
	if n := s.api.count(); n < 2 {
		t.Errorf("api asked %d time(s): the wait was not cut to the time left, so there was no second round", n)
	}
}

func TestCheckDoesNotFollowRedirectsAndAsksForMcpAsGiven(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	// Every address the script might ask for answers well, except the one it
	// was given: that one redirects to a place that would pass.
	s.mcp.setHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp" {
			http.Redirect(w, r, "/mcp/ok", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	wantOnlyDown(t, s.check(shortRun(10)), "mcp")
	for _, p := range s.mcp.paths() {
		if p != "/mcp" {
			t.Errorf("MCP was asked for %q; the address already has /mcp and redirects are not followed", p)
		}
	}
}

func TestCheckRefusesBadArguments(t *testing.T) {
	s := newStack(t)
	good := s.args()
	with := func(i int, v string) []string {
		a := append([]string{}, good...)
		a[i] = v
		return a
	}
	cases := map[string][]string{
		"three arguments":       good[:3],
		"five arguments":        append(append([]string{}, good...), "x"),
		"api without a scheme":  with(0, "127.0.0.1:1"),
		"site is ftp":           with(1, "ftp://example.test"),
		"mcp empty":             with(2, ""),
		"no such build folder":  with(3, good[3]+"-missing"),
		"build without en/faq":  with(3, filepath.Join(s.build, "en")),
		"build is not a folder": with(3, filepath.Join(s.build, "index.html")),
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			r := s.check(shortRun(4), args...)
			if r.Code != 2 {
				t.Fatalf("want exit 2 for a usage error, got %d\n%s%s", r.Code, r.Out, r.Err)
			}
			if !strings.Contains(r.Err, "check-services.sh:") {
				t.Errorf("no message: %q", r.Err)
			}
			if s.api.count()+s.mcp.count()+s.site.count() != 0 {
				t.Error("a request was made before the arguments were checked")
			}
		})
	}
}

// TestCheckRealBuild compares the real export with what a site serving it
// would answer, and with what a stale or missing page would.
func TestCheckRealBuild(t *testing.T) {
	t.Parallel()
	dir := realBuildDir(t)
	files := readBuild(t, dir)
	for _, rel := range []string{"index.html", "en/faq.html", "404.html"} {
		if files[rel] == "" {
			t.Fatalf("the real build has no %s, so the check compares with a file that is not there", rel)
		}
	}
	s := newStack(t)
	s.build = dir
	s.home, s.faq, s.notFound = files["index.html"], files["en/faq.html"], files["404.html"]
	s.site.setHandler(sitePages(s.pages()))
	mustPass(t, s.check(shortRun(6)))

	s.site.setHandler(sitePages(map[string]string{"/": s.home, "/en/faq": files["404.html"]}))
	wantOnlyDown(t, s.check(shortRun(10)), "site")
}

// slowRequests puts a `curl` first on PATH that runs the real one and then,
// for every request whose address matches the pattern (a shell glob) from the
// from-th on, keeps the script waiting for the given seconds: a request that
// ended exactly at its time limit, on every run, however fast the machine.
func (s *stack) slowRequests(address string, from int, seconds string) map[string]string {
	s.t.Helper()
	if _, err := os.Stat("/usr/bin/curl"); err != nil {
		s.t.Skip("no /usr/bin/curl to wrap")
	}
	s.bin = s.t.TempDir()
	count := filepath.Join(s.t.TempDir(), "count")
	writeFile(s.t, filepath.Join(s.bin, "curl"), `#!/bin/bash
/usr/bin/curl "$@"; rc=$?
for last; do :; done
case "$last" in
  $SLOW_URL)
    n=$(cat "$SLOW_COUNT" 2>/dev/null || echo 0); n=$((n + 1)); echo "$n" >"$SLOW_COUNT"
    [ "$n" -lt "$SLOW_FROM" ] || sleep "$SLOW_SECONDS" ;;
esac
exit $rc
`, 0o700)
	return map[string]string{
		"SLOW_URL": address, "SLOW_COUNT": count, "SLOW_FROM": strconv.Itoa(from), "SLOW_SECONDS": seconds,
	}
}

// TestCheckNoTimeLeftForARequestIsAFailure: the site answers fully once, then
// "/en/faq" breaks; another service is ready only in the second round, which
// ends with no time left for "/en/faq". The site must still be reported down:
// a check that could not run is not a pass, and an earlier pass does not count.
func TestCheckNoTimeLeftForARequestIsAFailure(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	var mu sync.Mutex
	faqCalls, mcpCalls := 0, 0
	pages := sitePages(s.pages())
	s.site.setHandler(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.URL.Path == "/en/faq" {
			faqCalls++
		}
		broken := r.URL.Path == "/en/faq" && faqCalls > 1
		mu.Unlock()
		if broken {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		pages(w, r)
	})
	s.mcp.setHandler(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		mcpCalls++
		n := mcpCalls
		mu.Unlock()
		if n < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mcpOK(w, r)
	})
	env := shortRun(12)
	for k, v := range s.slowRequests(s.site.srv.URL+"/", 2, "11") {
		env[k] = v
	}
	r := s.check(env)
	wantOnlyDown(t, r, "site")
	if !strings.Contains(r.Out, "no time left") {
		t.Errorf("the site's line does not say why it failed (no time left): %q", r.Out)
	}
}

// TestCheckLastRoundNeedsRoomForEveryService: each site request takes two
// seconds, so the first round takes about eight of the 13 and a second round
// would start with about five left, too little for the healthy site's four
// requests. It must not start: the site passed in the first round and is not
// reported down by a round that had no room for it. Only the broken api is.
// The total is 13, not 10: the first round then ends about five seconds
// short of it, so a slow machine cannot push the run over the limit. Any
// total under 17 still blocks a second round (nine seconds plus the eight of
// the first round).
func TestCheckLastRoundNeedsRoomForEveryService(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	s.api.setHandler(status(500))
	env := shortRun(13)
	for k, v := range s.slowRequests(s.site.srv.URL+"/*", 1, "2") {
		env[k] = v
	}
	r := s.check(env)
	wantOnlyDown(t, r, "api")
	if r.Elapsed > 13*time.Second+slack {
		t.Errorf("took %v with a limit of 13 seconds", r.Elapsed)
	}
}

// lineOf is the result line of one service ("ok site ..." or "FAIL site ...").
func lineOf(r result, name string) string {
	for _, line := range strings.Split(r.Out+r.Err, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && (f[0] == "ok" || f[0] == "FAIL") && f[1] == name {
			return line
		}
	}
	return ""
}

// stallMcp makes the script wait the given seconds after the from-th MCP
// request has answered, so that the site's turn comes with little time left.
func (s *stack) stallMcp(env map[string]string, from int, seconds string) {
	for k, v := range s.slowRequests(s.mcp.srv.URL+"/mcp", from, seconds) {
		env[k] = v
	}
}

// TestCheckHealthyServiceInAShortRoundPasses: MCP uses 5 of the 12 seconds, so
// the site's turn comes late in the round, with no more than the round minimum
// left. That is enough for its four requests: a service is not failed because
// it is late in the round.
func TestCheckHealthyServiceInAShortRoundPasses(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	env := shortRun(shortRoundTotal)
	s.stallMcp(env, 1, "5")
	r := s.check(env)
	mustPass(t, r)
	if p := s.site.paths(); len(p) != 4 {
		t.Errorf("site was asked for %v, want its four pages: it was skipped for lack of time", p)
	}
}

// TestCheckDownServiceInAShortRoundFails: the same short round, the site's
// second page broken. Its requests start, and it is reported down.
func TestCheckDownServiceInAShortRoundFails(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	siteWith("/en/faq", status(500))(s)
	env := shortRun(shortRoundTotal)
	s.stallMcp(env, 1, "5")
	r := s.check(env)
	wantOnlyDown(t, r, "site")
	if p := s.site.paths(); len(p) != 2 {
		t.Errorf("site was asked for %v, want / and /en/faq", p)
	}
}

// TestCheckServiceNeverAskedFails: a service that gets no turn, because the
// time is used up before its turn, fails and the line says why. It does not
// keep an earlier pass, and it does not pass without a check.
func TestCheckServiceNeverAskedFails(t *testing.T) {
	t.Run("it passed in an earlier round and then broke", func(t *testing.T) {
		t.Parallel()
		s := newStack(t)
		var mu sync.Mutex
		faqCalls, mcpCalls := 0, 0
		pages := sitePages(s.pages())
		s.site.setHandler(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			if r.URL.Path == "/en/faq" {
				faqCalls++
			}
			broken := r.URL.Path == "/en/faq" && faqCalls > 1
			mu.Unlock()
			if broken {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			pages(w, r)
		})
		s.mcp.setHandler(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			mcpCalls++
			n := mcpCalls
			mu.Unlock()
			if n == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			mcpOK(w, r)
		})
		env := shortRun(12)
		s.stallMcp(env, 2, "10") // round 2: MCP answers, then 10 seconds go by
		r := s.check(env)
		wantOnlyDown(t, r, "site")
		if line := lineOf(r, "site"); !strings.Contains(line, "no time left") {
			t.Errorf("the site's line does not say it had no time left: %q", line)
		}
	})
	t.Run("it was healthy and never got a turn", func(t *testing.T) {
		t.Parallel()
		s := newStack(t)
		env := shortRun(10)
		s.stallMcp(env, 1, "9")
		r := s.check(env)
		wantOnlyDown(t, r, "site")
		if line := lineOf(r, "site"); !strings.Contains(line, "no time left") {
			t.Errorf("the site's line does not say it had no time left: %q", line)
		}
		if n := s.site.count(); n != 0 {
			t.Errorf("site was asked %d time(s); it should not have had a turn", n)
		}
	})
}

// TestCheckRoundMinSetting: another round starts only if at least
// CHECK_ROUND_MIN_SECONDS (default 9) are left after the wait. With the api
// down every round asks it, so its request count is the number of rounds. The
// clock counts whole seconds, so the first round may use up one of them: a run
// with exactly the minimum may or may not start another round. "Starts one" is
// therefore shown by any of three runs doing so, and "does not" only if none of
// the three does.
func TestCheckRoundMinSetting(t *testing.T) {
	cases := []struct {
		name       string
		total, min string
		another    bool
	}{
		{"default 9: total 9 leaves no room for another round", "9", "", false},
		{"default 9: total 10 does", "10", "", true},
		{"set to 3: total 7 does", "7", "3", true},
		{"set to 12: total 12 does not", "12", "12", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			total, _ := strconv.Atoi(c.total)
			env := shortRun(total)
			if c.min != "" {
				env["CHECK_ROUND_MIN_SECONDS"] = c.min
			}
			started := false
			for range 3 {
				s := newStack(t)
				s.api.setHandler(status(500))
				wantOnlyDown(t, s.check(env), "api")
				if started = s.api.count() >= 2; started {
					break
				}
			}
			if started != c.another {
				t.Errorf("another round started: %v, want %v", started, c.another)
			}
		})
	}
}

// TestCheckRefusesBadTimeLimits: every limit is a whole number of seconds
// above 0, checked before the first request.
func TestCheckRefusesBadTimeLimits(t *testing.T) {
	s := newStack(t)
	for _, knob := range []string{
		"CHECK_TOTAL_SECONDS", "CHECK_REQUEST_SECONDS", "CHECK_INTERVAL_SECONDS", "CHECK_ROUND_MIN_SECONDS",
	} {
		for _, bad := range []string{"0", "abc", "-1", "2.5"} {
			t.Run(knob+"="+bad, func(t *testing.T) {
				env := shortRun(4)
				env[knob] = bad
				r := s.check(env)
				if r.Code != 2 {
					t.Fatalf("want exit 2 for a usage error, got %d\n%s%s", r.Code, r.Out, r.Err)
				}
				if s.api.count()+s.mcp.count()+s.site.count() != 0 {
					t.Error("a request was made before the limits were checked")
				}
			})
		}
	}
}

// gated puts HTTP Basic in front of a handler, as dev's website has been since v0-39. The
// header each request carried is added to *seen, so a test can check who was sent it.
func gated(user, pass string, next http.HandlerFunc, seen *[]string, mu *sync.Mutex) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*seen = append(*seen, r.Header.Get("Authorization"))
		mu.Unlock()
		if u, p, ok := r.BasicAuth(); !ok || u != user || p != pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="dev"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func TestCheckSendsTheSiteBasicCredentialsAndNeverPrintsThem(t *testing.T) {
	t.Parallel()
	const secret = "s3cretPassw0rd"
	var mu sync.Mutex
	var siteSeen, apiSeen, mcpSeen []string
	s := newStack(t)
	s.site.setHandler(gated("techlatam", secret, sitePages(s.pages()), &siteSeen, &mu))
	s.api.setHandler(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		apiSeen = append(apiSeen, r.Header.Get("Authorization"))
		mu.Unlock()
		apiOK(w, r)
	})
	s.mcp.setHandler(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		mcpSeen = append(mcpSeen, r.Header.Get("Authorization"))
		mu.Unlock()
		mcpOK(w, r)
	})

	env := shortRun(6)
	env["SITE_BASIC_AUTH"] = "techlatam:" + secret
	r := s.check(env)
	mustPass(t, r)
	if strings.Contains(r.Out+r.Err, secret) {
		t.Errorf("the password was printed:\n%s%s", r.Out, r.Err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, h := range siteSeen {
		if h == "" {
			t.Errorf("a site request carried no Authorization header")
		}
	}
	for _, h := range append(apiSeen, mcpSeen...) {
		if h != "" {
			t.Errorf("the api or mcp was sent the site's credential")
		}
	}
}

func TestCheckFailsOnAGatedSiteWithoutTheCredentials(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	s := newStack(t)
	s.site.setHandler(gated("techlatam", "s3cretPassw0rd", sitePages(s.pages()), &seen, &mu))
	r := s.check(shortRun(4))
	wantOnlyDown(t, r, "site")
	if !strings.Contains(r.Out+r.Err, "answered 401") {
		t.Errorf("the site failure should say it answered 401:\n%s%s", r.Out, r.Err)
	}
	env := shortRun(4)
	env["SITE_BASIC_AUTH"] = "techlatam:wrong"
	wantOnlyDown(t, s.check(env), "site")
}

// FR-024: the site's credential goes only to the site, never to a host that merely starts with the site's address
// ("<site>.evil" is a suffix trap for a prefix match). The three services are reached through a proxy that answers by
// host name, so the test can give the api the host "site.test.evil" next to the site "site.test".
func TestCheckNeverSendsTheSiteCredentialToAHostThatExtendsTheSiteAddress(t *testing.T) {
	t.Parallel()
	const secret = "s3cretPassw0rd"
	var mu sync.Mutex
	seen := map[string][]string{}
	s := newStack(t)
	record := func(r *http.Request) {
		mu.Lock()
		seen[r.URL.Host] = append(seen[r.URL.Host], r.Header.Get("Authorization"))
		mu.Unlock()
	}
	site := gated("techlatam", secret, sitePages(s.pages()), new([]string), &sync.Mutex{})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		switch r.URL.Host {
		case "site.test":
			site(w, r)
		case "site.test.evil":
			apiOK(w, r)
		default:
			mcpOK(w, r)
		}
	}))
	defer proxy.Close()

	env := shortRun(6)
	env["SITE_BASIC_AUTH"] = "techlatam:" + secret
	env["http_proxy"], env["HTTP_PROXY"], env["no_proxy"], env["NO_PROXY"] = proxy.URL, proxy.URL, "", ""
	r := s.check(env, "http://site.test.evil", "http://site.test", "http://mcp.test/mcp", s.build)
	mustPass(t, r)

	mu.Lock()
	defer mu.Unlock()
	if len(seen["site.test"]) == 0 || len(seen["site.test.evil"]) == 0 {
		t.Fatalf("the proxy saw %v: both hosts must be asked for the check to prove anything", seen)
	}
	for _, h := range seen["site.test"] {
		if h == "" {
			t.Errorf("a site request carried no Authorization header")
		}
	}
	for host, headers := range seen {
		for _, h := range headers {
			if host != "site.test" && h != "" {
				t.Errorf("the credential was sent to %s", host)
			}
		}
	}
}
