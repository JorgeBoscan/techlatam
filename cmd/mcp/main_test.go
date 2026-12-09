//go:build !stdio

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam"
	"github.com/JorgeBoscan/techlatam/internal/config"
)

const (
	publicURL  = "https://mcp.example.test/mcp"
	publicHost = "mcp.example.test"
	apiURL     = "https://api.example.test"
	// challenge is the 401 header of a request that carried no token: it names the metadata the client reads next.
	challenge = `Bearer resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource/mcp",` +
		` scope="mcp"`
	initBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
		`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
)

// reply is the status line and headers of a response.
type reply struct {
	Status int
	Header http.Header
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// setEnv clears every setting the program can read, so a developer's .env
// (which make test exports) cannot change the result, then sets only vars.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range config.Keys() {
		t.Setenv(k, "")
	}
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	tcp, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address is %T", l.Addr())
	}
	return tcp.Port
}

// baseSettings are the settings besides the port, the public address and the sign-in mode: a database address
// (never connected to: the pool is opened lazily) and the two profile limits.
func baseSettings() map[string]string {
	return map[string]string{
		"DATABASE_URL":             "postgres://127.0.0.1:1/none?sslmode=disable",
		"API_URL":                  apiURL,
		"PROFILE_CV_COOLDOWN_DAYS": "30", "PROFILE_CORRECTION_WINDOW_HOURS": "24",
	}
}

// noParameters is the parameter store of a run that was given no DATABASE_URL_PARAMETER.
func noParameters(context.Context, string) (string, error) {
	return "", fmt.Errorf("no parameter store in this test")
}

// startMCP runs the real run with the required settings plus extra
// ones and waits until it says it is listening. If run ends first, the test
// fails with run's own error, so a taken port is not mistaken for a bug in
// the code under test.
func startMCP(t *testing.T, mcpURL, authMode string, extra ...map[string]string) (port int, logs *syncBuffer) {
	t.Helper()
	port = freePort(t)
	vars := baseSettings()
	vars["MCP_PORT"], vars["MCP_URL"], vars["AUTH_MODE"] = strconv.Itoa(port), mcpURL, authMode
	for _, more := range extra {
		maps.Copy(vars, more)
	}
	setEnv(t, vars)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	logs = &syncBuffer{}
	var runErr error
	stopped := make(chan struct{})
	go func() {
		runErr = run(ctx, logs, noParameters)
		close(stopped)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-stopped:
			if runErr != nil {
				t.Errorf("run() = %v after a clean stop", runErr)
			}
		case <-time.After(15 * time.Second):
			t.Error("run did not stop after its context was cancelled")
		}
	})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-stopped:
			t.Fatalf("run ended before the test could use it: %v (logs: %s)", runErr, logs.String())
		default:
		}
		// The "listening" line comes after the socket is bound.
		if strings.Contains(logs.String(), "listening") {
			return port, logs
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("run did not log listening for port %d within 5s (logs: %s)", port, logs.String())
	return 0, nil
}

func localAddr(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// send writes one HTTP/1.1 request by hand over a real connection, so the
// test controls the method, the target (`*`, `//mcp`) and the Host header
// exactly, and returns the response status and headers. host == nil sends
// no Host line at all; a pointer to "" sends an empty one.
func send(t *testing.T, port int, method, target string, host *string, headers map[string]string) reply {
	t.Helper()
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(context.Background(), "tcp", localAddr(port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s HTTP/1.1\r\n", method, target)
	if host != nil {
		fmt.Fprintf(&b, "Host: %s\r\n", *host)
	}
	for k, v := range headers {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	body := ""
	if method == http.MethodPost {
		body = initBody
		fmt.Fprintf(&b, "Content-Type: application/json\r\nAccept: application/json, text/event-stream\r\n")
		fmt.Fprintf(&b, "Content-Length: %d\r\n", len(body))
	}
	b.WriteString("Connection: close\r\n\r\n" + body)
	if _, err = io.WriteString(conn, b.String()); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	_ = resp.Body.Close()
	return reply{Status: resp.StatusCode, Header: resp.Header}
}

func ptr(s string) *string { return &s }

// T007: it listens on 127.0.0.1:MCP_PORT, never on MCP_URL's host or port or on
// all interfaces, starts with only the required settings, and answers 401.
func TestRun_ListensOnLoopbackOnlyWithOnlyTheRequiredSettings(t *testing.T) {
	// MCP_URL's host and port differ from 127.0.0.1:MCP_PORT.
	port, logs := startMCP(t, "https://mcp.example.test:9443/mcp", "aws")

	var entry struct {
		Addr string `json:"addr"`
	}
	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.Contains(line, "listening") {
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatal(err)
			}
		}
	}
	if want := localAddr(port); entry.Addr != want {
		t.Errorf("the listener's own address is %q, want %q", entry.Addr, want)
	}
	if got := send(
		t,
		port,
		http.MethodGet,
		"/mcp",
		ptr("mcp.example.test"),
		nil,
	).Status; got != http.StatusUnauthorized {
		t.Errorf("GET /mcp = %d, want 401", got)
	}

	// A listener on all interfaces would also answer on this machine's other addresses.
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	other := 0
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
			continue
		}
		other++
		conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(
			context.Background(), "tcp", net.JoinHostPort(ipnet.IP.String(), strconv.Itoa(port)))
		if err == nil {
			_ = conn.Close()
			t.Errorf("the server answers on %s: it listens on more than 127.0.0.1", ipnet.IP)
		}
	}
	t.Logf("checked %d non-loopback IPv4 addresses", other)
}

// T007: MCP_URL's host and port (here a real, free local port) are never listened on.
func TestRun_IgnoresMCPURLsHostAndPort(t *testing.T) {
	other := freePort(t)
	port, _ := startMCP(t, "http://127.0.0.1:"+strconv.Itoa(other)+"/mcp", "aws")
	if got := send(t, port, http.MethodGet, "/mcp", ptr(localAddr(port)), nil).Status; got != http.StatusUnauthorized {
		t.Errorf("GET /mcp on MCP_PORT = %d, want 401", got)
	}
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(context.Background(), "tcp", localAddr(other))
	if err == nil {
		_ = conn.Close()
		t.Errorf("something listens on MCP_URL's port %d", other)
	}
}

// T007: /mcp is served whatever path MCP_URL has; nothing else is.
func TestRun_ServesExactlySlashMcpWhateverMCPURLsPath(t *testing.T) {
	for name, mcpURL := range map[string]string{
		"no path":    "http://127.0.0.1:1",
		"other path": "http://127.0.0.1:1/other",
		"path /mcp":  "http://127.0.0.1:1/mcp",
	} {
		t.Run(name, func(t *testing.T) {
			port, _ := startMCP(t, mcpURL, "dev")

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)
			session, err := client.Connect(ctx,
				&mcp.StreamableClientTransport{Endpoint: "http://" + localAddr(port) + "/mcp"}, nil)
			if err != nil {
				t.Fatalf("handshake on /mcp: %v", err)
			}
			_ = session.Close()

			for _, path := range []string{"/other", "/", "/mcp/x"} {
				if got := send(
					t,
					port,
					http.MethodPost,
					path,
					ptr(localAddr(port)),
					nil,
				).Status; got != http.StatusNotFound {
					t.Errorf("POST %s = %d, want 404", path, got)
				}
			}
		})
	}
}

// T007: each required setting is required, by name, and a missing
// MCP_PORT never becomes a random port.
func TestRun_RefusesToStartWithoutEachRequiredSetting(t *testing.T) {
	all := baseSettings()
	all["MCP_PORT"], all["MCP_URL"], all["AUTH_MODE"] = strconv.Itoa(freePort(t)), publicURL, "dev"

	for missing := range all {
		t.Run(missing, func(t *testing.T) {
			vars := map[string]string{}
			for k, v := range all {
				if k != missing {
					vars[k] = v
				}
			}
			setEnv(t, vars)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			err := run(ctx, io.Discard, noParameters)
			if ctx.Err() != nil {
				t.Fatalf("run kept serving without %s", missing)
			}
			if err == nil || !strings.Contains(err.Error(), missing) {
				t.Errorf("run() = %v, want an error naming %s", err, missing)
			}
		})
	}
}

// T008: through the real run, the public name is accepted and a wrong one is refused.
func TestRun_AcceptsOnlyItsOwnHostname(t *testing.T) {
	port, _ := startMCP(t, publicURL, "dev")
	tests := map[string]int{
		publicHost:                      http.StatusOK,
		"MCP.EXAMPLE.TEST":              http.StatusOK,
		publicHost + ":443":             http.StatusOK,
		localAddr(port):                 http.StatusOK,
		"localhost":                     http.StatusOK,
		"[::1]:8081":                    http.StatusOK,
		"xmcp.example.test":             http.StatusForbidden,
		"a.mcp.example.test":            http.StatusForbidden,
		"mcp.example.test.evil.example": http.StatusForbidden,
		"evil.example":                  http.StatusForbidden,
	}
	for host, want := range tests {
		t.Run(host, func(t *testing.T) {
			if got := send(t, port, http.MethodPost, "/mcp", ptr(host), nil).Status; got != want {
				t.Errorf("Host %q = %d, want %d", host, got, want)
			}
		})
	}
}

// T008: a port in MCP_URL is not part of the hostname that is compared, and
// an IPv6 MCP_URL matches only its bracketed address.
func TestRun_MCPURLWithAPortOrAnIPv6Address(t *testing.T) {
	port, _ := startMCP(t, "https://mcp.example.test:8443/mcp", "dev")
	for host, want := range map[string]int{
		publicHost:                http.StatusOK,
		publicHost + ":8443":      http.StatusOK,
		publicHost + ":443":       http.StatusOK,
		"mcp.example.test:8443x":  http.StatusForbidden,
		"[mcp.example.test]:8443": http.StatusForbidden,
		"[mcp.example.test]":      http.StatusForbidden,
		"[[mcp.example.test]]":    http.StatusForbidden,
		"[mcp.example.test":       http.StatusForbidden,
		"mcp.example.test]":       http.StatusForbidden,
	} {
		if got := send(t, port, http.MethodPost, "/mcp", ptr(host), nil).Status; got != want {
			t.Errorf("Host %q with MCP_URL=%s = %d, want %d", host, "https://mcp.example.test:8443/mcp", got, want)
		}
	}

	port, _ = startMCP(t, "https://[2001:db8::1]:8443/mcp", "dev")
	for host, want := range map[string]int{
		"[2001:db8::1]":      http.StatusOK,
		"[2001:DB8::1]:8443": http.StatusOK,
		"2001:db8::1":        http.StatusForbidden,
		"[2001:db8::2]":      http.StatusForbidden,
		"localhost":          http.StatusOK,
		"[::1]":              http.StatusOK,
	} {
		if got := send(t, port, http.MethodPost, "/mcp", ptr(host), nil).Status; got != want {
			t.Errorf("Host %q with an IPv6 MCP_URL = %d, want %d", host, got, want)
		}
	}
}

// T008: an empty hostname never matches, configured or in the request.
func TestRun_EmptyHostnameNeverMatches(t *testing.T) {
	port, _ := startMCP(t, "http://:8081/mcp", "dev")
	for _, host := range []string{"", ":8081"} {
		if got := send(t, port, http.MethodPost, "/mcp", ptr(host), nil).Status; got != http.StatusForbidden {
			t.Errorf("Host %q with MCP_URL=http://:8081/mcp = %d, want 403", host, got)
		}
	}
}

// T009: with AUTH_MODE=aws every path and method gets 401 Bearer, whatever
// the hostname or Authorization header, and nothing reaches the MCP library.
func TestRun_AWSModeAnswers401ToEverything(t *testing.T) {
	port, _ := startMCP(t, publicURL, "aws")
	targets := []string{"/mcp", "/", "/healthz", "//mcp", "/nothing/here", "*"}
	methods := []string{
		http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions, http.MethodHead,
	}
	hosts := map[string]string{
		"public": publicHost, "wrong": "evil.example", "local": localAddr(port), "localhost": "localhost",
	}
	for _, method := range methods {
		for _, target := range targets {
			if target == "*" && method != http.MethodOptions {
				continue
			}
			for hostName, host := range hosts {
				name := method + " " + target + " " + hostName
				t.Run(name, func(t *testing.T) {
					for _, authz := range []map[string]string{nil, {"Authorization": "Bearer anything"}} {
						resp := send(t, port, method, target, ptr(host), authz)
						if resp.Status != http.StatusUnauthorized {
							t.Errorf("%s (headers %v) = %d, want 401", name, authz, resp.Status)
						}
						want := challenge
						if authz != nil {
							want += `, error="invalid_token"`
						}
						if got := resp.Header.Get("WWW-Authenticate"); got != want {
							t.Errorf("%s WWW-Authenticate = %q, want %q", name, got, want)
						}
						if got := resp.Header.Get("Mcp-Session-Id"); got != "" {
							t.Errorf("%s opened a session %q", name, got)
						}
					}
				})
			}
		}
	}
}

// T009: dev mode still completes a full handshake.
func TestRun_DevModeCompletesAHandshake(t *testing.T) {
	port, _ := startMCP(t, publicURL, "dev")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)
	session, err := client.Connect(
		ctx,
		&mcp.StreamableClientTransport{Endpoint: "http://" + localAddr(port) + "/mcp"},
		nil,
	)
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	defer func() { _ = session.Close() }()
	if got := session.InitializeResult().ServerInfo.Name; got != serverName {
		t.Errorf("server name %q, want %q", got, serverName)
	}
	// One version everywhere: the MCP server reports the release in VERSION, as /healthz does.
	if got := session.InitializeResult().ServerInfo.Version; got != techlatam.Version {
		t.Errorf("server version %q, want the release %q from VERSION", got, techlatam.Version)
	}
}

// T010: the stdio build (a separate build tag, so `go test` never compiles it) still compiles.
func TestStdioBuildCompiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "build", "-tags", "stdio", "-o", os.DevNull, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build -tags stdio failed: %v\n%s", err, out)
	}
}

// FR-001: the protected-resource metadata is the one thing served without a token, at exactly its two paths and
// only for GET and HEAD. Nothing else gets past the sign-in gate, including look-alike paths.
func TestRun_ServesOnlyTheProtectedResourceMetadataWithoutAToken(t *testing.T) {
	port, _ := startMCP(t, publicURL, "aws")

	both := []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"}
	for _, path := range both {
		resp, err := http.Get("http://" + localAddr(port) + path) //nolint:noctx // a local test server
		if err != nil {
			t.Fatal(err)
		}

		var doc map[string]any
		err = json.NewDecoder(resp.Body).Decode(&doc)
		_ = resp.Body.Close()

		servers, _ := doc["authorization_servers"].([]any)
		if err != nil || resp.StatusCode != http.StatusOK || doc["resource"] != publicURL || len(servers) != 1 ||
			servers[0] != apiURL || doc["resource_name"] != "techlatam" ||
			resp.Header.Get(
				"Content-Type",
			) != "application/json" || resp.Header.Get("Cache-Control") != "public, max-age=3600" {
			t.Errorf("GET %s = %d %v %v (%v), want the document with the API as authorization server", path,
				resp.StatusCode, doc, resp.Header, err)
		}
	}

	for _, tc := range []struct{ method, target string }{
		{http.MethodPost, "/.well-known/oauth-protected-resource"},
		{http.MethodDelete, "/.well-known/oauth-protected-resource/mcp"},
		{http.MethodGet, "/.well-known/oauth-protected-resourceX"},
		{http.MethodGet, "/.well-known/oauth-protected-resource/"},
		{http.MethodGet, "/.well-known/oauth-protected-resource/mcp/x"},
		{http.MethodGet, "/.well-known/oauth-protected-resource/other"},
		{http.MethodGet, "/.well-known/"},
		{http.MethodGet, "/.well-known/../mcp"},
		{http.MethodGet, "/.well-known/oauth-protected-resource/../../mcp"},
		{http.MethodOptions, "*"},
	} {
		resp := send(t, port, tc.method, tc.target, ptr(publicHost), nil)
		// 401 from the gate, or a redirect/400 from the mux's own path cleaning: never a 2xx.
		if resp.Status < 300 && resp.Status != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want it refused", tc.method, tc.target, resp.Status)
		}
	}
}
