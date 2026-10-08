package consumer

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/queue"
)

// ReaperConfig configures the zombie job recovery task
type ReaperConfig struct {
	Interval     time.Duration
	LeaseTimeout time.Duration
}

// ZombieReaper periodically scans Redis for abandoned jobs left by crashed workers
type ZombieReaper struct {
	cfg      ReaperConfig
	jobQueue queue.JobQueue
	logger   *slog.Logger
	stopChan chan struct{}
	wg       sync.WaitGroup
}

// NewZombieReaper initializes a new recovery monitor
func NewZombieReaper(cfg ReaperConfig, jobQueue queue.JobQueue, logger *slog.Logger) *ZombieReaper {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Second
	}
	if cfg.LeaseTimeout <= 0 {
		cfg.LeaseTimeout = 30 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}

	return &ZombieReaper{
		cfg:      cfg,
		jobQueue: jobQueue,
		logger:   logger,
		stopChan: make(chan struct{}),
	}
}

// Start begins periodic polling for zombie jobs until context is cancelled
func (r *ZombieReaper) Start(ctx context.Context) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(r.cfg.Interval)
		defer ticker.Stop()

		r.logger.Info("Zombie job reaper started",
			"interval_sec", r.cfg.Interval.Seconds(),
			"lease_timeout_sec", r.cfg.LeaseTimeout.Seconds(),
		)

		for {
			select {
			case <-ctx.Done():
				r.logger.Info("Zombie job reaper stopping...")
				return
			case <-r.stopChan:
				return
			case <-ticker.C:
				r.RecoverOnce(ctx)
			}
		}
	}()
}

// RecoverOnce executes a single zombie recovery pass
func (r *ZombieReaper) RecoverOnce(ctx context.Context) ([]*models.VerificationJob, error) {
	recovered, err := r.jobQueue.RecoverZombieJobs(ctx, r.cfg.LeaseTimeout)
	if err != nil {
		r.logger.Error("Failed to check or recover zombie jobs", "error", err)
		return nil, err
	}

	if len(recovered) > 0 {
		r.logger.Warn("Reclaimed abandoned zombie jobs from crashed workers",
			"recovered_count", len(recovered),
		)
		for _, job := range recovered {
			r.logger.Info("Zombie job recovered",
				"job_id", job.JobID,
				"email", job.Email,
				"attempt", job.Attempt,
				"new_status", job.Status,
				"last_error", job.LastError,
			)
		}
	}

	return recovered, nil
}

// Stop terminates the reaper goroutine
func (r *ZombieReaper) Stop() {
	close(r.stopChan)
	r.wg.Wait()
}
