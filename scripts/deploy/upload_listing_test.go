package deploy_test

// A failure of listing the build (find, sed, sort, cut, or a folder that
// cannot be read) must stop upload-site.sh. A half list would upload some
// pages and leave the rest on their old content, or invalidate too little.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shim puts a tool ahead of the real one that runs the real one and then
// fails, as a tool that dies half way does. With onlyWith set it fails only
// when that argument is present.
func (e *awsEnv) shim(tool, onlyWith string) {
	e.t.Helper()
	cond := "true"
	if onlyWith != "" {
		cond = `case " $* " in *" ` + onlyWith + ` "*) true ;; *) false ;; esac`
	}
	body := "#!/bin/sh\n/usr/bin/" + tool + ` "$@"` + "\nstatus=$?\nif " + cond + "; then exit 1; fi\nexit $status\n"
	writeFile(e.t, filepath.Join(e.bin, tool), body, 0o700)
}

func (e *awsEnv) hasCall(name string) bool {
	e.t.Helper()
	for _, c := range e.calls() {
		if len(c.Args) > 0 && c.Args[0] == name {
			return true
		}
	}
	return false
}

func TestUploadListingFailureStopsTheScript(t *testing.T) {
	cases := []struct {
		name, tool, onlyWith string
	}{
		{"find fails", "find", ""},
		{"sed fails", "sed", ""},
		{"sort fails", "sort", ""},
		{"sort -u fails", "sort", "-u"},
		{"cut fails", "cut", ""},
		{"second sed fails", "sed", "/^_next$/d"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newAwsEnv(t)
			e.writeBuild(sampleBuild("v1"))
			e.shim(tc.tool, tc.onlyWith)
			r := e.uploadDefault()
			mustFail(t, r, "upload-site.sh:")
			// Every list is built before the first aws call, so nothing was deleted or copied.
			if len(e.calls()) != 0 {
				t.Errorf("a failed listing still reached aws: %v", e.calls())
			}
			if e.hasCall("cloudfront") {
				t.Errorf("the invalidation ran after the listing failed: %v", e.calls())
			}
		})
	}
}

func TestUploadUnreadableFolderStopsTheScript(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read any folder")
	}
	e := newAwsEnv(t)
	e.writeBuild(sampleBuild("v1"))
	locked := filepath.Join(e.build, "es")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // lets the temp folder be removed
	r := e.uploadDefault()
	mustFail(t, r, "upload-site.sh:")
	if n := len(e.calls()); n != 0 {
		t.Errorf("%d aws call(s) with a build folder that could not be read: %v", n, e.calls())
	}
	if strings.Contains(r.Out, "upload-site.sh: done") {
		t.Error("said done")
	}
}
