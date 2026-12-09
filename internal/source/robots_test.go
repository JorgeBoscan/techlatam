package source

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// A prefetched robots.txt in the shape real job sites publish: a group for
// another bot, a group naming us, and a `*` group we must not fall back to.
const robotsFixture = `# comment line
User-agent: OtherBot
Disallow: /

User-agent: TechLatam
User-agent: SomeoneElse
Disallow: /private/
Allow: /private/open/
Disallow: /*.pdf$
Disallow: /search?*q=
Sitemap: https://example.test/sitemap.xml

User-agent: *
Disallow: /jobs/
`

func TestParseRobots_OurGroupLongestMatchAndWildcards(t *testing.T) {
	rules := parseRobots(robotsFixture, robotsAgent)
	cases := map[string]bool{
		"/jobs/123":              true, // only the `*` group disallows it, and ours replaces `*`
		"/private/x":             false,
		"/private/open/x":        true, // the longer Allow wins
		"/files/cv.pdf":          false,
		"/files/cv.pdf?x=1":      true, // `$` anchors the end
		"/search?page=2&q=go":    false,
		"/search?page=2":         true,
		"/robots.txt":            true,
		"/":                      true,
		"/privatefoo/not-a-dir/": true,
	}
	for path, want := range cases {
		if got := rules.allows(path); got != want {
			t.Errorf("allows(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestParseRobots_StarGroupWhenNoneNamesUs(t *testing.T) {
	rules := parseRobots("User-agent: *\nDisallow: /jobs/\n\nUser-agent: OtherBot\nDisallow: /\n", robotsAgent)
	if rules.allows("/jobs/1") {
		t.Error("the `*` group's Disallow: /jobs/ must apply when no group names us")
	}
	if !rules.allows("/api/jobs") {
		t.Error("/api/jobs is not under /jobs/ and must be allowed")
	}
}

func TestParseRobots_TieGoesToAllowAndEmptyDisallowIsNothing(t *testing.T) {
	rules := parseRobots("User-agent: techlatam/2.0\nDisallow: /a\nAllow: /a\nDisallow:\n", robotsAgent)
	if !rules.allows("/a") {
		t.Error("equal-length Allow and Disallow: Allow wins")
	}
	if !rules.allows("/b") {
		t.Error("an empty Disallow disallows nothing")
	}
	if parseRobots("junk\n\x00\nDisallow: /\n", robotsAgent).allows("/x") == false {
		t.Error("rules outside any group, and junk, are ignored")
	}
}

// robotsClient is one client for "greenhouse" on greenhouse.example.test,
// whose /robots.txt the returned transport answers with reply.
func robotsClient(t *testing.T, reply fakeReply) (*Client, *fakeTransport, *recorder) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	t.Cleanup(srv.Close)
	ft := newFakeTransport(map[string]string{"greenhouse.example.test": realAddrOf(srv)})
	ft.robots = map[string]fakeReply{"greenhouse.example.test": reply}
	run := fastRun()
	run.MaxAttempts = 2
	c := NewClient(newFixtureLimits(run, SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 1000, Per: time.Second}, Enabled: true,
	}))
	c.httpClient.Transport = ft
	return c, ft, rec
}

func TestGet_RobotsDisallowedPathIsNeverRequested(t *testing.T) {
	c, ft, rec := robotsClient(t, fakeReply{status: http.StatusOK, body: "User-agent: *\nDisallow: /blocked/\n"})
	ctx := context.Background()

	_, err := c.Get(ctx, "greenhouse", "https://greenhouse.example.test/blocked/board")
	var d *DisallowedError
	if !errors.As(err, &d) || !errors.Is(err, ErrRobotsDisallowed) || d.Path != "/blocked/board" {
		t.Fatalf("Get(disallowed) = %v, want a *DisallowedError for /blocked/board", err)
	}
	if _, err := c.Get(ctx, "greenhouse", "https://greenhouse.example.test/open/board"); err != nil {
		t.Fatalf("Get(allowed) = %v, want nil", err)
	}
	if _, err := c.JSON(
		ctx,
		"greenhouse",
		"https://greenhouse.example.test/blocked/x",
		[]byte("{}"),
	); !errors.As(
		err,
		&d,
	) {
		t.Fatalf("JSON(disallowed) = %v, want a *DisallowedError", err)
	}
	if rec.hitCount() != 1 {
		t.Errorf("server saw %d request(s), want 1: only the allowed path", rec.hitCount())
	}
	if ft.robotsHits != 1 {
		t.Errorf("robots.txt read %d times, want once per host per run", ft.robotsHits)
	}
}

func TestGet_Robots4xxAllowsEverything(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusGone} {
		c, _, rec := robotsClient(t, fakeReply{status: status})
		if _, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/anything"); err != nil {
			t.Errorf("robots.txt %d: Get = %v, want nil", status, err)
		}
		if rec.hitCount() != 1 {
			t.Errorf("robots.txt %d: server saw %d request(s), want 1", status, rec.hitCount())
		}
	}
}

func TestGet_Robots5xxOrNetworkErrorFailsClosedForTheRun(t *testing.T) {
	for _, reply := range []fakeReply{{status: http.StatusServiceUnavailable}, {status: 0}} {
		c, ft, rec := robotsClient(t, reply)
		for range 3 {
			_, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs")
			if !errors.Is(err, ErrRobotsDisallowed) {
				t.Fatalf("robots.txt %d: Get = %v, want ErrRobotsDisallowed", reply.status, err)
			}
		}
		if rec.hitCount() != 0 {
			t.Errorf("robots.txt %d: server saw %d request(s), want none", reply.status, rec.hitCount())
		}
		// MaxAttempts 2: the one read of robots.txt is retried like any request, then cached.
		if ft.robotsHits != 2 {
			t.Errorf("robots.txt %d: read %d times, want 2 (one read, retried once, then cached)",
				reply.status, ft.robotsHits)
		}
	}
}

func TestGet_RobotsReadOnceUnderConcurrency(t *testing.T) {
	c, ft, rec := robotsClient(t, fakeReply{status: http.StatusOK, body: "User-agent: *\nAllow: /\n"})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs"); err != nil {
				t.Errorf("Get = %v, want nil", err)
			}
		})
	}
	wg.Wait()
	if ft.robotsHits != 1 || rec.hitCount() != 20 {
		t.Errorf("robots.txt read %d times and server saw %d, want 1 and 20", ft.robotsHits, rec.hitCount())
	}
}

func TestGet_RobotsCallerCancelIsNotCachedAsFailure(t *testing.T) {
	c, ft, _ := robotsClient(t, fakeReply{status: http.StatusNotFound})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Get(cancelled, "greenhouse", "https://greenhouse.example.test/jobs"); err == nil ||
		errors.Is(err, ErrRobotsDisallowed) {
		t.Fatalf("Get(cancelled) = %v, want the context's error, not a robots refusal", err)
	}
	if _, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs"); err != nil {
		t.Fatalf("Get after a cancelled caller = %v, want nil: the cancel must not be cached", err)
	}
	if ft.robotsHits != 1 {
		t.Errorf("robots.txt read %d times, want 1 (the cancelled caller never reached it)", ft.robotsHits)
	}
}
