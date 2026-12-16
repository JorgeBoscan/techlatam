package pass

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// rulesFields are the Deps fields that carry the parsing and eligibility rules.
var rulesFields = []string{"Parser", "Gazetteer", "Evaluator"}

// sources parses this command's own source files, not its tests.
func sources(t *testing.T) []*ast.File {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var parsed []*ast.File
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	return parsed
}

// depsLiterals finds every ingest.Deps{...} literal in this command's own source (not its tests), as field name
// to expression. The values cannot be compared while geo.Current is Unknown, so the source itself is checked.
func depsLiterals(t *testing.T) []map[string]ast.Expr {
	t.Helper()
	var found []map[string]ast.Expr
	for _, f := range sources(t) {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isSelector(lit.Type, "ingest", "Deps") {
				return true
			}
			fields := map[string]ast.Expr{}
			for _, elt := range lit.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok {
						fields[key.Name] = kv.Value
					}
				}
			}
			if len(fields) > 0 { // ingest.Deps{} is the empty value an error path returns
				found = append(found, fields)
			}
			return true
		})
	}
	return found
}

// assignedAfterwards lists the rules' fields that the command's source assigns to outside a literal
// (deps.Evaluator = ...), which would replace what the literal set.
func assignedAfterwards(t *testing.T) []string {
	t.Helper()
	var found []string
	for _, f := range sources(t) {
		ast.Inspect(f, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, lhs := range assign.Lhs {
				if sel, ok := lhs.(*ast.SelectorExpr); ok && slices.Contains(rulesFields, sel.Sel.Name) {
					found = append(found, sel.Sel.Name)
				}
			}
			return true
		})
	}
	return found
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg && sel.Sel.Name == name
}

// The real command reads jobs with the rules: a parser and places that are set, and geo.Current() as the evaluator
// and nothing else, so that the maintainer's rules take effect the day they are registered.
func TestCommandUsesTheRules(t *testing.T) {
	literals := depsLiterals(t)
	if len(literals) == 0 {
		t.Fatal("no ingest.Deps literal in the command")
	}
	for _, fields := range literals {
		for _, name := range []string{"Parser", "Gazetteer"} {
			if id, ok := fields[name].(*ast.Ident); !ok || id.Name == "nil" {
				t.Errorf("Deps.%s is missing or nil", name)
			}
		}
		call, ok := fields["Evaluator"].(*ast.CallExpr)
		if !ok || !isSelector(call.Fun, "geo", "Current") || len(call.Args) != 0 {
			t.Error("Deps.Evaluator must be exactly geo.Current()")
		}
	}
	if fields := assignedAfterwards(t); len(fields) > 0 {
		t.Errorf("the command assigns %v after the literal, which can replace the rules", fields)
	}
}

func TestPrintSummary_ShowsCrashedAndUnsaved(t *testing.T) {
	var out bytes.Buffer
	printSummary(&out, ingest.RunResult{Sources: []ingest.SourceOutcome{
		{Source: "lever", Outcome: "partial", Returned: 9, Stored: 5, Updated: 1, Rejected: 2, Crashed: 7, Unsaved: 3},
	}})
	for _, want := range []string{"crashed=7", "unsaved=3", "returned=9", "rejected=2"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("summary %q lacks %q", out.String(), want)
		}
	}
}

func TestCheckLoaded_RefusesAMissingParserOrPlaces(t *testing.T) {
	if err := checkLoaded(nil, nil); err == nil {
		t.Error("a nil parser and gazetteer were accepted")
	}
	p, g, err := loadParsing(os.DirFS("../../../data-sample"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkLoaded(p, g); err != nil {
		t.Errorf("a loaded parser and gazetteer were refused: %v", err)
	}
	if err := checkLoaded(p, nil); err == nil {
		t.Error("a nil gazetteer was accepted")
	}
	if err := checkLoaded(nil, g); err == nil {
		t.Error("a nil parser was accepted")
	}
}
