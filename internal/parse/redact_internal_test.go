package parse

import (
	"bytes"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const marker = "ZZQMARKERQZZ"

// exempt types hold only the published features, a source's own salary fields,
// or nothing at all. Every other type in the package can hold a rule pattern, a
// red-flag phrase or job text, and must be a key of protectedValues.
var exempt = []string{
	"Features", "Field", "Salary", "RedFlag", "SalaryFact", "hidden", "Settings",
	"Skills", "Language", "HiringModel", "TZWindow", // canonical values from the data, never matched text
}

// protectedValues has one value per type that can hold private text, keyed by
// the type's name, with the marker in every field.
func protectedValues(t *testing.T) map[string]any {
	t.Helper()
	pat, err := newPattern("(?i)" + marker)
	if err != nil {
		t.Fatal(err)
	}
	pat.must = [][]string{{marker}}
	hs := newHaystack(marker)
	r := rule{id: marker, pat: pat, output: marker, level: marker}
	voc := vocabulary{skills: []string{marker}, aliases: []aliasEntry{{alias: marker, target: marker}}}
	index := newSkillIndex(voc)
	f := flag{id: marker, lang: marker, pat: pat}
	c := &compiled{
		workModeRules: []rule{r}, seniorityRules: []rule{r}, flags: []flag{f}, skills: index,
		kinds: map[string][]rule{kindLanguage: {r}},
	}
	return map[string]any{
		"pattern":    pat,
		"reach":      reach{bounded: 1, free: []rune(marker), ok: true},
		"vocabulary": voc,
		"aliasEntry": voc.aliases[0],
		"skillIndex": index,
		"skillTerm":  index.byFirst[foldR('Z')][0],
		"skillHit":   skillHit{canonical: marker, id: marker},
		"rule":       r,
		"flag":       f,
		"haystack":   hs,
		"document":   document{title: hs, text: hs},
		"ruleEntry":  ruleEntry{Kind: marker, Lang: marker, Pattern: marker, Output: marker, Level: marker},
		"flagEntry":  flagEntry{Phrase: marker, Lang: marker, Reason: marker},
		"compiled":   *c,
		"Input":      Input{Title: marker, Text: marker, WorkMode: marker, Salary: &SalaryFact{Currency: marker}},
		"Parser":     Parser{version: "v1", rules: func() *compiled { return c }},
	}
}

// shapes are the ways a value reaches a printer: itself, a pointer to it, in a
// slice, and in an exported field.
func shapes(v any) map[string]any {
	ptr := reflect.New(reflect.TypeOf(v))
	ptr.Elem().Set(reflect.ValueOf(v))
	return map[string]any{
		"value":   v,
		"pointer": ptr.Interface(),
		"slice":   []any{v},
		"field":   struct{ V any }{v},
	}
}

func leaks(s string) bool {
	up := strings.ToUpper(s)
	return strings.Contains(up, marker) || strings.Contains(up, strings.ToUpper(hex.EncodeToString([]byte(marker))))
}

// printed runs x through every printer the package's types might meet.
func printed(x any) map[string]string {
	out := map[string]string{}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		out["fmt "+verb] = fmt.Sprintf(verb, x)
	}
	raw, err := json.Marshal(x)
	out["json"] = string(raw)
	if err != nil {
		out["json error"] = err.Error()
	}
	var buf bytes.Buffer
	if err = gob.NewEncoder(&buf).Encode(x); err != nil {
		out["gob error"] = err.Error()
	}
	out["gob"] = buf.String()
	for name, h := range map[string]func(*bytes.Buffer) slog.Handler{
		"slog json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
		"slog text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
	} {
		var b bytes.Buffer
		slog.New(h(&b)).Info("x", "v", x, slog.Any("w", x))
		out[name] = b.String()
	}
	return out
}

// Every type that holds a pattern, a phrase or job text prints nothing of it,
// so a stray %v, log field or JSON dump cannot leak it.
func TestPrivateTypesPrintNothingPrivate(t *testing.T) {
	for name, v := range protectedValues(t) {
		for shape, x := range shapes(v) {
			for how, got := range printed(x) {
				if leaks(got) {
					t.Errorf("%s as %s through %s shows private text: %s", name, shape, how, got)
				}
			}
		}
	}
}

// declaredTypes reads every type name from the package source, not the tests.
func declaredTypes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range slices.DeleteFunc(files, func(f string) bool { return strings.HasSuffix(f, "_test.go") }) {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok {
				names = append(names, ts.Name.Name)
			}
			return true
		})
	}
	return names
}

// A type added to the package must be listed in protectedValues, or in exempt
// because it holds nothing private. Both lists are checked against the source.
func TestEveryTypeIsCoveredByThePrivacyTest(t *testing.T) {
	declared := declaredTypes(t)
	covered := slices.Concat(exempt, slices.Collect(maps.Keys(protectedValues(t))))
	for _, name := range declared {
		if !slices.Contains(covered, name) {
			t.Errorf("type %s is neither protected nor exempt in the privacy test", name)
		}
	}
	for _, name := range covered {
		if !slices.Contains(declared, name) {
			t.Errorf("the privacy test lists %s, which is not declared", name)
		}
	}
}

// Entries that differ only in an invalid UTF-8 byte, or in a byte against its
// U+FFFD, are different content and must give different versions.
func TestVersionTellsInvalidBytesApart(t *testing.T) {
	phrase := func(s string) string { return version(nil, []flagEntry{{Phrase: s}}, vocabulary{}) }
	pattern := func(s string) string { return version([]ruleEntry{{Pattern: s}}, nil, vocabulary{}) }
	if phrase("a.b\xff") == phrase("a.b\xfe") || pattern("a.b\xff") == pattern("a.b\xfe") {
		t.Error("two different invalid bytes share a version")
	}
	if phrase("a.b\xff") == phrase("a.b�") || pattern("a.b\xff") == pattern("a.b�") {
		t.Error("an invalid byte and U+FFFD share a version")
	}
	if phrase("a.b\xff") == pattern("a.b�") {
		t.Error("a plain-text phrase and a pattern share a version")
	}
}
