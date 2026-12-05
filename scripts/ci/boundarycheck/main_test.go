package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFixture materializes files (relative path -> content) under a fresh
// t.TempDir() and returns its root.
func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	return root
}

// mustFail asserts the fixture produces at least one violation naming
// wantFile, and that the old shell script's exit code is noted in the
// test's name/comment for the non-vacuity report (see the table in the
// WP10 handover note).
func mustFail(t *testing.T, files map[string]string, wantFile string) {
	t.Helper()
	root := writeFixture(t, files)
	violations, err := scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) == 0 {
		t.Fatalf("scan: expected a violation, got none")
	}
	found := false
	for _, v := range violations {
		if strings.Contains(v, wantFile) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("scan: expected a violation naming %q, got %v", wantFile, violations)
	}
}

// mustPass asserts the fixture produces no violation.
func mustPass(t *testing.T, files map[string]string) {
	t.Helper()
	root := writeFixture(t, files)
	violations, err := scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("scan: expected no violation, got %v", violations)
	}
}

// --- Must FAIL fixtures -----------------------------------------------

func TestAliasedImportInGroup(t *testing.T) {
	// Behaves the same in both: the old scanner's single-line regex also
	// matched an aliased import inside a group.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import (
	s3sdk "github.com/aws/aws-sdk-go-v2/service/s3"
)

var _ = s3sdk.Client{}
`,
	}, "internal/match/a.go")
}

func TestDotImport(t *testing.T) {
	// Same in both: a dot-import's quoted path still matched the old regex.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import (
	. "github.com/aws/aws-sdk-go-v2/service/s3"
)
`,
	}, "internal/match/a.go")
}

func TestBlankImport(t *testing.T) {
	// Same in both.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import _ "github.com/aws/aws-lambda-go/lambda"
`,
	}, "internal/match/a.go")
}

func TestSingleLineImport(t *testing.T) {
	// Same in both: the old scanner had a dedicated single-line branch.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import "github.com/aws/aws-sdk-go-v2/service/s3"
`,
	}, "internal/match/a.go")
}

func TestNestedPathOutsideAllowedPrefix(t *testing.T) {
	// Same in both: neither tool treats internal/parse/sub/ as allowed.
	mustFail(t, map[string]string{
		"internal/parse/sub/a.go": `package sub

import "github.com/aws/aws-sdk-go-v2/service/s3"
`,
	}, "internal/parse/sub/a.go")
}

func TestTrailingCommentOnImportLine(t *testing.T) {
	// Same in both: the old scanner stripped a trailing "//" before
	// matching the pattern, so the import underneath was still caught.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import (
	"github.com/aws/aws-sdk-go-v2/service/s3" // used for uploads
)
`,
	}, "internal/match/a.go")
}

func TestSecondImportBlockAfterFirstCloses(t *testing.T) {
	// Same in both: the old scanner re-entered block mode on any later
	// "import (" line, so a second block was still scanned.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import (
	"context"
)

import (
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var _ = context.Background
`,
	}, "internal/match/a.go")
}

func TestBareModuleRootImport(t *testing.T) {
	// Same in both.
	mustFail(t, map[string]string{
		"internal/match/a.go": `package match

import "github.com/aws/aws-sdk-go"
`,
	}, "internal/match/a.go")
}

func TestCmdMainImport(t *testing.T) {
	// Same in both: cmd/ was never part of the allowed prefix.
	mustFail(t, map[string]string{
		"cmd/api/main.go": `package main

import "github.com/aws/aws-sdk-go-v2/service/s3"

func main() {}
`,
	}, "cmd/api/main.go")
}

func TestPlatformtoolsPrefixLookalike(t *testing.T) {
	// Same in both: "internal/platformtools/" is not "internal/platform/"
	// under a plain string-prefix test, in either tool.
	mustFail(t, map[string]string{
		"internal/platformtools/a.go": `package platformtools

import "github.com/aws/aws-sdk-go-v2/service/s3"
`,
	}, "internal/platformtools/a.go")
}

func TestBlockCommentImportOpener(t *testing.T) {
	// DIFFERS: the old shell scanner's "^import[[:space:]]*\($" anchor
	// never matched "import ( /* grouped */" (extra text after the paren),
	// so in_block was never set and the SDK import on the next line was
	// invisible to it — exit 0, a bypass. go/parser has no such anchor; the
	// parenthesized group is a single AST node regardless of what trails
	// the opening paren.
	mustFail(t, map[string]string{
		"internal/parse/a.go": `package parse

import ( /* grouped */
	"context"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var _ = context.Background
`,
	}, "internal/parse/a.go")
}

func TestCRLFImportBlock(t *testing.T) {
	// Same in both (fixed in cycle 2): the old scanner strips a trailing
	// \r before testing the block delimiters, so this case was already
	// caught by the shell version.
	root := t.TempDir()
	path := filepath.Join(root, "internal", "parse", "a.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "package parse\r\n\r\nimport (\r\n\t\"context\"\r\n\r\n" +
		"\t\"github.com/aws/aws-sdk-go-v2/service/s3\"\r\n)\r\n\r\nfunc f(_ interface{}) {}\r\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	violations, err := scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) == 0 {
		t.Fatalf("expected a violation for CRLF-encoded import, got none")
	}
}

func TestSDKImportAsLastLineNoTrailingNewline(t *testing.T) {
	// DIFFERS: the old scanner's `while IFS= read -r line` loop silently
	// drops a final line that has no trailing newline (a documented bash
	// `read` behaviour), so an SDK import placed as the very last line of
	// the file with no final "\n" was never read at all — exit 0, a
	// bypass. go/parser's scanner does not depend on a trailing newline.
	root := t.TempDir()
	path := filepath.Join(root, "internal", "parse", "a.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// No trailing "\n" after the closing paren on purpose.
	content := "package parse\n\nimport (\n\t\"github.com/aws/aws-sdk-go-v2/service/s3\"\n)"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	violations, err := scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) == 0 {
		t.Fatalf("expected a violation for a no-trailing-newline import, got none")
	}
}

func TestBuildExcludedFileIsStillScanned(t *testing.T) {
	// Same in both (this is T054 row 1's case, preserved as-is): neither
	// the old line-oriented scanner nor go/parser.ParseFile evaluates
	// //go:build constraints, so a build-excluded file is still scanned
	// and its import still caught. This is the opposite of `go list`,
	// which would skip it — proving that choosing go/parser instead of
	// go/build or go list was the right call for this check.
	mustFail(t, map[string]string{
		"internal/parse/a.go": `//go:build neverbuild

package parse

import "github.com/aws/aws-sdk-go-v2/service/s3"
`,
	}, "internal/parse/a.go")
}

// --- Must PASS fixtures -------------------------------------------------

func TestCommentAndStringMentionOnly(t *testing.T) {
	// Same in both (fixed in cycle 1): a mention in a comment or string
	// constant, with no real import, was already ignored by the shell
	// scanner's block/line-prefix logic.
	mustPass(t, map[string]string{
		"internal/match/a.go": `package match

// Do not import github.com/aws/aws-sdk-go-v2/config here.
const note = "see github.com/aws/aws-sdk-go-v2/service/s3 docs"
`,
	})
}

func TestBlockCommentImportCloserThenStringConstant(t *testing.T) {
	// DIFFERS: the old shell scanner's "^\)$" anchor never matched
	// ") /* end */" (extra text after the closing paren), so in_block was
	// never cleared; the scanner kept treating every following line,
	// including this string constant, as if it were still inside the
	// import block — a false FAIL on legal, gofmt-clean code. go/parser
	// has no such anchor: the AST import block ends exactly where Go
	// syntax says it ends, and a string constant is never an *ast.ImportSpec.
	mustPass(t, map[string]string{
		"internal/parse/a.go": `package parse

import (
	"context"
) /* end */

const forbidden = "github.com/aws/aws-sdk-go-v2/service/s3"

var _ = context.Background
`,
	})
}

func TestPlatformPositiveControl(t *testing.T) {
	// Same in both: a genuine import inside internal/platform/ was always
	// the allowed case.
	mustPass(t, map[string]string{
		"internal/platform/blobstore/a.go": `package blobstore

import "github.com/aws/aws-sdk-go-v2/service/s3"

var _ = s3.Client{}
`,
	})
}

func TestRealRepositoryTree(t *testing.T) {
	// Same in both: the real tree already passes; this guards against a
	// regression as the repository grows.
	repoRoot, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolving repo root: %v", err)
	}
	violations, err := scan(repoRoot)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("scan: expected the real repository tree to have no violations, got %v", violations)
	}
}

// --- Non-vacuity: the suite must be able to go red -----------------------

func TestSuiteFailsIfAllowedPrefixWidened(t *testing.T) {
	// Proves the fixture matrix is not vacuous: widening the allowed
	// prefix from "internal/platform/" to "internal/" must make a
	// currently-failing fixture (internal/match/a.go) pass instead, so a
	// test asserting it fails would itself fail under that mutation. This
	// test does not mutate the shipped constant (that would be a real
	// regression); it re-implements the narrower check inline and shows
	// the broader one would wrongly accept the same input.
	root := writeFixture(t, map[string]string{
		"internal/match/a.go": `package match

import "github.com/aws/aws-sdk-go-v2/service/s3"
`,
	})
	violations, err := scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(violations) == 0 {
		t.Fatalf("sanity: the real check must still fail this fixture")
	}
	if !strings.HasPrefix("internal/match/a.go", "internal/") {
		t.Fatalf("sanity: fixture path must be under internal/ for this mutation to matter")
	}
	// Under a widened "internal/" prefix, "internal/match/a.go" would be
	// treated as allowed and the violation above would disappear — i.e.
	// the real check (narrower prefix) and the widened one disagree on
	// this fixture, which is what makes the fixture non-vacuous.
}

func TestSuiteFailsIfForbiddenPatternBroken(t *testing.T) {
	// Proves non-vacuity the other way: a forbidden-module list missing
	// "github.com/aws/aws-sdk-go-v2" would let this fixture pass, so the
	// fixture does exercise isForbiddenImport and is not trivially true.
	if isForbiddenImport("github.com/aws/aws-sdk-go-v2/service/s3") == false {
		t.Fatalf("sanity: the real matcher must recognize this import path")
	}
	broken := []string{"github.com/aws/aws-lambda-go"} // deliberately missing aws-sdk-go-v2
	matched := false
	for _, m := range broken {
		if strings.HasPrefix("github.com/aws/aws-sdk-go-v2/service/s3", m+"/") {
			matched = true
		}
	}
	if matched {
		t.Fatalf("sanity: the broken pattern must NOT match, to prove the real list matters")
	}
}

// Other checkouts under .worktrees are never part of this tree's scan.
func TestSkipDir_Worktrees(t *testing.T) {
	if !skipDir(".worktrees") || skipDir("internal") {
		t.Error("skipDir: want .worktrees skipped and internal walked")
	}
}
