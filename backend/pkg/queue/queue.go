package queue

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

const (
	defaultMaxAttempts = 3
	defaultBaseBackoff = 1 * time.Second
	defaultMaxBackoff  = 1 * time.Hour

	keyPendingJobs    = "jobs:pending"
	keyProcessingJobs = "jobs:processing"
	keyDelayedJobs    = "jobs:delayed"
	keyDeadLetter     = "jobs:dead_letter"
	keyJobDataPrefix  = "jobs:data:"
	keyIdempPrefix    = "jobs:idemp:"
	keyWorkerHB       = "worker:heartbeat:"
	keyBulkJobPrefix  = "bulk:job:"
	keyBulkUserPrefix = "bulk:user:"
)

// JobQueue defines all queuing, scheduling, retry, and worker lifecycle operations
type JobQueue interface {
	Enqueue(ctx context.Context, job *models.VerificationJob) (*models.VerificationJob, error)
	Dequeue(ctx context.Context, timeout time.Duration) (*models.VerificationJob, error)
	Complete(ctx context.Context, jobID string, result *models.SingleVerificationResponse) error
	Retry(ctx context.Context, jobID string, processingErr error) (*models.VerificationJob, error)
	GetJob(ctx context.Context, jobID string) (*models.VerificationJob, error)
	MoveToDeadLetter(ctx context.Context, jobID string, reason string) error
	GetDeadLetterJobs(ctx context.Context, offset, limit int64) ([]*models.VerificationJob, error)
	RequeueDeadLetter(ctx context.Context, jobID string) (*models.VerificationJob, error)
	RegisterHeartbeat(ctx context.Context, hb models.WorkerHeartbeat, ttl time.Duration) error
	GetActiveWorkers(ctx context.Context) ([]models.WorkerHeartbeat, error)
	GracefulShutdown(ctx context.Context, inFlight []*models.VerificationJob) error
	IsHealthy(ctx context.Context) bool
	Close() error

	// Zombie failure recovery and in-flight inspection
	RecoverZombieJobs(ctx context.Context, leaseTimeout time.Duration) ([]*models.VerificationJob, error)
	GetProcessingJobs(ctx context.Context) ([]*models.VerificationJob, error)

	// Bulk CSV verification job operations
	SaveBulkJob(ctx context.Context, job *models.BulkVerificationJob) error
	GetBulkJob(ctx context.Context, bulkJobID string) (*models.BulkVerificationJob, error)
	UpdateBulkJobProgress(ctx context.Context, bulkJobID string, result *models.SingleVerificationResponse, failed bool) error
	CancelBulkJob(ctx context.Context, bulkJobID string) error
	ListUserBulkJobs(ctx context.Context, userID string) ([]*models.BulkVerificationJob, error)
}

// QueueConfig allows tuning backoff policies and timeouts
type QueueConfig struct {
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
	MaxAttempts int
}

// RedisJobQueue implements JobQueue on top of RedisClient
type RedisJobQueue struct {
	client      RedisClient
	baseBackoff time.Duration
	maxBackoff  time.Duration
	maxAttempts int
	mu          sync.RWMutex
}

// NewRedisJobQueue initializes a production Redis job queue
func NewRedisJobQueue(client RedisClient, cfg QueueConfig) *RedisJobQueue {
	baseBackoff := cfg.BaseBackoff
	if baseBackoff <= 0 {
		baseBackoff = defaultBaseBackoff
	}
	maxBackoff := cfg.MaxBackoff
	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}
	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}

	return &RedisJobQueue{
		client:      client,
		baseBackoff: baseBackoff,
		maxBackoff:  maxBackoff,
		maxAttempts: maxAttempts,
	}
}

func generateUUID() string {
	var uuid [16]byte
	_, _ = rand.Read(uuid[:])
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

func (q *RedisJobQueue) IsHealthy(ctx context.Context) bool {
	if q.client == nil {
		return false
	}
	return q.client.Ping(ctx) == nil
}

func (q *RedisJobQueue) Close() error {
	if q.client != nil {
		return q.client.Close()
	}
	return nil
}

// Enqueue pushes a new verification job to the queue with idempotency protection
func (q *RedisJobQueue) Enqueue(ctx context.Context, job *models.VerificationJob) (*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	now := time.Now().UTC()

	// 1. Idempotency Check: if idempotency key provided, check if already enqueued
	if job.IdempotencyKey != "" {
		idempKey := fmt.Sprintf("%s%s:%s", keyIdempPrefix, job.UserID, job.IdempotencyKey)
		existingJobID, err := q.client.Get(ctx, idempKey)
		if err == nil && existingJobID != "" {
			existingJob, err := q.GetJob(ctx, existingJobID)
			if err == nil && existingJob != nil {
				return existingJob, nil
			}
		}
	}

	// 2. Normalize and assign job metadata
	if job.JobID == "" {
		job.JobID = generateUUID()
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	job.Status = models.JobStatusPending
	if job.MaxAttempts <= 0 {
		job.MaxAttempts = q.maxAttempts
	}

	// 3. Persist Job Data
	dataBytes, err := json.Marshal(job)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize job: %w", err)
	}

	jobDataKey := keyJobDataPrefix + job.JobID
	if err := q.client.Set(ctx, jobDataKey, string(dataBytes), 7*24*time.Hour); err != nil {
		return nil, err
	}

	// 4. Record Idempotency Mapping (valid for 7 days)
	if job.IdempotencyKey != "" {
		idempKey := fmt.Sprintf("%s%s:%s", keyIdempPrefix, job.UserID, job.IdempotencyKey)
		_ = q.client.Set(ctx, idempKey, job.JobID, 7*24*time.Hour)
	}

	// 5. Push to Pending Queue
	if _, err := q.client.RPush(ctx, keyPendingJobs, job.JobID); err != nil {
		return nil, err
	}

	return job, nil
}

// promoteDelayedJobs checks for delayed retry jobs whose backoff time has arrived
func (q *RedisJobQueue) promoteDelayedJobs(ctx context.Context) error {
	nowUnix := float64(time.Now().UTC().UnixNano()) / 1e9
	readyJobIDs, err := q.client.ZRangeByScore(ctx, keyDelayedJobs, 0, nowUnix, 0, 100)
	if err != nil {
		return err
	}

	for _, jobID := range readyJobIDs {
		if _, err := q.client.ZRem(ctx, keyDelayedJobs, jobID); err == nil {
			job, err := q.GetJob(ctx, jobID)
			if err == nil && job != nil {
				job.Status = models.JobStatusPending
				job.UpdatedAt = time.Now().UTC()
				dataBytes, _ := json.Marshal(job)
				_ = q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour)
			}
			_, _ = q.client.RPush(ctx, keyPendingJobs, jobID)
		}
	}
	return nil
}

// Dequeue retrieves the next eligible job, promoting any mature delayed retries first
func (q *RedisJobQueue) Dequeue(ctx context.Context, timeout time.Duration) (*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	_ = q.promoteDelayedJobs(ctx)

	var jobID string
	if timeout > 0 {
		_, val, err := q.client.BLPop(ctx, timeout, keyPendingJobs)
		if err != nil {
			if errors.Is(err, ErrNilReply) {
				return nil, nil
			}
			return nil, err
		}
		jobID = val
	} else {
		val, err := q.client.LPop(ctx, keyPendingJobs)
		if err != nil {
			if errors.Is(err, ErrNilReply) {
				return nil, nil
			}
			return nil, err
		}
		jobID = val
	}

	if jobID == "" {
		return nil, nil
	}

	job, err := q.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	job.Attempt++
	job.Status = models.JobStatusProcessing
	job.StartedAt = &now
	job.UpdatedAt = now

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	if err := q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour); err != nil {
		return nil, err
	}

	score := float64(now.UnixNano()) / 1e9
	_ = q.client.ZAdd(ctx, keyProcessingJobs, score, job.JobID)

	return job, nil
}

// Complete marks a job as successfully finished and saves the outcome
func (q *RedisJobQueue) Complete(ctx context.Context, jobID string, result *models.SingleVerificationResponse) error {
	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)

	job, err := q.GetJob(ctx, jobID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	job.Status = models.JobStatusCompleted
	job.CompletedAt = &now
	job.UpdatedAt = now
	job.Result = result

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return err
	}
	if err := q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour); err != nil {
		return err
	}

	if job.BulkJobID != "" {
		_ = q.UpdateBulkJobProgress(ctx, job.BulkJobID, result, false)
	}
	return nil
}

// Retry handles failures by scheduling delayed retries or routing to dead-letter queue
func (q *RedisJobQueue) Retry(ctx context.Context, jobID string, processingErr error) (*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)

	job, err := q.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}

	errMsg := ""
	if processingErr != nil {
		errMsg = processingErr.Error()
	}
	job.LastError = errMsg

	if job.Attempt >= job.MaxAttempts {
		if err := q.MoveToDeadLetter(ctx, job.JobID, errMsg); err != nil {
			return nil, err
		}
		job.Status = models.JobStatusDeadLetter
		return job, nil
	}

	exponent := float64(job.Attempt - 1)
	if exponent < 0 {
		exponent = 0
	}
	backoffSec := q.baseBackoff.Seconds() * math.Pow(2, exponent)
	delay := time.Duration(backoffSec * float64(time.Second))
	if delay > q.maxBackoff {
		delay = q.maxBackoff
	}

	now := time.Now().UTC()
	backoffUntil := now.Add(delay)
	job.BackoffUntil = &backoffUntil
	job.Status = models.JobStatusRetryDelayed
	job.UpdatedAt = now

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	if err := q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour); err != nil {
		return nil, err
	}

	score := float64(backoffUntil.UnixNano()) / 1e9
	if err := q.client.ZAdd(ctx, keyDelayedJobs, score, job.JobID); err != nil {
		return nil, err
	}

	return job, nil
}

// GetJob retrieves current job state and details by ID
func (q *RedisJobQueue) GetJob(ctx context.Context, jobID string) (*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	dataStr, err := q.client.Get(ctx, keyJobDataPrefix+jobID)
	if err != nil {
		if errors.Is(err, ErrKeyNotFound) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}

	var job models.VerificationJob
	if err := json.Unmarshal([]byte(dataStr), &job); err != nil {
		return nil, fmt.Errorf("failed to deserialize job data: %w", err)
	}

	return &job, nil
}

// MoveToDeadLetter transfers an unrecoverable job into the dead-letter queue (DLQ)
func (q *RedisJobQueue) MoveToDeadLetter(ctx context.Context, jobID string, reason string) error {
	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)

	job, err := q.GetJob(ctx, jobID)
	if err != nil {
		return err
	}

	job.Status = models.JobStatusDeadLetter
	job.LastError = reason
	job.UpdatedAt = time.Now().UTC()

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return err
	}
	if err := q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 14*24*time.Hour); err != nil {
		return err
	}

	if _, err := q.client.RPush(ctx, keyDeadLetter, job.JobID); err != nil {
		return err
	}

	if job.BulkJobID != "" {
		_ = q.UpdateBulkJobProgress(ctx, job.BulkJobID, nil, true)
	}
	return nil
}

// GetDeadLetterJobs inspects dead-letter queue contents with pagination
func (q *RedisJobQueue) GetDeadLetterJobs(ctx context.Context, offset, limit int64) ([]*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	keys, err := q.client.Keys(ctx, keyJobDataPrefix+"*")
	if err != nil {
		return nil, err
	}

	var deadLetterJobs []*models.VerificationJob
	for _, k := range keys {
		jobID := strings.TrimPrefix(k, keyJobDataPrefix)
		job, err := q.GetJob(ctx, jobID)
		if err == nil && job != nil && job.Status == models.JobStatusDeadLetter {
			deadLetterJobs = append(deadLetterJobs, job)
		}
	}

	if offset > 0 && offset < int64(len(deadLetterJobs)) {
		deadLetterJobs = deadLetterJobs[offset:]
	}
	if limit > 0 && limit < int64(len(deadLetterJobs)) {
		deadLetterJobs = deadLetterJobs[:limit]
	}

	return deadLetterJobs, nil
}

// RequeueDeadLetter moves a dead-letter job back to pending for reprocessing
func (q *RedisJobQueue) RequeueDeadLetter(ctx context.Context, jobID string) (*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	job, err := q.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}

	job.Status = models.JobStatusPending
	job.Attempt = 0
	job.LastError = ""
	job.UpdatedAt = time.Now().UTC()

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	if err := q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour); err != nil {
		return nil, err
	}

	if _, err := q.client.RPush(ctx, keyPendingJobs, job.JobID); err != nil {
		return nil, err
	}

	return job, nil
}

// RegisterHeartbeat records telemetry indicating a worker is active and healthy
func (q *RedisJobQueue) RegisterHeartbeat(ctx context.Context, hb models.WorkerHeartbeat, ttl time.Duration) error {
	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	if ttl <= 0 {
		ttl = 10 * time.Second
	}
	hb.LastSeenAt = time.Now().UTC()
	hb.ExpiresAt = hb.LastSeenAt.Add(ttl)

	dataBytes, err := json.Marshal(hb)
	if err != nil {
		return err
	}

	key := keyWorkerHB + hb.WorkerID
	return q.client.Set(ctx, key, string(dataBytes), ttl)
}

// GetActiveWorkers queries currently beating workers across the cluster
func (q *RedisJobQueue) GetActiveWorkers(ctx context.Context) ([]models.WorkerHeartbeat, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	keys, err := q.client.Keys(ctx, keyWorkerHB+"*")
	if err != nil {
		return nil, err
	}

	var workers []models.WorkerHeartbeat
	for _, k := range keys {
		val, err := q.client.Get(ctx, k)
		if err == nil && val != "" {
			var hb models.WorkerHeartbeat
			if err := json.Unmarshal([]byte(val), &hb); err == nil {
				workers = append(workers, hb)
			}
		}
	}
	return workers, nil
}

// GracefulShutdown ensures in-flight jobs that cannot finish before termination are returned safely to pending
func (q *RedisJobQueue) GracefulShutdown(ctx context.Context, inFlight []*models.VerificationJob) error {
	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	for _, job := range inFlight {
		if job.Status == models.JobStatusProcessing {
			_, _ = q.client.ZRem(ctx, keyProcessingJobs, job.JobID)
			job.Status = models.JobStatusPending
			job.UpdatedAt = time.Now().UTC()

			dataBytes, err := json.Marshal(job)
			if err == nil {
				_ = q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour)
			}
			_, _ = q.client.RPush(ctx, keyPendingJobs, job.JobID)
		}
	}
	return nil
}

// RecoverZombieJobs identifies jobs stuck in processing whose worker died or exceeded lease timeout, restoring them safely to pending
func (q *RedisJobQueue) RecoverZombieJobs(ctx context.Context, leaseTimeout time.Duration) ([]*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	if leaseTimeout <= 0 {
		leaseTimeout = 30 * time.Second
	}

	activeWorkers, _ := q.GetActiveWorkers(ctx)
	activeWorkerMap := make(map[string]bool)
	for _, w := range activeWorkers {
		activeWorkerMap[w.WorkerID] = true
	}

	now := time.Now().UTC()
	nowUnix := float64(now.UnixNano()) / 1e9

	// Inspect all jobs currently recorded in processing sorted set
	processingIDs, err := q.client.ZRangeByScore(ctx, keyProcessingJobs, 0, nowUnix, 0, 500)
	if err != nil {
		return nil, err
	}

	var recovered []*models.VerificationJob
	for _, jobID := range processingIDs {
		job, err := q.GetJob(ctx, jobID)
		if err != nil || job == nil {
			_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)
			continue
		}

		if job.Status != models.JobStatusProcessing {
			// Already transitioned or finished
			_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)
			continue
		}

		isTimedOut := false
		if job.StartedAt != nil {
			isTimedOut = now.Sub(*job.StartedAt) > leaseTimeout
		} else {
			isTimedOut = true
		}

		isWorkerDead := false
		if job.WorkerID != "" && !activeWorkerMap[job.WorkerID] {
			isWorkerDead = true
		}

		if isTimedOut || isWorkerDead {
			_, _ = q.client.ZRem(ctx, keyProcessingJobs, jobID)

			recoveryReason := fmt.Sprintf("recovered zombie job from worker %s (timeout: %v, workerDead: %v)", job.WorkerID, isTimedOut, isWorkerDead)
			job.LastError = recoveryReason

			if job.Attempt >= job.MaxAttempts {
				_ = q.MoveToDeadLetter(ctx, job.JobID, recoveryReason)
				job.Status = models.JobStatusDeadLetter
			} else {
				job.Status = models.JobStatusPending
				job.WorkerID = ""
				job.StartedAt = nil
				job.UpdatedAt = now

				dataBytes, err := json.Marshal(job)
				if err == nil {
					_ = q.client.Set(ctx, keyJobDataPrefix+job.JobID, string(dataBytes), 7*24*time.Hour)
				}
				_, _ = q.client.RPush(ctx, keyPendingJobs, job.JobID)
			}
			recovered = append(recovered, job)
		}
	}

	return recovered, nil
}

// GetProcessingJobs returns all verification jobs currently marked as processing
func (q *RedisJobQueue) GetProcessingJobs(ctx context.Context) ([]*models.VerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	nowUnix := float64(time.Now().UTC().UnixNano()) / 1e9
	processingIDs, err := q.client.ZRangeByScore(ctx, keyProcessingJobs, 0, nowUnix+1000, 0, 500)
	if err != nil {
		return nil, err
	}

	var jobs []*models.VerificationJob
	for _, jobID := range processingIDs {
		job, err := q.GetJob(ctx, jobID)
		if err == nil && job != nil && job.Status == models.JobStatusProcessing {
			jobs = append(jobs, job)
		}
	}
	return jobs, nil
}

// SaveBulkJob persists a bulk verification job in Redis
func (q *RedisJobQueue) SaveBulkJob(ctx context.Context, job *models.BulkVerificationJob) error {
	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("failed to serialize bulk job: %w", err)
	}

	key := keyBulkJobPrefix + job.ID
	if err := q.client.Set(ctx, key, string(dataBytes), 7*24*time.Hour); err != nil {
		return err
	}

	if job.UserID != "" {
		userKey := keyBulkUserPrefix + job.UserID + ":jobs"
		_, _ = q.client.RPush(ctx, userKey, job.ID)
	}
	return nil
}

// GetBulkJob retrieves a bulk verification job by ID from Redis
func (q *RedisJobQueue) GetBulkJob(ctx context.Context, bulkJobID string) (*models.BulkVerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	key := keyBulkJobPrefix + bulkJobID
	dataStr, err := q.client.Get(ctx, key)
	if err != nil {
		if errors.Is(err, ErrKeyNotFound) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}

	var job models.BulkVerificationJob
	if err := json.Unmarshal([]byte(dataStr), &job); err != nil {
		return nil, fmt.Errorf("failed to deserialize bulk job: %w", err)
	}
	return &job, nil
}

// UpdateBulkJobProgress updates aggregate progress and results for a bulk verification job
func (q *RedisJobQueue) UpdateBulkJobProgress(ctx context.Context, bulkJobID string, result *models.SingleVerificationResponse, failed bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	job, err := q.GetBulkJob(ctx, bulkJobID)
	if err != nil {
		return err
	}

	// Do not mutate cancelled jobs
	if job.Status == models.BulkStatusCancelled {
		return nil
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
		switch result.Status {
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
	} else if failed {
		job.UnknownCount++
	}

	if job.ProcessedRows >= job.TotalRows {
		job.Status = models.BulkStatusCompleted
		job.CompletedAt = &now
	}

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return q.client.Set(ctx, keyBulkJobPrefix+bulkJobID, string(dataBytes), 7*24*time.Hour)
}

// CancelBulkJob marks a bulk job as cancelled in Redis
func (q *RedisJobQueue) CancelBulkJob(ctx context.Context, bulkJobID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if !q.client.IsConnected() {
		return ErrRedisUnavailable
	}

	job, err := q.GetBulkJob(ctx, bulkJobID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	job.Status = models.BulkStatusCancelled
	job.UpdatedAt = now

	dataBytes, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return q.client.Set(ctx, keyBulkJobPrefix+bulkJobID, string(dataBytes), 7*24*time.Hour)
}

// ListUserBulkJobs retrieves all bulk jobs submitted by a user
func (q *RedisJobQueue) ListUserBulkJobs(ctx context.Context, userID string) ([]*models.BulkVerificationJob, error) {
	if !q.client.IsConnected() {
		return nil, ErrRedisUnavailable
	}

	keys, err := q.client.Keys(ctx, keyBulkJobPrefix+"*")
	if err != nil {
		return nil, err
	}

	var userJobs []*models.BulkVerificationJob
	for _, k := range keys {
		bulkID := strings.TrimPrefix(k, keyBulkJobPrefix)
		job, err := q.GetBulkJob(ctx, bulkID)
		if err == nil && job != nil && job.UserID == userID {
			userJobs = append(userJobs, job)
		}
	}

	// Sort newest first
	sort.Slice(userJobs, func(i, j int) bool {
		return userJobs[i].CreatedAt.After(userJobs[j].CreatedAt)
	})

	return userJobs, nil
}
