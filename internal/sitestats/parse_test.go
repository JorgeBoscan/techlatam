package sitestats

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBotTokensEachFlagAnAgent(t *testing.T) {
	for _, token := range BotTokens {
		if !IsBot("Mozilla/5.0 (compatible; X" + strings.ToUpper(token) + "/1.0)") {
			t.Errorf("a user agent with %q was not flagged as a bot", token)
		}
	}
	if IsBot("Mozilla/5.0 (Macintosh) Safari/17.0") || IsBot("") {
		t.Error("an ordinary or empty user agent was flagged as a bot")
	}
}

func TestIsVisit(t *testing.T) {
	const ua = "Mozilla/5.0 Firefox/130"
	cases := []struct {
		name string
		rec  Record
		want bool
	}{
		{"page", Record{Method: "GET", Path: "/en/", Status: 200, UserAgent: ua}, true},
		{"redirect counts", Record{Method: "GET", Path: "/en", Status: 301, UserAgent: ua}, true},
		{"not modified counts", Record{Method: "GET", Path: "/en/faq", Status: 304, UserAgent: ua}, true},
		{"html file", Record{Method: "GET", Path: "/en/faq/index.html", Status: 200, UserAgent: ua}, true},
		{
			"odd extension with html content",
			Record{Method: "GET", Path: "/x.php", Status: 200, ContentType: "text/html"},
			true,
		},
		{"script", Record{Method: "GET", Path: "/_next/static/a.js", Status: 200, UserAgent: ua}, false},
		{"stylesheet", Record{Method: "GET", Path: "/a.css", Status: 200, ContentType: "text/css"}, false},
		{"font dir", Record{Method: "GET", Path: "/fonts/a", Status: 200}, false},
		{"third-party dir", Record{Method: "GET", Path: "/third-party/a", Status: 200}, false},
		{"image", Record{Method: "GET", Path: "/logo.png", Status: 200, ContentType: "image/png"}, false},
		{"favicon", Record{Method: "GET", Path: "/favicon.ico", Status: 200}, false},
		{"robots", Record{Method: "GET", Path: "/robots.txt", Status: 200, ContentType: "text/html"}, false},
		{"sitemap", Record{Method: "GET", Path: "/sitemap.xml", Status: 200}, false},
		{"og image", Record{Method: "GET", Path: "/en/opengraph-image", Status: 200}, false},
		{"txt", Record{Method: "GET", Path: "/llms.txt", Status: 200}, false},
		{"bot", Record{Method: "GET", Path: "/en/", Status: 200, UserAgent: "Googlebot/2.1"}, false},
		{"post", Record{Method: "POST", Path: "/en/", Status: 200, UserAgent: ua}, false},
		{"head", Record{Method: "HEAD", Path: "/en/", Status: 200, UserAgent: ua}, false},
		{"not found", Record{Method: "GET", Path: "/en/x", Status: 404, UserAgent: ua}, false},
		{"server error", Record{Method: "GET", Path: "/en/", Status: 503, UserAgent: ua}, false},
		{"status 199", Record{Method: "GET", Path: "/en/", Status: 199, UserAgent: ua}, false},
	}
	for _, c := range cases {
		if got := c.rec.IsVisit(); got != c.want {
			t.Errorf("%s: IsVisit = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPageGroup(t *testing.T) {
	cases := map[string]string{
		"/": "landing", "/en": "landing", "/en/": "landing", "/es/index.html": "landing", "/index.html": "landing",
		"/en/countries": "country", "/es/country/co": "country", "/es/empleos-tecnologia/colombia": "country",
		"/en/tech-jobs/brazil/": "country", "/pt/vagas-tecnologia/brasil": "country",
		"/en/sources/": "sources", "/pt/coverage": "coverage", "/es/quality": "quality", "/es/faq.html": "faq",
		"/en/privacy": "legal", "/en/terms": "legal", "/en/legal/notice": "legal",
		"/en/how-it-works": "how_it_works", "/es/sign-in": "sign_in",
		"/en/jobs": "other", "/en/admin/users": "other", "/zz/faq": "other", "/EN/FAQ": "faq",
	}
	for in, want := range cases {
		if got := PageGroup(in); got != want {
			t.Errorf("PageGroup(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every public route folder of the website must map to a named page group: a new public page cannot silently
// land in "other".
func TestEveryPublicRouteHasAGroup(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "src", "app", "[locale]", "(public)")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read the public routes: %v", err)
	}
	routes := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		routes++
		if PageGroup("/en/"+e.Name()) == otherGroup {
			t.Errorf("public route /%s maps to %q; add it to PageGroups", e.Name(), otherGroup)
		}
	}
	if routes == 0 {
		t.Fatal("no public route folder found; the path of this test is wrong")
	}
}

func TestReferrerHost(t *testing.T) {
	const site = "techlatam.example"
	cases := map[string]string{
		"https://www.google.com/search?q=secret": "google.com",
		"HTTP://News.Example.ORG:8080/a/b?c=d#e": "news.example.org",
		"https://t.co/abc":                       "t.co",
		"https://techlatam.example/en":           "",
		"https://www.techlatam.example/":         "",
		"":                                       "",
		"-":                                      "",
		"not a url":                              "",
		"%zz":                                    "",
		"android-app://com.google.android.gm":    "",
		"https://203.0.113.9/path":               "",
		"https://[2001:db8::1]/path":             "",
		"https://user:pw@example.com/x":          "example.com",
		"https://exa%6dple.com/":                 "",
		"https://" + strings.Repeat("a", 300) + "/": "",
	}
	for in, want := range cases {
		if got := ReferrerHost(in, site); got != want {
			t.Errorf("ReferrerHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCountryCode(t *testing.T) {
	cases := map[string]string{"CO": "CO", "co": "unknown", "": "unknown", "COL": "unknown", "C1": "unknown"}
	for in, want := range cases {
		if got := CountryCode(in); got != want {
			t.Errorf("CountryCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseHeaderNeedsTheVisitFields(t *testing.T) {
	if _, ok := parseHeader("#Fields: date time cs-method sc-status"); ok {
		t.Error("a header without the path and address fields was accepted")
	}
	c, ok := parseHeader("#Fields: sc-status c-ip date cs-uri-stem cs-method")
	if !ok || c.status != 0 || c.ip != 1 || c.date != 2 || c.stem != 3 || c.method != 4 || c.ua != -1 {
		t.Errorf("columns = %+v, ok = %v; want the header's own order", c, ok)
	}
}
