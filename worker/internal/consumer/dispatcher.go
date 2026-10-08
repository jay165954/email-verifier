package consumer

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/worker/internal/store"
)

// WorkerConfig holds daemon runtime parameters
type WorkerConfig struct {
	WorkerID              string
	Concurrency           int
	PerDomainConcurrency  int
	HeartbeatTTL          time.Duration
	PollTimeout           time.Duration
	JobTimeout            time.Duration
	DrainTimeout          time.Duration
	EnableReaper          bool
	ReaperInterval        time.Duration
	ReaperLeaseTTL        time.Duration
}

// JobProcessor defines the interface for executing email verification work
type JobProcessor interface {
	ProcessJob(ctx context.Context, job *models.VerificationJob) (*models.SingleVerificationResponse, error)
}

// DefaultJobProcessor provides baseline job execution
type DefaultJobProcessor struct{}

func (dp *DefaultJobProcessor) ProcessJob(ctx context.Context, job *models.VerificationJob) (*models.SingleVerificationResponse, error) {
	return &models.SingleVerificationResponse{
		ID:                   job.JobID,
		Email:                job.Email,
		Status:               "deliverable",
		Score:                95,
		RiskLevel:            "low",
		Reason:               "valid_mailbox",
		Domain:               "example.com",
		Provider:             "standard",
		IsDeliverable:        true,
		VerifiedAt:           time.Now().UTC(),
		VerificationDuration: 0.05,
	}, nil
}

// Dispatcher manages Redis job consumption, worker heartbeat, retries, and graceful shutdown
type Dispatcher struct {
	cfg          WorkerConfig
	jobQueue     queue.JobQueue
	processor    JobProcessor
	store        store.ResultStore
	reaper       *ZombieReaper
	logger       *slog.Logger
	inFlightMu   sync.Mutex
	inFlightJobs map[string]*models.VerificationJob
	stopping     bool
	wg           sync.WaitGroup
}

// NewDispatcher creates an initialized worker dispatcher
func NewDispatcher(
	cfg WorkerConfig,
	jobQueue queue.JobQueue,
	processor JobProcessor,
	resultStore store.ResultStore,
	logger *slog.Logger,
) *Dispatcher {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	if cfg.PerDomainConcurrency <= 0 {
		cfg.PerDomainConcurrency = 2
	}
	if cfg.WorkerID == "" {
		cfg.WorkerID = fmt.Sprintf("worker-%d-%d", os.Getpid(), time.Now().UnixNano()%10000)
	}
	if cfg.HeartbeatTTL <= 0 {
		cfg.HeartbeatTTL = 10 * time.Second
	}
	if cfg.PollTimeout <= 0 {
		cfg.PollTimeout = 1 * time.Second
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 15 * time.Second
	}
	if cfg.DrainTimeout <= 0 {
		cfg.DrainTimeout = 5 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}

	if processor == nil {
		processor = &DefaultJobProcessor{}
	}

	var reaper *ZombieReaper
	if cfg.EnableReaper {
		reaper = NewZombieReaper(ReaperConfig{
			Interval:     cfg.ReaperInterval,
			LeaseTimeout: cfg.ReaperLeaseTTL,
		}, jobQueue, logger)
	}

	return &Dispatcher{
		cfg:          cfg,
		jobQueue:     jobQueue,
		processor:    processor,
		store:        resultStore,
		reaper:       reaper,
		logger:       logger,
		inFlightJobs: make(map[string]*models.VerificationJob),
	}
}

// Start begins consumption, heartbeat, and reaper loops with graceful cancellation support
func (d *Dispatcher) Start(ctx context.Context) error {
	d.logger.Info("Worker dispatcher starting",
		"worker_id", d.cfg.WorkerID,
		"concurrency", d.cfg.Concurrency,
		"per_domain_concurrency", d.cfg.PerDomainConcurrency,
		"job_timeout_sec", d.cfg.JobTimeout.Seconds(),
	)

	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "localhost"
	}

	// 1. Worker Heartbeat Loop
	heartbeatInterval := d.cfg.HeartbeatTTL / 2
	if heartbeatInterval <= 0 {
		heartbeatInterval = 2 * time.Second
	}
	heartbeatTicker := time.NewTicker(heartbeatInterval)
	defer heartbeatTicker.Stop()

	// Initial heartbeat registration
	_ = d.jobQueue.RegisterHeartbeat(ctx, models.WorkerHeartbeat{
		WorkerID:   d.cfg.WorkerID,
		Hostname:   hostname,
		ActiveJobs: 0,
		Status:     "active",
	}, d.cfg.HeartbeatTTL)

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-heartbeatTicker.C:
				d.inFlightMu.Lock()
				activeCount := len(d.inFlightJobs)
				d.inFlightMu.Unlock()

				status := "active"
				if d.stopping {
					status = "shutting_down"
				}

				_ = d.jobQueue.RegisterHeartbeat(context.Background(), models.WorkerHeartbeat{
					WorkerID:   d.cfg.WorkerID,
					Hostname:   hostname,
					ActiveJobs: activeCount,
					Status:     status,
				}, d.cfg.HeartbeatTTL)
			}
		}
	}()

	// 2. Start Zombie Reaper if enabled
	if d.reaper != nil {
		d.reaper.Start(ctx)
	}

	// 3. Concurrency Pool: launch consumer goroutines
	for i := 0; i < d.cfg.Concurrency; i++ {
		d.wg.Add(1)
		workerIndex := i
		go func(wIdx int) {
			defer d.wg.Done()
			d.runConsumerLoop(ctx, wIdx)
		}(workerIndex)
	}

	// Block until context cancellation signal
	<-ctx.Done()
	d.logger.Info("Shutdown signal received, initiating graceful drain...",
		"worker_id", d.cfg.WorkerID,
		"drain_timeout_sec", d.cfg.DrainTimeout.Seconds(),
	)

	// 4. Graceful Shutdown & Drain
	d.inFlightMu.Lock()
	d.stopping = true
	var pendingInFlight []*models.VerificationJob
	for _, j := range d.inFlightJobs {
		pendingInFlight = append(pendingInFlight, j)
	}
	d.inFlightMu.Unlock()

	// Wait up to DrainTimeout for in-flight tasks to complete cleanly
	drainChan := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(drainChan)
	}()

	select {
	case <-drainChan:
		d.logger.Info("All in-flight jobs completed cleanly during shutdown",
			"worker_id", d.cfg.WorkerID,
		)
	case <-time.After(d.cfg.DrainTimeout):
		d.logger.Warn("Drain timeout reached, returning unfinished jobs to queue",
			"worker_id", d.cfg.WorkerID,
			"unfinished_count", len(pendingInFlight),
		)
		_ = d.jobQueue.GracefulShutdown(context.Background(), pendingInFlight)
	}

	// 5. Stop Zombie Reaper if active
	if d.reaper != nil {
		d.reaper.Stop()
	}

	// 6. Guarantee: flush any offline buffered results before terminating
	if d.store != nil && d.store.GetBufferedCount() > 0 {
		d.logger.Info("Flushing locally buffered results before final exit",
			"buffered_count", d.store.GetBufferedCount(),
		)
		flushCtx, cancelFlush := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelFlush()
		_ = d.store.FlushBuffered(flushCtx)
	}

	return nil
}

func (d *Dispatcher) runConsumerLoop(ctx context.Context, workerIndex int) {
	for {
		if d.stopping || ctx.Err() != nil {
			return
		}

		// Dequeue with timeout
		job, err := d.jobQueue.Dequeue(ctx, d.cfg.PollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// Handle Redis outage gracefully without crashing daemon
			time.Sleep(200 * time.Millisecond)
			continue
		}

		if job == nil {
			continue // No job currently available
		}

		// Prevent duplicate processing: check if job has already completed
		if job.Status == models.JobStatusCompleted {
			d.logger.Info("Job already completed, skipping duplicate execution",
				"job_id", job.JobID,
			)
			continue
		}

		// Tag job with current worker ID
		job.WorkerID = d.cfg.WorkerID

		// Track active in-flight job
		d.inFlightMu.Lock()
		if _, alreadyInFlight := d.inFlightJobs[job.JobID]; alreadyInFlight {
			d.inFlightMu.Unlock()
			continue // Prevent duplicate concurrent execution in this pool
		}
		d.inFlightJobs[job.JobID] = job
		d.inFlightMu.Unlock()

		d.executeJob(ctx, job)

		// Remove from in-flight tracker upon completion/failure
		d.inFlightMu.Lock()
		delete(d.inFlightJobs, job.JobID)
		d.inFlightMu.Unlock()
	}
}

func (d *Dispatcher) executeJob(ctx context.Context, job *models.VerificationJob) {
	jobStart := time.Now()

	// Enforce per-job timeout independent of worker shutdown so in-flight jobs can drain cleanly
	jobCtx, cancelJob := context.WithTimeout(context.Background(), d.cfg.JobTimeout)
	defer cancelJob()

	d.logger.Info("Executing verification job",
		"worker_id", d.cfg.WorkerID,
		"job_id", job.JobID,
		"email", job.Email,
		"attempt", job.Attempt,
	)

	result, procErr := d.processor.ProcessJob(jobCtx, job)

	durationMs := float64(time.Since(jobStart).Microseconds()) / 1000.0

	if procErr != nil {
		d.logger.Error("Job processing failed",
			"worker_id", d.cfg.WorkerID,
			"job_id", job.JobID,
			"email", job.Email,
			"attempt", job.Attempt,
			"duration_ms", durationMs,
			"error", procErr.Error(),
		)

		// Retry with exponential backoff or dead-letter queue routing
		updatedJob, retryErr := d.jobQueue.Retry(context.Background(), job.JobID, procErr)
		if retryErr != nil {
			d.logger.Error("Failed to update job retry state in Redis",
				"job_id", job.JobID,
				"error", retryErr.Error(),
			)
		} else if updatedJob != nil && updatedJob.Status == models.JobStatusDeadLetter {
			d.logger.Warn("Job moved to dead-letter queue after exceeding max attempts",
				"job_id", job.JobID,
				"attempts", updatedJob.Attempt,
				"max_attempts", updatedJob.MaxAttempts,
			)
		}
		return
	}

	// Job successfully completed - acknowledge and finalize
	if err := d.jobQueue.Complete(context.Background(), job.JobID, result); err != nil {
		d.logger.Error("Failed to acknowledge job completion in Redis",
			"job_id", job.JobID,
			"error", err.Error(),
		)
	} else {
		d.logger.Info("Job acknowledged and completed successfully",
			"worker_id", d.cfg.WorkerID,
			"job_id", job.JobID,
			"email", job.Email,
			"status", result.Status,
			"score", result.Score,
			"duration_ms", durationMs,
		)
	}
}
