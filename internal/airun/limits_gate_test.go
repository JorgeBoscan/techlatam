package airun

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Admins skip per-user limits only through the single limits policy (AGENTS.md, ARCHITECTURE §16). So nothing under
// internal/airun may read a role (.Admin) for its own decision: the only reads allowed are the argument of a
// Policy.For(...) call and copying the role into a struct literal (Admin: id.Admin).
func TestNoRoleCheckInAIRunOutsideLimits(t *testing.T) {
	var found []string

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		found = append(found, roleReads(t, path)...)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range found {
		t.Errorf("%s reads .Admin outside limits.Policy.For: take the decision from internal/limits", f)
	}
}

func roleReads(t *testing.T, path string) []string {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	allowed := map[ast.Node]bool{}

	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "For" {
				for _, a := range v.Args {
					allowed[a] = true
				}
			}
		case *ast.KeyValueExpr:
			allowed[v.Value] = true
		}

		return true
	})

	var out []string

	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Admin" && !allowed[sel] {
			out = append(out, fset.Position(sel.Pos()).String())
		}

		return true
	})

	return out
}
