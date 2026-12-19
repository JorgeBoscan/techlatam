package source_test

import (
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

func TestBoardIDPattern(t *testing.T) {
	for _, site := range []string{"greenhouse", "lever", "ashby", "gem"} {
		re, ok := source.BoardIDPattern(site)
		if !ok {
			t.Fatalf("%s has no pattern", site)
		}
		for _, id := range sourcetest.AcceptedBoardIDs {
			if !re.MatchString(id) {
				t.Errorf("%s rejects %q", site, id)
			}
		}
		for _, id := range sourcetest.RejectedBoardIDs {
			if re.MatchString(id) {
				t.Errorf("%s accepts %q", site, id)
			}
		}
	}
	for _, site := range []string{"teamtailor", "workday", "getonbrd", "nonesuch", ""} {
		if _, ok := source.BoardIDPattern(site); ok {
			t.Errorf("%s has a pattern", site)
		}
	}
	if re, _ := source.BoardIDPattern("gem"); re.MatchString("a.b") {
		t.Error("gem accepts a dot, which the company schema's gem pattern refuses")
	}
}

func TestAddable_OnlyFixedHostATS(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	set, err := settings.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"greenhouse": true, "lever": true, "ashby": true, "gem": true,
		"teamtailor": false, "workday": false, "getonbrd": false, "remoteok": false, "nonesuch": false,
	}
	for site, w := range want {
		if got := source.Addable(set, site); got != w {
			t.Errorf("Addable(%s) = %v, want %v", site, got, w)
		}
	}
	rule := source.AddRule(set)
	if !rule("greenhouse", "acme") || rule("greenhouse", "a/b") || rule("teamtailor", "acme") {
		t.Error("AddRule disagrees with Addable and the pattern")
	}
}
