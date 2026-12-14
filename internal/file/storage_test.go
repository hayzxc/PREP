package file_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/file"
)

func TestS3Storage_EnsureBucketPutGetDelete(t *testing.T) {
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("random: %v", err)
	}
	bucket := "test-" + hex.EncodeToString(suffix)
	st := newS3Storage(t, bucket)
	t.Cleanup(func() { deleteBucket(t, bucket) })
	if err := st.EnsureBucket(t.Context()); err != nil {
		t.Fatalf("ensure existing bucket: %v", err)
	}

	ctx := t.Context()
	key := uuid.NewString()
	content := []byte("isi file uji")
	if err := st.Put(ctx, key, bytes.NewReader(content), int64(len(content)), "text/plain"); err != nil {
		t.Fatalf("put: %v", err)
	}
	body, err := st.Get(ctx, key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got, err := io.ReadAll(body)
	if cerr := body.Close(); cerr != nil {
		t.Fatalf("close body: %v", cerr)
	}
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("content = %q, want %q", got, content)
	}
	if err := st.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.Get(ctx, key); !errors.Is(err, file.ErrObjectNotFound) {
		t.Fatalf("get after delete err = %v, want ErrObjectNotFound", err)
	}
	if err := st.Delete(ctx, key); err != nil {
		t.Fatalf("delete missing object: %v", err)
	}
}

func TestS3Storage_RequiresConfig(t *testing.T) {
	for name, cfg := range map[string]file.S3Config{
		"endpoint": {Bucket: "b", AccessKey: "a", SecretKey: "s"},
		"bucket":   {Endpoint: "http://127.0.0.1:1", AccessKey: "a", SecretKey: "s"},
		"keys":     {Endpoint: "http://127.0.0.1:1", Bucket: "b"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := file.NewS3Storage(cfg); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func deleteBucket(t *testing.T, bucket string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := s3.New(s3.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(requireEnv(t, "S3_ENDPOINT")),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider(requireEnv(t, "S3_ACCESS_KEY"), requireEnv(t, "S3_SECRET_KEY"), ""),
	})
	if _, err := client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Errorf("delete bucket %s: %v", bucket, err)
	}
}
