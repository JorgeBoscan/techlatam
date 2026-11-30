// Command ingest runs the goroutine pool over every configured job source:
// company ATS adapters, job boards and company discovery.
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §6 (Sources and
// ingestion).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "ingest: not implemented (see docs/ARCHITECTURE.md §6)")
	os.Exit(1)
}
