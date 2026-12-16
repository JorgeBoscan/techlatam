package blobstore

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// ErrReadOnly is returned by the S3 store's Put and Delete: the only S3 use is reading the site logs
// (AGENTS.md outbound exception 8), so a write is a bug, never a feature.
var ErrReadOnly = errors.New("blobstore: the S3 store is read-only")

// S3API is the two S3 calls the read-only store needs; tests pass a client pointed at an httptest server.
type S3API interface {
	ListObjectsV2(
		ctx context.Context, in *s3.ListObjectsV2Input, opts ...func(*s3.Options),
	) (*s3.ListObjectsV2Output, error)
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// S3BlobStore is a read-only BlobStore over the one configured bucket (List and Get only). The bucket comes from
// configuration, never from a request.
type S3BlobStore struct {
	client S3API
	bucket string
}

// NewS3BlobStore builds the store on the default AWS credential chain and region.
func NewS3BlobStore(ctx context.Context, bucket string) (*S3BlobStore, error) {
	if bucket == "" {
		return nil, errors.New("blobstore: the S3 bucket name is empty")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, errors.New("blobstore: load AWS configuration")
	}

	return &S3BlobStore{client: s3.NewFromConfig(cfg), bucket: bucket}, nil
}

// NewS3BlobStoreWithClient is NewS3BlobStore with the client given (tests).
func NewS3BlobStoreWithClient(client S3API, bucket string) *S3BlobStore {
	return &S3BlobStore{client: client, bucket: bucket}
}

// List implements BlobStore: every key under prefix, following the continuation tokens.
func (s *S3BlobStore) List(ctx context.Context, prefix string) ([]string, error) {
	var keys []string
	var token *string
	for {
		out, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket: aws.String(s.bucket), Prefix: aws.String(prefix), ContinuationToken: token,
		})
		if err != nil {
			return nil, errors.New("blobstore: the S3 listing failed")
		}
		for _, o := range out.Contents {
			keys = append(keys, aws.ToString(o.Key))
		}
		if !aws.ToBool(out.IsTruncated) || out.NextContinuationToken == nil {
			return keys, nil
		}
		token = out.NextContinuationToken
	}
}

// Get implements BlobStore. The caller must close the returned reader.
func (s *S3BlobStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, errors.New("blobstore: the S3 read failed")
	}

	return out.Body, nil
}

// Put implements BlobStore and always fails: the store is read-only.
func (*S3BlobStore) Put(context.Context, string, io.Reader) error {
	return fmt.Errorf("%w: put", ErrReadOnly)
}

// Delete implements BlobStore and always fails: the store is read-only.
func (*S3BlobStore) Delete(context.Context, string) error {
	return fmt.Errorf("%w: delete", ErrReadOnly)
}
