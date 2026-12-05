package parse_test

import (
	"encoding/base64"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func TestRedFlagWithInvalidUTF8IsPlainText(t *testing.T) {
	flags := `- {phrase: !!binary //79, lang: en, reason: r}` + "\n" // bytes FF FE FD, not UTF-8
	p := load(t, "[]", flags)
	want := parse.FlagID("en", "\xff\xfe\xfd")
	for _, text := range []string{"see \xff\xfe\xfd here", "a\xff\xff\xffb", "a\ufffd\ufffd\ufffdb"} {
		got := flagIDs(p.Parse(parse.Input{Title: "t", Text: text}))
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q: red flags = %v, want [%s]", text, got, want)
		}
	}
	if got := p.Parse(parse.Input{Text: "plain text"}).RedFlags; len(got) != 0 {
		t.Errorf("a plain text matched: %v", got)
	}
}

// yamlString is a YAML scalar for s: bytes that are not UTF-8 go through !!binary.
func yamlString(s string) string {
	return "!!binary " + base64.StdEncoding.EncodeToString([]byte(s))
}

// junk draws a short string from pieces that include invalid UTF-8.
func junk(r *rand.Rand, pieces []string) string {
	var b strings.Builder
	for range 1 + r.IntN(3) {
		b.WriteString(pieces[r.IntN(len(pieces))])
	}
	return b.String()
}

// TestParseNeverPanicsOnALoadedFile writes generated files with invalid UTF-8
// in every string. Load may refuse a file, naming it and the entry; a file it
// accepts must parse any job without panicking.
func TestParseNeverPanicsOnALoadedFile(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5)) //nolint:gosec // deterministic test data, not security
	bad := []string{"\xff", "\xfe\xfd", "\xc3", "\xe2\x82", "(", "[", "a\xffb"}
	good := []string{"remote", "(?i)lead", "senior", "x", "\\bhybrid\\b", "US only", " "}
	pieces := append(append([]string{}, bad...), good...)
	texts := []string{"", "lead remote hybrid", "a\xffb \xc3 US only", "\xff\xfe\xfd senior", "senior \xe2\x82"}
	loaded, refused := 0, 0
	for i := range 80 {
		patterns := good
		if r.IntN(4) == 0 {
			patterns = pieces
		}
		var rules, flags strings.Builder
		for range 1 + r.IntN(4) {
			fmt.Fprintf(
				&rules,
				"- {kind: %s, lang: en, pattern: %s, output: %s}\n",
				[]string{"work_mode", "seniority", "skills"}[r.IntN(3)],
				yamlString(
					junk(r, patterns),
				),
				yamlString(junk(r, []string{"remote", "senior", "unknown", " ", "\xff"})),
			)
			fmt.Fprintf(
				&flags,
				"- {phrase: %s, lang: es, reason: %s}\n",
				yamlString(junk(r, pieces)),
				yamlString(junk(r, pieces)),
			)
		}
		p, err := parse.Load(os.DirFS(writeData(t, rules.String(), flags.String())))
		if err != nil {
			refused++
			if !strings.Contains(err.Error(), "parsing/") || !strings.Contains(err.Error(), "entry") {
				// Refusing is allowed; naming nothing is not (schema errors name entry too).
				t.Errorf("file %d: refused without a file and entry: %v", i, err)
			}
			continue
		}
		loaded++
		for _, s := range texts {
			func() {
				defer func() {
					if v := recover(); v != nil {
						t.Errorf(
							"file %d: Parse panicked on %q: %v\nrules:\n%sflags:\n%s",
							i,
							s,
							v,
							rules.String(),
							flags.String(),
						)
					}
				}()
				validate(t, p.Parse(parse.Input{Title: s, Text: s, WorkMode: s}))
			}()
		}
	}
	if loaded < 10 || refused < 10 {
		t.Errorf("weak generator: %d files loaded, %d refused", loaded, refused)
	}
}
