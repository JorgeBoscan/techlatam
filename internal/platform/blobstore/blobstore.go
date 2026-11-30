// Package blobstore stores opaque byte blobs under string keys (backups,
// exports) behind the BlobStore interface (docs/ARCHITECTURE.md §3). The
// local implementation is a directory on disk; an AWS implementation (S3)
// is a later mission's adapter behind this same interface.
package blobstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrInvalidKey is returned when a key would resolve outside the store's
// root directory: a path-traversal attempt. Keys are untrusted input
// wherever they originate from a request, so every operation rejects one
// before it ever reaches the filesystem (gosec; AGENTS.md "Security").
var ErrInvalidKey = errors.New("blobstore: key escapes the store root")

// BlobStore stores and retrieves blobs by key.
type BlobStore interface {
	Put(ctx context.Context, key string, r io.Reader) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	List(ctx context.Context, prefix string) ([]string, error)
	Delete(ctx context.Context, key string) error
}

// LocalBlobStore is the local BlobStore, rooted at a directory on disk.
type LocalBlobStore struct {
	root string
}

// NewLocalBlobStore returns a BlobStore rooted at root, creating root if
// it does not already exist.
func NewLocalBlobStore(root string) (*LocalBlobStore, error) {
	if err := os.MkdirAll(root, 0o755); err != nil { //nolint:gosec // local dev directory, not world-writable by intent
		return nil, fmt.Errorf("blobstore: create root %s: %w", root, err)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("blobstore: resolve root %s: %w", root, err)
	}
	return &LocalBlobStore{root: abs}, nil
}

// resolve turns a logical key into an absolute path guaranteed to be
// inside s.root, or returns ErrInvalidKey. Keys use "/" as their logical
// separator regardless of OS, matching the convention an S3 implementation
// of the same interface would need.
func (s *LocalBlobStore) resolve(key string) (string, error) {
	if key == "" || filepath.IsAbs(key) {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	for _, part := range strings.Split(key, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
		}
	}

	joined := filepath.Join(s.root, key)
	if joined != s.root && !strings.HasPrefix(joined, s.root+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	return joined, nil
}

// Put implements BlobStore.
func (s *LocalBlobStore) Put(_ context.Context, key string, r io.Reader) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o755); mkdirErr != nil { //nolint:gosec // local dev directory
		return fmt.Errorf("blobstore: create parent directory for %q: %w", key, mkdirErr)
	}
	f, err := os.Create(path) //nolint:gosec // path is bounds-checked by resolve() against s.root
	if err != nil {
		return fmt.Errorf("blobstore: create %q: %w", key, err)
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(f, r); err != nil {
		return fmt.Errorf("blobstore: write %q: %w", key, err)
	}
	return nil
}

// Get implements BlobStore. The caller must close the returned reader.
func (s *LocalBlobStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path) //nolint:gosec // path is bounds-checked by resolve() against s.root
	if err != nil {
		return nil, fmt.Errorf("blobstore: open %q: %w", key, err)
	}
	return f, nil
}

// Delete implements BlobStore.
func (s *LocalBlobStore) Delete(_ context.Context, key string) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("blobstore: delete %q: %w", key, err)
	}
	return nil
}

// List implements BlobStore, returning every key whose name starts with
// prefix.
func (s *LocalBlobStore) List(_ context.Context, prefix string) ([]string, error) {
	var keys []string
	walkErr := filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(s.root, path)
		if relErr != nil {
			return relErr
		}
		key := filepath.ToSlash(rel)
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("blobstore: list %q: %w", prefix, walkErr)
	}
	return keys, nil
}
