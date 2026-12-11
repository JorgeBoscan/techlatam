package deploy_test

// The "+ aws ..." lines in the deploy log are what the maintainer copies for
// the real-tool exclude check. Pasted into bash or zsh they must pass the same
// arguments the script passed: `--exclude *.js` unquoted would not in zsh.

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestUploadLogLinesPasteBackAsTheSameArguments(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	e.writeBuild(sampleBuild("v1"))
	r := e.uploadDefault()
	mustPass(t, r)
	var lines []string
	for _, l := range strings.Split(r.Out, "\n") {
		if strings.HasPrefix(l, "+ aws ") {
			lines = append(lines, strings.TrimPrefix(l, "+ "))
		}
	}
	calls := e.calls()
	if len(lines) == 0 || len(lines) != len(calls) {
		t.Fatalf("%d log lines for %d aws calls", len(lines), len(calls))
	}
	// The copies of step 4 run eight at a time, so a log line may not sit at the same place as its call:
	// each line must give the arguments of some call, and every call must be given by a line.
	given := map[string]int{}
	for _, c := range calls {
		given[strings.Join(c.Args, "\n")+"\n"]++
	}
	// An `aws` that prints each argument it gets on a line of its own.
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "aws"), "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done\n", 0o700)
	for _, sh := range shells() {
		if sh.name == "zsh pasted" {
			continue // the block here is one line, so the plain script run says the same
		}
		t.Run(sh.name, func(t *testing.T) {
			t.Parallel()
			for i, line := range lines {
				t.Run(strconv.Itoa(i+1), func(t *testing.T) {
					t.Parallel()
					got, ok := sh.run(t, line, bin, map[string]string{})
					if !ok {
						t.Skip(sh.name + " is not installed")
					}
					mustPass(t, got)
					if given[got.Out] == 0 {
						t.Errorf("line %d pasted into %s gave arguments no aws call had\nline: %s\ngot:  %q",
							i+1, sh.name, line, got.Out)
					}
				})
			}
		})
	}
}
