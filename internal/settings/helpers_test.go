package settings_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const sampleDir = "../../data-sample"

// baseFS is /data-sample without its settings folder: the non-settings files
// every set needs (Validate requires them), ready for a testdata set on top.
func baseFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS(sampleDir)
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(p, "settings/") {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// layeringFS is baseFS plus the invented testdata/layering set.
func layeringFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := baseFS(t)
	set := os.DirFS("testdata/layering")
	err := fs.WalkDir(set, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(set, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func validator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func load(t *testing.T, fsys fs.FS) (*settings.Set, error) {
	t.Helper()
	return settings.Load(fsys, validator(t))
}

func mustLoad(t *testing.T, fsys fs.FS) *settings.Set {
	t.Helper()
	s, err := load(t, fsys)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

// layering loads the invented set the layering tests share.
func layering(t *testing.T) *settings.Set { return mustLoad(t, layeringFS(t)) }
