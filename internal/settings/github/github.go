// Package github fetches one ref of one configured private repository from
// api.github.com into an in-memory [fs.FS], for the settings refresh.
//
// This package is the approved outbound exception for the settings refresh. The
// maintainer-approved guardrail reads:
//
//	Never fetch user-provided URLs. Outbound HTTP only in source adapters, to
//	configured source hosts, with two exceptions, each fixed by configuration
//	and never by a request or a token: (1) settings refresh: reading the one
//	configured private data repo from `api.github.com`, read-only, with a token
//	from AWS Parameter Store, following no redirects, with size and time limits;
//	(2) sign-in: fetching Cognito's public signing keys from the one configured
//	address; the keys are cached and size-limited, and a fetch failure refuses
//	the request instead of letting it through.
//
// How the code keeps to that: the base URL is a constant (tests override the
// field, production never takes a URL from input); every request goes through
// a transport that refuses any host other than the base URL's host; redirects
// are refused; blob and commit identifiers taken from responses are checked
// against a strict pattern and used only as path segments; the file count and
// the total size are checked on the tree listing before any blob is fetched;
// every body is read through a size cap; the whole fetch has a deadline. The
// token is read-only, is sent only as the Authorization header, and never
// appears in an error, a log record or a response.
package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
)

const (
	baseURL = "https://api.github.com"

	// DefaultMaxFiles and DefaultMaxBytes are the NFR-003 limits.
	DefaultMaxFiles = 500
	DefaultMaxBytes = 5 << 20
	// DefaultTimeout is the overall fetch deadline (NFR-002).
	DefaultTimeout = 15 * time.Second

	// maxMetaBytes caps the commit and tree responses: a 500-entry recursive tree is about 100 KiB, so
	// 2 MiB leaves headroom while refusing an unbounded listing.
	maxMetaBytes = 2 << 20
	// maxShaBytes caps the bare-sha commit response: it is 40 bytes of hex, so 1 KiB refuses anything else early.
	maxShaBytes = 1 << 10
	jsonSlack   = 4096 // JSON framing around a base64 blob body
	userAgent   = "techlatam-settings-refresh"

	acceptJSON = "application/vnd.github+json"
	// acceptSHA makes GET /commits/{ref} return only the sha, not the commit with its patches.
	acceptSHA = "application/vnd.github.sha"
)

var (
	// ErrUnreachable means the host could not be reached (dial or TLS).
	ErrUnreachable = errors.New("github: repository host unreachable")
	// ErrAuth means GitHub refused the token or the repository (401, 403, 404 on the commit call).
	ErrAuth = errors.New("github: access refused, check the token and the repository")
	// ErrTimeout means the fetch deadline passed.
	ErrTimeout = errors.New("github: fetch timed out")
	// ErrTooLarge means the settings set is over the file, size or response limits.
	ErrTooLarge = errors.New("github: settings set too large")
	// ErrUpstream means any other unexpected response.
	ErrUpstream = errors.New("github: unexpected response")

	errRedirect = errors.New("redirect refused")
	errHost     = errors.New("host not allowed")

	repoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	refRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	shaRe  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	badRef = []string{"..", "//", ".lock/", "@{"}
)

// Fetcher reads one repository ref. Build it with [New]; tests override the
// exported fields.
type Fetcher struct {
	BaseURL  string
	HTTP     *http.Client // only its Transport is used; the fence and redirect refusal are always applied
	MaxFiles int
	MaxBytes int64
	Timeout  time.Duration // overall deadline; zero, negative or above DefaultTimeout means DefaultTimeout
	Log      *slog.Logger  // nil means slog.Default()

	token string
}

type client struct {
	f     *Fetcher
	base  string
	http  *http.Client
	token string
}

// fence refuses every request that is not for the base URL's host.
type fence struct {
	host string
	next http.RoundTripper
}

type treeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
}

// New returns a Fetcher for api.github.com using a read-only token.
func New(token string) *Fetcher {
	return &Fetcher{
		BaseURL:  baseURL,
		HTTP:     &http.Client{},
		MaxFiles: DefaultMaxFiles,
		MaxBytes: DefaultMaxBytes,
		Timeout:  DefaultTimeout,
		token:    token,
	}
}

// Fetch returns the files of repo ("owner/name") at ref, and the commit sha.
// A top-level .github folder and README.md are left out; everything else is
// returned so that extra files reach validation.
func (f *Fetcher) Fetch(ctx context.Context, repo, ref string) (fs.FS, string, error) {
	if err := validate(repo, ref); err != nil {
		return nil, "", err
	}
	c, err := f.newClient()
	if err != nil {
		return nil, "", err
	}
	timeout := f.Timeout
	if timeout <= 0 || timeout > DefaultTimeout {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fsys, sha, err := c.fetch(ctx, repo, ref)
	if err != nil {
		f.logger().WarnContext(ctx, "github fetch failed", "repo", repo, "ref", ref, "error", err.Error())
		return nil, "", err
	}
	f.logger().InfoContext(ctx, "github fetch done", "repo", repo, "ref", ref, "sha", sha)
	return fsys, sha, nil
}

func (f *Fetcher) logger() *slog.Logger {
	if f.Log != nil {
		return f.Log
	}
	return slog.Default()
}

func validate(repo, ref string) error {
	if !repoRe.MatchString(repo) {
		return errors.New("github: invalid repository name")
	}
	for _, part := range strings.Split(repo, "/") {
		if part == "." || part == ".." {
			return errors.New("github: invalid repository name")
		}
	}
	if !refRe.MatchString(ref) || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".lock") {
		return errors.New("github: invalid ref")
	}
	for _, bad := range badRef {
		if strings.Contains(ref, bad) {
			return errors.New("github: invalid ref")
		}
	}
	return nil
}

func (f *Fetcher) newClient() (*client, error) {
	u, err := url.Parse(f.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("github: base URL must be an https URL")
	}
	next := http.DefaultTransport
	if f.HTTP != nil && f.HTTP.Transport != nil {
		next = f.HTTP.Transport
	}
	return &client{
		f:     f,
		base:  strings.TrimRight(f.BaseURL, "/"),
		token: f.token,
		http: &http.Client{
			Transport: fence{host: u.Host, next: next},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errRedirect
			},
		},
	}, nil
}

func (t fence) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Host, t.host) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errHost
	}
	return t.next.RoundTrip(req)
}

func (c *client) fetch(ctx context.Context, repo, ref string) (fs.FS, string, error) {
	body, err := c.get(ctx, "/repos/"+repo+"/commits/"+ref, acceptSHA, maxShaBytes, true)
	if err != nil {
		return nil, "", err
	}
	sha := strings.TrimSpace(string(body))
	if !shaRe.MatchString(sha) {
		return nil, "", fmt.Errorf("%w: malformed commit", ErrUpstream)
	}
	files, err := c.listFiles(ctx, repo, sha)
	if err != nil {
		return nil, "", err
	}
	// ponytail: sequential fetches; parallelize only if the file count grows well past ~20.
	m := fstest.MapFS{}
	remaining := c.f.MaxBytes
	for _, e := range files {
		var blob struct {
			Encoding string `json:"encoding"`
			Content  string `json:"content"`
		}
		limit := remaining/3*4 + remaining/20 + 4 + jsonSlack
		if err := c.getJSON(ctx, "/repos/"+repo+"/git/blobs/"+e.SHA, limit, &blob); err != nil {
			return nil, "", err
		}
		data, err := base64.StdEncoding.DecodeString(blob.Content)
		if blob.Encoding != "base64" || err != nil {
			return nil, "", fmt.Errorf("%w: malformed blob", ErrUpstream)
		}
		if int64(len(data)) > remaining {
			return nil, "", fmt.Errorf("%w: over %d bytes", ErrTooLarge, c.f.MaxBytes)
		}
		remaining -= int64(len(data))
		m[e.Path] = &fstest.MapFile{Data: data, Mode: 0o444}
	}
	return m, sha, nil
}

// listFiles reads the tree and checks the file count and total size before
// any blob is fetched.
func (c *client) listFiles(ctx context.Context, repo, sha string) ([]treeEntry, error) {
	var tree struct {
		Truncated bool        `json:"truncated"`
		Tree      []treeEntry `json:"tree"`
	}
	if err := c.getJSON(ctx, "/repos/"+repo+"/git/trees/"+sha+"?recursive=1", maxMetaBytes, &tree); err != nil {
		return nil, err
	}
	if tree.Truncated {
		return nil, fmt.Errorf("%w: repository tree truncated", ErrTooLarge)
	}
	var files []treeEntry
	var total int64
	for _, e := range tree.Tree {
		keep, err := keepEntry(e)
		if err != nil {
			return nil, err
		}
		if !keep {
			continue
		}
		if len(files) >= c.f.MaxFiles || e.Size > c.f.MaxBytes-total {
			return nil, fmt.Errorf("%w: over %d files or %d bytes", ErrTooLarge, c.f.MaxFiles, c.f.MaxBytes)
		}
		total += e.Size
		files = append(files, e)
	}
	return files, nil
}

// keepEntry says whether e is a file to fetch. The path is checked first, then
// the shared rule drops what is not a data file before its sha or size is looked
// at: such an entry is never fetched or counted.
func keepEntry(e treeEntry) (bool, error) {
	if e.Type != "blob" {
		return false, nil
	}
	if !fs.ValidPath(e.Path) || e.Path == "." {
		return false, fmt.Errorf("%w: malformed tree entry", ErrUpstream)
	}
	if datafile.Ignored(e.Path) {
		return false, nil
	}
	if !validEntry(e) {
		return false, fmt.Errorf("%w: malformed tree entry", ErrUpstream)
	}
	return true, nil
}

func validEntry(e treeEntry) bool {
	return shaRe.MatchString(e.SHA) && e.Size >= 0
}

// getJSON fetches path and decodes at most limit bytes of JSON into out.
func (c *client) getJSON(ctx context.Context, path string, limit int64, out any) error {
	body, err := c.get(ctx, path, acceptJSON, limit, false)
	if err != nil {
		return err
	}
	if json.Unmarshal(body, out) != nil {
		return fmt.Errorf("%w: malformed response", ErrUpstream)
	}
	return nil
}

// get fetches path and returns at most limit bytes of the body. When
// authStatus is set, 401, 403 and 404 mean ErrAuth.
func (c *client) get(ctx context.Context, path, accept string, limit int64, authStatus bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: bad request", ErrUpstream)
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, classify(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode, authStatus)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, classify(ctx, err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w: response over %d bytes", ErrTooLarge, limit)
	}
	return body, nil
}

func statusError(code int, authStatus bool) error {
	kind := ErrUpstream
	if authStatus && (code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusNotFound) {
		kind = ErrAuth
	}
	return fmt.Errorf("%w (status %d)", kind, code)
}

// classify maps a transport failure to a typed error with a fixed message:
// the cause is dropped on purpose, since it can carry the URL.
func classify(ctx context.Context, err error) error {
	var ne net.Error
	switch {
	case errors.Is(err, errRedirect):
		return fmt.Errorf("%w: %w", ErrUpstream, errRedirect)
	case errors.Is(err, errHost):
		return fmt.Errorf("%w: %w", ErrUpstream, errHost)
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return ErrTimeout
	case errors.Is(err, context.Canceled):
		return ctx.Err()
	default:
		return ErrUnreachable
	}
}
