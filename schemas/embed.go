// Package schemas embeds the project's JSON Schema files (contracts first,
// AGENTS.md: "change /api/openapi.yaml or /schemas first, then run make
// generate") so internal/schema can validate against them without a
// filesystem at runtime — a Lambda has no schemas/ directory next to it.
package schemas

import "embed"

// FS holds every *.json file directly under schemas/, schemas/mcp/ and
// schemas/data/<category>/ (WP09: the curated data-file schemas, one
// category folder deep — e.g. data/companies/seed.json — so the single
// validator in internal/schema reaches them the same way it reaches every
// other schema; without this pattern they would compile but never be
// loaded, the reachability gap WP04's review flagged for WP09 to close).
// internal/schema walks it to compile every schema once at startup.
//
//go:embed *.json mcp/*.json data/*/*.json
var FS embed.FS
