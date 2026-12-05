package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	secret = "tok_SECRET_123"
	repo   = "acme/settings-data"
	commit = "1111111111111111111111111111111111111111"
	treeSH = "2222222222222222222222222222222222222222"
)

// fake is an invented GitHub: it serves the fixtures in testdata and counts
// requests per kind. Every error body and header echoes the secret, so a
// failure path that copied either into an error or a log would be caught.
type fake struct {
	t        *testing.T
	srv      *httptest.Server
	mu       sync.Mutex
	reqs     map[string]int // kind -> count
	blobPath []string
	override map[string]http.HandlerFunc // kind -> handler
}

type logCapture struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// deadlineSpy records the deadline each request carries.
type deadlineSpy struct {
	next      http.RoundTripper
	mu        sync.Mutex
	remaining []time.Duration
	missing   int
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{t: t, reqs: map[string]int{}, override: map[string]http.HandlerFunc{}}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) count(kind string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[kind]
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	kind := "other"
	switch {
	case strings.Contains(r.URL.Path, "/commits/"):
		kind = "commit"
	case strings.Contains(r.URL.Path, "/git/trees/"):
		kind = "tree"
	case strings.Contains(r.URL.Path, "/git/blobs/"):
		kind = "blob"
	}
	f.mu.Lock()
	f.reqs[kind]++
	if kind == "blob" {
		f.blobPath = append(f.blobPath, r.URL.Path)
	}
	h := f.override[kind]
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+secret {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if h != nil {
		h(w, r)
		return
	}
	switch kind {
	case "commit":
		commitBody(f.t, w, r)
	case "tree":
		_, _ = w.Write(fixture(f.t, "tree.json"))
	case "blob":
		sha := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		names := map[string]string{
			strings.Repeat("a", 40): "global", strings.Repeat("b", 40): "site", strings.Repeat("c", 40): "docreadme",
		}
		name, ok := names[sha]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fixture(f.t, "blob_"+name+".json"))
	default:
		http.NotFound(w, r)
	}
}

// commitBody is GitHub's commit endpoint: the bare sha only for the sha media
// type, the full commit JSON (patches included in real life) otherwise.
func commitBody(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if r.Header.Get("Accept") == "application/vnd.github.sha" {
		_, _ = io.WriteString(w, commit)
		return
	}
	_, _ = w.Write(fixture(t, "commit.json"))
}

// failWith answers with a status and a body and header that echo the secret.
func failWith(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Echo", "Authorization: Bearer "+secret)
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, `{"message":"Bad credentials %s"}`, secret)
	}
}

func serveFixture(name string, t *testing.T) http.HandlerFunc {
	b := fixture(t, name)
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(b) }
}

// fetcher returns a Fetcher aimed at the fake that trusts its certificate.
func (f *fake) fetcher() *Fetcher {
	ft := New(secret)
	ft.BaseURL = f.srv.URL
	ft.HTTP = f.srv.Client()
	ft.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	return ft
}

func (l *logCapture) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logCapture) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func TestFetchValidRepo(t *testing.T) {
	f := newFake(t)
	fsys, sha, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if err != nil {
		t.Fatal(err)
	}
	if sha != commit {
		t.Errorf("sha = %q", sha)
	}
	want := map[string]string{
		"settings/global.yaml":     "version: 1\nwords:\n  remote: [remote]\n",
		"settings/sites/acme.yaml": "enabled: true\ndefault_country: CO\n",
	}
	got := map[string]string{}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(fsys, p)
			got[p] = string(b)
		}
		return nil
	})
	if len(got) != len(want) {
		t.Errorf("files = %v", got)
	}
	for p, w := range want {
		if got[p] != w {
			t.Errorf("%s = %q, want %q", p, got[p], w)
		}
	}
	if n := f.count("blob"); n != 2 {
		t.Errorf("blob requests = %d, want 2 (the dot-folder and the non-YAML files are never fetched)", n)
	}
}

// Every entry the shared rule ignores is dropped from the tree listing first:
// no blob request for it, and it counts toward neither limit, whatever size or
// sha it claims (here a size over the budget and a sha that is not one).
func TestIgnoredEntriesAreDroppedBeforeAnyBlobIsFetched(t *testing.T) {
	ignored := []string{
		".git/config", ".claude/settings.json", ".claude/agents/x.yaml", ".editorconfig", ".github/workflows/ci.yaml",
		"AGENTS.md", "CLAUDE.md", "DECISIONS.md", "LICENSE", "SETUP.md", "README.md", "docs/README.md", "notes.txt",
		"settings/.hidden.yaml", "settings/sites/.draft/x.yaml",
	}
	f := newFake(t)
	f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) {
		var b strings.Builder
		b.WriteString(`{"truncated":false,"tree":[`)
		for _, p := range ignored {
			_, _ = fmt.Fprintf(&b, `{"path":%q,"type":"blob","sha":"not-a-sha","size":999999999},`, p)
		}
		_, _ = fmt.Fprintf(
			&b,
			`{"path":"settings/global.yaml","type":"blob","sha":"%s","size":37},`,
			strings.Repeat("a", 40),
		)
		_, _ = fmt.Fprintf(
			&b,
			`{"path":"settings/sites/acme.yaml","type":"blob","sha":"%s","size":34}]}`,
			strings.Repeat("b", 40),
		)
		_, _ = io.WriteString(w, b.String())
	}
	ft := f.fetcher()
	ft.MaxFiles, ft.MaxBytes = 2, 71
	fsys, _, err := ft.Fetch(context.Background(), repo, "main")
	if err != nil {
		t.Fatalf("Fetch = %v, want the two settings files and no complaint about the ignored ones", err)
	}
	if n := f.count("blob"); n != 2 {
		t.Errorf("blob requests = %d, want 2 (%v)", n, f.blobPath)
	}
	for _, p := range ignored {
		if _, err := fs.Stat(fsys, p); err == nil {
			t.Errorf("%s is in the fetched files", p)
		}
	}
}

// A path that could leave the tree is still refused, whatever it would be
// ignored as: the check on the path comes before the ignore rule.
func TestUnsafeIgnoredPathIsStillRefused(t *testing.T) {
	f := newFake(t)
	f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(
			w,
			`{"tree":[{"path":"../.git/config","type":"blob","sha":"%s","size":1}]}`,
			strings.Repeat("a", 40),
		)
	}
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrUpstream) || f.count("blob") != 0 {
		t.Errorf("err = %v, blob requests = %d", err, f.count("blob"))
	}
	if err != nil && strings.Contains(err.Error(), ".git") {
		t.Errorf("the error names the path: %v", err)
	}
}

func TestRequestHeaders(t *testing.T) {
	f := newFake(t)
	got := map[string]http.Header{}
	var mu sync.Mutex
	record := func(kind string, next func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			got[kind] = r.Header.Clone()
			mu.Unlock()
			next(w, r)
		}
	}
	f.override["commit"] = record("commit", func(w http.ResponseWriter, r *http.Request) { commitBody(t, w, r) })
	f.override["tree"] = record(
		"tree",
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(fixture(t, "tree.json")) },
	)
	f.override["blob"] = record("blob", failWith(500))
	_, _, _ = f.fetcher().Fetch(context.Background(), repo, "feat/x")
	// The commit call asks for the bare sha, so a large commit never hits the meta cap.
	const asJSON = "application/vnd.github+json"
	for kind, accept := range map[string]string{
		"commit": "application/vnd.github.sha", "tree": asJSON, "blob": asJSON,
	} {
		h := got[kind]
		for name, want := range map[string]string{
			"Authorization":        "Bearer " + secret,
			"Accept":               accept,
			"X-Github-Api-Version": "2022-11-28",
			"User-Agent":           userAgent,
		} {
			if h.Get(name) != want {
				t.Errorf("%s %s = %q, want %q", kind, name, h.Get(name), want)
			}
		}
	}
}

func TestStatusMapping(t *testing.T) {
	tests := []struct {
		kind string
		code int
		want error
	}{
		{"commit", 401, ErrAuth}, {"commit", 403, ErrAuth}, {"commit", 404, ErrAuth},
		{"commit", 500, ErrUpstream}, {"commit", 429, ErrUpstream},
		{"tree", 500, ErrUpstream}, {"tree", 404, ErrUpstream},
		{"blob", 500, ErrUpstream},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s-%d", tc.kind, tc.code), func(t *testing.T) {
			f := newFake(t)
			f.override[tc.kind] = failWith(tc.code)
			_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !strings.Contains(err.Error(), fmt.Sprint(tc.code)) {
				t.Errorf("status missing from %q", err)
			}
		})
	}
}

func TestTruncatedTree(t *testing.T) {
	f := newFake(t)
	f.override["tree"] = serveFixture("tree_truncated.json", t)
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if n := f.count("blob"); n != 0 {
		t.Errorf("blob requests = %d", n)
	}
}

func TestOversizeTreeFetchesNoBlobs(t *testing.T) {
	f := newFake(t)
	f.override["tree"] = serveFixture("tree_oversize.json", t)
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if n := f.count("blob"); n != 0 {
		t.Errorf("blob requests = %d, want 0", n)
	}
}

func TestTooManyFilesFetchesNoBlobs(t *testing.T) {
	f := newFake(t)
	var b strings.Builder
	b.WriteString(`{"truncated":false,"tree":[`)
	for i := 0; i <= DefaultMaxFiles; i++ { // 501 files
		if i > 0 {
			b.WriteString(",")
		}
		_, _ = fmt.Fprintf(
			&b,
			`{"path":"settings/f%d.yaml","type":"blob","sha":"%s","size":1}`,
			i,
			strings.Repeat("a", 40),
		)
	}
	b.WriteString("]}")
	f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, b.String()) }
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if n := f.count("blob"); n != 0 {
		t.Errorf("blob requests = %d, want 0", n)
	}
}

// The valid fixture has 2 fetchable files totalling 71 bytes: the limits
// are inclusive.
func TestLimitBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		files int
		bytes int64
		ok    bool
	}{
		{"exact", 2, 71, true},
		{"one file short", 1, 71, false},
		{"one byte short", 2, 70, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			ft := f.fetcher()
			ft.MaxFiles, ft.MaxBytes = tc.files, tc.bytes
			_, _, err := ft.Fetch(context.Background(), repo, "main")
			if tc.ok && err != nil {
				t.Fatal(err)
			}
			if !tc.ok && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
			if !tc.ok && f.count("blob") != 0 {
				t.Errorf("blob requests = %d", f.count("blob"))
			}
		})
	}
}

// A blob that is larger than the tree said: the body cap stops the read.
// The server tries to write 64 MiB; the client must hang up long before.
func TestBlobBodyCapStopsTheRead(t *testing.T) {
	f := newFake(t)
	var written atomic.Int64
	f.override["blob"] = func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"encoding":"base64","content":"`)
		chunk := []byte(strings.Repeat("A", 64<<10))
		for i := 0; i < 1024 && r.Context().Err() == nil; i++ { // 64 MiB
			n, err := w.Write(chunk)
			written.Add(int64(n))
			if err != nil {
				return
			}
		}
	}
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if w := written.Load(); w >= 32<<20 {
		t.Errorf("server wrote %d bytes: the client kept reading past the cap", w)
	}
}

// The tree says small files; a blob decodes to more than the budget left.
func TestBlobLargerThanBudgetIsRefused(t *testing.T) {
	f := newFake(t)
	f.override["blob"] = func(w http.ResponseWriter, _ *http.Request) {
		// 80 decoded bytes per blob; with MaxBytes 100 the second blob busts the budget.
		_, _ = io.WriteString(w, `{"encoding":"base64","content":"`+strings.Repeat("QUFB", 27)+`"}`)
	}
	ft := f.fetcher()
	ft.MaxBytes = 100
	f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"tree":[
{"path":"a.yaml","type":"blob","sha":"`+strings.Repeat("a", 40)+`","size":10},
{"path":"b.yaml","type":"blob","sha":"`+strings.Repeat("b", 40)+`","size":10}]}`)
	}
	_, _, err := ft.Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

// The commit and tree responses are capped at maxMetaBytes: padding a valid
// response past the cap must be refused before any blob is fetched.
func TestOverCapMetaResponsesAreRefused(t *testing.T) {
	pad := strings.Repeat(" ", maxMetaBytes+1)
	for kind, body := range map[string]string{
		"commit": commit + pad,
		"tree":   string(fixture(t, "tree.json")) + pad,
	} {
		t.Run(kind, func(t *testing.T) {
			f := newFake(t)
			f.override[kind] = func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
			_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
			if !errors.Is(err, ErrTooLarge) {
				t.Fatalf("err = %v", err)
			}
			if n := f.count("blob"); n != 0 {
				t.Errorf("blob requests = %d, want 0", n)
			}
		})
	}
}

// The bare-sha call has its own small cap, far under maxMetaBytes: a 2 KiB
// answer is refused before the tree or any blob is fetched.
func TestBareShaResponseHasItsOwnCap(t *testing.T) {
	f := newFake(t)
	f.override["commit"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, commit+strings.Repeat(" ", 2<<10))
	}
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if n := f.count("tree") + f.count("blob"); n != 0 {
		t.Errorf("tree and blob requests = %d, want 0", n)
	}
}

func TestMalformedResponsesAreUpstream(t *testing.T) {
	for kind, body := range map[string]string{
		"commit": `{"sha":"nothex"}`,
		"tree":   `not json ` + secret,
		"blob":   `{"encoding":"utf-8","content":"x"}`,
	} {
		t.Run(kind, func(t *testing.T) {
			f := newFake(t)
			f.override[kind] = func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
			_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
			if !errors.Is(err, ErrUpstream) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestDeadline(t *testing.T) {
	if DefaultTimeout != 15*time.Second {
		t.Errorf("DefaultTimeout = %v", DefaultTimeout)
	}
	if New("x").Timeout != DefaultTimeout {
		t.Error("New must set the default timeout")
	}
	f := newFake(t)
	f.override["commit"] = func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}
	ft := f.fetcher()
	ft.Timeout = 150 * time.Millisecond
	start := time.Now()
	_, _, err := ft.Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

func (d *deadlineSpy) RoundTrip(r *http.Request) (*http.Response, error) {
	d.mu.Lock()
	if dl, ok := r.Context().Deadline(); ok {
		d.remaining = append(d.remaining, time.Until(dl))
	} else {
		d.missing++
	}
	d.mu.Unlock()
	return d.next.RoundTrip(r)
}

// NFR-002: whatever Timeout holds, the effective deadline is at most DefaultTimeout.
func TestTimeoutIsClampedToDefault(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		max     time.Duration
	}{
		{"zero", 0, DefaultTimeout},
		{"negative", -time.Second, DefaultTimeout},
		{"above the limit", time.Hour, DefaultTimeout},
		{"just above the limit", DefaultTimeout + time.Second, DefaultTimeout},
		{"shorter is honoured", 5 * time.Second, 5 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			ft := f.fetcher()
			spy := &deadlineSpy{next: ft.HTTP.Transport}
			ft.HTTP = &http.Client{Transport: spy}
			ft.Timeout = tc.timeout
			if _, _, err := ft.Fetch(context.Background(), repo, "main"); err != nil {
				t.Fatal(err)
			}
			if spy.missing != 0 || len(spy.remaining) == 0 {
				t.Fatalf("requests without a deadline: %d of %d", spy.missing, spy.missing+len(spy.remaining))
			}
			for _, r := range spy.remaining {
				if r <= 0 || r > tc.max {
					t.Errorf("remaining = %v, want in (0, %v]", r, tc.max)
				}
			}
		})
	}
}

func TestCallerCancelIsNotATimeout(t *testing.T) {
	f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := f.fetcher().Fetch(ctx, repo, "main")
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnreachableAndUntrustedCertificate(t *testing.T) {
	f := newFake(t)
	ft := New(secret) // default transport does not trust the test certificate
	ft.BaseURL = f.srv.URL
	ft.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, _, err := ft.Fetch(context.Background(), repo, "main"); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("untrusted cert: err = %v", err)
	}
	ft = f.fetcher()
	f.srv.Close()
	if _, _, err := ft.Fetch(context.Background(), repo, "main"); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("closed server: err = %v", err)
	}
}

// redirectFixture returns a fake whose commit endpoint redirects to target.
func redirectTo(f *fake, target string) {
	f.override["commit"] = func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusFound)
	}
}

func TestRedirectToAnotherHostIsRefused(t *testing.T) {
	var hits atomic.Int64
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(fixture(t, "commit.json"))
	}))
	defer other.Close()
	f := newFake(t)
	redirectTo(f, other.URL+"/repos/x/y/commits/main")
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrUpstream) || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("err = %v", err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("redirect target received %d requests", n)
	}
}

func TestRedirectOnSameHostIsRefused(t *testing.T) {
	f := newFake(t)
	redirectTo(f, "/elsewhere")
	_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
	if !errors.Is(err, ErrUpstream) || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("err = %v", err)
	}
	if n := f.count("other"); n != 0 {
		t.Errorf("redirect target received %d requests", n)
	}
}

// The fence refuses any request for another host, whatever put it there.
func TestFenceRefusesOtherHosts(t *testing.T) {
	var hits atomic.Int64
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer other.Close()
	f := newFake(t)
	c, err := f.fetcher().newClient()
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, other.URL, nil)
	resp, err := c.http.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errHost) {
		t.Fatalf("err = %v", err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("other host received %d requests", n)
	}
}

// Nothing in a response chooses where the next request goes.
func TestResponseFieldsCannotChooseAHost(t *testing.T) {
	var hits atomic.Int64
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer other.Close()
	otherHost := strings.TrimPrefix(other.URL, "https://")
	for name, sha := range map[string]string{
		"url field only":   strings.Repeat("a", 40),
		"host in sha":      "@" + otherHost,
		"path climbing":    "../../../x",
		"query in sha":     strings.Repeat("a", 39) + "?x=1",
		"uppercase in sha": strings.Repeat("A", 40),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(
					w,
					`{"tree":[{"path":"a.yaml","type":"blob","sha":%q,"size":1,"url":"%s/blob"}]}`,
					sha,
					other.URL,
				)
			}
			_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
			if sha != strings.Repeat("a", 40) && !errors.Is(err, ErrUpstream) {
				t.Fatalf("err = %v", err)
			}
			for _, p := range f.blobPath {
				if strings.Contains(p, "..") || strings.Contains(p, otherHost) {
					t.Errorf("blob request path %q", p)
				}
			}
			if n := hits.Load(); n != 0 {
				t.Errorf("other host received %d requests", n)
			}
		})
	}
}

func TestUnsafeTreePathsAreRefused(t *testing.T) {
	for _, p := range []string{"../x.yaml", "/abs.yaml", "a/../b.yaml", "a//b.yaml", "./x.yaml"} {
		f := newFake(t)
		f.override["tree"] = func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprintf(
				w,
				`{"tree":[{"path":%q,"type":"blob","sha":"%s","size":1}]}`,
				p,
				strings.Repeat("a", 40),
			)
		}
		_, _, err := f.fetcher().Fetch(context.Background(), repo, "main")
		if !errors.Is(err, ErrUpstream) || f.count("blob") != 0 {
			t.Errorf("path %q: err = %v, blob requests = %d", p, err, f.count("blob"))
		}
	}
}

func TestPlainHTTPBaseURLIsRefused(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	ft := New(secret)
	ft.BaseURL = srv.URL
	if _, _, err := ft.Fetch(
		context.Background(),
		repo,
		"main",
	); err == nil ||
		!strings.Contains(err.Error(), "https") {
		t.Errorf("err = %v", err)
	}
	if hits.Load() != 0 {
		t.Errorf("plain http server received %d requests: the token would travel unencrypted", hits.Load())
	}
}

func TestInvalidInputsAreRefusedBeforeAnyRequest(t *testing.T) {
	f := newFake(t)
	for _, repoName := range []string{"", "acme", "../..", "acme/..", "a/b/c", "acme/x y", "acme/x?y"} {
		if _, _, err := f.fetcher().Fetch(context.Background(), repoName, "main"); err == nil {
			t.Errorf("repo %q accepted", repoName)
		}
	}
	for _, ref := range []string{"", "-x", "/main", "a..b", "a//b", "main/", "x.lock", "a b", "a?b", "a@{b", "a#b"} {
		if _, _, err := f.fetcher().Fetch(context.Background(), repo, ref); err == nil {
			t.Errorf("ref %q accepted", ref)
		}
	}
	if n := f.count("commit") + f.count("tree") + f.count("blob"); n != 0 {
		t.Errorf("%d requests for invalid input", n)
	}
}

func TestProductionBaseURLIsFixed(t *testing.T) {
	if got := New(secret).BaseURL; got != "https://api.github.com" {
		t.Errorf("BaseURL = %q", got)
	}
}

// Every failure path, with the secret echoed in bodies and headers, must keep
// it out of the error and the log.
func TestTokenNeverInOutput(t *testing.T) {
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer other.Close()
	paths := map[string]func(f *fake){
		"commit 401":      func(f *fake) { f.override["commit"] = failWith(401) },
		"commit 404":      func(f *fake) { f.override["commit"] = failWith(404) },
		"commit 500":      func(f *fake) { f.override["commit"] = failWith(500) },
		"tree 500":        func(f *fake) { f.override["tree"] = failWith(500) },
		"blob 500":        func(f *fake) { f.override["blob"] = failWith(500) },
		"truncated":       func(f *fake) { f.override["tree"] = serveFixture("tree_truncated.json", t) },
		"oversize":        func(f *fake) { f.override["tree"] = serveFixture("tree_oversize.json", t) },
		"redirect":        func(f *fake) { redirectTo(f, other.URL+"/"+secret) },
		"malformed tree":  func(f *fake) { f.override["tree"] = echoBody("not json " + secret) },
		"malformed blob":  func(f *fake) { f.override["blob"] = echoBody(`{"encoding":"` + secret + `"}`) },
		"malformed field": func(f *fake) { f.override["commit"] = echoBody(`{"sha":"` + secret + `"}`) },
		"huge blob": func(f *fake) {
			f.override["blob"] = echoBody(`{"encoding":"base64","content":"` + strings.Repeat(secret, 5000) + `"}`)
		},
		"slow": func(f *fake) {
			f.override["commit"] = func(_ http.ResponseWriter, r *http.Request) {
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
				}
			}
		},
		"tree entry": func(f *fake) {
			f.override["tree"] = echoBody(`{"tree":[{"path":"../` + secret + `","type":"blob","sha":"x","size":1}]}`)
		},
	}
	for name, setup := range paths {
		t.Run(name, func(t *testing.T) {
			logs := &logCapture{}
			f := newFake(t)
			setup(f)
			ft := f.fetcher()
			ft.Log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			ft.Timeout = 300 * time.Millisecond
			_, _, err := ft.Fetch(context.Background(), repo, "main")
			if err == nil {
				t.Fatal("expected a failure")
			}
			assertNoSecret(t, err.Error(), logs.String())
			if strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "https://") {
				t.Errorf("URL in error: %q", err)
			}
		})
	}
	t.Run("closed server", func(t *testing.T) {
		logs := &logCapture{}
		f := newFake(t)
		ft := f.fetcher()
		ft.Log = slog.New(slog.NewTextHandler(logs, nil))
		f.srv.Close()
		_, _, err := ft.Fetch(context.Background(), repo, "main")
		if err == nil {
			t.Fatal("expected a failure")
		}
		assertNoSecret(t, err.Error(), logs.String())
		if err.Error() != ErrUnreachable.Error() {
			t.Errorf("unreachable error is not the fixed message: %q", err)
		}
	})
	t.Run("success logs", func(t *testing.T) {
		logs := &logCapture{}
		f := newFake(t)
		ft := f.fetcher()
		ft.Log = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		if _, _, err := ft.Fetch(context.Background(), repo, "main"); err != nil {
			t.Fatal(err)
		}
		if logs.String() == "" {
			t.Error("no log record written")
		}
		assertNoSecret(t, logs.String())
	})
	t.Run("invalid input", func(t *testing.T) {
		_, _, err := New(secret).Fetch(context.Background(), "bad repo", "main")
		assertNoSecret(t, err.Error())
	})
}

func echoBody(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Echo", "Bearer "+secret)
		_, _ = io.WriteString(w, s)
	}
}

func assertNoSecret(t *testing.T, outputs ...string) {
	t.Helper()
	for _, o := range outputs {
		if strings.Contains(o, secret) || strings.Contains(strings.ToLower(o), "bearer") ||
			strings.Contains(strings.ToLower(o), "authorization") {
			t.Errorf("secret or header leaked: %q", o)
		}
	}
}
