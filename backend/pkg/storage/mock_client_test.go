package storage

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestMockStorageClient_Operations(t *testing.T) {
	client := NewMockStorageClient("my-test-bucket")
	ctx := context.Background()

	key := "uploads/u1/job1/data.csv"
	content := "email\ntest@example.com\n"

	// 1. Upload
	res, err := client.Upload(ctx, key, strings.NewReader(content), int64(len(content)), ContentTypeCSV, nil)
	if err != nil {
		t.Fatalf("mock upload failed: %v", err)
	}
	if res.Bucket != "my-test-bucket" || res.Key != key {
		t.Errorf("unexpected upload result: %+v", res)
	}

	// 2. Exists
	exists, err := client.Exists(ctx, key)
	if err != nil || !exists {
		t.Errorf("expected object to exist")
	}

	// 3. Download
	rc, size, _, err := client.Download(ctx, key)
	if err != nil {
		t.Fatalf("mock download failed: %v", err)
	}
	defer rc.Close()

	if size != int64(len(content)) {
		t.Errorf("expected size %d, got %d", len(content), size)
	}
	body, _ := io.ReadAll(rc)
	if string(body) != content {
		t.Errorf("body content mismatch")
	}

	// 4. Presigned URL
	url, err := client.GetPresignedDownloadURL(ctx, key, "downloaded.csv", 15*time.Minute)
	if err != nil {
		t.Fatalf("presigned URL generation failed: %v", err)
	}
	if !strings.Contains(url, "my-test-bucket") || !strings.Contains(url, "downloaded.csv") {
		t.Errorf("unexpected presigned URL format: %s", url)
	}

	// 5. Delete
	if err := client.Delete(ctx, key); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	existsAfter, _ := client.Exists(ctx, key)
	if existsAfter {
		t.Errorf("object should not exist after deletion")
	}

	// 6. Test Failure Simulation
	client.SetShouldFail(true)
	_, err = client.Upload(ctx, "fail-key", strings.NewReader("data"), 4, ContentTypeCSV, nil)
	if err != ErrStorageUnavailable {
		t.Errorf("expected ErrStorageUnavailable, got: %v", err)
	}
	_, _, _, err = client.Download(ctx, "fail-key")
	if err != ErrStorageUnavailable {
		t.Errorf("expected ErrStorageUnavailable on download, got: %v", err)
	}
}

func TestMockStorageClient_LifecyclePolicy(t *testing.T) {
	client := NewMockStorageClient("prod-bucket")
	policy := client.GetLifecyclePolicy()

	if policy.Bucket != "prod-bucket" {
		t.Errorf("expected bucket prod-bucket, got %s", policy.Bucket)
	}
	if len(policy.Rules) != 3 {
		t.Errorf("expected 3 default lifecycle rules, got %d", len(policy.Rules))
	}

	foundUploads := false
	foundProcessed := false
	for _, r := range policy.Rules {
		if r.Prefix == DefaultUploadPrefix+"/" && r.ExpirationDays == 14 {
			foundUploads = true
		}
		if r.Prefix == DefaultProcessedPrefix+"/" && r.ExpirationDays == 30 {
			foundProcessed = true
		}
	}

	if !foundUploads || !foundProcessed {
		t.Errorf("lifecycle rules missing uploads (14d) or processed (30d) expiration")
	}
}
