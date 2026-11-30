// Command lifecycle warns and deletes accounts inactive for 12 months, and
// runs the daily backup job.
// Not implemented in mission v0-01; see docs/PRD.md (account lifecycle and
// backups) and docs/ARCHITECTURE.md §4 (repository layout).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "lifecycle: not implemented (see docs/PRD.md, account lifecycle)")
	os.Exit(1)
}
