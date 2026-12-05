// The settings gate (v0-09 SC-006 support): collection reads its data from the
// active settings set and from nowhere else. These tests read the source, so a
// loader that goes back to a data folder fails here at once.
package ingest_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// oldLayoutOwner is the one package that may still name the old files.
const oldLayoutOwner = "internal/datafile/"

// repoRoot is the repository root, seen from internal/ingest.
const repoRoot = "../.."

// fileReadGuarded are the packages that must read nothing from disk: their data
// comes from an fs.FS the caller hands over (a settings set's Set.FS()).
var fileReadGuarded = []string{"internal/ingest", "internal/source", "internal/geo", "internal/parse"}

// fileReadAllowed lists the production files that may call os.ReadFile or os.Open
// in a guarded package, each with its reason.
var fileReadAllowed = map[string]string{
	// A test harness importable by adapter tests only (no production code imports it). It reads recorded
	// fixtures from the repository, never curated data.
	"internal/source/sourcetest/sourcetest.go": "reads recorded fixtures for adapter tests",
}

// oldLayoutFiles are the files of the layout before settings. Only internal/datafile may still name them,
// because its tables and Validate still list them until their removal; nothing may read them.
var oldLayoutFiles = []string{"companies/seed.yaml", "sources/limits.yaml"}

// oldLayoutNamed lists the other production files whose string literals still name an old file, each with its
// reason. A literal is not a read: this list is about the name, TestCollectionSetupNeverOpensTheOldLayoutFiles
// about reads.
var oldLayoutNamed = map[string]string{
	// An error message that says where a source is configured. upsert.go belongs to WP07, which rewrites it
	// for the settings set; this WP may not touch it.
	"internal/ingest/upsert.go": "error message text only",
}

// forbidOldFS fails the test on any Open of an old-layout file.
type forbidOldFS struct {
	report func(format string, args ...any)
	base   fs.FS
}

// productionFiles parses every non-test Go file under cmd/ and internal/, keyed by its path from the repository root.
func productionFiles(t *testing.T) map[string]*ast.File {
	t.Helper()
	files := map[string]*ast.File{}
	for _, root := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, root), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(repoRoot, p)
			f, parseErr := parser.ParseFile(token.NewFileSet(), p, nil, 0) // no comments: only code counts
			if parseErr != nil {
				return parseErr
			}
			files[filepath.ToSlash(rel)] = f
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) < 50 {
		t.Fatalf("found only %d production files: the walk is broken, so the gate would pass for nothing", len(files))
	}
	return files
}

// stringLiterals lists the string literals of f.
func stringLiterals(f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil {
				out = append(out, s)
			}
		}
		return true
	})
	return out
}

// No program reads a data-folder setting any more.
func TestGate_NoDataFolderSetting(t *testing.T) {
	const name = "DATA" + "_DIR" // this file is the one place the name appears in Go source
	for p, f := range productionFiles(t) {
		for _, s := range stringLiterals(f) {
			if strings.Contains(s, name) {
				t.Errorf("%s names %s: collection reads the active settings set, not a data folder", p, name)
			}
		}
	}
	if slices.Contains(config.Keys(), name) {
		t.Errorf("config still reads %s", name)
	}
}

// The guarded packages call neither os.ReadFile nor os.Open.
func TestGate_GuardedPackagesReadNoFiles(t *testing.T) {
	checked := 0
	for p, f := range productionFiles(t) {
		guarded := slices.ContainsFunc(fileReadGuarded, func(dir string) bool { return strings.HasPrefix(p, dir+"/") })
		if !guarded {
			continue
		}
		checked++
		if _, ok := fileReadAllowed[p]; ok {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "os" &&
				(sel.Sel.Name == "ReadFile" || sel.Sel.Name == "Open") {
				t.Errorf("%s calls os.%s: read from the fs.FS the caller passes instead", p, sel.Sel.Name)
			}
			return true
		})
	}
	if checked < 20 {
		t.Fatalf("checked only %d files in the guarded packages", checked)
	}
	for p := range fileReadAllowed {
		if _, err := os.Stat(filepath.Join(repoRoot, p)); err != nil {
			t.Errorf("allowlisted %s does not exist: remove the entry", p)
		}
	}
}

// Nothing outside internal/datafile names the old layout's files.
func TestGate_OldLayoutFilesAreNeverNamed(t *testing.T) {
	for p, f := range productionFiles(t) {
		if _, ok := oldLayoutNamed[p]; ok || strings.HasPrefix(p, oldLayoutOwner) {
			continue
		}
		for _, s := range stringLiterals(f) {
			for _, old := range oldLayoutFiles {
				if strings.Contains(s, old) {
					t.Errorf("%s names %s: nothing reads the old layout", p, old)
				}
			}
		}
	}
}

func (f forbidOldFS) Open(name string) (fs.File, error) {
	if slices.Contains(oldLayoutFiles, name) {
		f.report("a loader opened %s, a file of the old layout", name)
	}
	return f.base.Open(name)
}

// The collection setup (the rules, the places, the limits) reads nothing of the old layout. settings.Load itself
// still opens both files, because datafile.Validate lists them in SchemaByPath (internal/datafile/datafile.go)
// and reports them missing otherwise; that is why they are in the set. Everything built from the set after that
// goes through Set.FS() or the set's own fields, which this test watches.
func TestCollectionSetupNeverOpensTheOldLayoutFiles(t *testing.T) {
	set, _ := runFixtureSet(t, "- name: Acme\n  source: greenhouse\n  board: acme-gh\n", runGreenhouseOnlyLimitsYAML)
	watched := forbidOldFS{report: t.Errorf, base: set.FS()}

	if _, err := parse.Load(watched); err != nil {
		t.Errorf("parse.Load: %v", err)
	}
	if _, err := geo.Load(watched); err != nil {
		t.Errorf("geo.Load: %v", err)
	}
	if _, err := source.LimitsFrom(set); err != nil {
		t.Errorf("LimitsFrom: %v", err)
	}
	// The control: the watcher does see an open of an old file, so silence above means something.
	reported := false
	probe := forbidOldFS{
		report: func(string, ...any) { reported = true },
		base:   fstest.MapFS{"sources/limits.yaml": {}},
	}
	_, _ = probe.Open("sources/limits.yaml")
	if !reported {
		t.Error("control: opening an old-layout file was not reported")
	}
}
