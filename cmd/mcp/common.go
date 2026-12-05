// Command mcp runs TechLatam's MCP front door (docs/ARCHITECTURE.md §11).
//
// Two transports are available:
//   - Streamable HTTP (the default, and the deployed transport): plain
//     `go run ./cmd/mcp` or `go build ./cmd/mcp`.
//   - stdio, for local development only (ARCHITECTURE §4): build or run
//     with `-tags stdio`. See main_stdio.go.
//
// The HTTP build registers the five tools (internal/mcpserver) and signs
// callers in with personal access tokens (internal/auth.Tokens): a request
// without a valid token gets 401. AUTH_MODE=dev also lets a request with no
// token reach the transport, for local runs; the tools still refuse it. The
// stdio build reads no settings, opens no port, registers no tool and is for
// local use only.
package main

import (
	"io"
	"log/slog"
)

// serverName and serverVersion are this mission's MCP server identity,
// shown to a connecting client (docs/ARCHITECTURE.md §11).
const (
	serverName    = "techlatam-mcp"
	serverVersion = "0.1.0-dev"
)

// newLogger returns the structured JSON logger every entrypoint in this
// command uses (docs/ARCHITECTURE.md §17). Never log a credential or a
// request body here: once tools exist, those bodies carry user data.
func newLogger(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, nil))
}
