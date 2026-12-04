// Command admin is the maintainer CLI: loads curated data files into the
// database and exports promoted runtime findings for review. It does not grant
// admin rights: admins are the emails in the data repo's global settings
// (docs/ARCHITECTURE.md §16).
// Not implemented in mission v0-01; see docs/ARCHITECTURE.md §19 (Public
// code, private data) and §16 (roles and admin audit).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "admin: not implemented (see docs/ARCHITECTURE.md §19)")
	os.Exit(1)
}
