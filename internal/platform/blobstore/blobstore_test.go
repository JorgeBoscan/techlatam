package blobstore_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
)

var _ blobstore.BlobStore = (*blobstore.LocalBlobStore)(nil) // compile-time interface conformance.

// TestLocalBlobStore_TraversalRejectedNormalKeyAccepted uses one fixture
// root for both cases (T010's review guidance): a rejection-only test
// cannot tell "traversal blocked" from "everything blocked", so this test
// also proves a normal key on the very same root succeeds end to end.
func TestLocalBlobStore_TraversalRejectedNormalKeyAccepted(t *testing.T) {
	store, err := blobstore.NewLocalBlobStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalBlobStore: %v", err)
	}
	ctx := context.Background()

	traversalKeys := []string{"../escape.txt", "jobs/../../escape.txt", "/etc/passwd"}
	for _, key := range traversalKeys {
		if putErr := store.Put(ctx, key, strings.NewReader("x")); !errors.Is(putErr, blobstore.ErrInvalidKey) {
			t.Errorf("Put(%q) = %v, want ErrInvalidKey", key, putErr)
		}
	}

	const normalKey = "exports/2026-11-29.json"
	const body = "hello from the acceptance case"
	if putErr := store.Put(ctx, normalKey, strings.NewReader(body)); putErr != nil {
		t.Fatalf("Put(%q): %v", normalKey, putErr)
	}

	rc, err := store.Get(ctx, normalKey)
	if err != nil {
		t.Fatalf("Get(%q): %v", normalKey, err)
	}
	defer func() { _ = rc.Close() }()
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != body {
		t.Fatalf("got %q, want %q", got, body)
	}
}

func TestLocalBlobStore_ListAndDelete(t *testing.T) {
	root := t.TempDir()
	store, err := blobstore.NewLocalBlobStore(root)
	if err != nil {
		t.Fatalf("NewLocalBlobStore: %v", err)
	}
	ctx := context.Background()

	for _, key := range []string{"backups/a.json", "backups/b.json", "exports/c.json"} {
		if putErr := store.Put(ctx, key, strings.NewReader("x")); putErr != nil {
			t.Fatalf("Put(%q): %v", key, putErr)
		}
	}

	keys, err := store.List(ctx, "backups/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("List(\"backups/\") = %v, want 2 keys", keys)
	}

	if err := store.Delete(ctx, "backups/a.json"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(ctx, "backups/a.json"); err == nil {
		t.Fatal("Get() after Delete() = nil error, want a not-found error")
	}
}

func TestNewLocalBlobStore_CreatesRootIfMissing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "does", "not", "exist", "yet")
	if _, err := os.Stat(root); err == nil {
		t.Fatal("test setup: root should not exist yet")
	}
	if _, err := blobstore.NewLocalBlobStore(root); err != nil {
		t.Fatalf("NewLocalBlobStore: %v", err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root was not created: %v", err)
	}
}
