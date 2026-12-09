// Tests for the deploy scripts and the files that call them. The scripts are
// bash and run here under /bin/bash (3.2 on macOS, so a bashism that 3.2 does
// not know fails on a developer's machine, not first in a deploy). No test
// calls AWS: `aws` is the fake in fakeaws_test.go, and PATH holds only that
// and the system folders, so a real `aws` is out of reach.
package deploy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	testBucket       = "tl-test-site"
	testDistribution = "E2TESTDIST"
	cacheStatic      = "public, max-age=31536000, immutable"
	cacheNone        = "no-cache"
	htmlType         = "text/html; charset=utf-8"
)

type result struct {
	Out, Err string
	Code     int
	Elapsed  time.Duration
}

// awsEnv is one pretend bucket, one fake `aws` on PATH and one build folder.
type awsEnv struct {
	t     testing.TB
	state string
	bin   string
	build string
}

func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeStateEnv); dir != "" {
		os.Exit(fakeAwsMain(dir, os.Args[1:]))
	}
	flag.Parse()
	raiseParallel()
	os.Exit(m.Run())
}

// raiseParallel lets many parallel tests run at once. Most of this package's
// time is spent waiting: the check script's tests run it for several seconds
// against a service that stays down, so a run that limits itself to GOMAXPROCS
// parallel tests (2 on a small CI machine) takes minutes for no work. An
// explicit -parallel is left as given.
func raiseParallel() {
	given := false
	flag.Visit(func(f *flag.Flag) { given = given || f.Name == "test.parallel" })
	if !given {
		if err := flag.Set("test.parallel", "48"); err != nil {
			panic(err)
		}
	}
}

// repoRoot is the folder two levels above this package.
func repoRoot(t testing.TB) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

// runBash runs `/bin/bash script args...` with a clean environment: only the
// variables in env, and a PATH of the given folders then /usr/bin and /bin.
func runBash(t testing.TB, pathFirst string, env map[string]string, script string, args ...string) result {
	t.Helper()
	return runCmd(t, "/bin/bash", "", pathFirst, env, append([]string{script}, args...)...)
}

// runCmd runs a shell (or any program) with a clean environment, giving it
// stdin as its input when that is not empty.
func runCmd(t testing.TB, program, stdin, pathFirst string, env map[string]string, argv ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, argv...)
	cmd.WaitDelay = 3 * time.Second // a child that outlives bash must not hold the test
	cmd.Dir = repoRoot(t)
	path := "/usr/bin:/bin"
	if pathFirst != "" {
		path = pathFirst + ":" + path
	}
	cmd.Env = []string{"PATH=" + path, "HOME=" + t.TempDir(), "LC_ALL=C"}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	res := result{Out: stdout.String(), Err: stderr.String(), Elapsed: time.Since(start)}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		res.Code = exit.ExitCode()
	case err != nil:
		t.Fatalf("could not run %s: %v", argv, err)
	}
	return res
}

func newAwsEnv(t testing.TB) *awsEnv {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e := &awsEnv{t: t, state: t.TempDir(), bin: t.TempDir(), build: filepath.Join(t.TempDir(), "out")}
	wrapper := "#!/bin/sh\n" + fakeStateEnv + "='" + e.state + "' exec '" + exe + "' \"$@\"\n"
	writeFile(t, filepath.Join(e.bin, "aws"), wrapper, 0o700)
	e.setConfig(fakeConfig{Bucket: testBucket, Distribution: testDistribution})
	return e
}

func (e *awsEnv) setConfig(c fakeConfig) {
	e.t.Helper()
	writeJSON(filepath.Join(e.state, "config.json"), c)
}

// resetLogs forgets the calls and events of earlier runs, keeping the bucket.
func (e *awsEnv) resetLogs() {
	e.t.Helper()
	for _, f := range []string{"calls.jsonl", "events.jsonl"} {
		if err := os.Remove(filepath.Join(e.state, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			e.t.Fatal(err)
		}
	}
}

func (e *awsEnv) setBucket(objs map[string]object) {
	e.t.Helper()
	writeJSON(filepath.Join(e.state, "bucket.json"), objs)
}

func (e *awsEnv) bucket() map[string]object {
	e.t.Helper()
	b := map[string]object{}
	readJSON(filepath.Join(e.state, "bucket.json"), &b)
	return b
}

func (e *awsEnv) events() []event {
	e.t.Helper()
	lines := readLines(filepath.Join(e.state, "events.jsonl"))
	out := make([]event, 0, len(lines))
	for _, line := range lines {
		var ev event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, ev)
	}
	return out
}

func (e *awsEnv) calls() []callRecord {
	e.t.Helper()
	lines := readLines(filepath.Join(e.state, "calls.jsonl"))
	out := make([]callRecord, 0, len(lines))
	for _, line := range lines {
		var c callRecord
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// run starts the upload script the way the workflows do.
func (e *awsEnv) upload(args ...string) result {
	e.t.Helper()
	return runBash(e.t, e.bin, nil, filepath.Join(repoRoot(e.t), "scripts/deploy/upload-site.sh"), args...)
}

func (e *awsEnv) uploadDefault() result {
	e.t.Helper()
	return e.upload(e.build, testBucket, testDistribution)
}

// writeTree writes files (path -> content) under root, creating folders.
func writeTree(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// sampleBuild has the shapes of the real export (see TestUploadRealBuild):
// pages that share a name with a folder, text payloads, one script without a
// content hash, hashed files, a file with no extension and odd characters.
func sampleBuild(version string) map[string]string {
	files := map[string]string{
		"index.html":                           "home " + version,
		"index.txt":                            "home payload " + version,
		"404.html":                             "not found " + version,
		"_not-found.html":                      "internal not found " + version,
		"_not-found.txt":                       "internal payload",
		"_not-found/__next._tree.txt":          "tree",
		"theme-init.js":                        "theme " + version,
		"sitemap.xml":                          "<urlset/>",
		"robots.txt":                           "User-agent: *",
		"third-party/google/google-g.svg":      "<svg/>",
		"third-party/google/.gitkeep":          "",
		"third-party/vendor.js":                "vendor",
		"_next/static/chunks/app-1.js":         "chunk",
		"_next/static/inline/abc123.js":        "inline " + version,
		"_next/static/css/site-1.css":          "css",
		"_next/static/BUILD/_buildManifest.js": "manifest",
		"_next/BUILD.json":                     "{}",
		"en/opengraph-image-abc":               "png",
	}
	for _, lang := range []string{"en", "es", "pt"} {
		files[lang+".html"] = lang + " home " + version
		files[lang+".txt"] = lang + " payload"
		files[lang+"/__next._tree.txt"] = "tree"
		files[lang+"/__next.$d$locale.!KHB1YmxpYyk.__PAGE__.txt"] = "odd name"
		for _, page := range []string{"faq", "jobs", "how-it-works"} {
			files[lang+"/"+page+".html"] = lang + " " + page + " " + version
			files[lang+"/"+page+".txt"] = lang + " " + page + " payload"
		}
	}
	return files
}

func (e *awsEnv) writeBuild(files map[string]string) {
	e.t.Helper()
	if err := os.RemoveAll(e.build); err != nil { // e.build is this test's own folder.
		e.t.Fatal(err)
	}
	writeTree(e.t, e.build, files)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func mustFail(t testing.TB, r result, want ...string) {
	t.Helper()
	if r.Code == 0 {
		t.Fatalf("expected a failure, got exit 0\nstdout: %s\nstderr: %s", r.Out, r.Err)
	}
	for _, w := range want {
		if !strings.Contains(r.Out+r.Err, w) {
			t.Fatalf("expected output to mention %q\nstdout: %s\nstderr: %s", w, r.Out, r.Err)
		}
	}
}

func mustPass(t testing.TB, r result) {
	t.Helper()
	if r.Code != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout: %s\nstderr: %s", r.Code, r.Out, r.Err)
	}
}

// readRepoFile reads a file of this checkout.
func readRepoFile(t testing.TB, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), rel)) //nolint:gosec // a file of this checkout
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// writeFile writes a file the test owns (mode 0o700 for an executable).
func writeFile(t testing.TB, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}
