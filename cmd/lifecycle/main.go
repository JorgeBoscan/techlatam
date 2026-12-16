// Command lifecycle is a placeholder: there is no backup job (the database's Neon restore history is the only backup)
// and no inactivity deletion (docs/PRD.md F16).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "lifecycle: not implemented (see docs/PRD.md F16)")
	os.Exit(1)
}
