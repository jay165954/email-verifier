package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/csvutil"
	pkgmodels "github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/storage"
)

var (
	ErrBulkJobNotFound          = errors.New("bulk verification job not found")
	ErrUnauthorizedBulkAccess   = errors.New("unauthorized access to bulk job")
	ErrCannotCancelCompletedJob = errors.New("cannot cancel a completed or failed job")
	ErrEmptyJobResults          = errors.New("bulk verification job has no completed results to download")
)

// BulkVerificationService manages batch CSV verification jobs, credit lifecycle, and result export
type BulkVerificationService interface {
	CreateBulkJob(ctx context.Context, userID, fileName string, emails []string, totalRows, duplicateCount int) (*models.BulkVerificationJob, error)
	CreateBulkJobWithSource(ctx context.Context, userID, fileName string, emails []string, totalRows, duplicateCount int, sourceReader io.Reader, sourceSize int64) (*models.BulkVerificationJob, error)
	GetJob(ctx context.Context, userID, jobID string) (*models.BulkVerificationJob, error)
	GetJobProgress(ctx context.Context, userID, jobID string) (*models.BulkJobProgress, error)
	ListJobs(ctx context.Context, userID string, offset, limit int) ([]*models.BulkVerificationJob, error)
	CancelJob(ctx context.Context, userID, jobID string) (*models.BulkCancelResponse, error)
	RecordJobResult(ctx context.Context, jobID string, result *models.SingleVerificationResponse, isError bool) error
	DownloadResultsCSV(ctx context.Context, userID, jobID string) ([]byte, string, error)
	GetPresignedDownloadURL(ctx context.Context, userID, jobID string, ttl time.Duration) (*models.PresignedDownloadResponse, error)
}

// BulkServiceConfig provides configuration dependencies for BulkVerificationService
type BulkServiceConfig struct {
	Database            database.Database
	JobQueue            queue.JobQueue
	RedisClient         queue.RedisClient
	VerificationService VerificationService
	Storage             storage.StorageService
}

// DefaultBulkVerificationService implements BulkVerificationService with Redis worker queueing
// and thread-safe in-memory caching fallback
type DefaultBulkVerificationService struct {
	db          database.Database
	jobQueue    queue.JobQueue
	redisClient queue.RedisClient
	verifySvc   VerificationService
	storage     storage.StorageService

	mu       sync.RWMutex
	jobs     map[string]*models.BulkVerificationJob
	userJobs map[string][]string // userID -> []jobID
}

// NewBulkVerificationService creates an initialized BulkVerificationService
func NewBulkVerificationService(cfg BulkServiceConfig) *DefaultBulkVerificationService {
	return &DefaultBulkVerificationService{
		db:          cfg.Database,
		jobQueue:    cfg.JobQueue,
		redisClient: cfg.RedisClient,
		verifySvc:   cfg.VerificationService,
		storage:     cfg.Storage,
		jobs:        make(map[string]*models.BulkVerificationJob),
		userJobs:    make(map[string][]string),
	}
}

// CreateBulkJob validates credits, creates a queued bulk job, atomically reserves credits,
// and pushes individual verification tasks to the Redis worker queue
func (s *DefaultBulkVerificationService) CreateBulkJob(
	ctx context.Context,
	userID, fileName string,
	emails []string,
	totalRows, duplicateCount int,
) (*models.BulkVerificationJob, error) {
	return s.CreateBulkJobWithSource(ctx, userID, fileName, emails, totalRows, duplicateCount, nil, 0)
}

// CreateBulkJobWithSource validates credits, uploads the raw source file to S3 (if provided),
// creates a queued bulk job, and queues verification tasks for workers
func (s *DefaultBulkVerificationService) CreateBulkJobWithSource(
	ctx context.Context,
	userID, fileName string,
	emails []string,
	totalRows, duplicateCount int,
	sourceReader io.Reader,
	sourceSize int64,
) (*models.BulkVerificationJob, error) {
	requiredCredits := int64(len(emails))
	if requiredCredits == 0 {
		return nil, errors.New("cannot create bulk verification job with zero emails")
	}

	// 1. Credit Check: verify user has sufficient balance before taking action
	if s.verifySvc != nil {
		balance, err := s.verifySvc.GetCredits(ctx, userID)
		if err != nil {
			return nil, err
		}
		if balance < requiredCredits {
			return nil, ErrInsufficientCredits
		}
	}

	jobID := GenerateUUID()
	now := time.Now().UTC()

	// 2. Atomic Credit Reservation
	if s.verifySvc != nil {
		desc := fmt.Sprintf("Bulk CSV verification reservation: %s (%d emails)", fileName, requiredCredits)
		if err := s.verifySvc.ReserveCredits(ctx, userID, requiredCredits, jobID, desc); err != nil {
			return nil, err
		}
	}

	// 3. Server-side S3 upload of raw CSV source if storage configured
	var sourceS3Key string
	if s.storage != nil && sourceReader != nil && sourceSize > 0 {
		safeFileName := storage.SanitizeFilename(fileName)
		s3Key, err := storage.BuildSafeS3Key(storage.DefaultUploadPrefix, userID, jobID, safeFileName)
		if err == nil {
			uploadRes, uploadErr := s.storage.Upload(ctx, s3Key, sourceReader, sourceSize, storage.ContentTypeCSV, map[string]string{
				"user_id":   userID,
				"job_id":    jobID,
				"file_name": safeFileName,
			})
			if uploadErr == nil && uploadRes != nil {
				sourceS3Key = uploadRes.Key
			}
		}
	}

	// 4. Construct Bulk Job Model
	job := &models.BulkVerificationJob{
		ID:                 jobID,
		UserID:             userID,
		FileName:           fileName,
		SourceS3Key:        sourceS3Key,
		TotalRows:          len(emails),
		ProcessedRows:      0,
		DeliverableCount:   0,
		UndeliverableCount: 0,
		RiskyCount:         0,
		UnknownCount:       0,
		DuplicateCount:     duplicateCount,
		Status:             models.BulkStatusQueued,
		CreditsReserved:    requiredCredits,
		CreditsUsed:        0,
		CreatedAt:          now,
		UpdatedAt:          now,
		Results:            make([]*models.SingleVerificationResponse, 0, len(emails)),
	}

	// 4. Save to in-memory store
	s.mu.Lock()
	s.jobs[jobID] = job
	s.userJobs[userID] = append(s.userJobs[userID], jobID)
	s.mu.Unlock()

	// 5. Save to Redis Queue Store (if available)
	if s.jobQueue != nil {
		pkgJob := toPkgBulkJob(job)
		_ = s.jobQueue.SaveBulkJob(ctx, pkgJob)
	}

	// 6. Push individual verification tasks to Redis Worker Queue
	if s.jobQueue != nil {
		enqueuedCount := 0
		for _, email := range emails {
			task := &pkgmodels.VerificationJob{
				JobID:       GenerateUUID(),
				BulkJobID:   jobID,
				UserID:      userID,
				Email:       email,
				CreatedAt:   now,
				MaxAttempts: 3,
			}
			_, err := s.jobQueue.Enqueue(ctx, task)
			if err != nil {
				// If enqueue failed on first task, refund reserved credits
				if enqueuedCount == 0 {
					if s.verifySvc != nil {
						_ = s.verifySvc.RefundCredits(ctx, userID, requiredCredits, jobID, "Refund for failed job enqueue: "+fileName)
					}
					s.mu.Lock()
					job.Status = models.BulkStatusFailed
					job.ErrorMessage = "Failed to enqueue tasks to Redis: " + err.Error()
					s.mu.Unlock()
					return nil, fmt.Errorf("failed to enqueue verification tasks: %w", err)
				}
			} else {
				enqueuedCount++
			}
		}
	}

	return job, nil
}

// GetJob retrieves a bulk job ensuring strict tenant isolation
func (s *DefaultBulkVerificationService) GetJob(ctx context.Context, userID, jobID string) (*models.BulkVerificationJob, error) {
	// Try fetching from Redis first for up-to-date telemetry
	if s.jobQueue != nil {
		pkgJob, err := s.jobQueue.GetBulkJob(ctx, jobID)
		if err == nil && pkgJob != nil {
			job := fromPkgBulkJob(pkgJob)
			if job.UserID != userID {
				return nil, ErrUnauthorizedBulkAccess
			}
			// Sync into local memory
			s.mu.Lock()
			s.jobs[jobID] = job
			s.mu.Unlock()
			return job, nil
		}
	}

	// Fallback to in-memory store
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()

	if !exists || job == nil {
		return nil, ErrBulkJobNotFound
	}

	if job.UserID != userID {
		return nil, ErrUnauthorizedBulkAccess
	}

	return job, nil
}

// GetJobProgress calculates real-time progress percentage and returns summary metrics
func (s *DefaultBulkVerificationService) GetJobProgress(ctx context.Context, userID, jobID string) (*models.BulkJobProgress, error) {
	job, err := s.GetJob(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}

	progressPct := 0.0
	if job.TotalRows > 0 {
		progressPct = (float64(job.ProcessedRows) / float64(job.TotalRows)) * 100.0
		if progressPct > 100.0 {
			progressPct = 100.0
		}
	}

	return &models.BulkJobProgress{
		JobID:              job.ID,
		FileName:           job.FileName,
		Status:             job.Status,
		SourceS3Key:        job.SourceS3Key,
		ResultS3Key:        job.ResultS3Key,
		TotalRows:          job.TotalRows,
		ProcessedRows:      job.ProcessedRows,
		ProgressPercentage: progressPct,
		DeliverableCount:   job.DeliverableCount,
		UndeliverableCount: job.UndeliverableCount,
		RiskyCount:         job.RiskyCount,
		UnknownCount:       job.UnknownCount,
		CreditsReserved:    job.CreditsReserved,
		CreditsUsed:        job.CreditsUsed,
		ErrorMessage:       job.ErrorMessage,
		CreatedAt:          job.CreatedAt,
		UpdatedAt:          job.UpdatedAt,
	}, nil
}

// ListJobs returns user's bulk jobs with tenant isolation and newest-first ordering
func (s *DefaultBulkVerificationService) ListJobs(ctx context.Context, userID string, offset, limit int) ([]*models.BulkVerificationJob, error) {
	var userJobs []*models.BulkVerificationJob

	// Fetch from Redis if available
	if s.jobQueue != nil {
		pkgJobs, err := s.jobQueue.ListUserBulkJobs(ctx, userID)
		if err == nil && len(pkgJobs) > 0 {
			for _, pj := range pkgJobs {
				userJobs = append(userJobs, fromPkgBulkJob(pj))
			}
		}
	}

	// If Redis was empty or unavailable, use local store
	if len(userJobs) == 0 {
		s.mu.RLock()
		jobIDs := s.userJobs[userID]
		for _, id := range jobIDs {
			if j, ok := s.jobs[id]; ok && j != nil {
				userJobs = append(userJobs, j)
			}
		}
		s.mu.RUnlock()
	}

	// Sort newest first
	sort.Slice(userJobs, func(i, j int) bool {
		return userJobs[i].CreatedAt.After(userJobs[j].CreatedAt)
	})

	if offset < 0 {
		offset = 0
	}
	if offset >= len(userJobs) {
		return []*models.BulkVerificationJob{}, nil
	}
	userJobs = userJobs[offset:]

	if limit > 0 && limit < len(userJobs) {
		userJobs = userJobs[:limit]
	}

	return userJobs, nil
}

// CancelJob cancels an active bulk job and refunds any unused reserved credits
func (s *DefaultBulkVerificationService) CancelJob(ctx context.Context, userID, jobID string) (*models.BulkCancelResponse, error) {
	job, err := s.GetJob(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}

	if job.Status == models.BulkStatusCompleted || job.Status == models.BulkStatusFailed {
		return nil, ErrCannotCancelCompletedJob
	}

	if job.Status == models.BulkStatusCancelled {
		return &models.BulkCancelResponse{
			JobID:           jobID,
			Status:          models.BulkStatusCancelled,
			CreditsRefunded: 0,
			Message:         "Job is already cancelled",
		}, nil
	}

	s.mu.Lock()
	job.Status = models.BulkStatusCancelled
	now := time.Now().UTC()
	job.UpdatedAt = now

	// Calculate unused reserved credits to refund
	unusedCredits := job.CreditsReserved - job.CreditsUsed
	if unusedCredits < 0 {
		unusedCredits = 0
	}
	job.CreditsReserved = job.CreditsUsed
	s.mu.Unlock()

	// Refund unused credits to user balance
	if unusedCredits > 0 && s.verifySvc != nil {
		refundDesc := fmt.Sprintf("Refund for cancelled bulk job: %s", job.FileName)
		_ = s.verifySvc.RefundCredits(ctx, userID, unusedCredits, jobID, refundDesc)
	}

	// Cancel in Redis
	if s.jobQueue != nil {
		_ = s.jobQueue.CancelBulkJob(ctx, jobID)
	}

	return &models.BulkCancelResponse{
		JobID:           jobID,
		Status:          models.BulkStatusCancelled,
		CreditsRefunded: unusedCredits,
		Message:         fmt.Sprintf("Job cancelled successfully. %d unused credits refunded.", unusedCredits),
	}, nil
}

// RecordJobResult records a finished single email verification into the bulk job aggregate metrics
func (s *DefaultBulkVerificationService) RecordJobResult(
	ctx context.Context,
	jobID string,
	result *models.SingleVerificationResponse,
	isError bool,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	job, exists := s.jobs[jobID]
	if !exists || job == nil {
		return ErrBulkJobNotFound
	}

	if job.Status == models.BulkStatusCancelled {
		return nil // Ignore items arriving after cancellation
	}

	now := time.Now().UTC()
	if job.Status == models.BulkStatusQueued {
		job.Status = models.BulkStatusProcessing
		job.StartedAt = &now
	}

	job.ProcessedRows++
	job.CreditsUsed++
	job.UpdatedAt = now

	if result != nil {
		job.Results = append(job.Results, result)
		switch strings.ToLower(result.Status) {
		case "deliverable":
			job.DeliverableCount++
		case "undeliverable":
			job.UndeliverableCount++
		case "risky":
			job.RiskyCount++
		case "unknown":
			job.UnknownCount++
		default:
			job.UnknownCount++
		}
	} else if isError {
		job.UnknownCount++
	}

	// Consume 1 reserved credit
	if s.verifySvc != nil {
		_ = s.verifySvc.ConsumeReservedCredits(ctx, job.UserID, 1, jobID, "Processed bulk email row")
	}

	if job.ProcessedRows >= job.TotalRows {
		job.Status = models.BulkStatusCompleted
		job.CompletedAt = &now
	}

	pkgJob := toPkgBulkJob(job)

	// Sync to Redis
	if s.jobQueue != nil {
		_ = s.jobQueue.SaveBulkJob(ctx, pkgJob)
	}

	return nil
}

// DownloadResultsCSV produces a safe downloadable CSV with anti-formula injection protections
// and caches the generated result file to private S3 storage
func (s *DefaultBulkVerificationService) DownloadResultsCSV(ctx context.Context, userID, jobID string) ([]byte, string, error) {
	job, err := s.GetJob(ctx, userID, jobID)
	if err != nil {
		return nil, "", err
	}

	cleanFileName := storage.SanitizeFilename(job.FileName)
	downloadName := fmt.Sprintf("verified_%s", cleanFileName)

	// 1. If already stored in S3, download from S3
	if s.storage != nil && job.ResultS3Key != "" {
		if exists, _ := s.storage.Exists(ctx, job.ResultS3Key); exists {
			rc, _, _, err := s.storage.Download(ctx, job.ResultS3Key)
			if err == nil {
				defer rc.Close()
				s3Data, err := io.ReadAll(rc)
				if err == nil && len(s3Data) > 0 {
					return s3Data, downloadName, nil
				}
			}
		}
	}

	// 2. Generate CSV bytes from verification results
	var pkgResults []*pkgmodels.SingleVerificationResponse
	for _, r := range job.Results {
		if r == nil {
			continue
		}
		pkgResults = append(pkgResults, &pkgmodels.SingleVerificationResponse{
			ID:                   r.ID,
			Email:                r.Email,
			Status:               r.Status,
			Score:                r.Score,
			RiskLevel:            r.RiskLevel,
			Reason:               r.Reason,
			Domain:               r.Domain,
			Provider:             r.Provider,
			IsDeliverable:        r.IsDeliverable,
			IsRisky:              r.IsRisky,
			IsDisposable:         r.IsDisposable,
			IsRole:               r.IsRole,
			IsCatchAll:           r.IsCatchAll,
			VerifiedAt:           r.VerifiedAt,
			VerificationDuration: r.VerificationDuration,
		})
	}

	csvBytes, err := csvutil.GenerateResultsCSV(pkgResults)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate CSV export: %w", err)
	}

	// 3. Save generated results to S3 for fast future downloads and presigned URLs
	if s.storage != nil {
		resultKey, err := storage.BuildSafeS3Key(storage.DefaultProcessedPrefix, userID, jobID, "results.csv")
		if err == nil {
			uploadRes, uploadErr := s.storage.Upload(ctx, resultKey, bytes.NewReader(csvBytes), int64(len(csvBytes)), storage.ContentTypeCSV, map[string]string{
				"user_id":   userID,
				"job_id":    jobID,
				"file_name": downloadName,
			})
			if uploadErr == nil && uploadRes != nil {
				job.ResultS3Key = uploadRes.Key
				s.mu.Lock()
				s.jobs[jobID] = job
				s.mu.Unlock()
				if s.jobQueue != nil {
					_ = s.jobQueue.SaveBulkJob(ctx, toPkgBulkJob(job))
				}
			}
		}
	}

	return csvBytes, downloadName, nil
}

// GetPresignedDownloadURL generates a secure, time-limited presigned S3 download link
// ensuring AWS credentials and permanent URLs are NEVER exposed to the frontend
func (s *DefaultBulkVerificationService) GetPresignedDownloadURL(ctx context.Context, userID, jobID string, ttl time.Duration) (*models.PresignedDownloadResponse, error) {
	job, err := s.GetJob(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}
	if len(job.Results) == 0 && job.ProcessedRows == 0 {
		return nil, ErrEmptyJobResults
	}

	if ttl <= 0 {
		ttl = storage.DefaultPresignedTTL
	}

	cleanFileName := storage.SanitizeFilename(job.FileName)
	downloadName := fmt.Sprintf("verified_%s", cleanFileName)

	if s.storage == nil {
		return nil, errors.New("s3 storage is not configured for presigned download")
	}

	// Ensure results CSV has been generated and uploaded to S3
	if job.ResultS3Key == "" {
		_, _, err := s.DownloadResultsCSV(ctx, userID, jobID)
		if err != nil {
			return nil, err
		}
		job, err = s.GetJob(ctx, userID, jobID)
		if err != nil {
			return nil, err
		}
	}

	if job.ResultS3Key == "" {
		return nil, errors.New("failed to generate S3 storage key for results")
	}

	presignedURL, err := s.storage.GetPresignedDownloadURL(ctx, job.ResultS3Key, downloadName, ttl)
	if err != nil {
		return nil, fmt.Errorf("failed to generate presigned download URL: %w", err)
	}

	return &models.PresignedDownloadResponse{
		JobID:       jobID,
		DownloadURL: presignedURL,
		FileName:    downloadName,
		ExpiresIn:   int(ttl.Seconds()),
	}, nil
}

// Helper converters between internal/models and pkg/models
func toPkgBulkJob(j *models.BulkVerificationJob) *pkgmodels.BulkVerificationJob {
	if j == nil {
		return nil
	}
	var results []*pkgmodels.SingleVerificationResponse
	for _, r := range j.Results {
		if r == nil {
			continue
		}
		results = append(results, &pkgmodels.SingleVerificationResponse{
			ID:                   r.ID,
			Email:                r.Email,
			Status:               r.Status,
			Score:                r.Score,
			RiskLevel:            r.RiskLevel,
			Reason:               r.Reason,
			Domain:               r.Domain,
			Provider:             r.Provider,
			IsDeliverable:        r.IsDeliverable,
			IsRisky:              r.IsRisky,
			IsDisposable:         r.IsDisposable,
			IsRole:               r.IsRole,
			IsCatchAll:           r.IsCatchAll,
			VerifiedAt:           r.VerifiedAt,
			VerificationDuration: r.VerificationDuration,
		})
	}

	return &pkgmodels.BulkVerificationJob{
		ID:                 j.ID,
		UserID:             j.UserID,
		FileName:           j.FileName,
		SourceS3Key:        j.SourceS3Key,
		ResultS3Key:        j.ResultS3Key,
		TotalRows:          j.TotalRows,
		ProcessedRows:      j.ProcessedRows,
		DeliverableCount:   j.DeliverableCount,
		UndeliverableCount: j.UndeliverableCount,
		RiskyCount:         j.RiskyCount,
		UnknownCount:       j.UnknownCount,
		DuplicateCount:     j.DuplicateCount,
		Status:             j.Status,
		CreditsReserved:    j.CreditsReserved,
		CreditsUsed:        j.CreditsUsed,
		ErrorMessage:       j.ErrorMessage,
		StartedAt:          j.StartedAt,
		CompletedAt:        j.CompletedAt,
		CreatedAt:          j.CreatedAt,
		UpdatedAt:          j.UpdatedAt,
		Results:            results,
	}
}

func fromPkgBulkJob(pj *pkgmodels.BulkVerificationJob) *models.BulkVerificationJob {
	if pj == nil {
		return nil
	}
	var results []*models.SingleVerificationResponse
	for _, r := range pj.Results {
		if r == nil {
			continue
		}
		results = append(results, &models.SingleVerificationResponse{
			ID:                   r.ID,
			Email:                r.Email,
			Status:               r.Status,
			Score:                r.Score,
			RiskLevel:            r.RiskLevel,
			Reason:               r.Reason,
			Domain:               r.Domain,
			Provider:             r.Provider,
			IsDeliverable:        r.IsDeliverable,
			IsRisky:              r.IsRisky,
			IsDisposable:         r.IsDisposable,
			IsRole:               r.IsRole,
			IsCatchAll:           r.IsCatchAll,
			VerifiedAt:           r.VerifiedAt,
			VerificationDuration: r.VerificationDuration,
		})
	}

	return &models.BulkVerificationJob{
		ID:                 pj.ID,
		UserID:             pj.UserID,
		FileName:           pj.FileName,
		SourceS3Key:        pj.SourceS3Key,
		ResultS3Key:        pj.ResultS3Key,
		TotalRows:          pj.TotalRows,
		ProcessedRows:      pj.ProcessedRows,
		DeliverableCount:   pj.DeliverableCount,
		UndeliverableCount: pj.UndeliverableCount,
		RiskyCount:         pj.RiskyCount,
		UnknownCount:       pj.UnknownCount,
		DuplicateCount:     pj.DuplicateCount,
		Status:             pj.Status,
		CreditsReserved:    pj.CreditsReserved,
		CreditsUsed:        pj.CreditsUsed,
		ErrorMessage:       pj.ErrorMessage,
		StartedAt:          pj.StartedAt,
		CompletedAt:        pj.CompletedAt,
		CreatedAt:          pj.CreatedAt,
		UpdatedAt:          pj.UpdatedAt,
		Results:            results,
	}
}
