//go:build stdio

// Build or run with `-tags stdio` for this development-only transport
// (docs/ARCHITECTURE.md §4: "stdio build for development only"). Plain
// `go run ./cmd/mcp` / `go build ./cmd/mcp` (no tag) uses Streamable HTTP,
// the deployed transport and this command's default; see main.go.
//
// This build is for local use only: it reads no settings (no MCP_URL, no
// AUTH_MODE), opens no port and has no sign-in, because the only client is
// the process that started it. It is never deployed. Logs go to stderr
// because stdout carries the protocol.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
)

// registeredToolCount is zero: the stdio build has no sign-in, so it cannot know whose data a tool would touch.
const registeredToolCount = 0

func main() {
	logger := newLogger(os.Stderr)

	server := mcpserver.NewServer(mcpserver.Config{Name: serverName, Version: serverVersion})

	logger.Info("mcp: starting",
		"transport", "stdio",
		"server_name", serverName,
		"server_version", serverVersion,
		"registered_tools", registeredToolCount,
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		logger.Error("mcp: exited with error", "error", err)
		os.Exit(1)
	}
}
