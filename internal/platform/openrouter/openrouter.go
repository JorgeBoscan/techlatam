// Package openrouter is the monthly AI run's one way to a model (F12, AGENTS.md "Product guardrails"):
// OpenRouter's chat
// completions, always with zero data retention (provider.zdr), only on the hosts the model's settings entry lists, and
// only where every requested parameter is supported (provider.require_parameters). It implements airun.LLM.
//
// It never logs, and no error carries, a request or response body: a failure is a status and a short code. The host is
// fixed here and the redirects are never followed, so nothing a request or a response says can send it elsewhere.
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
)

const (
	// DefaultBaseURL is OpenRouter's API. A Client changes it only in tests.
	DefaultBaseURL = "https://openrouter.ai/api/v1"
	// DefaultTimeout bounds one call when the request names none.
	DefaultTimeout = 12 * time.Second

	maxResponseBytes = 1 << 20
	schemaName       = "result"
)

// ErrUnavailable means the call was not made: no key is configured, or the request lacks a model or a host to send it
// to. The caller shows "AI is unavailable" and does not count the run.
var ErrUnavailable = errors.New("openrouter: unavailable")

// ErrTimeout is a call that ran out of time.
var ErrTimeout = classedError{"openrouter: the call timed out", "timeout"}

// ErrCallFailed is a call that did not reach OpenRouter or lost the connection.
var ErrCallFailed = classedError{"openrouter: the call failed", "call_failed"}

var _ airun.LLM = (*Client)(nil)

// Error is a call that reached OpenRouter and failed. Status is the HTTP status; Code is OpenRouter's short error code,
// or "bad_output" for an answer that is not JSON. It never holds a body or a message.
type Error struct {
	Status int
	Code   string
}

// classedError is a failure with a fixed message and a class a log may carry.
type classedError struct{ msg, class string }

// KeyFunc returns the provider key; empty with a nil error means none is configured.
type KeyFunc func(ctx context.Context) (string, error)

// Client calls OpenRouter. Use New.
type Client struct {
	// BaseURL is the API root; New sets DefaultBaseURL.
	BaseURL string
	// Key reads the provider key on every call, so a rotated key needs no restart.
	Key  KeyFunc
	HTTP *http.Client
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model          string    `json:"model"`
	Messages       []message `json:"messages"`
	ResponseFormat struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Name   string          `json:"name"`
			Strict bool            `json:"strict"`
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	} `json:"response_format"`
	Provider struct {
		ZDR               bool     `json:"zdr"`
		Only              []string `json:"only"`
		RequireParameters bool     `json:"require_parameters"`
	} `json:"provider"`
	Usage struct {
		Include bool `json:"include"`
	} `json:"usage"`
	Reasoning *reasoning `json:"reasoning,omitempty"`
}

type reasoning struct {
	Effort string `json:"effort"`
}

type response struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		Cost             float64 `json:"cost"`
		Details          struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
	Error *apiError `json:"error"`
}

// apiError is OpenRouter's error object; only its code is read, never its message (it can echo request text).
type apiError struct {
	Code any `json:"code"`
}

func (e *Error) Error() string { return fmt.Sprintf("openrouter: status %d (%s)", e.Status, e.Code) }

// FailureClass is what a log may say about the failure: the HTTP status and OpenRouter's short code, never a body.
func (e *Error) FailureClass() string { return fmt.Sprintf("provider_status_%d_%s", e.Status, e.Code) }

func (e classedError) Error() string        { return e.msg }
func (e classedError) FailureClass() string { return e.class }

// New returns a Client for the real OpenRouter. Its HTTP client never follows a redirect.
func New(key KeyFunc) *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		Key:     key,
		HTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

// buildBody is the one place a request is made, so zdr, only and require_parameters can never be left out.
func buildBody(req airun.CompletionRequest) ([]byte, error) {
	if req.Model == "" || len(req.Hosts) == 0 || len(req.Schema) == 0 {
		return nil, fmt.Errorf("%w: a model, its hosts and a schema are required", ErrUnavailable)
	}

	var body request

	body.Model = req.Model
	body.Messages = []message{{Role: "system", Content: req.System}, {Role: "user", Content: req.User}}
	body.ResponseFormat.Type = "json_schema"
	body.ResponseFormat.JSONSchema.Name = schemaName
	body.ResponseFormat.JSONSchema.Strict = true
	body.ResponseFormat.JSONSchema.Schema = req.Schema
	body.Provider.ZDR = true
	body.Provider.Only = req.Hosts
	body.Provider.RequireParameters = true
	body.Usage.Include = true

	if req.ReasoningEffort != "" {
		body.Reasoning = &reasoning{Effort: req.ReasoningEffort}
	}

	return json.Marshal(body)
}

// Complete asks the model and returns its JSON answer and what the call cost. When the call was made and billed but the
// answer is unusable, the error is non-nil and the result still carries the usage, so the caller's ledger counts it.
func (c *Client) Complete(ctx context.Context, req airun.CompletionRequest) (airun.CompletionResult, error) {
	body, err := buildBody(req)
	if err != nil {
		return airun.CompletionResult{}, err
	}

	key, err := c.Key(ctx)
	if err != nil {
		return airun.CompletionResult{}, fmt.Errorf("%w: the key could not be read", ErrUnavailable)
	}

	if key == "" {
		return airun.CompletionResult{}, fmt.Errorf("%w: no key is configured", ErrUnavailable)
	}

	limit := req.Timeout
	if limit <= 0 {
		limit = DefaultTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	return c.post(ctx, key, body)
}

func (c *Client) post(ctx context.Context, key string, body []byte) (airun.CompletionResult, error) {
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(c.BaseURL, "/")+"/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		return airun.CompletionResult{}, errors.New("openrouter: the request could not be built")
	}

	httpReq.Header.Set("Authorization", "Bearer "+key)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		// The transport's error can quote the URL; the host is fixed, but say only what failed.
		if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
			return airun.CompletionResult{}, ErrTimeout
		}

		return airun.CompletionResult{}, ErrCallFailed
	}

	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(raw) > maxResponseBytes {
		return airun.CompletionResult{}, &Error{Status: resp.StatusCode, Code: "bad_response"}
	}

	return parse(resp.StatusCode, raw)
}

func parse(status int, raw []byte) (airun.CompletionResult, error) {
	var out response
	if err := json.Unmarshal(raw, &out); err != nil {
		return airun.CompletionResult{}, &Error{Status: status, Code: "bad_response"}
	}

	usage := airun.Usage{
		InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens, CostUSD: out.Usage.Cost,
		ReasoningTokens: out.Usage.Details.ReasoningTokens,
	}

	if status != http.StatusOK || out.Error != nil {
		return airun.CompletionResult{Usage: usage}, &Error{Status: status, Code: errorCode(out.Error)}
	}

	if len(out.Choices) == 0 {
		return airun.CompletionResult{Usage: usage}, &Error{Status: status, Code: "no_choice"}
	}

	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if !json.Valid([]byte(content)) {
		return airun.CompletionResult{Usage: usage}, &Error{Status: status, Code: "bad_output"}
	}

	return airun.CompletionResult{JSON: json.RawMessage(content), Usage: usage}, nil
}

// errorCode is OpenRouter's error code (a number or a short word), never its message.
func errorCode(e *apiError) string {
	if e == nil {
		return "error"
	}

	switch v := e.Code.(type) {
	case string:
		if len(v) <= 40 && !strings.ContainsAny(v, " \n\t") {
			return v
		}
	case float64:
		return fmt.Sprintf("%d", int(v))
	}

	return "error"
}
