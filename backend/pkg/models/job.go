package models

import "time"

// Job status constants
const (
	JobStatusPending      = "pending"
	JobStatusProcessing   = "processing"
	JobStatusCompleted    = "completed"
	JobStatusFailed       = "failed"
	JobStatusRetryDelayed = "retry_delayed"
	JobStatusDeadLetter   = "dead_letter"
)

// VerificationJob represents an asynchronous verification task in the Redis queue
type VerificationJob struct {
	JobID          string                      `json:"job_id"`
	CorrelationID  string                      `json:"correlation_id,omitempty"`
	BulkJobID      string                      `json:"bulk_job_id,omitempty"`
	UserID         string                      `json:"user_id"`
	Email          string                      `json:"email"`
	Attempt        int                         `json:"attempt"`
	Status         string                      `json:"status"` // pending, processing, completed, failed, retry_delayed, dead_letter
	WorkerID       string                      `json:"worker_id,omitempty"`
	StartedAt      *time.Time                  `json:"started_at,omitempty"`
	CreatedAt      time.Time                   `json:"created_at"`
	UpdatedAt      time.Time                   `json:"updated_at"`
	MaxAttempts    int                         `json:"max_attempts,omitempty"`
	IdempotencyKey string                      `json:"idempotency_key,omitempty"`
	LastError      string                      `json:"last_error,omitempty"`
	BackoffUntil   *time.Time                  `json:"backoff_until,omitempty"`
	CompletedAt    *time.Time                  `json:"completed_at,omitempty"`
	Result         *SingleVerificationResponse `json:"result,omitempty"`
}

// WorkerHeartbeat represents heartbeat telemetry sent periodically by active workers
type WorkerHeartbeat struct {
	WorkerID   string    `json:"worker_id"`
	Hostname   string    `json:"hostname"`
	ActiveJobs int       `json:"active_jobs"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Status     string    `json:"status"` // "active", "shutting_down", "idle"
}
