// Command rank scores eligible jobs against stored profiles and sends the
// weekly digest email.
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §10 (Matching).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "rank: not implemented (see docs/ARCHITECTURE.md §10)")
	os.Exit(1)
}
