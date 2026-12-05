// Package match holds the filters, the scorer, the confidence calculation
// and the explanations shown with a ranked job.
// See docs/ARCHITECTURE.md §10.
//
// The v0 scorer was built by mission v0-04 on the maintainer's instruction
// (2026-12-05) and may be rewritten by hand behind Rank. Its tests call only
// Load and Rank and read fixtures, so a hand-written scorer passes or fails
// them without editing the tests. Every weight, threshold and template comes
// from scoring/weights.yaml (Load); nothing numeric about scoring is kept in
// code.
package match
