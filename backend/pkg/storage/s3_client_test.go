package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestS3Client_UploadDownloadDelete_Flow(t *testing.T) {
	storedObjects := make(map[string][]byte)
	var capturedHeaders http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedHeaders = r.Header.Clone()
		key := strings.TrimPrefix(r.URL.Path, "/test-bucket/")

		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			storedObjects[key] = body
			w.Header().Set("ETag", `"etag-12345"`)
			w.WriteHeader(http.StatusOK)

		case http.MethodGet:
			data, ok := storedObjects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)

		case http.MethodHead:
			_, ok := storedObjects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)

		case http.MethodDelete:
			delete(storedObjects, key)
			w.WriteHeader(http.StatusNoContent)

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	cfg := S3Config{
		Bucket:          "test-bucket",
		Region:          "ap-south-1",
		AccessKeyID:     "TESTACCESSKEY",
		SecretAccessKey: "TESTSECRETKEY",
		Endpoint:        server.URL,
		ForcePathStyle:  true,
		UseSSL:          false,
	}

	client, err := NewS3Client(cfg, server.Client())
	if err != nil {
		t.Fatalf("failed to initialize client: %v", err)
	}

	ctx := context.Background()
	testPayload := "email,status\nalice@test.com,deliverable\n"
	key := "uploads/usr_1/job_1/contacts.csv"

	// 1. Test Upload
	res, err := client.Upload(ctx, key, strings.NewReader(testPayload), int64(len(testPayload)), ContentTypeCSV, map[string]string{
		"owner": "user_1",
	})
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	if res.Key != key || res.ETag != "etag-12345" {
		t.Errorf("unexpected upload result: %+v", res)
	}

	// Verify private ACL and AES256 encryption headers
	if capturedHeaders.Get("x-amz-server-side-encryption") != "AES256" {
		t.Errorf("expected AES256 server-side encryption, got: %s", capturedHeaders.Get("x-amz-server-side-encryption"))
	}
	if capturedHeaders.Get("x-amz-acl") != "private" {
		t.Errorf("expected private ACL, got: %s", capturedHeaders.Get("x-amz-acl"))
	}
	if !strings.HasPrefix(capturedHeaders.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
		t.Errorf("missing or invalid SigV4 authorization header: %s", capturedHeaders.Get("Authorization"))
	}

	// 2. Test Exists
	exists, err := client.Exists(ctx, key)
	if err != nil || !exists {
		t.Errorf("expected object to exist, got exists=%v, err=%v", exists, err)
	}

	// 3. Test Download
	rc, size, contentType, err := client.Download(ctx, key)
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	defer rc.Close()

	if size != int64(len(testPayload)) {
		t.Errorf("expected size %d, got %d", len(testPayload), size)
	}
	if contentType != "text/csv; charset=utf-8" {
		t.Errorf("unexpected content type: %s", contentType)
	}
	downloadedBytes, _ := io.ReadAll(rc)
	if string(downloadedBytes) != testPayload {
		t.Errorf("downloaded content mismatch")
	}

	// 4. Test Presigned Download URL
	presignedURL, err := client.GetPresignedDownloadURL(ctx, key, "download_test.csv", 10*time.Minute)
	if err != nil {
		t.Fatalf("failed to generate presigned URL: %v", err)
	}
	if !strings.Contains(presignedURL, "X-Amz-Signature=") {
		t.Errorf("expected presigned URL to contain signature")
	}
	if !strings.Contains(presignedURL, "attachment") {
		t.Errorf("expected presigned URL to include attachment content-disposition")
	}

	// 5. Test Delete
	if err := client.Delete(ctx, key); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	existsAfter, err := client.Exists(ctx, key)
	if err != nil || existsAfter {
		t.Errorf("expected object to not exist after delete")
	}
}

func TestS3Client_IAMRoleSessionToken(t *testing.T) {
	var capturedPutHeaders http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPutHeaders = r.Header.Clone()
		w.Header().Set("ETag", `"etag-iam-123"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := S3Config{
		Bucket:          "email-verifier-pro-storage",
		Region:          "ap-south-1",
		AccessKeyID:     "ASIA_MOCK_ROLE_KEY",
		SecretAccessKey: "MOCK_SECRET_KEY",
		SessionToken:    "MOCK_IAM_SESSION_TOKEN_XYZ",
		Endpoint:        server.URL,
		ForcePathStyle:  true,
		UseSSL:          false,
	}

	client, err := NewS3Client(cfg, server.Client())
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	ctx := context.Background()
	payload := "email\nbob@test.com\n"
	_, err = client.Upload(ctx, "uploads/u1/j1/test.csv", strings.NewReader(payload), int64(len(payload)), ContentTypeCSV, nil)
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	if capturedPutHeaders.Get("x-amz-security-token") != "MOCK_IAM_SESSION_TOKEN_XYZ" {
		t.Errorf("expected x-amz-security-token header for IAM role, got: %s", capturedPutHeaders.Get("x-amz-security-token"))
	}

	// Test presigned URL contains X-Amz-Security-Token
	presigned, err := client.GetPresignedDownloadURL(ctx, "uploads/u1/j1/test.csv", "test.csv", 15*time.Minute)
	if err != nil {
		t.Fatalf("presigned url generation failed: %v", err)
	}
	if !strings.Contains(presigned, "X-Amz-Security-Token=MOCK_IAM_SESSION_TOKEN_XYZ") {
		t.Errorf("expected presigned URL to contain X-Amz-Security-Token query param, got: %s", presigned)
	}
}

func TestS3Client_RetryOnTransientFailure(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count == 1 {
			// Simulate 503 SlowDown
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("SlowDown"))
			return
		}
		if count == 2 {
			// Simulate 500 Internal Error
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Internal Error"))
			return
		}
		// Succeeded on 3rd attempt
		w.Header().Set("ETag", `"etag-retry-ok"`)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := S3Config{
		Bucket:          "test-retry-bucket",
		Region:          "ap-south-1",
		AccessKeyID:     "AKIA_RETRY",
		SecretAccessKey: "SECRET_RETRY",
		Endpoint:        server.URL,
		ForcePathStyle:  true,
		UseSSL:          false,
		MaxRetries:      3,
	}

	client, err := NewS3Client(cfg, server.Client())
	if err != nil {
		t.Fatalf("failed to init client: %v", err)
	}

	ctx := context.Background()
	payload := "email\ntest@test.com\n"
	res, err := client.Upload(ctx, "test.csv", strings.NewReader(payload), int64(len(payload)), ContentTypeCSV, nil)
	if err != nil {
		t.Fatalf("expected retry to succeed on 3rd attempt, got err: %v", err)
	}
	if res.ETag != "etag-retry-ok" {
		t.Errorf("unexpected etag: %s", res.ETag)
	}
	if atomic.LoadInt32(&attempts) != 3 {
		t.Errorf("expected exactly 3 attempts, got %d", atomic.LoadInt32(&attempts))
	}
}

func TestS3Client_ErrorHandling(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "missing.csv") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if strings.Contains(r.URL.Path, "forbidden.csv") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("Access Denied"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := S3Config{
		Bucket:          "error-test-bucket",
		Region:          "ap-south-1",
		AccessKeyID:     "AKIA_ERR",
		SecretAccessKey: "SECRET_ERR",
		Endpoint:        server.URL,
		ForcePathStyle:  true,
		UseSSL:          false,
		MaxRetries:      1,
	}

	client, err := NewS3Client(cfg, server.Client())
	if err != nil {
		t.Fatalf("failed to init client: %v", err)
	}

	ctx := context.Background()

	// 1. 404 maps to ErrObjectNotFound
	_, _, _, err = client.Download(ctx, "missing.csv")
	if !errors.Is(err, ErrObjectNotFound) {
		t.Errorf("expected ErrObjectNotFound for 404, got %v", err)
	}

	// 2. 403 returns clear error
	_, _, _, err = client.Download(ctx, "forbidden.csv")
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("expected HTTP 403 error, got %v", err)
	}

	// 3. File size limit exceeded
	hugePayload := strings.NewReader("some data")
	_, err = client.Upload(ctx, "huge.csv", hugePayload, DefaultMaxFileSize+100, ContentTypeCSV, nil)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("expected ErrFileTooLarge, got %v", err)
	}

	// 4. Empty payload rejected
	_, err = client.Upload(ctx, "empty.csv", strings.NewReader(""), 0, ContentTypeCSV, nil)
	if !errors.Is(err, ErrEmptyUpload) {
		t.Errorf("expected ErrEmptyUpload, got %v", err)
	}
}
