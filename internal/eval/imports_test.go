package main

import (
	"go/parser"
	"go/token"
	"path/filepath"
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
