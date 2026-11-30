// Command stats computes the per-country aggregates shown on the public
// country pages. It never emits a job title, description or link: those
// pages show only aggregates (F19).
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §12.2 (Country
// pages).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "stats: not implemented (see docs/ARCHITECTURE.md §12.2)")
	os.Exit(1)
}
