package deploy_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// check-sign-in.sh is tested only against a local fake server: it never reaches
// AWS here. The fake token and email are recognisable so a leak is easy to see.
const (
	fakeToken = "eyJfakeheader.eyJfakeclaims.fakesignatureNEVERPRINT" //nolint:gosec // a fake, not a credential
	fakeEmail = "someone-private@example.test"
)

const signInScript = "scripts/deploy/check-sign-in.sh"

type meServer struct {
	srv  *httptest.Server
	mu   sync.Mutex
	auth []string
}

func newMeServer(t testing.TB, h http.HandlerFunc) *meServer {
	t.Helper()
	m := &meServer{}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.auth = append(m.auth, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		m.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *meServer) seen() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.auth...)
}

// meWith answers GET /v1/me with the status; a 200 carries a body that holds an email.
func meWith(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"email":"` + fakeEmail + `"}`))
	}
}

func runSignIn(t testing.TB, pathFirst string, token string, args ...string) result {
	t.Helper()
	env := map[string]string{}
	if token != "" {
		env["SIGN_IN_ID_TOKEN"] = token
	}
	return runBash(t, pathFirst, env, filepath.Join(repoRoot(t), signInScript), args...)
}

func mustNotShow(t testing.TB, r result, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(r.Out, s) || strings.Contains(r.Err, s) {
			t.Errorf("the output shows %q:\nstdout: %s\nstderr: %s", s, r.Out, r.Err)
		}
	}
}

func TestSignInCheckPassesWhenTheTokenIsAccepted(t *testing.T) {
	t.Parallel()
	srv := newMeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me" || r.Header.Get("Authorization") != "Bearer "+fakeToken {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		meWith(http.StatusOK)(w, r)
	})
	r := runSignIn(t, "", fakeToken, srv.srv.URL)
	mustPass(t, r)
	if !strings.Contains(r.Out, "PASS") {
		t.Errorf("no PASS line: %q", r.Out)
	}
	mustNotShow(t, r, fakeToken, fakeEmail, "fakesignature")
	if got := srv.seen(); len(got) != 1 || got[0] != "GET /v1/me Bearer "+fakeToken {
		t.Errorf("the server saw %q, want one GET /v1/me with the bearer token", got)
	}
}

func TestSignInCheckFailsClearlyOnEveryOtherAnswer(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]string{
		http.StatusUnauthorized:        "401",
		http.StatusServiceUnavailable:  "auth_unavailable",
		http.StatusForbidden:           "403",
		http.StatusInternalServerError: "500",
		http.StatusFound:               "302", // a redirect is not followed and is not a pass
		http.StatusNoContent:           "204",
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			srv := newMeServer(t, meWith(status))
			r := runSignIn(t, "", fakeToken, srv.srv.URL)
			mustFail(t, r, "FAIL", want)
			mustNotShow(t, r, fakeToken, fakeEmail, "fakesignature")
		})
	}
}

func TestSignInCheck401NamesTheLikelyCause(t *testing.T) {
	t.Parallel()
	srv := newMeServer(t, meWith(http.StatusUnauthorized))
	mustFail(t, runSignIn(t, "", fakeToken, srv.srv.URL), "region", "user pool id", "app client id")
}

func TestSignInCheckFailsWhenTheServerCannotBeReached(t *testing.T) {
	t.Parallel()
	srv := newMeServer(t, meWith(http.StatusOK))
	url := srv.srv.URL
	srv.srv.Close()
	r := runSignIn(t, "", fakeToken, url)
	mustFail(t, r, "FAIL")
	mustNotShow(t, r, fakeToken)
}

func TestSignInCheckNeverPutsTheTokenInAnArgumentList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "argv.log")
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" >> " + log + "\nexec /usr/bin/curl \"$@\"\n"
	writeFile(t, filepath.Join(dir, "curl"), stub, 0o700)
	srv := newMeServer(t, meWith(http.StatusOK))
	mustPass(t, runSignIn(t, dir, fakeToken, srv.srv.URL))
	argv, err := os.ReadFile(log) //nolint:gosec // a path in the test's own folder
	if err != nil || len(argv) == 0 {
		t.Fatalf("the curl stub was not used (err %v), so nothing was proved", err)
	}
	if strings.Contains(string(argv), "fakeheader") || strings.Contains(string(argv), "Bearer") {
		t.Errorf("the token or its header is in curl's arguments:\n%s", argv)
	}
	if got := srv.seen(); len(got) != 1 || !strings.HasSuffix(got[0], "Bearer "+fakeToken) {
		t.Errorf("the token did not reach the server through the stub: %q", got)
	}
}

func TestSignInCheckRefusesBadInputWithoutShowingTheToken(t *testing.T) {
	t.Parallel()
	srv := newMeServer(t, meWith(http.StatusOK))
	t.Run("cases", func(t *testing.T) {
		for name, c := range map[string]struct {
			token string
			args  []string
			want  string
		}{
			"no token":            {"", []string{srv.srv.URL}, "no token"},
			"a quote in it":       {`a.b".c`, []string{srv.srv.URL}, "not shaped like an ID token"},
			"a newline in it":     {"a.b.c\nheader = \"X: y\"", []string{srv.srv.URL}, "not shaped like an ID token"},
			"only two parts":      {"abc.def", []string{srv.srv.URL}, "not shaped like an ID token"},
			"no address":          {fakeToken, nil, "usage"},
			"a plain http host":   {fakeToken, []string{"http://api.example.test"}, "https://<host>"},
			"a path in address":   {fakeToken, []string{"https://api.example.test/v1"}, "https://<host>"},
			"a space in address":  {fakeToken, []string{"https://api.example.test x"}, "https://<host>"},
			"a userinfo address":  {fakeToken, []string{"https://user@api.example.test"}, "https://<host>"},
			"two address words":   {fakeToken, []string{srv.srv.URL, "x"}, "usage"},
			"an empty address":    {fakeToken, []string{""}, "empty"},
			"another-host http":   {fakeToken, []string{"http://127.0.0.1.evil.test"}, "https://<host>"},
			"a query on the host": {fakeToken, []string{"https://api.example.test?x=1"}, "https://<host>"},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				r := runSignIn(t, "", c.token, c.args...)
				mustFail(t, r, c.want)
				mustNotShow(t, r, "fakesignature")
				if c.token != "" {
					mustNotShow(t, r, c.token)
				}
			})
		}
	})
	if got := srv.seen(); len(got) != 0 {
		t.Errorf("a refused run still called the server: %q", got)
	}
}

// The check must stay a manual first-deploy step: no workflow, make target or
// CI step may call it (it needs a real token and would hit AWS).
func TestSignInCheckIsNotCalledByAnyWorkflowOrMakeTarget(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	files, err := filepath.Glob(filepath.Join(root, ".github/workflows/*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflow files found (err %v)", err)
	}
	files = append(files, filepath.Join(root, "Makefile"))
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // a repo file found by the test's own glob
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "check-sign-in") || strings.Contains(string(b), "SIGN_IN_ID_TOKEN") {
			t.Errorf("%s runs the sign-in smoke check; it is manual only", f)
		}
	}
}
