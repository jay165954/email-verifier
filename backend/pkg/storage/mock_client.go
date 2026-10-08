package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"
)

type mockObject struct {
	data        []byte
	contentType string
	uploadedAt  time.Time
	metadata    map[string]string
}

// MockStorageClient provides a thread-safe in-memory S3 storage engine for deterministic tests
type MockStorageClient struct {
	mu           sync.RWMutex
	bucket       string
	objects      map[string]*mockObject
	shouldFail   bool
	uploadCount  int
	downloadCount int
}

// NewMockStorageClient initializes a new in-memory test S3 client
func NewMockStorageClient(bucket string) *MockStorageClient {
	if bucket == "" {
		bucket = "test-bucket"
	}
	return &MockStorageClient{
		bucket:  bucket,
		objects: make(map[string]*mockObject),
	}
}

// SetShouldFail configures the mock to simulate S3 outages or permission errors
func (m *MockStorageClient) SetShouldFail(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shouldFail = fail
}

func (m *MockStorageClient) Upload(
	ctx context.Context,
	key string,
	data io.Reader,
	size int64,
	contentType string,
	metadata map[string]string,
) (*UploadResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shouldFail {
		return nil, ErrStorageUnavailable
	}
	if data == nil || size == 0 {
		return nil, ErrEmptyUpload
	}

	bodyBytes, err := io.ReadAll(data)
	if err != nil {
		return nil, err
	}

	if contentType == "" {
		contentType = ContentTypeCSV
	}

	sha := sha256.Sum256(bodyBytes)
	etag := hex.EncodeToString(sha[:])

	metaCopy := make(map[string]string)
	for k, v := range metadata {
		metaCopy[k] = v
	}

	m.objects[key] = &mockObject{
		data:        bodyBytes,
		contentType: contentType,
		uploadedAt:  time.Now().UTC(),
		metadata:    metaCopy,
	}
	m.uploadCount++

	return &UploadResult{
		Bucket:      m.bucket,
		Key:         key,
		ETag:        etag,
		Size:        int64(len(bodyBytes)),
		ContentType: contentType,
		UploadedAt:  time.Now().UTC(),
		Metadata:    metaCopy,
	}, nil
}

func (m *MockStorageClient) Download(ctx context.Context, key string) (io.ReadCloser, int64, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.shouldFail {
		return nil, 0, "", ErrStorageUnavailable
	}

	obj, ok := m.objects[key]
	if !ok {
		return nil, 0, "", ErrObjectNotFound
	}

	m.downloadCount++
	return io.NopCloser(bytes.NewReader(obj.data)), int64(len(obj.data)), obj.contentType, nil
}

func (m *MockStorageClient) GetPresignedDownloadURL(
	ctx context.Context,
	key string,
	downloadFilename string,
	ttl time.Duration,
) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.shouldFail {
		return "", ErrStorageUnavailable
	}

	if _, ok := m.objects[key]; !ok {
		return "", ErrObjectNotFound
	}

	if ttl <= 0 {
		ttl = DefaultPresignedTTL
	}
	if downloadFilename == "" {
		downloadFilename = "results.csv"
	}

	safeName := SanitizeFilename(downloadFilename)

	now := time.Now().UTC()
	dateStr := now.Format("20060102")
	timeStr := now.Format("20060102T150405Z")
	mockURL := fmt.Sprintf("https://%s.s3.amazonaws.com/%s?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Credential=mockkey%%2F%s%%2Fus-east-1%%2Fs3%%2Faws4_request&X-Amz-Date=%s&X-Amz-Expires=%d&X-Amz-SignedHeaders=host&response-content-disposition=%s&X-Amz-Signature=mocksignature64chars000000000000000000000000000000000000000000000000",
		m.bucket,
		strings.TrimPrefix(key, "/"),
		dateStr,
		timeStr,
		int(ttl.Seconds()),
		url.QueryEscape(fmt.Sprintf("attachment; filename=%q", safeName)),
	)

	return mockURL, nil
}

func (m *MockStorageClient) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.shouldFail {
		return ErrStorageUnavailable
	}

	delete(m.objects, key)
	return nil
}

func (m *MockStorageClient) Exists(ctx context.Context, key string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.shouldFail {
		return false, ErrStorageUnavailable
	}

	_, ok := m.objects[key]
	return ok, nil
}

func (m *MockStorageClient) GetLifecyclePolicy() LifecyclePolicy {
	return GetDefaultLifecyclePolicy(m.bucket)
}

func (m *MockStorageClient) GetObjectCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.objects)
}

func (m *MockStorageClient) Close() error {
	return nil
}
