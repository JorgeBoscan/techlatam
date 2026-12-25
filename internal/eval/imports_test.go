package main

import (
	"context"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// C-001: no AI and no AWS in this package. The platform adapters are the only code allowed to import an AWS SDK,
// so importing one of them is refused too.
func TestNoAIOrAWSImports(t *testing.T) {
	banned := []string{"aws", "anthropic", "openai", "genai", "bedrock", "langchain", "llm", "internal/platform"}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files found: %v", err)
	}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			for _, word := range banned {
				if strings.Contains(strings.ToLower(path), word) {
					t.Errorf("%s imports %q, which looks like AI or AWS", file, path)
				}
			}
		}
	}
}

// C-001, whole tree: `make eval` and the gate replay committed recordings and never reach a provider, the network, AWS
// or the platform adapters, however indirectly. The full import tree of ./internal/eval/... holds none of them.
//
// net/http is the standard library's, so the check is who imports it: only the packages listed here do, and none of
// them makes a request from the eval (internal/fx reads the one configured ECB file, and only when asked to).
func TestImportTreeHasNoNetworkPlatformOrAWS(t *testing.T) {
	const module = "github.com/JorgeBoscan/techlatam/"
	allowedHTTP := map[string]bool{module + "internal/fx": true}
	allowedAIRun := map[string]bool{module + "internal/airun/rankout": true}
	bannedParts := []string{
		"/internal/platform",
		"openrouter",
		"aws-sdk",
		"github.com/aws/",
		"/internal/httpapi",
		"/internal/settings",
	}

	format := `{{.ImportPath}}|{{join .Imports " "}}`
	out, err := exec.CommandContext(context.Background(), "go", "list", "-deps", "-f", format, "./...").
		Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	checked := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, imports, _ := strings.Cut(line, "|")
		checked++
		for _, word := range bannedParts {
			if strings.Contains(pkg, word) {
				t.Errorf("the import tree holds %s (banned: %q)", pkg, word)
			}
		}
		if strings.HasPrefix(pkg, module+"internal/airun") && !allowedAIRun[pkg] {
			t.Errorf("the import tree holds %s: only internal/airun/rankout may be imported from the AI run", pkg)
		}
		if slices.Contains(strings.Fields(imports), "net/http") && !allowedHTTP[pkg] {
			t.Errorf("%s imports net/http and is not on the list of packages the eval may reach", pkg)
		}
	}
	if checked < 50 {
		t.Fatalf("go list gave %d packages: the check did not run on the real tree", checked)
	}
}
