package store

import (
	"context"

	"github.com/emailverifierpro/backend/pkg/models"
)

// ResultStore defines persistence operations for email verification outcomes and job updates
type ResultStore interface {
	SaveVerificationResult(ctx context.Context, job *models.VerificationJob, result *models.SingleVerificationResponse) error
	UpdateJobStatus(ctx context.Context, jobID string, status string, errMsg string) error
	GetBufferedCount() int
	FlushBuffered(ctx context.Context) error
	Close() error
}
