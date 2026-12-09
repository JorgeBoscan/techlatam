package deploy_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func isShortSkipped(rel string) bool {
	return rel == "index.html" || rel == "404.html" || rel == "_not-found.html"
}

func isStaticOrJS(key string) bool {
	return strings.HasPrefix(key, "_next/static/") || strings.HasSuffix(key, ".js")
}

func isPageFile(key string) bool {
	return strings.HasSuffix(key, ".html") || strings.HasSuffix(key, ".txt")
}

// copyKeys are the short addresses the build calls for: every page except the
// three that have none, without ".html".
func copyKeys(files map[string]string) []string {
	var out []string
	for rel := range files {
		if strings.HasSuffix(rel, ".html") && !isShortSkipped(rel) {
			out = append(out, strings.TrimSuffix(rel, ".html"))
		}
	}
	sort.Strings(out)
	return out
}

// expectedObjects is what the pretend bucket must hold after a good run: every
// build file under its own name with its header, and one copy per page.
func expectedObjects(files map[string]string) map[string]object {
	want := map[string]object{}
	for rel, content := range files {
		cache := cacheNone
		if strings.HasPrefix(rel, "_next/static/") {
			cache = cacheStatic
		}
		want[rel] = object{SHA: sha(content), CacheControl: cache}
	}
	for _, key := range copyKeys(files) {
		want[key] = object{SHA: sha(files[key+".html"]), CacheControl: cacheNone, ContentType: htmlType}
	}
	return want
}

// checkBucket compares the pretend bucket with expectedObjects plus the keys
// that are meant to survive (old scripts and hashed files).
func checkBucket(t testing.TB, got map[string]object, files map[string]string, kept ...string) {
	t.Helper()
	want := expectedObjects(files)
	for _, k := range kept {
		if _, ok := got[k]; !ok {
			t.Errorf("%s was deleted but must be kept", k)
		}
	}
	for _, key := range sortedKeys(want) {
		o, ok := got[key]
		switch {
		case !ok:
			t.Errorf("%s never reached the bucket", key)
		case o.SHA != want[key].SHA:
			t.Errorf("%s holds old or wrong content", key)
		case o.CacheControl != want[key].CacheControl:
			t.Errorf("%s has cache-control %q, want %q", key, o.CacheControl, want[key].CacheControl)
		case want[key].ContentType != "" && o.ContentType != want[key].ContentType:
			t.Errorf("%s has content-type %q, want %q", key, o.ContentType, want[key].ContentType)
		}
	}
	for _, key := range sortedKeys(got) {
		if _, ok := want[key]; !ok && !contains(kept, key) {
			t.Errorf("%s is in the bucket but not in the build (a removed page's copy must go)", key)
		}
	}
}

// checkRun inspects the log of one run of the script.
func checkRun(t testing.TB, e *awsEnv, files map[string]string, copies []string) {
	t.Helper()
	evs := e.events()
	checkSameHeaders(t, evs)
	deleteCall := checkSingleDelete(t, e)
	copySet := map[string]bool{}
	for _, c := range copies {
		copySet[c] = true
	}
	firstNonPage := map[string]int{}
	for _, ev := range evs {
		switch ev.Kind {
		case "delete":
			if isStaticOrJS(ev.Key) {
				t.Errorf("call %d deleted %s (hashed files and scripts must stay)", ev.Call, ev.Key)
			}
			if copySet[ev.Key] {
				t.Errorf("call %d deleted the current copy %s", ev.Call, ev.Key)
			}
		case "put":
			checkPutOrder(t, ev, deleteCall, copySet)
			if !isPageFile(ev.Key) && !copySet[ev.Key] && !isStaticOrJS(ev.Key) {
				if c, ok := firstNonPage[ev.Key]; !ok || ev.Call < c {
					firstNonPage[ev.Key] = ev.Call
				}
			}
		}
	}
	for rel := range files {
		if !isPageFile(rel) && !isStaticOrJS(rel) && (firstNonPage[rel] == 0 || firstNonPage[rel] >= deleteCall) {
			t.Errorf("%s is not uploaded before the step that deletes", rel)
		}
	}
}

func checkPutOrder(t testing.TB, ev event, deleteCall int, copySet map[string]bool) {
	t.Helper()
	switch {
	case isStaticOrJS(ev.Key) && ev.Call >= deleteCall:
		t.Errorf("%s uploaded in call %d, not before the deleting call %d", ev.Key, ev.Call, deleteCall)
	case copySet[ev.Key] && ev.Call <= deleteCall:
		t.Errorf("copy %s uploaded in call %d, not after the deleting call %d", ev.Key, ev.Call, deleteCall)
	case isPageFile(ev.Key) && !copySet[ev.Key] && ev.Call < deleteCall:
		t.Errorf("page %s uploaded in call %d, before the deleting call %d", ev.Key, ev.Call, deleteCall)
	}
}

// checkSameHeaders fails when one run uploads a key twice with different headers.
func checkSameHeaders(t testing.TB, evs []event) {
	t.Helper()
	seen := map[string]event{}
	for _, ev := range evs {
		if ev.Kind != "put" {
			continue
		}
		if prev, ok := seen[ev.Key]; ok &&
			(prev.CacheControl != ev.CacheControl || prev.ContentType != ev.ContentType) {
			t.Errorf("%s uploaded twice with different headers: %q/%q then %q/%q",
				ev.Key, prev.CacheControl, prev.ContentType, ev.CacheControl, ev.ContentType)
		}
		seen[ev.Key] = ev
	}
}

// checkSingleDelete requires exactly one call with --delete, and that it syncs
// the whole build folder; it returns that call's number.
func checkSingleDelete(t testing.TB, e *awsEnv) int {
	t.Helper()
	deleteCall := 0
	for _, c := range e.calls() {
		if !contains(c.Args, "--delete") {
			continue
		}
		if deleteCall != 0 {
			t.Errorf("--delete used in call %d and call %d", deleteCall, c.Call)
		}
		deleteCall = c.Call
		if len(c.Args) < 3 || c.Args[2] != e.build {
			t.Errorf("--delete used on %q, not on the whole build folder", c.Args)
		}
	}
	if deleteCall == 0 {
		t.Fatal("no call used --delete, so old pages are never removed")
	}
	return deleteCall
}

func TestUploadHappyPath(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	e.writeBuild(files)
	mustPass(t, e.uploadDefault())
	checkBucket(t, e.bucket(), files)
	checkRun(t, e, files, copyKeys(files))
	checkInvalidation(t, e, files)
}

func checkInvalidation(t testing.TB, e *awsEnv, files map[string]string) {
	t.Helper()
	var paths []string
	n := 0
	for _, ev := range e.events() {
		if ev.Kind == "invalidate" {
			n++
			paths = append(paths, ev.Paths...)
		}
	}
	if n != 1 {
		t.Fatalf("want one invalidation call, got %d", n)
	}
	want := []string{"/", "/index.html", "/404.html", "/en*", "/es*", "/pt*"}
	// Pages that live outside the language folders: the sign-in callback and the OAuth consent redirect.
	for _, folder := range []string{"auth", "oauth"} {
		for key := range files {
			if strings.HasPrefix(key, folder+"/") {
				want = append(want, "/"+folder+"*")
				break
			}
		}
	}
	sort.Strings(paths)
	sort.Strings(want)
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("invalidation paths = %q, want %q (one per language, never one per page of %d)",
			paths, want, len(copyKeys(files)))
	}
}

func TestUploadNeverDeletesCurrentCopiesNorScripts(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	e.writeBuild(files)
	mustPass(t, e.uploadDefault())

	// A second deploy: one page is gone, one is new, content changed, and the
	// bucket holds files from earlier builds.
	files = sampleBuild("v2")
	delete(files, "en/jobs.html")
	delete(files, "en/jobs.txt")
	files["en/new-page.html"] = "new page"
	e.writeBuild(files)
	old := e.bucket()
	staleKeys := []string{
		"_next/static/chunks/old-1.js",
		"old-theme.js",
		"third-party/old.js",
		"_next/static/css/old.css",
	}
	for _, key := range staleKeys {
		old[key] = object{SHA: "old", CacheControl: cacheStatic}
	}
	e.setBucket(old)
	e.resetLogs()

	mustPass(t, e.uploadDefault())
	checkBucket(
		t,
		e.bucket(),
		files,
		"_next/static/chunks/old-1.js",
		"old-theme.js",
		"third-party/old.js",
		"_next/static/css/old.css",
	)
	checkRun(t, e, files, copyKeys(files))
	assertDeleted(t, e, "en/jobs", "en/jobs.html", "en/jobs.txt")
}

func assertDeleted(t testing.TB, e *awsEnv, keys ...string) {
	t.Helper()
	got := map[string]bool{}
	for _, ev := range e.events() {
		if ev.Kind == "delete" {
			got[ev.Key] = true
		}
	}
	for _, k := range keys {
		if !got[k] {
			t.Errorf("%s was not deleted although its page is gone", k)
		}
	}
}

func TestUploadRerunAfterStoppingAtTheCopies(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	e.writeBuild(files)
	mustPass(t, e.uploadDefault())

	files = sampleBuild("v2")
	delete(files, "es/faq.html")
	delete(files, "es/faq.txt")
	e.writeBuild(files)
	old := e.bucket()
	old["_next/static/chunks/old-1.js"] = object{SHA: "old", CacheControl: cacheStatic}
	old["old-theme.js"] = object{SHA: "old", CacheControl: cacheNone}
	e.setBucket(old)
	e.resetLogs()
	copies := copyKeys(files)
	e.setConfig(fakeConfig{Bucket: testBucket, Distribution: testDistribution, FailCopyKey: copies[len(copies)/2]})

	mustFail(t, e.uploadDefault(), "upload-site.sh:")
	if e.bucket()["_next/static/chunks/old-1.js"].SHA != "old" || e.bucket()["old-theme.js"].SHA != "old" {
		t.Fatal("the interrupted run deleted a script or a hashed file")
	}
	for _, c := range e.calls() {
		if c.Args[0] == "cloudfront" {
			t.Fatal("a run that stopped at a failed copy still invalidated the cache")
		}
	}

	e.resetLogs()
	e.setConfig(fakeConfig{Bucket: testBucket, Distribution: testDistribution})
	mustPass(t, e.uploadDefault())
	checkBucket(t, e.bucket(), files, "_next/static/chunks/old-1.js", "old-theme.js")
	checkRun(t, e, files, copyKeys(files))
}

func TestUploadFailedCopyInTheMiddleFailsTheScript(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	e.writeBuild(files)
	copies := copyKeys(files)
	for _, idx := range []int{0, len(copies) / 2, len(copies) - 1} {
		e.resetLogs()
		e.setConfig(fakeConfig{Bucket: testBucket, Distribution: testDistribution, FailCopyKey: copies[idx]})
		r := e.uploadDefault()
		mustFail(t, r, "upload-site.sh:")
		for _, c := range e.calls() {
			if c.Args[0] == "cloudfront" {
				t.Fatalf("copy %s failed but the script went on to invalidate", copies[idx])
			}
		}
	}
}

func TestUploadHeadersOfTheThreeKindsOfFile(t *testing.T) {
	t.Parallel()
	e := newAwsEnv(t)
	files := sampleBuild("v1")
	e.writeBuild(files)
	mustPass(t, e.uploadDefault())
	got := e.bucket()
	if got["theme-init.js"].CacheControl != cacheNone {
		t.Errorf("theme-init.js has no hash in its name and needs no-cache, got %q", got["theme-init.js"].CacheControl)
	}
	if got["_next/static/inline/abc123.js"].CacheControl != cacheStatic {
		t.Errorf("hashed files need the long cache, got %q", got["_next/static/inline/abc123.js"].CacheControl)
	}
	if got["en/faq"].ContentType != htmlType || got["en/faq"].CacheControl != cacheNone {
		t.Errorf("the copy en/faq has %q and %q", got["en/faq"].ContentType, got["en/faq"].CacheControl)
	}
	for _, ev := range e.events() {
		if ev.Kind == "put" && ev.Key == "theme-init.js" && ev.Call >= checkSingleDelete(t, e) {
			t.Errorf("theme-init.js uploaded in call %d, the step that deletes", ev.Call)
		}
	}
}

func TestUploadChecksTheBuildBeforeAnyAwsCall(t *testing.T) {
	args := func(b, bucket, dist string) func(*awsEnv, string) []string {
		return func(_ *awsEnv, build string) []string {
			if b == "" {
				b = build
			}
			return []string{b, bucket, dist}
		}
	}
	pages := make([]string, 0, 12)
	for _, lang := range []string{"en", "es", "pt"} {
		pages = append(pages, lang+".html", lang+"/faq.html", lang+"/jobs.html", lang+"/how-it-works.html")
	}
	// Each case names the message of its own check, so a check that is removed
	// but caught by a later one still fails the test.
	cases := []struct {
		name   string
		mutate func(*awsEnv, string) []string
		want   string
	}{
		{"empty bucket", args("", "", testDistribution), "bucket name is empty"},
		{"empty distribution", args("", testBucket, ""), "distribution id is empty"},
		{"bucket with a slash", args("", testBucket+"/x", testDistribution), "not a plain bucket name"},
		{"distribution with a space", args("", testBucket, "E2 X"), "not a plain id"},
		{"two arguments", func(_ *awsEnv, b string) []string { return []string{b, testBucket} }, "usage:"},
		{
			"four arguments",
			func(_ *awsEnv, b string) []string { return []string{b, testBucket, testDistribution, "x"} },
			"usage:",
		},
		{
			"no such folder",
			func(_ *awsEnv, b string) []string { return []string{b + "-missing", testBucket, testDistribution} },
			"no build folder",
		},
		{"no index.html", dropFile("index.html"), "no index.html"},
		{"no 404.html", dropFile("404.html"), "no 404.html"},
		{"no theme-init.js", dropFile("theme-init.js"), "no theme-init.js"},
		{"no _next/static", dropFiles("_next/static"), "no _next/static"},
		{"no script in static", dropFile(
			"_next/static/chunks/app-1.js", "_next/static/inline/abc123.js", "_next/static/BUILD/_buildManifest.js",
		), "no .js file under _next/static"},
		{"no page to copy", dropFile(pages...), "no page to copy"},
		{"page name with a glob", addFile("en/fa*q.html"), "not safe in an exclude pattern"},
		{"page name with a space", addFile("en/a b.html"), "not safe in an exclude pattern"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newAwsEnv(t)
			e.writeBuild(sampleBuild("v1"))
			r := e.upload(tc.mutate(e, e.build)...)
			mustFail(t, r, "upload-site.sh:", tc.want)
			if n := len(e.calls()); n != 0 {
				t.Fatalf("%d aws call(s) made before the check failed: %v", n, e.calls())
			}
		})
	}
}

func dropFile(rels ...string) func(*awsEnv, string) []string {
	return func(e *awsEnv, build string) []string {
		for _, rel := range rels {
			if err := os.Remove(filepath.Join(build, filepath.FromSlash(rel))); err != nil {
				e.t.Fatal(err)
			}
		}
		return []string{build, testBucket, testDistribution}
	}
}

// dropFiles removes whole folders of the sample build.
func dropFiles(rels ...string) func(*awsEnv, string) []string {
	return func(e *awsEnv, build string) []string {
		for _, rel := range rels {
			if err := os.RemoveAll(
				filepath.Join(build, filepath.FromSlash(rel)),
			); err != nil { // inside this test's own build folder.
				e.t.Fatal(err)
			}
		}
		return []string{build, testBucket, testDistribution}
	}
}

func addFile(rel string) func(*awsEnv, string) []string {
	return func(e *awsEnv, build string) []string {
		writeTree(e.t, build, map[string]string{rel: "x"})
		return []string{build, testBucket, testDistribution}
	}
}

func TestUploadEmptyBuildFolder(t *testing.T) {
	e := newAwsEnv(t)
	e.writeBuild(map[string]string{"placeholder.txt": "x"})
	if err := os.Remove(filepath.Join(e.build, "placeholder.txt")); err != nil {
		t.Fatal(err)
	}
	mustFail(t, e.uploadDefault(), "upload-site.sh:")
	if len(e.calls()) != 0 {
		t.Fatal("an empty build folder reached aws")
	}
}

// TestUploadRealBuild runs the script on the real export. It needs web/out
// built with the three addresses (make test and the CI job do that); without
// DEPLOY_TEST_BUILD_DIR it is skipped, and with it set a missing folder fails.
func TestUploadRealBuild(t *testing.T) {
	dir := realBuildDir(t)
	files := readBuild(t, dir)
	e := newAwsEnv(t)
	e.build = dir
	mustPass(t, e.uploadDefault())
	checkBucket(t, e.bucket(), files)
	checkRun(t, e, files, copyKeys(files))
	checkInvalidation(t, e, files)
	if n := len(copyKeys(files)); n < 70 {
		t.Errorf("only %d pages have a short address; the real site has about 75", n)
	}
}

func realBuildDir(t testing.TB) string {
	t.Helper()
	dir := os.Getenv("DEPLOY_TEST_BUILD_DIR")
	if dir == "" {
		t.Skip("DEPLOY_TEST_BUILD_DIR is not set; run `make test` or the CI job `deploy-scripts` for this test")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(repoRoot(t), dir)
	}
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil { //nolint:gosec // the test names its own build folder
		t.Fatalf("DEPLOY_TEST_BUILD_DIR=%s has no built site: %v", dir, err)
	}
	return dir
}

func readBuild(t testing.TB, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // the build folder of this checkout.
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestFakeAwsRefuses shows that the fake itself rejects what the real tool
// would take but this project never wants, so a passing script test means
// something.
func TestFakeAwsRefuses(t *testing.T) {
	e := newAwsEnv(t)
	e.writeBuild(sampleBuild("v1"))
	page := filepath.Join(e.build, "en/faq.html")
	folder := filepath.Join(e.build, "en")
	bucket := "s3://" + testBucket
	dst := bucket + "/en/faq"
	inv := func(extra ...string) []string {
		return append([]string{"cloudfront", "create-invalidation", "--distribution-id", testDistribution}, extra...)
	}
	// Each case names the reason it must be refused for, so a refusal for
	// another reason (a typo in the test) does not count.
	cases := []struct {
		name   string
		args   []string
		reason string
	}{
		{"--delete on s3 cp", []string{"s3", "cp", page, dst, "--delete"}, "flag not on the list"},
		{"a folder on s3 cp", []string{"s3", "cp", folder, dst}, "needs --recursive"},
		{"--recursive on s3 cp", []string{"s3", "cp", folder, dst, "--recursive"}, "flag not on the list"},
		{"a single file on s3 sync", []string{"s3", "sync", page, bucket}, "must be a local folder"},
		{"an S3 to S3 copy", []string{"s3", "cp", bucket + "/en/faq.html", dst}, "no S3-to-S3 copy"},
		{"a download", []string{"s3", "cp", dst, filepath.Join(e.build, "x")}, "no download"},
		{"a sync from S3", []string{"s3", "sync", bucket, e.build}, "must be a local folder"},
		{"--acl on s3 cp", []string{"s3", "cp", page, dst, "--acl", "public-read"}, "flag not on the list"},
		{"--acl on s3 sync", []string{"s3", "sync", e.build, bucket, "--acl", "public-read"}, "flag not on the list"},
		{"flag=value form", []string{"s3", "cp", page, dst, "--cache-control=no-cache"}, "flag=value form"},
		{"an unknown flag", []string{"s3", "sync", e.build, bucket, "--size-only"}, "flag not on the list"},
		{"another bucket", []string{"s3", "sync", e.build, "s3://another-bucket"}, "not the pretend bucket"},
		{"s3 rm", []string{"s3", "rm", dst}, "command not on the list"},
		{"s3 mv", []string{"s3", "mv", page, dst}, "command not on the list"},
		{"another service", []string{"lambda", "update-function-configuration"}, "command not on the list"},
		{"cloudfront wait", []string{"cloudfront", "wait", "invalidation-completed"}, "command not on the list"},
		{"a path without /", inv("--paths", "en*"), "must start with /"},
		{"a * before the end", inv("--paths", "/e*n"), "only at its end"},
		{
			"another distribution",
			append(inv()[:2], "--distribution-id", "OTHER", "--paths", "/"),
			"--distribution-id must be",
		},
		{"an invalidation with no paths", inv(), "needs at least one path"},
		{"an invalidation batch", inv("--invalidation-batch", "x"), "flag not on the list"},
		{"s3 cp with no destination key", []string{"s3", "cp", page, bucket + "/"}, "needs a key"},
		{"s3 cp with one argument", []string{"s3", "cp", page}, "takes a source and a destination"},
		{"nothing at all", nil, "command not on the list"},
		{
			"a global flag before s3",
			[]string{"--region", "us-east-2", "s3", "cp", page, dst},
			"command not on the list",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runBash(t, e.bin, nil, "-c", append([]string{`exec aws "$@"`, "aws"}, tc.args...)...)
			if r.Code != 2 || !strings.Contains(r.Err, "fake aws:") || !strings.Contains(r.Err, tc.reason) {
				t.Fatalf("the fake did not refuse %q for %q: exit %d, stderr %q", tc.args, tc.reason, r.Code, r.Err)
			}
			if len(e.events()) != 0 {
				t.Fatalf("a refused call changed the bucket: %v", e.events())
			}
		})
	}
}

// TestFakeAwsFilters pins the pattern rules the upload tests lean on.
func TestFakeAwsFilters(t *testing.T) {
	for _, c := range []struct {
		pattern, key string
		want         bool
	}{
		{"en", "en", true},
		{"en", "en/faq.html", false}, // a pattern is the whole key
		{"en*", "en/faq.html", true}, // and * crosses /
		{"*.js", "a/b/c.js", true},
		{"_next/static/*", "_next/static/x/y.js", true},
		{"*.js", "a.json", false},
		{"en/faq", "en/faq.html", false},
	} {
		if got := globMatch(c.pattern, c.key); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", c.pattern, c.key, got, c.want)
		}
	}
}

func TestSampleBuildHasThePagesAndFolderWithOneName(t *testing.T) {
	files := sampleBuild("v1")
	keys := copyKeys(files)
	for _, want := range []string{"en", "en/faq", "es", "pt/how-it-works"} {
		if !contains(keys, want) {
			t.Errorf("fixture has no copy %q; the test would not cover a page and a folder with one name", want)
		}
	}
	if contains(keys, "index") || contains(keys, "404") || contains(keys, "_not-found") {
		t.Error("index, 404 and _not-found get no copy")
	}
}
