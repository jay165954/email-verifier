package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

var (
	ErrObjectNotFound     = errors.New("s3 object not found")
	ErrFileTooLarge       = errors.New("file exceeds maximum allowed size")
	ErrInvalidMimeType    = errors.New("invalid or prohibited MIME type: only valid CSV/text is allowed")
	ErrInvalidKey         = errors.New("invalid S3 object key")
	ErrEmptyUpload        = errors.New("cannot upload empty content")
	ErrStorageUnavailable = errors.New("s3 storage service is unavailable")
)

// Default limits and timeouts
const (
	DefaultMaxFileSize      int64         = 50 * 1024 * 1024 // 50 MB
	DefaultPresignedTTL     time.Duration = 15 * time.Minute // 15 Minutes
	MaxPresignedTTL         time.Duration = 7 * 24 * time.Hour
	ContentTypeCSV                        = "text/csv; charset=utf-8"
	DefaultUploadPrefix                   = "uploads"
	DefaultProcessedPrefix                = "processed"
	DefaultExportPrefix                   = "exports"
)

// UploadResult contains metadata returned after successful S3 storage
type UploadResult struct {
	Bucket       string            `json:"bucket"`
	Key          string            `json:"key"`
	ETag         string            `json:"etag,omitempty"`
	Size         int64             `json:"size"`
	ContentType  string            `json:"content_type"`
	UploadedAt   time.Time         `json:"uploaded_at"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// S3Config holds connection and security parameters for S3-compatible object storage
type S3Config struct {
	Bucket              string
	Region              string
	AccessKeyID         string
	SecretAccessKey     string
	SessionToken        string // Temporary session token (from IAM Role / STS)
	Endpoint            string // Custom endpoint for MinIO, Cloudflare R2, LocalStack (optional)
	UseSSL              bool   // Default true (HTTPS)
	ForcePathStyle      bool   // Useful for MinIO / LocalStack
	MaxFileSize         int64  // Bytes (default 50MB)
	PresignedTTL        time.Duration
	MaxRetries          int                 // Max retry attempts on transient S3 errors (default 3)
	CredentialsProvider CredentialsProvider // Custom or default chain
}

// LifecycleRule defines an automated retention and expiration policy for S3 objects
type LifecycleRule struct {
	ID                             string `json:"id"`
	Prefix                         string `json:"prefix"`
	Status                         string `json:"status"` // "Enabled" or "Disabled"
	ExpirationDays                 int    `json:"expiration_days"`
	AbortIncompleteMultipartDays  int    `json:"abort_incomplete_multipart_days,omitempty"`
	NoncurrentVersionExpirationDays int   `json:"noncurrent_version_expiration_days,omitempty"`
}

// LifecyclePolicy represents the complete bucket lifecycle configuration
type LifecyclePolicy struct {
	Bucket string          `json:"bucket"`
	Rules  []LifecycleRule `json:"rules"`
}

// StorageService defines the contract for all S3 object storage operations
type StorageService interface {
	Upload(ctx context.Context, key string, data io.Reader, size int64, contentType string, metadata map[string]string) (*UploadResult, error)
	Download(ctx context.Context, key string) (io.ReadCloser, int64, string, error)
	GetPresignedDownloadURL(ctx context.Context, key string, downloadFilename string, ttl time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	GetLifecyclePolicy() LifecyclePolicy
	Close() error
}

// GetDefaultLifecyclePolicy returns the standard retention policy for Email Verifier Pro
// - uploads: 14 days retention (raw user input)
// - processed: 30 days retention (verification outcomes)
// - exports: 7 days retention (temporary export downloads)
// - abort incomplete multipart uploads after 1 day
func GetDefaultLifecyclePolicy(bucket string) LifecyclePolicy {
	return LifecyclePolicy{
		Bucket: bucket,
		Rules: []LifecycleRule{
			{
				ID:                            "expire-raw-uploads-14d",
				Prefix:                        DefaultUploadPrefix + "/",
				Status:                        "Enabled",
				ExpirationDays:                14,
				AbortIncompleteMultipartDays: 1,
			},
			{
				ID:                            "expire-processed-results-30d",
				Prefix:                        DefaultProcessedPrefix + "/",
				Status:                        "Enabled",
				ExpirationDays:                30,
				AbortIncompleteMultipartDays: 1,
			},
			{
				ID:                            "expire-temporary-exports-7d",
				Prefix:                        DefaultExportPrefix + "/",
				Status:                        "Enabled",
				ExpirationDays:                7,
				AbortIncompleteMultipartDays: 1,
			},
		},
	}
}
