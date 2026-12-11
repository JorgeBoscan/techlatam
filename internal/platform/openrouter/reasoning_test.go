package openrouter_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// reasoning.effort is sent only when the request names one, so every other call keeps the model's default.
func TestComplete_ReasoningEffortOnlyWhenNamed(t *testing.T) {
	for effort, want := range map[string]string{"none": `{"effort":"none"}`, "": ""} {
		var got capture

		srv := httptest.NewServer(got.handler(200, okBody))

		req := request()
		req.ReasoningEffort = effort

		_, err := newClient(srv.URL, "fake-key").Complete(context.Background(), req)

		srv.Close()

		if err != nil {
			t.Fatal(err)
		}

		var sent struct {
			Reasoning json.RawMessage `json:"reasoning"`
		}
		if err = json.Unmarshal(got.body, &sent); err != nil {
			t.Fatal(err)
		}

		if string(sent.Reasoning) != want {
			t.Errorf("effort %q: reasoning = %s, want %q", effort, sent.Reasoning, want)
		}
	}
}
