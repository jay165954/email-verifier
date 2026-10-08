package models

import "time"

// Bulk verification job statuses
const (
	BulkStatusQueued     = "queued"
	BulkStatusProcessing = "processing"
	BulkStatusCompleted  = "completed"
	BulkStatusFailed     = "failed"
	BulkStatusCancelled  = "cancelled"
)

// BulkVerificationJob represents a batch CSV verification job
type BulkVerificationJob struct {
	ID                 string                        `json:"id"`
	UserID             string                        `json:"user_id"`
	FileName           string                        `json:"file_name"`
	TotalRows          int                           `json:"total_rows"`
	ProcessedRows      int                           `json:"processed_rows"`
	DeliverableCount   int                           `json:"deliverable_count"`
	UndeliverableCount int                           `json:"undeliverable_count"`
	RiskyCount         int                           `json:"risky_count"`
	UnknownCount       int                           `json:"unknown_count"`
	DuplicateCount     int                           `json:"duplicate_count"`
	Status             string                        `json:"status"` // queued, processing, completed, failed, cancelled
	SourceS3Key        string                        `json:"source_s3_key,omitempty"`
	ResultS3Key        string                        `json:"result_s3_key,omitempty"`
	CreditsReserved    int64                         `json:"credits_reserved"`
	CreditsUsed        int64                         `json:"credits_used"`
	ErrorMessage       string                        `json:"error_message,omitempty"`
	StartedAt          *time.Time                    `json:"started_at,omitempty"`
	CompletedAt        *time.Time                    `json:"completed_at,omitempty"`
	CreatedAt          time.Time                     `json:"created_at"`
	UpdatedAt          time.Time                     `json:"updated_at"`
	Results            []*SingleVerificationResponse `json:"results,omitempty"`
}

// BulkJobProgress represents the progress telemetry for a bulk job
type BulkJobProgress struct {
	JobID              string    `json:"job_id"`
	FileName           string    `json:"file_name"`
	Status             string    `json:"status"`
	SourceS3Key        string    `json:"source_s3_key,omitempty"`
	ResultS3Key        string    `json:"result_s3_key,omitempty"`
	TotalRows          int       `json:"total_rows"`
	ProcessedRows      int       `json:"processed_rows"`
	ProgressPercentage float64   `json:"progress_percentage"`
	DeliverableCount   int       `json:"deliverable_count"`
	UndeliverableCount int       `json:"undeliverable_count"`
	RiskyCount         int       `json:"risky_count"`
	UnknownCount       int       `json:"unknown_count"`
	CreditsReserved    int64     `json:"credits_reserved"`
	CreditsUsed        int64     `json:"credits_used"`
	ErrorMessage       string    `json:"error_message,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// PresignedDownloadResponse provides a time-limited download URL for verified results
type PresignedDownloadResponse struct {
	JobID       string `json:"job_id"`
	DownloadURL string `json:"download_url"`
	FileName    string `json:"file_name"`
	ExpiresIn   int    `json:"expires_in"` // Seconds until link expiration
}

// BulkUploadResponse represents the response payload returned on POST /api/v1/bulk/verify
type BulkUploadResponse struct {
	JobID             string    `json:"job_id"`
	FileName          string    `json:"file_name"`
	Status            string    `json:"status"`
	TotalRows         int       `json:"total_rows"`
	UniqueEmails      int       `json:"unique_emails"`
	DuplicatesRemoved int       `json:"duplicates_removed"`
	CreditsReserved   int64     `json:"credits_reserved"`
	CreatedAt         time.Time `json:"created_at"`
}

// BulkCancelResponse represents outcome of job cancellation
type BulkCancelResponse struct {
	JobID           string `json:"job_id"`
	Status          string `json:"status"`
	CreditsRefunded int64  `json:"credits_refunded"`
	Message         string `json:"message"`
}
