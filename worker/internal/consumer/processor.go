package consumer

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/verifier"
	"github.com/emailverifierpro/worker/internal/store"
)

// PipelineExecutor abstracts the email verification pipeline
type PipelineExecutor interface {
	Verify(ctx context.Context, rawEmail string) *verifier.EmailResult
}

// DomainPermitAcquirer abstracts per-domain concurrency limiting
type DomainPermitAcquirer interface {
	Acquire(ctx context.Context, domain string) (func(), error)
}

// VerificationProcessor integrates the verification pipeline, domain limiter, and Supabase store
type VerificationProcessor struct {
	pipeline      PipelineExecutor
	domainLimiter DomainPermitAcquirer
	store         store.ResultStore
	logger        *slog.Logger
}

// NewVerificationProcessor initializes a production-grade verification job processor
func NewVerificationProcessor(
	pipeline PipelineExecutor,
	limiter DomainPermitAcquirer,
	resStore store.ResultStore,
	logger *slog.Logger,
) *VerificationProcessor {
	if logger == nil {
		logger = slog.Default()
	}
	return &VerificationProcessor{
		pipeline:      pipeline,
		domainLimiter: limiter,
		store:         resStore,
		logger:        logger,
	}
}

// ProcessJob executes verification with per-domain throttling, pipeline verification, and Supabase persistence
func (vp *VerificationProcessor) ProcessJob(ctx context.Context, job *models.VerificationJob) (*models.SingleVerificationResponse, error) {
	if job == nil {
		return nil, fmt.Errorf("cannot process nil job")
	}

	start := time.Now()

	// 1. Extract domain for per-domain concurrency throttling
	domain := ""
	parts := strings.Split(job.Email, "@")
	if len(parts) == 2 {
		domain = strings.ToLower(strings.TrimSpace(parts[1]))
	}

	// 2. Acquire per-domain concurrency slot if limiter configured
	if vp.domainLimiter != nil && domain != "" {
		release, err := vp.domainLimiter.Acquire(ctx, domain)
		if err != nil {
			return nil, fmt.Errorf("per-domain concurrency throttle error for %s: %w", domain, err)
		}
		defer release()
	}

	// 3. Execute full 13-stage verification pipeline
	emailResult := vp.pipeline.Verify(ctx, job.Email)
	if emailResult == nil {
		return nil, fmt.Errorf("verification pipeline returned nil result for email: %s", job.Email)
	}

	// 4. Map verification outcome to response format
	resp := EmailResultToResponse(emailResult, job.JobID)

	// 5. Persist to Supabase with automatic offline buffering guarantee
	if vp.store != nil {
		if err := vp.store.SaveVerificationResult(ctx, job, resp); err != nil {
			vp.logger.Warn("Failed to persist verification result to Supabase immediately (safely buffered)",
				"job_id", job.JobID,
				"email", job.Email,
				"error", err.Error(),
			)
			// Do not fail the verification since result is safely buffered in ResultStore
		}

		_ = vp.store.UpdateJobStatus(ctx, job.JobID, models.JobStatusCompleted, "")
	}

	corrID := job.CorrelationID
	if corrID == "" {
		corrID = job.JobID
	}

	vp.logger.Info("Verification completed",
		"job_id", job.JobID,
		"correlation_id", corrID,
		"user_id", job.UserID,
		"email", job.Email,
		"domain", resp.Domain,
		"status", resp.Status,
		"score", resp.Score,
		"risk_level", resp.RiskLevel,
		"duration_ms", float64(time.Since(start).Microseconds())/1000.0,
	)

	return resp, nil
}

// EmailResultToResponse converts a verifier.EmailResult into a models.SingleVerificationResponse
func EmailResultToResponse(res *verifier.EmailResult, jobID string) *models.SingleVerificationResponse {
	if res == nil {
		return nil
	}

	checks := make([]models.VerificationCheck, len(res.Checks))
	for i, c := range res.Checks {
		checks[i] = models.VerificationCheck{
			Name:       c.Name,
			Passed:     c.Passed,
			Status:     c.Status,
			Details:    c.Details,
			DurationMs: c.DurationMs,
		}
	}

	return &models.SingleVerificationResponse{
		ID:                   jobID,
		Email:                res.Email,
		Status:               res.Status,
		Score:                res.Score,
		RiskLevel:            res.RiskLevel,
		RiskScore:            res.RiskScore,
		Reason:               string(res.Reason),
		ReasonCodes:          res.ReasonCodes,
		Checks:               checks,
		Domain:               res.Domain,
		Provider:             res.Provider,
		IsDeliverable:        res.IsDeliverable,
		IsRisky:              res.IsRisky,
		IsDisposable:         res.IsDisposable,
		IsRole:               res.IsRole,
		IsCatchAll:           res.IsCatchAll,
		VerifiedAt:           res.VerifiedAt,
		VerificationDuration: res.DurationMs / 1000.0,
	}
}
