package github

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// outboundAllowlist lists the directories (and everything below them) whose
// non-test Go files may build HTTP clients or requests (C-007, AGENTS.md
// outbound rule). Every entry needs a reason.
//
// The guardrail names a second exception: sign-in fetching Cognito's public
// signing keys from the one configured address (internal/auth/cognito).
var outboundAllowlist = map[string]string{
	"internal/source":          "source adapters fetch from configured source hosts (ARCHITECTURE §11)",
	"internal/auth/cognito":    "sign-in fetches Cognito's public signing keys from the one configured pool address",
	"internal/settings/github": "the settings refresh: the one configured data repo on api.github.com",
	"internal/fx": "exception 9: the daily ECB exchange-rate file from the one configured address, a read-only GET " +
		"with no redirect, a size cap and a time limit, made only by the scheduled ingest run (v1-59)",
	"internal/platform/openrouter": "the monthly AI run (F12): the one OpenRouter address, zero data retention, " +
		"host allowlist; the key and the host come from configuration, never from a request",
}

// outboundCalls are the net/http names that start an outbound request.
var outboundCalls = map[string]bool{
	"Client": true, "DefaultClient": true, "Get": true, "Head": true, "Post": true, "PostForm": true,
	"NewRequest": true, "NewRequestWithContext": true, "DefaultTransport": true,
	"Transport": true, // any mention: new(http.Transport), var tr http.Transport, &http.Transport{}
}

// outboundLiterals are net/http types that are fine to name (handlers take
// *http.Request) but not to build by hand: &http.Request{} reaches the network
// without going through the names above.
var outboundLiterals = map[string]bool{"Request": true}

func allowed(dir string) bool {
	for a := range outboundAllowlist {
		if dir == a || strings.HasPrefix(dir, a+"/") {
			return true
		}
	}
	return false
}

// outboundViolations returns "file:line name" for every outbound HTTP use in
// a non-test Go file of fsys that is outside the allowlist.
func outboundViolations(t *testing.T, fsys fs.FS) []string {
	t.Helper()
	var found []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || allowed(path.Dir(p)) {
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, src, 0)
		if err != nil {
			t.Errorf("parse %s: %v", p, err)
			return nil
		}
		name := httpImportName(file)
		if name == "" {
			return nil
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel := outboundUse(n, name); sel != nil {
				found = append(found, fset.Position(sel.Pos()).String()+" http."+sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// outboundUse returns the net/http selector when n is an outbound name or a
// hand-built outbound literal, and nil otherwise. name is the import name.
func outboundUse(n ast.Node, name string) *ast.SelectorExpr {
	isHTTP := func(e ast.Expr) *ast.SelectorExpr {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != name || id.Obj != nil {
			return nil
		}
		return sel
	}
	switch n := n.(type) {
	case *ast.SelectorExpr:
		if sel := isHTTP(n); sel != nil && outboundCalls[sel.Sel.Name] {
			return sel
		}
	case *ast.CompositeLit:
		if sel := isHTTP(n.Type); sel != nil && outboundLiterals[sel.Sel.Name] {
			return sel
		}
	}
	return nil
}

// httpImportName returns the local name net/http is imported under, or "".
func httpImportName(f *ast.File) string {
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p != "net/http" {
			continue
		}
		switch {
		case imp.Name == nil:
			return "http"
		case imp.Name.Name == "_" || imp.Name.Name == ".":
			return ""
		default:
			return imp.Name.Name
		}
	}
	return ""
}

func TestOutboundHTTPOnlyInAllowedPackages(t *testing.T) {
	for dir, reason := range outboundAllowlist {
		if reason == "" {
			t.Errorf("allowlist entry %s has no reason", dir)
		}
		if _, err := os.Stat("../../../" + dir); err != nil {
			t.Errorf("allowlist entry %s does not exist: %v", dir, err)
		}
	}
	if v := outboundViolations(t, os.DirFS("../../..")); len(v) > 0 {
		t.Errorf("outbound HTTP outside the allowlist:\n%s", strings.Join(v, "\n"))
	}
}

func TestOutboundGateCatchesViolations(t *testing.T) {
	file := func(imp, body string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("package x\n\nimport " + imp + "\n\nfunc f() {\n" + body + "\n}\n")}
	}
	tests := []struct {
		name string
		fs   fstest.MapFS
		want int
	}{
		{"client literal", fstest.MapFS{"cmd/x/main.go": file(`"net/http"`, `_ = &http.Client{}`)}, 1},
		{"http.Get", fstest.MapFS{"internal/httpapi/a.go": file(`"net/http"`, `_, _ = http.Get("x")`)}, 1},
		{
			"http.NewRequest",
			fstest.MapFS{"internal/a/a.go": file(`"net/http"`, `_, _ = http.NewRequest("GET", "x", nil)`)},
			1,
		},
		{
			"NewRequestWithContext",
			fstest.MapFS{"a.go": file(`"net/http"`, `_, _ = http.NewRequestWithContext(nil, "GET", "x", nil)`)},
			1,
		},
		{"DefaultClient", fstest.MapFS{"internal/a/a.go": file(`"net/http"`, `_ = http.DefaultClient`)}, 1},
		{
			"DefaultTransport",
			fstest.MapFS{"a.go": file(`"net/http"`, `_, _ = http.DefaultTransport.RoundTrip(nil)`)},
			1,
		},
		{"Transport literal", fstest.MapFS{"a.go": file(`"net/http"`, `_ = &http.Transport{}`)}, 1},
		{"new Transport", fstest.MapFS{"a.go": file(`"net/http"`, `_, _ = new(http.Transport).RoundTrip(nil)`)}, 1},
		{
			"var Transport",
			fstest.MapFS{"a.go": file(`"net/http"`, `var tr http.Transport; _, _ = tr.RoundTrip(nil)`)},
			1,
		},
		{"Request literal", fstest.MapFS{"a.go": file(`"net/http"`, `_ = &http.Request{}`)}, 1},
		{"Request value literal", fstest.MapFS{"a.go": file(`"net/http"`, `_ = http.Request{}`)}, 1},
		{"Request literal via alias", fstest.MapFS{"a.go": file(`h "net/http"`, `_ = &h.Request{}`)}, 1},
		{
			"allowed github Transport literal",
			fstest.MapFS{"internal/settings/github/a.go": file(`"net/http"`, `_ = &http.Transport{}`)},
			0,
		},
		{
			"Request as a handler parameter",
			fstest.MapFS{
				"a.go": &fstest.MapFile{
					Data: []byte(
						"package x\n\nimport \"net/http\"\n\nfunc h(_ http.ResponseWriter, _ *http.Request) {}\n",
					),
				},
			},
			0,
		},
		{"aliased import", fstest.MapFS{"internal/a/a.go": file(`h "net/http"`, `_, _ = h.Get("x")`)}, 1},
		{
			"sibling of an allowed path",
			fstest.MapFS{"internal/sourcex/a.go": file(`"net/http"`, `_ = &http.Client{}`)},
			1,
		},
		{"allowed source", fstest.MapFS{"internal/source/a.go": file(`"net/http"`, `_ = &http.Client{}`)}, 0},
		{"allowed below source", fstest.MapFS{"internal/source/sub/a.go": file(`"net/http"`, `_ = &http.Client{}`)}, 0},
		{"allowed github", fstest.MapFS{"internal/settings/github/a.go": file(`"net/http"`, `_ = &http.Client{}`)}, 0},
		{"allowed cognito", fstest.MapFS{"internal/auth/cognito/a.go": file(`"net/http"`, `_ = &http.Client{}`)}, 0},
		{
			"sibling of cognito",
			fstest.MapFS{"internal/auth/cognitox/a.go": file(`"net/http"`, `_ = &http.Client{}`)},
			1,
		},
		{"auth parent not allowed", fstest.MapFS{"internal/auth/a.go": file(`"net/http"`, `_ = &http.Client{}`)}, 1},
		{
			"settings parent not allowed",
			fstest.MapFS{"internal/settings/a.go": file(`"net/http"`, `_ = &http.Client{}`)},
			1,
		},
		{"test file ignored", fstest.MapFS{"cmd/x/main_test.go": file(`"net/http"`, `_ = &http.Client{}`)}, 0},
		{"handlers are fine", fstest.MapFS{"a.go": file(`"net/http"`, `_ = http.StatusOK; _ = http.MethodGet`)}, 0},
		{
			"local variable named http",
			fstest.MapFS{"a.go": file(`"net/http"`, `http := struct{ Get func() }{}; http.Get()`)},
			0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := outboundViolations(t, tc.fs); len(got) != tc.want {
				t.Errorf("violations = %v, want %d", got, tc.want)
			}
		})
	}
}
