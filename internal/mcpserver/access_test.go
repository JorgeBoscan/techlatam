package mcpserver

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
