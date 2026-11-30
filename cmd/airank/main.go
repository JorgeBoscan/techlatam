// Command airank runs the monthly AI ranking job used by the website (F12).
// It is the only backend entrypoint ever allowed to call an AI provider, and
// only after checking the per-user limit and the global monthly budget.
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §14 (Monthly AI
// run and CV tailoring).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "airank: not implemented (see docs/ARCHITECTURE.md §14)")
	os.Exit(1)
}
