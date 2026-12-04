// Command mcp runs TechLatam's MCP front door (docs/ARCHITECTURE.md §11).
//
// Two transports are available:
//   - Streamable HTTP (the default, and the deployed transport): plain
//     `go run ./cmd/mcp` or `go build ./cmd/mcp`.
//   - stdio, for local development only (ARCHITECTURE §4): build or run
//     with `-tags stdio`. See main_stdio.go.
//
// This mission registers zero tools and zero prompts (C-002). Sign-in is
// not built yet: on AWS (AUTH_MODE=aws) internal/mcpserver.Authenticate
// answers 401 to every request, so the endpoint stays closed until the
// sign-in work replaces it. Only AUTH_MODE=dev serves requests, for local
// runs. The stdio build reads no settings, opens no port and is for local
// use only.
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

// registeredToolCount is always zero in this mission (C-002: no product
// behaviour in a foundations mission; see internal/mcpserver.RegisterTools).
// It is a named constant, not a computed value, so startup logging states
// the correct number honestly rather than deriving it from a seam that is
// guaranteed empty. go-sdk v1.8.0's *mcp.Server exposes no tool-count
// accessor (only Sessions()), so there is nothing to derive it from today.
// A later mission that registers real tools MUST replace this constant
// with a real count, or this startup log line will lie.
const registeredToolCount = 0

// newLogger returns the structured JSON logger every entrypoint in this
// command uses (docs/ARCHITECTURE.md §17). Never log a credential or a
// request body here: once tools exist, those bodies carry user data.
func newLogger(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, nil))
}
