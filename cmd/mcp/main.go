//go:build !stdio

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
)

// Explicit net/http.Server timeouts: an MCP server with none of these set
// is a gosec finding (G112, slowloris) and a real resource exposure. These
// bound the HTTP listener; internal/mcpserver already bounds the request
// body size and idle MCP sessions independently of this listener, so a
// Lambda adapter reusing that handler is bounded the same way without
// these net/http.Server-specific fields.
//
// writeTimeout: net/http.Server.WriteTimeout is not per-write and is not
// generous by default — it is set once, when the request's header is
// read, and only cleared after the handler returns (the godoc's "reset
// whenever a new request's header is read" means per *request*, not per
// write). The Streamable HTTP GET that internal/mcpserver's SDK handler
// holds open for a session is, from net/http's point of view, a single
// response: any server-initiated write more than writeTimeout after the
// GET's header was read fails the connection. It is therefore set to at
// least internal/mcpserver's session idle timeout (sessionIdleTimeout,
// currently 10 minutes and not exported) so this listener never cuts a
// session the transport still considers alive; raise both together if
// either changes.
//
// http.TimeoutHandler is deliberately not used to bound this instead:
// its timeoutWriter buffers every Write into an internal buffer and only
// flushes it after the handler returns, and implements neither Flush nor
// Unwrap, so neither http.Flusher nor http.ResponseController can reach
// the real connection through it. Wrapping the Streamable HTTP handler in
// it would silently turn the SSE stream into one fully-buffered response
// delivered only at the end. Do not add it back under gosec pressure.
const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Minute
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	logger := newLogger()

	cfg, err := config.Load()
	if err != nil {
		logger.Error("mcp: invalid configuration", "error", err)
		os.Exit(1)
	}

	// config.Load already validated MCP_URL has a scheme and a host, so
	// the only remaining decision here is the mount path: MCP_URL's own
	// path if it has one, "/mcp" otherwise.
	mcpURL, err := url.Parse(cfg.MCPURL)
	if err != nil {
		logger.Error("mcp: invalid MCP_URL", "error", err)
		os.Exit(1)
	}
	addr := mcpURL.Host
	path := mcpURL.Path
	if path == "" {
		path = "/mcp"
	}

	mux := http.NewServeMux()
	mux.Handle(path, mcpserver.New(mcpserver.Config{Name: serverName, Version: serverVersion}))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	logger.Info("mcp: starting",
		"transport", "streamable-http",
		"addr", addr,
		"path", path,
		"server_name", serverName,
		"server_version", serverVersion,
		"registered_tools", registeredToolCount,
	)

	if err := serveUntilSignal(logger, srv); err != nil {
		logger.Error("mcp: exited with error", "error", err)
		os.Exit(1)
	}
}

// serveUntilSignal runs srv until SIGINT or SIGTERM, then drains with
// shutdownTimeout.
func serveUntilSignal(logger *slog.Logger, srv *http.Server) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("mcp: shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return nil
	}
}
