//go:build toolsdeps

// This file (built only with the toolsdeps tag) keeps the runtime modules the services depend on declared in go.mod
// even if a refactor leaves one without an importer (`go mod tidy` drops a module with none). The build tag is never
// set, so it never compiles into a real binary or a `go test` run. Each module below is imported for real today.
package techlatam

import (
	// pgx is the Postgres driver.
	_ "github.com/jackc/pgx/v5"
	// pdf reads the text of an uploaded CV in memory for the AI run's CV reading (v0-42; BSD-3, maintained).
	_ "github.com/ledongthuc/pdf"
	// go-sdk is the MCP transport of cmd/mcp and internal/mcpserver.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
	// oapi-codegen/runtime is imported by the generated internal/httpapi code.
	_ "github.com/oapi-codegen/runtime"
	// jsonschema/v6 validates /data-sample and profile.v1.
	_ "github.com/santhosh-tekuri/jsonschema/v6"
)
