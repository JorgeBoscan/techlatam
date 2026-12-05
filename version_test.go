package techlatam

import (
	"regexp"
	"runtime/debug"
	"testing"
)

// TestVersion_IsSemVer: VERSION holds MAJOR.MINOR.PATCH and nothing else.
func TestVersion_IsSemVer(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Errorf("VERSION = %q, want MAJOR.MINOR.PATCH", Version)
	}
}

// TestCommitOf: the short commit, "-dirty" for uncommitted changes, and
// "unknown" when the build carries no VCS stamp.
func TestCommitOf(t *testing.T) {
	stamp := func(kv ...string) *debug.BuildInfo {
		info := &debug.BuildInfo{}
		for i := 0; i < len(kv); i += 2 {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return info
	}
	const rev = "7b862790c0ffee"
	for _, c := range []struct {
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{stamp("vcs.revision", rev, "vcs.modified", "false"), true, "7b86279"},
		{stamp("vcs.revision", rev, "vcs.modified", "true"), true, "7b86279-dirty"},
		{stamp("vcs.modified", "true"), true, "unknown"},
		{nil, false, "unknown"},
	} {
		if got := commitOf(c.info, c.ok); got != c.want {
			t.Errorf("commitOf(%v, %v) = %q, want %q", c.info, c.ok, got, c.want)
		}
	}
}
