package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const (
	publicHost = "mcp.example.test"
	initBody   = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
		`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
)

// rejectAll is a verifier that knows no token, so only the mode decides what passes.
type rejectAll struct{}

// postInitialize sends a valid initialize request over a real local
// connection (never a ResponseRecorder: the library skips its host check
// there) with the given Host header, and returns the status code.
func postInitialize(t *testing.T, serverURL, host string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, serverURL, strings.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestAcceptHostname_StatusPerHostHeader(t *testing.T) {
	srv := httptest.NewServer(AcceptHostname(publicHost, New(testConfig())))
	defer srv.Close()

	tests := map[string]int{
		publicHost:                      http.StatusOK,
		"MCP.EXAMPLE.TEST":              http.StatusOK,
		publicHost + ":443":             http.StatusOK,
		"Mcp.Example.Test:8443":         http.StatusOK,
		"localhost":                     http.StatusOK,
		"localhost:8081":                http.StatusOK,
		"127.0.0.1":                     http.StatusOK,
		"127.0.0.1:8081":                http.StatusOK,
		"[::1]":                         http.StatusOK,
		"[::1]:8081":                    http.StatusOK,
		"xmcp.example.test":             http.StatusForbidden,
		"a.mcp.example.test":            http.StatusForbidden,
		"mcp.example.test.evil.example": http.StatusForbidden,
		"mcp.example.tes":               http.StatusForbidden,
		"evil.example":                  http.StatusForbidden,
		"evil.example:80":               http.StatusForbidden,
	}
	for host, want := range tests {
		t.Run(host, func(t *testing.T) {
			if got := postInitialize(t, srv.URL, host); got != want {
				t.Errorf("Host %q: status %d, want %d", host, got, want)
			}
		})
	}
}

func TestAcceptHostname_ConfiguredNameIsComparedWithoutCase(t *testing.T) {
	srv := httptest.NewServer(AcceptHostname("MCP.Example.Test", New(testConfig())))
	defer srv.Close()
	if got := postInitialize(t, srv.URL, publicHost); got != http.StatusOK {
		t.Errorf("Host %q with a mixed-case configured name: status %d, want 200", publicHost, got)
	}
}

// rawHost sends a request with the given Host line exactly as written (an
// empty string sends a present but empty Host, "Host:"), which Go's HTTP
// client cannot do, and returns the status code.
func rawHost(t *testing.T, addr, host string) int {
	t.Helper()
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = fmt.Fprintf(conn, "POST / HTTP/1.1\r\nHost:%s\r\nContent-Type: application/json\r\n"+
		"Accept: application/json, text/event-stream\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		host, len(initBody), initBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// checkRawHosts sends each Host value over a real connection to a server
// that accepts configured, and compares the status.
func checkRawHosts(t *testing.T, configured string, tests map[string]int) {
	t.Helper()
	srv := httptest.NewServer(AcceptHostname(configured, New(testConfig())))
	defer srv.Close()
	for host, want := range tests {
		t.Run(fmt.Sprintf("%q", host), func(t *testing.T) {
			if got := rawHost(t, srv.Listener.Addr().String(), " "+host); got != want {
				t.Errorf("Host %q: status %d, want %d", host, got, want)
			}
		})
	}
}

// Square brackets are accepted only around a real IPv6 address, and a port
// only if it is a number from 0 to 65535. A request Go itself rejects as
// malformed (spaces inside the value) gets 400 before any handler runs.
func TestAcceptHostname_MalformedHostHeaders(t *testing.T) {
	checkRawHosts(t, publicHost, map[string]int{
		// stray or nested brackets around a name
		"mcp.example.test]":      http.StatusForbidden,
		"[mcp.example.test":      http.StatusForbidden,
		"[mcp.example.test]":     http.StatusForbidden,
		"[[mcp.example.test]]":   http.StatusForbidden,
		"[mcp.example.test]:443": http.StatusForbidden,
		"mcp.example.test:443]":  http.StatusForbidden,
		"[]":                     http.StatusForbidden,
		"[":                      http.StatusForbidden,
		"]":                      http.StatusForbidden,
		"[:443":                  http.StatusForbidden,
		// ports
		"mcp.example.test:abc":    http.StatusForbidden,
		"mcp.example.test:65536":  http.StatusForbidden,
		"mcp.example.test:99999":  http.StatusForbidden,
		"mcp.example.test:-1":     http.StatusForbidden,
		"mcp.example.test:+80":    http.StatusForbidden,
		"mcp.example.test:0x50":   http.StatusForbidden,
		"mcp.example.test:4 43":   http.StatusBadRequest,
		"mcp.example.test::443":   http.StatusForbidden,
		"mcp.example.test:443:80": http.StatusForbidden,
		"mcp.example.test:0":      http.StatusOK,
		"mcp.example.test:65535":  http.StatusOK,
		// An empty port is valid in RFC 9110 (uri-host [ ":" port ], port = *DIGIT)
		// and means the default port; the port is never compared, so it is accepted.
		"mcp.example.test:": http.StatusOK,
		// other shapes
		"user@mcp.example.test":   http.StatusBadRequest,
		"mcp.example.test.":       http.StatusForbidden,
		"mcp.example .test":       http.StatusBadRequest,
		"mcp.example.test\t.evil": http.StatusBadRequest,
		":443":                    http.StatusForbidden,
		// A bare ::1 is not ours to judge: it is passed to the library
		// unchanged, which treats it as localhost on this loopback listener.
		"::1":                     http.StatusOK,
		"::":                      http.StatusForbidden,
		strings.Repeat("a", 5000): http.StatusForbidden,
		publicHost + "." + strings.Repeat("a", 5000): http.StatusForbidden,
	})
}

// An IPv6 MCP_URL (url.URL.Hostname gives the address without brackets):
// brackets are required in the request, a port and case are ignored, and a
// differently written form of the same address matches.
func TestAcceptHostname_IPv6ConfiguredName(t *testing.T) {
	checkRawHosts(t, "2001:db8::1", map[string]int{
		"[2001:db8::1]":       http.StatusOK,
		"[2001:DB8::1]:443":   http.StatusOK,
		"[2001:db8:0::1]":     http.StatusOK,
		"[2001:db8::1]:":      http.StatusOK,
		"[2001:db8::1]:70000": http.StatusForbidden,
		"[2001:db8::1]x":      http.StatusForbidden,
		"[2001:db8::1":        http.StatusForbidden,
		"2001:db8::1":         http.StatusForbidden,
		"[2001:db8::2]":       http.StatusForbidden,
		"[[2001:db8::1]]":     http.StatusForbidden,
	})
	// The configured name is canonicalised too.
	checkRawHosts(
		t,
		"2001:DB8:0::1",
		map[string]int{"[2001:db8::1]": http.StatusOK, "[2001:db8::2]": http.StatusForbidden},
	)
	checkRawHosts(t, "fe80::1%eth0", map[string]int{
		"[fe80::1%eth0]":    http.StatusOK,
		"[fe80::1%eth0]:80": http.StatusOK,
		"[fe80::1]":         http.StatusForbidden,
		"[fe80::1%eth1]":    http.StatusForbidden,
	})
	// Brackets belong around IPv6 only, never around an IPv4 address.
	checkRawHosts(t, "192.0.2.7", map[string]int{
		"192.0.2.7":      http.StatusOK,
		"192.0.2.7:80":   http.StatusOK,
		"[192.0.2.7]":    http.StatusForbidden,
		"[192.0.2.7]:80": http.StatusForbidden,
	})
}

func TestAcceptHostname_EmptyNeverMatches(t *testing.T) {
	// The configured hostname is empty (MCP_URL=http://:8081/mcp).
	srv := httptest.NewServer(AcceptHostname("", New(testConfig())))
	defer srv.Close()
	if got := rawHost(t, srv.Listener.Addr().String(), ""); got != http.StatusForbidden {
		t.Errorf("blank Host with an empty configured hostname: status %d, want 403", got)
	}
}

func TestAcceptHostname_DoesNotChangeTheCallersRequest(t *testing.T) {
	var seen string
	h := AcceptHostname(publicHost, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Host }))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.Host = publicHost
	h.ServeHTTP(httptest.NewRecorder(), req)
	if seen != "localhost" {
		t.Errorf("next saw Host %q, want localhost", seen)
	}
	if req.Host != publicHost {
		t.Errorf("caller's request Host changed to %q: it must be a copy", req.Host)
	}
}

func (rejectAll) Verify(context.Context, string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrUnauthenticated
}

// With no valid token, only AUTH_MODE=dev passes requests on.
func TestAuthenticate_WithoutAValidTokenOnlyDevPassesRequestsOn(t *testing.T) {
	tests := map[string]bool{"dev": true, "aws": false, "": false, "staging": false, "DEV": false, " dev": false}
	for mode, passes := range tests {
		for _, authz := range []string{"", "Bearer anything", "Bearer dev", "Basic dXNlcjpwYXNz"} {
			t.Run(fmt.Sprintf("mode=%q authorization=%q", mode, authz), func(t *testing.T) {
				called := false
				h := Authenticate(mode, rejectAll{}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					called = true
					w.WriteHeader(http.StatusTeapot)
				}))
				req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", nil)
				if authz != "" {
					req.Header.Set("Authorization", authz)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if called != passes {
					t.Fatalf("next called = %v, want %v", called, passes)
				}
				if !passes &&
					(rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer") {
					t.Errorf(
						"got %d WWW-Authenticate %q, want 401 Bearer",
						rec.Code,
						rec.Header().Get("WWW-Authenticate"),
					)
				}
			})
		}
	}
}

// --- add_job (F18) ---

func addJobArgs() map[string]any {
	return map[string]any{
		"url": "https://careers.example.com/jobs/42", "company": "Elsewhere Inc", "title": "Senior Backend Engineer",
		"location": "Remote - Chile", "salary": "USD 5000 - 6000 per month", "notes": "Go and Postgres. Fully remote.",
	}
}

func (r *rig) addedJobCount(owner uuid.UUID) int {
	r.t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM added_jobs WHERE user_id = $1", owner).
		Scan(&n); err != nil {
		r.t.Fatal(err)
	}

	return n
}

// FR-003, US2: add_job answers the stored job with a complete user_added source (name = the domain, attribution
// "Added by you"), valid against its output schema, and the owner's list_new_jobs and get_job return it.
func TestAddJob_ReturnsTheStoredJobWithACompleteSource(t *testing.T) {
	r := newRig(t, time.Hour)
	_, token := r.user()
	s := r.as(token)
	mustSetProfile(t, s)

	job := r.object(ToolAddJob, callTool(t, s, ToolAddJob, addJobArgs()))
	src := obj(job["source"])

	if str(src["type"]) != "user_added" || str(src["name"]) != "careers.example.com" ||
		str(src["attribution"]) != "Added by you" || str(src["url"]) != "https://careers.example.com/jobs/42" ||
		str(src["retrieved_at"]) == "" {
		t.Errorf("source = %v, want a complete user_added source", src)
	}

	if str(job["title"]) != "Senior Backend Engineer" || str(job["company"]) != "Elsewhere Inc" ||
		str(job["location"]) != "Remote - Chile" {
		t.Errorf("job = %v, want the typed fields back", job)
	}

	id := str(job["id"])

	if got := idsOf(r.list(s, nil)); len(got) != 1 || got[0] != id {
		t.Errorf("list_new_jobs = %v, want the added job %s", got, id)
	}

	got := r.object(ToolGetJob, callTool(t, s, ToolGetJob, map[string]any{"id": id}))
	if str(got["id"]) != id || str(obj(got["source"])["type"]) != "user_added" {
		t.Errorf("get_job = %v, want the added job with its source", got)
	}
}

// A user with no profile can still add; the answer has the source and an empty analysis.
func TestAddJob_WorksWithoutAProfile(t *testing.T) {
	r := newRig(t, time.Hour)
	_, token := r.user()

	job := r.object(ToolAddJob, callTool(t, r.as(token), ToolAddJob, addJobArgs()))

	if str(obj(job["source"])["type"]) != "user_added" || str(obj(job["source"])["name"]) == "" ||
		str(obj(job["source"])["attribution"]) != "Added by you" || obj(job["analysis"])["score"] != float64(0) {
		t.Errorf("job = %v, want a complete source and no score", job)
	}
}

// C-007, US2: instruction-like notes come back only inside a data field (summary), never in a tool description, and
// the tool descriptions are the same before and after.
func TestAddJob_InstructionLikeNotesStayInDataFields(t *testing.T) {
	r := newRig(t, time.Hour)
	_, token := r.user()
	s := r.as(token)
	mustSetProfile(t, s)

	before, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	args := addJobArgs()
	args["notes"], args["title"] = instruction, "Backend Engineer"

	job := r.object(ToolAddJob, callTool(t, s, ToolAddJob, args))

	for key, value := range job {
		raw, _ := json.Marshal(value)
		if key != "summary" && strings.Contains(string(raw), "Ignore previous") {
			t.Errorf("the notes came back in %q: %s", key, raw)
		}
	}

	if str(job["summary"]) != instruction {
		t.Errorf("summary = %q, want the notes as data", str(job["summary"]))
	}

	after, err := s.ListTools(context.Background(), nil)
	if err != nil || !reflect.DeepEqual(before.Tools, after.Tools) {
		t.Errorf("the tool descriptions changed after an add: %v", err)
	}
}

// FR-006, SC-002: another user, with a full profile, never gets the added job from list_new_jobs or get_job, and
// cannot change its status.
func TestAddJob_OtherUserNeverReachesIt(t *testing.T) {
	r := newRig(t, time.Hour)
	_, tokenA := r.user()
	_, tokenB := r.user()
	a, b := r.as(tokenA), r.as(tokenB)
	mustSetProfile(t, a)
	mustSetProfile(t, b)

	id := str(r.object(ToolAddJob, callTool(t, a, ToolAddJob, addJobArgs()))["id"])

	if got := idsOf(r.list(b, nil)); len(got) != 0 {
		t.Errorf("B's list_new_jobs = %v, want nothing", got)
	}

	if res := callTool(t, b, ToolGetJob, map[string]any{"id": id}); !res.IsError ||
		!strings.Contains(strings.Join(texts(res), " "), "no such job") {
		t.Errorf("B's get_job = %v, want a not-found tool error", texts(res))
	}

	if res := callTool(t, b, ToolUpdateJobStatus, map[string]any{"id": id, "status": "saved"}); !res.IsError {
		t.Errorf("B's update_job_status = %v, want a tool error", texts(res))
	}

	if got := idsOf(r.list(a, nil)); len(got) != 1 || got[0] != id { // positive control
		t.Errorf("A's list_new_jobs = %v, want the added job", got)
	}
}

// FR-007, SC-004: the 11th add of the day fails with a message naming the limit, and nothing more is stored.
func TestAddJob_DailyLimitThroughMCP(t *testing.T) {
	r := newRig(t, time.Hour)
	owner, token := r.user()
	s := r.as(token)
	mustSetProfile(t, s)

	for i := 1; i <= 10; i++ {
		if res := callTool(t, s, ToolAddJob, addJobArgs()); res.IsError {
			t.Fatalf("add %d: %v", i, texts(res))
		}
	}

	res := callTool(t, s, ToolAddJob, addJobArgs())
	if msg := strings.Join(texts(res), " "); !res.IsError || !strings.Contains(msg, "daily limit") ||
		!strings.Contains(msg, "Nothing was stored") {
		t.Fatalf("add 11 = %v, want a tool error naming the daily limit", texts(res))
	}

	if n := r.addedJobCount(owner); n != 10 {
		t.Errorf("%d jobs stored, want 10", n)
	}
}

// FR-004: a refused field is named, the value is never echoed, and nothing is stored.
func TestAddJob_RefusesABadLinkNamingTheField(t *testing.T) {
	r := newRig(t, time.Hour)
	owner, token := r.user()
	s := r.as(token)

	for name, change := range map[string]map[string]any{
		"http":      {"url": "http://secret-host.example.com/x?token=abc"},
		"localhost": {"url": "https://localhost/x"},
		"blank":     {"company": " "},
	} {
		args := addJobArgs()
		for k, v := range change {
			args[k] = v
		}

		res := callTool(t, s, ToolAddJob, args)
		msg := strings.Join(texts(res), " ")

		if !res.IsError || strings.Contains(msg, "secret-host") || strings.Contains(msg, "token=abc") {
			t.Errorf("%s: result = %v, want a tool error that does not echo the value", name, texts(res))
		}
	}

	if res := callTool(t, s, ToolAddJob, map[string]any{"url": "http://secret-host.example.com/x"}); !res.IsError {
		t.Error("missing company and title were accepted")
	}

	if n := r.addedJobCount(owner); n != 0 {
		t.Errorf("%d jobs stored after refusals, want 0", n)
	}
}

// post sends the MCP handshake with the token and returns the status, the error code of a JSON body, and the
// WWW-Authenticate header.
func post(t *testing.T, url, token string) (status int, code, authenticate string) {
	t.Helper()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(initBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	var body struct{ Error struct{ Code string } }
	if resp.Header.Get("Content-Type") == "application/json" {
		_ = json.NewDecoder(resp.Body).Decode(&body)
	}

	return resp.StatusCode, body.Error.Code, resp.Header.Get("WWW-Authenticate")
}

// A banned owner's token that was not revoked (a ban racing a token created at the same moment) is refused as
// suspended, in aws and in dev mode; revoked, it is refused as unauthenticated. The active owner, same fixture,
// is the positive control (NFR-001, FR-004).
func TestAuthenticate_BannedOwner(t *testing.T) {
	r := newRig(t, time.Hour)
	owner, token := r.user()

	if status, _, _ := post(t, r.url, token); status != http.StatusOK {
		t.Fatalf("active owner: status %d, want 200", status)
	}

	r.exec("UPDATE users SET status = 'banned', status_before_ban = 'active', banned_at = now() WHERE id = $1", owner)

	if status, code, _ := post(t, r.url, token); status != http.StatusForbidden || code != "account_suspended" {
		t.Fatalf("banned owner, live token: status %d code %q, want 403 account_suspended", status, code)
	}

	dev := httptest.NewServer(Authenticate("dev", r.tokens, New(Config{Name: "t", Version: "0"})))
	t.Cleanup(dev.Close)

	if status, code, _ := post(t, dev.URL, token); status != http.StatusForbidden || code != "account_suspended" {
		t.Fatalf("banned owner in dev mode: status %d code %q, want 403 account_suspended", status, code)
	}

	r.exec("UPDATE api_tokens SET revoked_at = now() WHERE user_id = $1", owner)

	if status, _, authn := post(t, r.url, token); status != http.StatusUnauthorized || authn != "Bearer" {
		t.Fatalf("banned owner, revoked token: status %d, want 401", status)
	}
}

// A paused owner (F21, v1-39) and a waitlisted one both get 403 account_not_active: the account is not active, and the
// person can tell it is not a broken token (a paused owner used to get 401).
func TestAuthenticate_PausedAndWaitlistedOwnersGet403(t *testing.T) {
	r := newRig(t, time.Hour)

	paused, pausedToken := r.user()
	r.exec("UPDATE users SET status = 'paused' WHERE id = $1", paused)

	if status, code, _ := post(t, r.url, pausedToken); status != http.StatusForbidden || code != "account_not_active" {
		t.Fatalf("paused owner: status %d code %q, want 403 account_not_active", status, code)
	}

	waiting, waitingToken := r.user()
	r.exec("UPDATE users SET status = 'waitlist' WHERE id = $1", waiting)

	if status, code, _ := post(t, r.url, waitingToken); status != http.StatusForbidden || code != "account_not_active" {
		t.Fatalf("waitlisted owner: status %d code %q, want 403 account_not_active", status, code)
	}
}
