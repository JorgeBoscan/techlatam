// Command fx fetches the daily reference exchange rates used to compare
// salaries in a user's currency.
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §4 (repository
// layout) and docs/PRD.md (salary comparison).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "fx: not implemented (see docs/ARCHITECTURE.md §4)")
	os.Exit(1)
}
