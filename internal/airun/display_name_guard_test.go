package airun_test

import (
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// Privacy tier (FULL): the person's sign-in name is for the menu and the export only. The F12 and F22 prompt
// builders, the OpenRouter client, the traces, the MCP server and the admin routes take only profile and CV content
// (or ids); none of them may so much as mention the name field. Any new file that does must be added here on purpose.
func TestDisplayNameIsReadOnlyWhereTheMenuAndExportNeedIt(t *testing.T) {
	allowed := map[string]bool{
		"auth/seams.go":            true, // Claims.Name
		"auth/identity.go":         true, // Identity.DisplayName, redacted
		"auth/displayname.go":      true, // the cleaner
		"auth/middleware.go":       true, // claims -> session identity
		"auth/dev.go":              true, // the dev user's name
		"auth/cognito/verifier.go": true, // reads the claim
		"httpapi/me.go":            true, // GET /v1/me and settings
		"httpapi/account.go":       true, // the export
		"httpapi/openapi.gen.go":   true, // generated Session type
	}

	root := filepath.Join("..") // internal/

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}

		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)

		src, readErr := os.ReadFile(path) //nolint:gosec // path comes from walking this repository's own internal/ tree
		if readErr != nil {
			return readErr
		}

		if strings.Contains(string(src), "DisplayName") && !allowed[rel] {
			t.Errorf("%s mentions DisplayName: the sign-in name must not reach it", rel)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Privacy tier (FULL): the cleaned name rides on auth.Claims.Name. Only the auth package (middleware, dev login) and
// its Cognito verifier may read or set that field; the type checker finds every other use, by any variable name.
func TestClaimsNameIsOnlyUsedInsideAuth(t *testing.T) {
	const module = "github.com/JorgeBoscan/techlatam/"

	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   filepath.Join("..", ".."),
		Tests: false,
	}, module+"internal/...", module+"cmd/...")
	if err != nil {
		t.Fatal(err)
	}

	var field types.Object

	for _, p := range pkgs {
		if p.PkgPath == module+"internal/auth" {
			if obj, ok := p.Types.Scope().Lookup("Claims").(*types.TypeName); ok {
				field, _, _ = types.LookupFieldOrMethod(obj.Type(), false, p.Types, "Name")
			}
		}
	}

	if field == nil {
		t.Fatal("auth.Claims.Name not found: the guard has lost its target")
	}

	for _, p := range pkgs {
		if p.PkgPath == module+"internal/auth" || p.PkgPath == module+"internal/auth/cognito" {
			continue
		}

		for id, obj := range p.TypesInfo.Uses {
			if obj == field {
				t.Errorf("%s: %s uses auth.Claims.Name outside internal/auth", p.PkgPath, p.Fset.Position(id.Pos()))
			}
		}
	}
}
