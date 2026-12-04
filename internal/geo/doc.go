// Package geo holds the gazetteer and the country-eligibility contract.
// No GIS and no AI: see docs/ARCHITECTURE.md §8.
//
// gazetteer.go resolves place names (Load, Lookup, LookupCode, Find, Regions). contract.go defines the
// Evaluator interface, the safe default Unknown and Decide, the only entry point callers use: Decide restricts
// every red-flagged job itself and never calls the evaluator for it.
//
// AGENTS.md marks the location and eligibility rules [MAINTAINER]: the maintainer writes them by hand in
// rules.go (WP05), which registers Evaluate in init. Until then geo.Current is geo.Unknown. Do not write
// rules.go without being asked; rules_test.go runs the shared suite (internal/geotest) once it exists.
package geo
