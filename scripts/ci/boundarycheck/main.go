// Command boundarycheck enforces FR-020 / C-004: business logic never
// imports a cloud SDK; only internal/platform/ adapters may (AGENTS.md
// "Engineering rules": "business logic never imports AWS SDKs (only
// /internal/platform adapters do)"; ARCHITECTURE §3).
//
// Usage: boundarycheck [root]
//
//	root defaults to the current directory. In CI this is the repo root.
//
// This replaces an earlier line-oriented shell scanner. That approach was
// patched three times for bypasses that all shared one root cause: Go
// syntax (comments, string constants, block comments, CRLF, a missing
// trailing newline) does not reduce to line-oriented string matching. This
// version parses every file with go/parser (ImportsOnly mode) and inspects
// the resulting AST import declarations, so comments and string constants
// can never be mistaken for an import and a missing trailing newline can
// never hide one.
//
// Note: parser.ParseFile with ImportsOnly never evaluates build constraints
// (that is go/build's and go list's job, not go/parser's), so a file
// excluded by a //go:build tag is still scanned here — unlike `go list`,
// which would skip it.
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// allowedPrefix is the only import-path prefix (relative to root) permitted
// to import a cloud SDK.
const allowedPrefix = "internal/platform/"

// forbiddenModules are the cloud SDK module paths business logic may not
// import. A match requires the import path to equal one of these or to
// have one of these as a "/"-terminated prefix, so "aws-sdk-go" does not
// spuriously match "aws-sdk-go-v2" (reviewed and intentional).
var forbiddenModules = []string{
	"github.com/aws/aws-sdk-go-v2",
	"github.com/aws/aws-sdk-go",
	"github.com/aws/aws-lambda-go",
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}

	violations, err := scan(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, v)
		}
		fmt.Fprintf(os.Stderr, "check-aws-sdk-boundary: %d violation(s) found.\n", len(violations))
		os.Exit(1)
	}

	fmt.Printf("check-aws-sdk-boundary: no cloud SDK import found outside %s.\n", allowedPrefix)
}

// scan walks root for *.go files (skipping node_modules and vendor
// directories) and returns one formatted violation message per forbidden
// import found outside allowedPrefix.
func scan(root string) ([]string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("boundarycheck: resolving root: %w", err)
	}

	var violations []string
	//nolint:gosec // G703: path comes from WalkDir over a CLI-supplied root (default ".", the
	// repo root in CI); this tool is a deliberate source-tree scanner, not attacker-input-facing.
	walkErr := filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		rel, relErr := filepath.Rel(absRoot, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)

		fileViolations, fileErr := checkFile(path, rel)
		if fileErr != nil {
			return fileErr
		}
		violations = append(violations, fileViolations...)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return violations, nil
}

// skipDir reports whether a directory of this name should never be walked
// into: vendored Go (any "vendor" directory), the website's npm tree, which
// ships vendored Go in some packages, and .worktrees (other checkouts of this
// repository, each scanned on its own).
func skipDir(name string) bool {
	return name == "vendor" || name == "node_modules" || name == ".worktrees"
}

// checkFile parses one Go file for its import declarations only (comments
// and build constraints are never evaluated) and returns a violation
// message for each forbidden import found outside allowedPrefix.
func checkFile(path, rel string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, fmt.Errorf("boundarycheck: parsing %s: %w", rel, err)
	}

	if strings.HasPrefix(rel, allowedPrefix) {
		return nil, nil
	}

	var violations []string
	for _, imp := range f.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)
		if !isForbiddenImport(importPath) {
			continue
		}
		line := fset.Position(imp.Pos()).Line
		violations = append(violations, fmt.Sprintf(
			"FAIL: %s:%d: imports a cloud SDK (%q) outside %s\n"+
				"      rule: business logic never imports AWS SDKs (AGENTS.md \"Engineering rules\"); "+
				"move this code into an %s adapter.",
			rel, line, importPath, allowedPrefix, allowedPrefix,
		))
	}
	return violations, nil
}

// isForbiddenImport reports whether importPath is, or is a sub-package of,
// one of forbiddenModules.
func isForbiddenImport(importPath string) bool {
	for _, module := range forbiddenModules {
		if importPath == module || strings.HasPrefix(importPath, module+"/") {
			return true
		}
	}
	return false
}
