package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// S3Client implements StorageService against AWS S3 or S3-compatible APIs
type S3Client struct {
	cfg         S3Config
	httpClient  *http.Client
	endpointURL *url.URL
	provider    CredentialsProvider
}

// NewS3Client initializes a production S3 storage client
func NewS3Client(cfg S3Config, httpClient *http.Client) (*S3Client, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("s3 bucket name is required")
	}
	if cfg.Region == "" {
		cfg.Region = "ap-south-1"
	}
	if cfg.MaxFileSize <= 0 {
		cfg.MaxFileSize = DefaultMaxFileSize
	}
	if cfg.PresignedTTL <= 0 {
		cfg.PresignedTTL = DefaultPresignedTTL
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}

	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://s3.%s.amazonaws.com", cfg.Region)
	}
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		scheme := "https://"
		if !cfg.UseSSL && cfg.Endpoint != "" {
			scheme = "http://"
		}
		endpoint = scheme + endpoint
	}

	parsedEndpoint, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid s3 endpoint URL: %w", err)
	}

	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 30 * time.Second,
		}
	}

	provider := cfg.CredentialsProvider
	if provider == nil {
		provider = NewDefaultCredentialsProvider(cfg)
	}

	// Verify credentials resolution when connecting to AWS production
	if cfg.Endpoint == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := provider.GetCredentials(ctx); err != nil {
			return nil, fmt.Errorf("aws credentials unavailable: %w", err)
		}
	}

	return &S3Client{
		cfg:         cfg,
		httpClient:  httpClient,
		endpointURL: parsedEndpoint,
		provider:    provider,
	}, nil
}

func (s *S3Client) getCredentials(ctx context.Context) (*Credentials, error) {
	if s.provider != nil {
		creds, err := s.provider.GetCredentials(ctx)
		if err == nil && creds != nil {
			return creds, nil
		}
	}
	if s.cfg.AccessKeyID != "" && s.cfg.SecretAccessKey != "" {
		return &Credentials{
			AccessKeyID:     s.cfg.AccessKeyID,
			SecretAccessKey: s.cfg.SecretAccessKey,
			SessionToken:    s.cfg.SessionToken,
		}, nil
	}
	return nil, ErrNoCredentials
}

func (s *S3Client) executeWithRetry(ctx context.Context, op string, reqFactory func() (*http.Request, error)) (*http.Response, error) {
	maxAttempts := s.cfg.MaxRetries
	if maxAttempts <= 0 {
		maxAttempts = 3
	}

	var lastErr error
	backoff := 100 * time.Millisecond

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		req, err := reqFactory()
		if err != nil {
			return nil, err
		}

		resp, err := s.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt < maxAttempts {
				select {
				case <-time.After(backoff):
					backoff *= 2
					continue
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			break
		}

		// Retry on transient status codes
		if isRetryableStatusCode(resp.StatusCode) && attempt < maxAttempts {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("s3 %s returned HTTP %d", op, resp.StatusCode)
			select {
			case <-time.After(backoff):
				backoff *= 2
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		return resp, nil
	}

	return nil, fmt.Errorf("%w: %s failed after %d attempts: %v", ErrStorageUnavailable, op, maxAttempts, lastErr)
}

func isRetryableStatusCode(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusInternalServerError ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func (s *S3Client) buildObjectURL(key string) (*url.URL, error) {
	u := *s.endpointURL
	cleanKey := strings.TrimPrefix(key, "/")

	if s.cfg.ForcePathStyle || (!strings.Contains(u.Host, "amazonaws.com") && u.Host != "") {
		// Path-style: https://endpoint/bucket/key
		u.Path = fmt.Sprintf("/%s/%s", s.cfg.Bucket, cleanKey)
	} else {
		// Virtual-hosted style: https://bucket.s3.region.amazonaws.com/key
		if !strings.HasPrefix(u.Host, s.cfg.Bucket+".") {
			u.Host = fmt.Sprintf("%s.%s", s.cfg.Bucket, u.Host)
		}
		u.Path = "/" + cleanKey
	}
	return &u, nil
}

// Upload stores an object with server-side AES-256 encryption and private ACL
func (s *S3Client) Upload(
	ctx context.Context,
	key string,
	data io.Reader,
	size int64,
	contentType string,
	metadata map[string]string,
) (*UploadResult, error) {
	if data == nil || size == 0 {
		return nil, ErrEmptyUpload
	}
	if size > s.cfg.MaxFileSize {
		return nil, fmt.Errorf("%w: max %d bytes, got %d", ErrFileTooLarge, s.cfg.MaxFileSize, size)
	}
	if contentType == "" {
		contentType = ContentTypeCSV
	}

	// Buffer body to calculate SHA-256 for SigV4 payload hash
	bodyBytes, err := io.ReadAll(data)
	if err != nil {
		return nil, fmt.Errorf("failed reading upload payload: %w", err)
	}

	sha := sha256.Sum256(bodyBytes)
	payloadHash := hex.EncodeToString(sha[:])

	objURL, err := s.buildObjectURL(key)
	if err != nil {
		return nil, err
	}

	creds, err := s.getCredentials(ctx)
	if err != nil {
		return nil, fmt.Errorf("s3 authentication failed: %w", err)
	}

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, objURL.String(), bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("failed creating S3 put request: %w", err)
		}

		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Content-Length", strconv.FormatInt(int64(len(bodyBytes)), 10))

		// Enforce private storage and server-side encryption
		req.Header.Set("x-amz-acl", "private")
		req.Header.Set("x-amz-server-side-encryption", "AES256")

		if creds.SessionToken != "" {
			req.Header.Set("x-amz-security-token", creds.SessionToken)
		}

		// Custom metadata (prefixed with x-amz-meta-)
		for k, v := range metadata {
			req.Header.Set("x-amz-meta-"+strings.ToLower(k), v)
		}

		SignS3Request(req, s.cfg.Region, creds.AccessKeyID, creds.SecretAccessKey, payloadHash, time.Now().UTC())
		return req, nil
	}

	resp, err := s.executeWithRetry(ctx, "upload", reqFactory)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("s3 upload failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	etag := strings.Trim(resp.Header.Get("ETag"), `"`)

	return &UploadResult{
		Bucket:      s.cfg.Bucket,
		Key:         key,
		ETag:        etag,
		Size:        int64(len(bodyBytes)),
		ContentType: contentType,
		UploadedAt:  time.Now().UTC(),
		Metadata:    metadata,
	}, nil
}

// Download retrieves the object stream from S3
func (s *S3Client) Download(ctx context.Context, key string) (io.ReadCloser, int64, string, error) {
	objURL, err := s.buildObjectURL(key)
	if err != nil {
		return nil, 0, "", err
	}

	creds, err := s.getCredentials(ctx)
	if err != nil {
		return nil, 0, "", fmt.Errorf("s3 authentication failed: %w", err)
	}

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, objURL.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("failed creating download request: %w", err)
		}
		if creds.SessionToken != "" {
			req.Header.Set("x-amz-security-token", creds.SessionToken)
		}
		SignS3Request(req, s.cfg.Region, creds.AccessKeyID, creds.SecretAccessKey, "UNSIGNED-PAYLOAD", time.Now().UTC())
		return req, nil
	}

	resp, err := s.executeWithRetry(ctx, "download", reqFactory)
	if err != nil {
		return nil, 0, "", err
	}

	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, 0, "", ErrObjectNotFound
	}
	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return nil, 0, "", fmt.Errorf("s3 download failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	contentType := resp.Header.Get("Content-Type")
	contentLength := resp.ContentLength

	return resp.Body, contentLength, contentType, nil
}

// GetPresignedDownloadURL generates a secure, time-limited presigned GET URL for client download
func (s *S3Client) GetPresignedDownloadURL(
	ctx context.Context,
	key string,
	downloadFilename string,
	ttl time.Duration,
) (string, error) {
	if ttl <= 0 {
		ttl = s.cfg.PresignedTTL
	}
	if downloadFilename == "" {
		downloadFilename = "results.csv"
	}

	creds, err := s.getCredentials(ctx)
	if err != nil {
		return "", fmt.Errorf("s3 authentication failed: %w", err)
	}

	return GeneratePresignedDownloadURLWithToken(
		s.endpointURL,
		s.cfg.Bucket,
		key,
		s.cfg.Region,
		creds.AccessKeyID,
		creds.SecretAccessKey,
		creds.SessionToken,
		downloadFilename,
		ttl,
		time.Now().UTC(),
	)
}

// Delete removes an object from S3
func (s *S3Client) Delete(ctx context.Context, key string) error {
	objURL, err := s.buildObjectURL(key)
	if err != nil {
		return err
	}

	creds, err := s.getCredentials(ctx)
	if err != nil {
		return fmt.Errorf("s3 authentication failed: %w", err)
	}

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, objURL.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("failed creating delete request: %w", err)
		}
		if creds.SessionToken != "" {
			req.Header.Set("x-amz-security-token", creds.SessionToken)
		}
		SignS3Request(req, s.cfg.Region, creds.AccessKeyID, creds.SecretAccessKey, "UNSIGNED-PAYLOAD", time.Now().UTC())
		return req, nil
	}

	resp, err := s.executeWithRetry(ctx, "delete", reqFactory)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("s3 delete returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// Exists checks if an object exists in S3 via HEAD request
func (s *S3Client) Exists(ctx context.Context, key string) (bool, error) {
	objURL, err := s.buildObjectURL(key)
	if err != nil {
		return false, err
	}

	creds, err := s.getCredentials(ctx)
	if err != nil {
		return false, fmt.Errorf("s3 authentication failed: %w", err)
	}

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, objURL.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("failed creating head request: %w", err)
		}
		if creds.SessionToken != "" {
			req.Header.Set("x-amz-security-token", creds.SessionToken)
		}
		SignS3Request(req, s.cfg.Region, creds.AccessKeyID, creds.SecretAccessKey, "UNSIGNED-PAYLOAD", time.Now().UTC())
		return req, nil
	}

	resp, err := s.executeWithRetry(ctx, "head", reqFactory)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("s3 head returned HTTP %d", resp.StatusCode)
}

func (s *S3Client) GetLifecyclePolicy() LifecyclePolicy {
	return GetDefaultLifecyclePolicy(s.cfg.Bucket)
}

func (s *S3Client) Close() error {
	return nil
}
