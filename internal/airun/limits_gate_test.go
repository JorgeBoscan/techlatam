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
// Policy.For(...) call and copying the role into the struct field of the same name (an `Admin:` key in a literal).
func TestNoRoleCheckInAIRunOutsideLimits(t *testing.T) {
	var found []string

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		found = append(found, roleReads(t, path, nil)...)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range found {
		t.Errorf("%s reads .Admin outside limits.Policy.For: take the decision from internal/limits", f)
	}
}

// roleReads lists where the file reads .Admin outside the two allowed forms; src is the source, or nil to read path.
func roleReads(t *testing.T, path string, src any) []string {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, src, 0)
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
			if key, ok := v.Key.(*ast.Ident); ok && key.Name == "Admin" {
				allowed[v.Value] = true
			}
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

// The check itself: it passes the two allowed forms and fails every other read of the flag, including a copy into a
// differently named key (a way to carry the role to a check somewhere else).
func TestRoleReadsFindsOnlyTheForbiddenForms(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"a plain check", "func f(user User) { if user.Admin { return } }", 1},
		{"a negated check", "func f(user User) { if !user.Admin { return } }", 1},
		{"an assignment", "func f(user User) { skip := user.Admin; _ = skip }", 1},
		{"a copy under another key", "func f(user User) { _ = T{skip: user.Admin} }", 1},
		{"the limits policy argument", "func f(user User) { _ = policy.For(user.Admin) }", 0},
		{"the Admin key", "func f(id Identity) { _ = User{Admin: id.Admin} }", 0},
		{"no role at all", "func f(user User) { _ = user.ID }", 0},
	} {
		src := "package x\n" + tc.body

		if got := roleReads(t, "planted.go", src); len(got) != tc.want {
			t.Errorf("%s: %d reads found %v, want %d", tc.name, len(got), got, tc.want)
		}
	}
}
