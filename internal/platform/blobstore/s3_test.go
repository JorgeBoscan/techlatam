package blobstore_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/JorgeBoscan/techlatam/internal/platform/blobstore"
)

// listPage is a ListObjectsV2 answer with one key; more is the extra XML (the continuation token) of a truncated page.
func listPage(truncated bool, more, key string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>logs</Name><Prefix>E1/</Prefix>
<IsTruncated>%t</IsTruncated>%s<Contents><Key>%s</Key></Contents></ListBucketResult>`, truncated, more, key)
}

// s3Fake serves two list pages (continuation token "t2" for the second) and one object, and records every request.
func s3Fake(t *testing.T) (*blobstore.S3BlobStore, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		switch {
		case r.URL.Path == "/logs/E1/a.gz":
			_, _ = io.WriteString(w, "body-bytes")
		case r.URL.Query().Get("continuation-token") == "t2":
			_, _ = io.WriteString(w, listPage(false, "", "E1/b.gz"))
		default:
			_, _ = io.WriteString(w, listPage(true, "<NextContinuationToken>t2</NextContinuationToken>", "E1/a.gz"))
		}
	}))
	t.Cleanup(srv.Close)
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(srv.URL), Region: "us-east-1", UsePathStyle: true,
		Credentials: aws.AnonymousCredentials{},
	})

	return blobstore.NewS3BlobStoreWithClient(client, "logs"), &seen
}

func TestS3ListFollowsPagesAndGetReads(t *testing.T) {
	store, seen := s3Fake(t)
	keys, err := store.List(context.Background(), "E1/")
	if err != nil || len(keys) != 2 || keys[0] != "E1/a.gz" {
		t.Fatalf("List = %v, %v; want two keys across two pages", keys, err)
	}
	if len(*seen) != 2 {
		t.Fatalf("list requests = %v; want 2 (pagination)", *seen)
	}
	rc, err := store.Get(context.Background(), "E1/a.gz")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer func() { _ = rc.Close() }()
	if b, _ := io.ReadAll(rc); string(b) != "body-bytes" {
		t.Fatalf("Get body = %q", b)
	}
}

func TestS3IsReadOnly(t *testing.T) {
	store, seen := s3Fake(t)
	if err := store.Put(context.Background(), "k", strings.NewReader("x")); !errors.Is(err, blobstore.ErrReadOnly) {
		t.Fatalf("Put error = %v; want ErrReadOnly", err)
	}
	if err := store.Delete(context.Background(), "k"); !errors.Is(err, blobstore.ErrReadOnly) {
		t.Fatalf("Delete error = %v; want ErrReadOnly", err)
	}
	if len(*seen) != 0 {
		t.Fatalf("a write reached S3: %v", *seen)
	}
}

func TestS3NewRejectsEmptyBucket(t *testing.T) {
	if _, err := blobstore.NewS3BlobStore(context.Background(), ""); err == nil {
		t.Fatal("an empty bucket name was accepted")
	}
}
