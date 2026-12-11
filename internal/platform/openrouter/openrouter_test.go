package openrouter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/platform/openrouter"
)

const okBody = `{"choices":[{"message":{"content":"{\"items\":[]}"}}],` +
	`"usage":{"prompt_tokens":120,"completion_tokens":30,"cost":0.00027}}`

// capture serves okBody and keeps the request it got.
type capture struct {
	body   []byte
	header http.Header
	path   string
	calls  atomic.Int32
}

func newClient(url, key string) *openrouter.Client {
	c := openrouter.New(func(context.Context) (string, error) { return key, nil })
	c.BaseURL = url

	return c
}

func request() airun.CompletionRequest {
	return airun.CompletionRequest{
		Model: "anthropic/claude-haiku-5.5", Hosts: []string{"google-vertex", "amazon-bedrock"},
		System: "system text", User: "user text", Schema: json.RawMessage(`{"type":"object"}`),
	}
}

func (c *capture) handler(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c.calls.Add(1)
		c.body, _ = io.ReadAll(r.Body)
		c.header, c.path = r.Header.Clone(), r.URL.Path

		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// Every request carries zdr, the host allowlist and require_parameters (AGENTS.md: ZDR and the host list always).
func TestComplete_EveryRequestCarriesZDRAndTheHostAllowlist(t *testing.T) {
	var got capture

	srv := httptest.NewServer(got.handler(200, okBody))
	defer srv.Close()

	res, err := newClient(srv.URL, "fake-key").Complete(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}

	var sent struct {
		Model    string `json:"model"`
		Messages []struct{ Role, Content string }
		Provider struct {
			ZDR               *bool    `json:"zdr"`
			Only              []string `json:"only"`
			RequireParameters *bool    `json:"require_parameters"`
		} `json:"provider"`
		ResponseFormat struct {
			Type       string `json:"type"`
			JSONSchema struct {
				Strict bool            `json:"strict"`
				Schema json.RawMessage `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}

	if err = json.Unmarshal(got.body, &sent); err != nil {
		t.Fatal(err)
	}

	if sent.Provider.ZDR == nil || !*sent.Provider.ZDR {
		t.Error("provider.zdr is not true")
	}

	if strings.Join(sent.Provider.Only, ",") != "google-vertex,amazon-bedrock" {
		t.Errorf("provider.only = %v", sent.Provider.Only)
	}

	if sent.Provider.RequireParameters == nil || !*sent.Provider.RequireParameters {
		t.Error("provider.require_parameters is not true")
	}

	if sent.ResponseFormat.Type != "json_schema" || !sent.ResponseFormat.JSONSchema.Strict ||
		string(sent.ResponseFormat.JSONSchema.Schema) != `{"type":"object"}` {
		t.Errorf("response_format = %+v", sent.ResponseFormat)
	}

	if sent.Model != "anthropic/claude-haiku-5.5" || len(sent.Messages) != 2 || sent.Messages[0].Role != "system" ||
		sent.Messages[1].Content != "user text" {
		t.Errorf("model and messages = %+v", sent)
	}

	if got.path != "/chat/completions" || got.header.Get("Authorization") != "Bearer fake-key" {
		t.Errorf("path %q, authorization %q", got.path, got.header.Get("Authorization"))
	}

	want := airun.Usage{InputTokens: 120, OutputTokens: 30, CostUSD: 0.00027}
	if res.Usage != want || string(res.JSON) != `{"items":[]}` {
		t.Errorf("result = %+v", res)
	}
}

// A request that cannot name a host is never sent: there is no way to ask OpenRouter without the allowlist.
func TestComplete_NothingIsSentWithoutKeyHostsModelOrSchema(t *testing.T) {
	var got capture

	srv := httptest.NewServer(got.handler(200, okBody))
	defer srv.Close()

	noHosts, noModel, noSchema := request(), request(), request()
	noHosts.Hosts, noModel.Model, noSchema.Schema = nil, "", nil

	for name, req := range map[string]airun.CompletionRequest{"hosts": noHosts, "model": noModel, "schema": noSchema} {
		if _, err := newClient(
			srv.URL,
			"fake-key",
		).Complete(context.Background(), req); !errors.Is(
			err,
			openrouter.ErrUnavailable,
		) {
			t.Errorf("no %s: err = %v, want ErrUnavailable", name, err)
		}
	}

	if _, err := newClient(
		srv.URL,
		"",
	).Complete(context.Background(), request()); !errors.Is(
		err,
		openrouter.ErrUnavailable,
	) {
		t.Errorf("no key: err = %v", err)
	}

	failing := openrouter.New(func(context.Context) (string, error) { return "", errors.New("ssm down") })
	failing.BaseURL = srv.URL

	if _, err := failing.Complete(context.Background(), request()); !errors.Is(err, openrouter.ErrUnavailable) {
		t.Errorf("unreadable key: err = %v", err)
	}

	if n := got.calls.Load(); n != 0 {
		t.Errorf("%d calls reached the server, want 0", n)
	}
}

// An error carries a status and a code, never the body or the message (which can echo the CV or the jobs).
func TestComplete_ErrorsNeverCarryABody(t *testing.T) {
	const leak = "SECRET-CV-TEXT-IN-AN-ERROR-MESSAGE"

	for _, tc := range []struct {
		name, body string
		status     int
		wantCode   string
	}{
		{"a 429 with a numeric code", `{"error":{"code":429,"message":"` + leak + `"}}`, 429, "429"},
		{
			"a 200 that carries an error", `{"error":{"code":"no_zdr_endpoint","message":"` + leak + `"}}`, 200,
			"no_zdr_endpoint",
		},
		{"a long code is not repeated", `{"error":{"code":"` + strings.Repeat("x", 80) + `"}}`, 502, "error"},
		{"not JSON", leak, 502, "bad_response"},
		{"no choice", `{"choices":[]}`, 200, "no_choice"},
		{"content that is not JSON", `{"choices":[{"message":{"content":"` + leak + `"}}]}`, 200, "bad_output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got capture

			srv := httptest.NewServer(got.handler(tc.status, tc.body))
			defer srv.Close()

			_, err := newClient(srv.URL, "fake-key").Complete(context.Background(), request())

			var oe *openrouter.Error
			if !errors.As(err, &oe) || oe.Status != tc.status || oe.Code != tc.wantCode {
				t.Fatalf("err = %v, want status %d code %q", err, tc.status, tc.wantCode)
			}

			if strings.Contains(err.Error(), leak) {
				t.Errorf("the error carries the body: %v", err)
			}
		})
	}
}

// A call that was billed but gave an unusable answer still reports its usage, so the ledger counts it.
func TestComplete_ABilledBadAnswerStillReportsUsage(t *testing.T) {
	var got capture

	body := `{"choices":[{"message":{"content":"not json"}}],` +
		`"usage":{"prompt_tokens":10,"completion_tokens":5,"cost":0.0004}}`
	srv := httptest.NewServer(got.handler(200, body))
	defer srv.Close()

	res, err := newClient(srv.URL, "fake-key").Complete(context.Background(), request())
	if err == nil || res.Usage.CostUSD != 0.0004 || res.Usage.InputTokens != 10 {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}

func TestComplete_NeverFollowsARedirect(t *testing.T) {
	var elsewhere capture

	other := httptest.NewServer(elsewhere.handler(200, okBody))
	defer other.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	if _, err := newClient(srv.URL, "fake-key").Complete(context.Background(), request()); err == nil {
		t.Error("a redirect was followed to a good answer")
	}

	if n := elsewhere.calls.Load(); n != 0 {
		t.Errorf("the redirect target got %d calls (and the key)", n)
	}
}

func TestComplete_TheTimeoutBoundsTheCall(t *testing.T) {
	srv := httptest.NewServer(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(2 * time.Second) }),
	)
	defer srv.Close()

	req := request()
	req.Timeout = 50 * time.Millisecond

	start := time.Now()
	_, err := newClient(srv.URL, "fake-key").Complete(context.Background(), req)

	if err == nil || time.Since(start) > time.Second {
		t.Errorf("err = %v after %v, want a quick failure", err, time.Since(start))
	}

	var classed interface{ FailureClass() string }
	if !errors.As(err, &classed) || classed.FailureClass() != "timeout" {
		t.Errorf("err = %v, want the class timeout", err)
	}
}

// A failed call names its class for a log: the status and OpenRouter's code, never the body.
func TestError_FailureClass(t *testing.T) {
	if got := (&openrouter.Error{Status: 400, Code: "400"}).FailureClass(); got != "provider_status_400_400" {
		t.Errorf("FailureClass = %q", got)
	}
}
