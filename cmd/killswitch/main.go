// Command killswitch is a stub and is not deployed. The automatic pause at the
// cost ceiling lives in the API (internal/ceiling, v1-39): it reads the month's
// spend, records a trip in the database and every API and MCP instance pauses,
// with no Lambda, SNS topic or alarm subscription. See docs/ARCHITECTURE.md §16
// (Security, cost and abuse protection).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "killswitch: not implemented (see docs/ARCHITECTURE.md §16)")
	os.Exit(1)
}
