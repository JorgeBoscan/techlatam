package mcpserver

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// toolNames is a CountTool hook that remembers the names it was given.
type toolNames struct {
	mu    sync.Mutex
	names []string
}

func (n *toolNames) count(_ context.Context, tool string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.names = append(n.names, tool)
}

// A call of a registered tool is counted under its name; a name the server does not register is never counted (it is
// the client's text and must not become a counter key); listing tools and the handshake are not calls.
func TestCountTool_CountsRegisteredToolNamesOnly(t *testing.T) {
	seen := &toolNames{}
	cfg := testConfig()
	cfg.CountTool = seen.count
	server := NewServer(cfg)

	type none struct{}

	for _, name := range []string{ToolGetProfile, "throwaway_test_only_tool"} {
		mcp.AddTool(server, &mcp.Tool{Name: name, Description: "test"},
			func(_ context.Context, _ *mcp.CallToolRequest, _ *none) (*mcp.CallToolResult, any, error) {
				return &mcp.CallToolResult{}, nil, nil
			})
	}

	session, cleanup := connect(t, wrap(server, nil, nil))
	defer cleanup()

	ctx := context.Background()

	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{ToolGetProfile, "throwaway_test_only_tool", "no_such_tool", ToolGetProfile} {
		_, _ = session.CallTool(
			ctx,
			&mcp.CallToolParams{Name: name},
		) // an unknown tool is an error; it is still not counted
	}

	if want := []string{ToolGetProfile, ToolGetProfile}; !slices.Equal(seen.names, want) {
		t.Errorf("counted %v, want %v", seen.names, want)
	}
}

// The admin tool is a registered name too.
func TestCountTool_TheAdminToolIsRegistered(t *testing.T) {
	seen := &toolNames{}
	cfg := testConfig()
	cfg.CountTool = seen.count
	server := NewServer(cfg)

	type none struct{}

	mcp.AddTool(server, &mcp.Tool{Name: ToolListUnknownTerms, Description: "test"},
		func(_ context.Context, _ *mcp.CallToolRequest, _ *none) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})

	session, cleanup := connect(t, wrap(server, nil, nil))
	defer cleanup()

	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolListUnknownTerms}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(seen.names, []string{ToolListUnknownTerms}) {
		t.Errorf("counted %v", seen.names)
	}
}

// Both hooks run for one call: the existing mcp_calls counter keeps working beside the per-tool one.
func TestCountTool_BesideCountCall(t *testing.T) {
	var calls int

	seen := &toolNames{}
	cfg := testConfig()
	cfg.CountCall = func(context.Context) { calls++ }
	cfg.CountTool = seen.count
	server := NewServer(cfg)

	type none struct{}

	mcp.AddTool(server, &mcp.Tool{Name: ToolSearchJobs, Description: "test"},
		func(_ context.Context, _ *mcp.CallToolRequest, _ *none) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})

	session, cleanup := connect(t, wrap(server, nil, nil))
	defer cleanup()

	if _, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolSearchJobs}); err != nil {
		t.Fatal(err)
	}

	if calls != 1 || len(seen.names) != 1 {
		t.Errorf("mcp_calls hook ran %d times and the tool hook %d, want 1 and 1", calls, len(seen.names))
	}
}
