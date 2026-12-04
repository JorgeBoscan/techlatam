// Package parse is the rule-based job parser: work mode, published salary,
// seniority and red flags read from one job with fixed rules. No AI.
// See docs/ARCHITECTURE.md §7.
//
// The rules are data (parsing/rules.yaml and parsing/red_flags.yaml, loaded by
// Load); this package holds no pattern. AGENTS.md does not reserve parsing for
// the maintainer (mission v0-03, A-3): only dedup, location/eligibility and the
// scorer are written by hand. A value with no evidence, or with conflicting
// evidence, is unknown, and every known value records its origin: `api` (the
// source sent it) or `rule:<id>`. Matched text is never stored or returned.
//
// parse imports neither internal/source nor internal/geo.
package parse
