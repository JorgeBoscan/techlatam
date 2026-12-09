package addedjobs

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The link is stored as text and never requested (spec FR-005, C-001, AGENTS.md "never fetch user-provided URLs").
// Two proofs: (a) no source file of the add path imports a network client, (b) a full Add makes no request and no
// name lookup.

// bannedImports are the packages that can open a connection. "net" itself is allowed in validate.go only, for
// net.ParseIP, which reads text and resolves nothing.
var bannedImports = []string{
	"net/http",
	"net/http/httptrace",
	"net/http/httputil",
	"net/rpc",
	"net/smtp",
	"net/textproto",
	"crypto/tls",
	"os/exec",
}

// blockedTransport fails the test when any code sends a request through http.DefaultTransport (or a client that uses
// it).
type blockedTransport struct{ t *testing.T }

func TestNoFetch_AddPathImportsNoNetworkClient(t *testing.T) {
	// The whole of this package and limits, plus the add-path files of jobs (the stored rows) and ingest
	// (InterpretUserFields), whose other files may import what they need.
	for _, pattern := range []string{"*.go", "../limits/*.go", "../jobs/added.go", "../ingest/interpret.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no source files match %s: %v", pattern, err)
		}

		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}

			parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}

			for _, spec := range parsed.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)

				if path == "net" && filepath.Base(f) != "validate.go" {
					t.Errorf("%s imports net; only validate.go may (net.ParseIP)", f)
				}

				for _, banned := range bannedImports {
					if path == banned {
						t.Errorf("%s imports %s: the add path must never open a connection", f, path)
					}
				}
			}
		}
	}
}

func (b blockedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b.t.Errorf("an HTTP request was sent to %s", r.URL.Host)

	return nil, errors.New("blocked by the no-fetch test")
}

func TestNoFetch_AddMakesNoRequestAndNoLookup(t *testing.T) {
	e := newEnv(t, 10, 200)

	// Warm the pool, so the database connection is open before the hooks are installed.
	if _, err := e.add(false); err != nil {
		t.Fatalf("Add = %v", err)
	}

	oldTransport, oldResolver := http.DefaultTransport, net.DefaultResolver

	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = oldTransport, oldResolver })

	http.DefaultTransport = blockedTransport{t}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(_ context.Context, network, address string) (net.Conn, error) {
			t.Errorf("a name lookup dialed %s %s", network, address)

			return nil, errors.New("blocked by the no-fetch test")
		},
	}

	in := goodInput()
	in.URL = "https://never-opened.example.org/jobs/1?token=abc"

	item, err := e.svc.Add(context.Background(), e.user, false, in)
	if err != nil {
		t.Fatalf("Add = %v, want it accepted without any request", err)
	}

	if !strings.Contains(string(item.Source), "never-opened.example.org") {
		t.Errorf("source = %s, want the link stored as text", item.Source)
	}
}
