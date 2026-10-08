package consumer

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/verifier"
	"github.com/emailverifierpro/worker/internal/store"
)

type mockTestDNSResolver struct{}

func (m *mockTestDNSResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	return []*net.MX{{Host: "mail.example.com", Pref: 10}}, nil
}

func (m *mockTestDNSResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("192.0.2.1")}, nil
}

type mockSlowOrFailingProcessor struct {
	processedCount int
	shouldFail     bool
	sleepDuration  time.Duration
}

func (m *mockSlowOrFailingProcessor) ProcessJob(ctx context.Context, job *models.VerificationJob) (*models.SingleVerificationResponse, error) {
	m.processedCount++
	if m.sleepDuration > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(m.sleepDuration):
		}
	}
	if m.shouldFail {
		return nil, errors.New("simulated transient failure")
	}
	return &models.SingleVerificationResponse{
		ID:                   job.JobID,
		Email:                job.Email,
		Status:               "deliverable",
		Score:                98,
		VerifiedAt:           time.Now().UTC(),
		VerificationDuration: 0.02,
	}, nil
}

func TestDispatcher_ProcessesJobAndCompletes(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 10 * time.Millisecond,
		MaxAttempts: 3,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Enqueue test job
	job, err := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID: "user-w1",
		Email:  "worker-test@example.com",
	})
	if err != nil {
		t.Fatalf("failed to enqueue: %v", err)
	}

	processor := &mockSlowOrFailingProcessor{}
	resStore := store.NewMockResultStore()

	cfg := WorkerConfig{
		WorkerID:     "test-worker-1",
		Concurrency:  2,
		HeartbeatTTL: 2 * time.Second,
		PollTimeout:  50 * time.Millisecond,
		JobTimeout:   2 * time.Second,
	}

	dispatcher := NewDispatcher(cfg, jobQueue, processor, resStore, nil)

	errChan := make(chan error, 1)
	go func() {
		errChan <- dispatcher.Start(ctx)
	}()

	// Wait for job completion
	var completedJob *models.VerificationJob
	for i := 0; i < 25; i++ {
		time.Sleep(40 * time.Millisecond)
		j, err := jobQueue.GetJob(context.Background(), job.JobID)
		if err == nil && j != nil && j.Status == models.JobStatusCompleted {
			completedJob = j
			break
		}
	}

	if completedJob == nil {
		t.Fatalf("expected job to be completed by dispatcher")
	}
	if completedJob.Result == nil || completedJob.Result.Status != "deliverable" {
		t.Errorf("expected deliverable result in completed job")
	}

	// Verify worker heartbeat
	workers, err := jobQueue.GetActiveWorkers(context.Background())
	if err != nil || len(workers) == 0 {
		t.Errorf("expected active worker heartbeat registered")
	}

	cancel()
	select {
	case err := <-errChan:
		if err != nil {
			t.Fatalf("dispatcher exited with error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("dispatcher shutdown timed out")
	}
}

func TestDispatcher_ExponentialBackoffRetry(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 2 * time.Second,
		MaxAttempts: 3,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Enqueue job with max 3 attempts
	job, _ := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID:      "retry-user",
		Email:       "transient@example.com",
		MaxAttempts: 3,
	})

	processor := &mockSlowOrFailingProcessor{shouldFail: true}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "retry-worker",
		Concurrency: 1,
		PollTimeout: 20 * time.Millisecond,
		JobTimeout:  1 * time.Second,
	}, jobQueue, processor, nil, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	// Wait for job to transition to retry_delayed
	var delayedJob *models.VerificationJob
	for i := 0; i < 20; i++ {
		time.Sleep(30 * time.Millisecond)
		j, err := jobQueue.GetJob(context.Background(), job.JobID)
		if err == nil && j != nil && j.Status == models.JobStatusRetryDelayed {
			delayedJob = j
			break
		}
	}

	cancel()

	if delayedJob == nil {
		t.Fatalf("expected job to be in retry_delayed status")
	}
	if delayedJob.Attempt != 1 {
		t.Errorf("expected attempt 1, got %d", delayedJob.Attempt)
	}
	if delayedJob.BackoffUntil == nil {
		t.Errorf("expected BackoffUntil to be populated")
	}
}

func TestDispatcher_DeadLetterOnMaxAttempts(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 10 * time.Millisecond,
		MaxAttempts: 2,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	job, _ := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID:      "dlq-user",
		Email:       "dead@example.com",
		MaxAttempts: 1, // Will fail on attempt 1 and immediately move to DLQ
	})

	processor := &mockSlowOrFailingProcessor{shouldFail: true}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "dlq-worker",
		Concurrency: 1,
		PollTimeout: 20 * time.Millisecond,
	}, jobQueue, processor, nil, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	var dlqJob *models.VerificationJob
	for i := 0; i < 20; i++ {
		time.Sleep(30 * time.Millisecond)
		j, err := jobQueue.GetJob(context.Background(), job.JobID)
		if err == nil && j != nil && j.Status == models.JobStatusDeadLetter {
			dlqJob = j
			break
		}
	}

	cancel()

	if dlqJob == nil {
		t.Fatalf("expected job to be in dead_letter status")
	}
	deadLetters, err := jobQueue.GetDeadLetterJobs(context.Background(), 0, 10)
	if err != nil || len(deadLetters) == 0 {
		t.Errorf("expected dead letter queue to contain failed job")
	}
}

func TestDispatcher_ZombieRecovery(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 10 * time.Millisecond,
		MaxAttempts: 3,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Enqueue job
	job, _ := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID:      "zombie-user",
		Email:       "zombie-reclaimed@example.com",
		MaxAttempts: 3,
	})

	// 2. Simulate worker dequeuing job and then crashing
	dequeued, _ := jobQueue.Dequeue(ctx, 20*time.Millisecond)
	if dequeued == nil || dequeued.Status != models.JobStatusProcessing {
		t.Fatalf("expected dequeued job in processing state")
	}

	// Fast-forward lease timeout
	time.Sleep(15 * time.Millisecond)

	// 3. Start ZombieReaper with short lease timeout
	reaper := NewZombieReaper(ReaperConfig{
		Interval:     20 * time.Millisecond,
		LeaseTimeout: 10 * time.Millisecond,
	}, jobQueue, nil)

	recovered, err := reaper.RecoverOnce(ctx)
	if err != nil {
		t.Fatalf("reaper failed: %v", err)
	}
	if len(recovered) != 1 {
		t.Fatalf("expected 1 recovered job, got %d", len(recovered))
	}

	// 4. Start normal dispatcher to pick up recovered job
	proc := &mockSlowOrFailingProcessor{}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "healthy-worker",
		Concurrency: 1,
		PollTimeout: 20 * time.Millisecond,
	}, jobQueue, proc, nil, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	var finalJob *models.VerificationJob
	for i := 0; i < 20; i++ {
		time.Sleep(30 * time.Millisecond)
		j, _ := jobQueue.GetJob(context.Background(), job.JobID)
		if j != nil && j.Status == models.JobStatusCompleted {
			finalJob = j
			break
		}
	}

	cancel()

	if finalJob == nil {
		t.Fatalf("expected recovered zombie job to be picked up and completed")
	}
}

func TestDispatcher_PerJobTimeout(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 10 * time.Millisecond,
		MaxAttempts: 2,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	job, _ := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID:      "timeout-user",
		Email:       "timeout@example.com",
		MaxAttempts: 2,
	})

	// Processor that sleeps longer than JobTimeout
	slowProc := &mockSlowOrFailingProcessor{sleepDuration: 300 * time.Millisecond}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "timeout-worker",
		Concurrency: 1,
		PollTimeout: 20 * time.Millisecond,
		JobTimeout:  50 * time.Millisecond, // Enforces 50ms execution timeout
	}, jobQueue, slowProc, nil, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	var timedOutJob *models.VerificationJob
	for i := 0; i < 20; i++ {
		time.Sleep(30 * time.Millisecond)
		j, _ := jobQueue.GetJob(context.Background(), job.JobID)
		if j != nil && (j.Status == models.JobStatusRetryDelayed || j.Status == models.JobStatusDeadLetter) {
			timedOutJob = j
			break
		}
	}

	cancel()

	if timedOutJob == nil {
		t.Fatalf("expected job to fail due to per-job timeout")
	}
}

func TestDispatcher_GracefulShutdownDrainsInFlight(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{})

	ctx, cancel := context.WithCancel(context.Background())

	// Enqueue job
	_, _ = jobQueue.Enqueue(ctx, &models.VerificationJob{
		JobID:  "shutdown-job",
		UserID: "user-sd",
		Email:  "shutdown@example.com",
	})

	// Processor takes 150ms
	slowProc := &mockSlowOrFailingProcessor{sleepDuration: 150 * time.Millisecond}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:     "sd-worker",
		Concurrency:  1,
		PollTimeout:  10 * time.Millisecond,
		DrainTimeout: 500 * time.Millisecond,
	}, jobQueue, slowProc, nil, nil)

	errChan := make(chan error, 1)
	go func() {
		errChan <- dispatcher.Start(ctx)
	}()

	// Wait for job to be dequeued and in-flight
	time.Sleep(50 * time.Millisecond)

	// Trigger shutdown while job is actively running
	cancel()

	select {
	case err := <-errChan:
		if err != nil {
			t.Fatalf("unexpected shutdown error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("dispatcher failed to drain cleanly")
	}

	// Job should have completed during drain
	completed, err := jobQueue.GetJob(context.Background(), "shutdown-job")
	if err != nil || completed.Status != models.JobStatusCompleted {
		t.Errorf("expected job to finish during graceful drain, status: %s", completed.Status)
	}
}

func TestDispatcher_BulkJobItem_UpdatesBulkJobProgress(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{
		BaseBackoff: 10 * time.Millisecond,
		MaxAttempts: 3,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Create a parent bulk job in Redis
	bulkJobID := "bulk-test-123"
	_ = jobQueue.SaveBulkJob(ctx, &models.BulkVerificationJob{
		ID:        bulkJobID,
		UserID:    "user-bulk-worker",
		FileName:  "batch.csv",
		TotalRows: 2,
		Status:    models.BulkStatusQueued,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	})

	// 2. Enqueue two tasks with BulkJobID
	_, _ = jobQueue.Enqueue(ctx, &models.VerificationJob{
		JobID:     "task-1",
		BulkJobID: bulkJobID,
		UserID:    "user-bulk-worker",
		Email:     "first@test.com",
	})
	_, _ = jobQueue.Enqueue(ctx, &models.VerificationJob{
		JobID:     "task-2",
		BulkJobID: bulkJobID,
		UserID:    "user-bulk-worker",
		Email:     "second@test.com",
	})

	processor := &mockSlowOrFailingProcessor{}
	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "bulk-worker",
		Concurrency: 2,
		PollTimeout: 20 * time.Millisecond,
	}, jobQueue, processor, nil, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	// 3. Wait for both tasks to complete and verify bulk job progress was updated
	var finalBulkJob *models.BulkVerificationJob
	for i := 0; i < 30; i++ {
		time.Sleep(40 * time.Millisecond)
		bj, err := jobQueue.GetBulkJob(context.Background(), bulkJobID)
		if err == nil && bj != nil && bj.ProcessedRows == 2 {
			finalBulkJob = bj
			break
		}
	}

	cancel()

	if finalBulkJob == nil {
		t.Fatalf("expected bulk job to be processed by worker")
	}
	if finalBulkJob.Status != models.BulkStatusCompleted {
		t.Errorf("expected bulk status completed, got %s", finalBulkJob.Status)
	}
	if finalBulkJob.DeliverableCount != 2 {
		t.Errorf("expected 2 deliverable rows, got %d", finalBulkJob.DeliverableCount)
	}
}

func TestDispatcher_WithRealPipeline_Success(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{})
	resStore := store.NewMockResultStore()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Enqueue real verification job
	job, err := jobQueue.Enqueue(ctx, &models.VerificationJob{
		UserID: "real-user",
		Email:  "valid.person@example.com",
	})
	if err != nil {
		t.Fatalf("enqueue failed: %v", err)
	}

	// Real pipeline + domain limiter with mock DNS resolver
	limiter := verifier.NewDomainLimiter(2, 10*time.Millisecond)
	pipeline := verifier.NewPipeline(verifier.PipelineConfig{
		DNSResolver: &mockTestDNSResolver{},
		Timeout:     2 * time.Second,
	})
	proc := NewVerificationProcessor(pipeline, limiter, resStore, nil)

	dispatcher := NewDispatcher(WorkerConfig{
		WorkerID:    "real-pipeline-worker",
		Concurrency: 1,
		PollTimeout: 20 * time.Millisecond,
		JobTimeout:  3 * time.Second,
	}, jobQueue, proc, resStore, nil)

	go func() {
		_ = dispatcher.Start(ctx)
	}()

	var completedJob *models.VerificationJob
	for i := 0; i < 30; i++ {
		time.Sleep(50 * time.Millisecond)
		j, err := jobQueue.GetJob(context.Background(), job.JobID)
		if err == nil && j != nil && j.Status == models.JobStatusCompleted {
			completedJob = j
			break
		}
	}

	cancel()

	if completedJob == nil {
		t.Fatalf("expected job to be completed by real pipeline")
	}
	if completedJob.Result == nil {
		t.Fatalf("expected result object attached to completed job")
	}
	if resStore.Results[job.JobID] == nil {
		t.Errorf("expected result to be persisted in ResultStore")
	}
}
