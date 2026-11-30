// Command killswitch pauses the application Lambdas when the AWS budget
// alarm fires, so an unbounded bill cannot accrue (NFR-007).
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §16 (Security,
// cost and abuse protection).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "killswitch: not implemented (see docs/ARCHITECTURE.md §16)")
	os.Exit(1)
}
