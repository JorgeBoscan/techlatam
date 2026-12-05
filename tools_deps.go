//go:build toolsdeps

// This file (built only with the toolsdeps tag) pins the runtime modules that WP02 (pgx), WP03
// (oapi-codegen/runtime), WP04 (jsonschema/v6) and WP06 (the MCP SDK) depend
// on, before any of those work packages has imported them for real.
//
// go.mod and go.sum are owned exclusively by WP01 (see AGENTS.md "Pinned
// versions" and plan.md IC-01), so every runtime module the mission needs is
// declared here, once, instead of in each consuming work package. A module
// with no importer is dropped by `go mod tidy`; this build-tag-guarded file
// keeps all four present without compiling into any real binary. The build
// tag is never set, so this file never builds as part of `go build ./...` or
// any `go run`/`go test` invocation.
package techlatam

import (
	// pgx is the Postgres driver WP02's internal/platform/db and WP05 use.
	_ "github.com/jackc/pgx/v5"
	// go-sdk is the MCP transport WP06's cmd/mcp and internal/mcpserver use.
	_ "github.com/modelcontextprotocol/go-sdk/mcp"
	// oapi-codegen/runtime is imported by WP03's generated internal/httpapi code.
	_ "github.com/oapi-codegen/runtime"
	// jsonschema/v6 validates /data-sample and profile.v1 for WP04 and WP09.
	_ "github.com/santhosh-tekuri/jsonschema/v6"
)
