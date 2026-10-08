package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

func setupTestQueue() (*RedisJobQueue, *MockRedisClient) {
	mockClient := NewMockRedisClient()
	cfg := QueueConfig{
		BaseBackoff: 20 * time.Millisecond, // Fast backoff for testing
		MaxBackoff:  200 * time.Millisecond,
		MaxAttempts: 3,
	}
	q := NewRedisJobQueue(mockClient, cfg)
	return q, mockClient
}

func TestJobQueue_EnqueueAndDequeue(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	job := &models.VerificationJob{
		UserID: "usr_1001",
		Email:  "test@example.com",
	}

	enqueued, err := q.Enqueue(ctx, job)
	if err != nil {
		t.Fatalf("unexpected enqueue error: %v", err)
	}

	// Verify required fields
	if enqueued.JobID == "" {
		t.Errorf("expected non-empty JobID")
	}
	if enqueued.UserID != "usr_1001" {
		t.Errorf("expected UserID usr_1001, got %s", enqueued.UserID)
	}
	if enqueued.Email != "test@example.com" {
		t.Errorf("expected Email test@example.com, got %s", enqueued.Email)
	}
	if enqueued.Status != models.JobStatusPending {
		t.Errorf("expected status 'pending', got %s", enqueued.Status)
	}
	if enqueued.Attempt != 0 {
		t.Errorf("expected initial attempt 0, got %d", enqueued.Attempt)
	}
	if enqueued.CreatedAt.IsZero() || enqueued.UpdatedAt.IsZero() {
		t.Errorf("expected non-zero created_at and updated_at")
	}

	// Dequeue job
	dequeued, err := q.Dequeue(ctx, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected dequeue error: %v", err)
	}
	if dequeued == nil {
		t.Fatalf("expected dequeued job, got nil")
	}

	if dequeued.JobID != enqueued.JobID {
		t.Errorf("expected job ID %s, got %s", enqueued.JobID, dequeued.JobID)
	}
	if dequeued.Attempt != 1 {
		t.Errorf("expected attempt 1 after first dequeue, got %d", dequeued.Attempt)
	}
	if dequeued.Status != models.JobStatusProcessing {
		t.Errorf("expected status 'processing', got %s", dequeued.Status)
	}

	// Complete job
	res := &models.SingleVerificationResponse{
		ID:     dequeued.JobID,
		Email:  dequeued.Email,
		Status: "deliverable",
		Score:  95,
	}
	if err := q.Complete(ctx, dequeued.JobID, res); err != nil {
		t.Fatalf("unexpected complete error: %v", err)
	}

	completedJob, err := q.GetJob(ctx, dequeued.JobID)
	if err != nil {
		t.Fatalf("unexpected GetJob error: %v", err)
	}
	if completedJob.Status != models.JobStatusCompleted {
		t.Errorf("expected status 'completed', got %s", completedJob.Status)
	}
	if completedJob.CompletedAt == nil {
		t.Errorf("expected non-nil completed_at")
	}
}

func TestJobQueue_Idempotency(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	job1 := &models.VerificationJob{
		UserID:         "usr_2002",
		Email:          "duplicate@example.com",
		IdempotencyKey: "idemp_order_555",
	}

	enqueued1, err := q.Enqueue(ctx, job1)
	if err != nil {
		t.Fatalf("first enqueue failed: %v", err)
	}

	// Second enqueue with identical user and idempotency key
	job2 := &models.VerificationJob{
		UserID:         "usr_2002",
		Email:          "duplicate@example.com",
		IdempotencyKey: "idemp_order_555",
	}

	enqueued2, err := q.Enqueue(ctx, job2)
	if err != nil {
		t.Fatalf("second enqueue failed: %v", err)
	}

	// Must return existing job without creating a new ID
	if enqueued1.JobID != enqueued2.JobID {
		t.Errorf("idempotency failed: generated different job IDs (%s vs %s)", enqueued1.JobID, enqueued2.JobID)
	}

	// Must only have 1 job in queue
	firstPop, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("first dequeue failed: %v", err)
	}
	if firstPop == nil {
		t.Fatalf("expected to pop first job")
	}

	// Second pop must be nil (no duplicate enqueued)
	secondPop, err := q.Dequeue(ctx, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("second dequeue error: %v", err)
	}
	if secondPop != nil {
		t.Errorf("expected nil on second pop, got duplicate job %s", secondPop.JobID)
	}
}

func TestJobQueue_DelayedRetry(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	job := &models.VerificationJob{
		UserID:      "usr_3003",
		Email:       "retry@example.com",
		MaxAttempts: 3,
	}

	enqueued, err := q.Enqueue(ctx, job)
	if err != nil {
		t.Fatalf("enqueue failed: %v", err)
	}

	// Attempt 1
	dequeued, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil || dequeued == nil {
		t.Fatalf("failed to dequeue attempt 1")
	}

	// Transient failure triggering retry
	simulatedErr := errors.New("450 4.2.0 greylisted, try again later")
	retried, err := q.Retry(ctx, dequeued.JobID, simulatedErr)
	if err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	if retried.Status != models.JobStatusRetryDelayed {
		t.Errorf("expected status 'retry_delayed', got %s", retried.Status)
	}
	if retried.LastError != simulatedErr.Error() {
		t.Errorf("expected last_error to be recorded")
	}
	if retried.BackoffUntil == nil {
		t.Fatalf("expected non-nil backoff_until")
	}

	// Immediate dequeue should be nil because backoff has not expired yet
	immediatePop, _ := q.Dequeue(ctx, 10*time.Millisecond)
	if immediatePop != nil {
		t.Errorf("expected no job dequeued before backoff expires, got %s", immediatePop.JobID)
	}

	// Wait for backoff duration (20ms) + buffer
	time.Sleep(50 * time.Millisecond)

	// Now dequeue should promote and return the job for Attempt 2
	attempt2Job, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil || attempt2Job == nil {
		t.Fatalf("expected job to be dequeued after backoff expired")
	}

	if attempt2Job.JobID != enqueued.JobID {
		t.Errorf("expected job ID %s, got %s", enqueued.JobID, attempt2Job.JobID)
	}
	if attempt2Job.Attempt != 2 {
		t.Errorf("expected attempt 2, got %d", attempt2Job.Attempt)
	}
	if attempt2Job.Status != models.JobStatusProcessing {
		t.Errorf("expected status 'processing', got %s", attempt2Job.Status)
	}
}

func TestJobQueue_DeadLetterHandling(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	job := &models.VerificationJob{
		UserID:      "usr_4004",
		Email:       "deadletter@example.com",
		MaxAttempts: 2, // Only 2 attempts allowed
	}

	enqueued, err := q.Enqueue(ctx, job)
	if err != nil {
		t.Fatalf("enqueue failed: %v", err)
	}

	// Attempt 1: fail and retry
	pop1, _ := q.Dequeue(ctx, 50*time.Millisecond)
	_, _ = q.Retry(ctx, pop1.JobID, errors.New("failure 1"))

	time.Sleep(30 * time.Millisecond)

	// Attempt 2: fail again -> exceeds max attempts!
	pop2, _ := q.Dequeue(ctx, 50*time.Millisecond)
	if pop2.Attempt != 2 {
		t.Fatalf("expected attempt 2, got %d", pop2.Attempt)
	}

	finalErr := errors.New("permanent failure 2")
	deadJob, err := q.Retry(ctx, pop2.JobID, finalErr)
	if err != nil {
		t.Fatalf("retry on max attempts returned error: %v", err)
	}

	if deadJob.Status != models.JobStatusDeadLetter {
		t.Errorf("expected status 'dead_letter', got %s", deadJob.Status)
	}

	// Verify job appears in DLQ
	dlqJobs, err := q.GetDeadLetterJobs(ctx, 0, 10)
	if err != nil {
		t.Fatalf("failed to get dead letter jobs: %v", err)
	}
	if len(dlqJobs) != 1 {
		t.Fatalf("expected 1 job in DLQ, got %d", len(dlqJobs))
	}
	if dlqJobs[0].JobID != enqueued.JobID {
		t.Errorf("expected DLQ job ID %s, got %s", enqueued.JobID, dlqJobs[0].JobID)
	}

	// Normal dequeue must NOT return the dead job
	normalPop, _ := q.Dequeue(ctx, 20*time.Millisecond)
	if normalPop != nil {
		t.Errorf("dead-letter job returned in normal dequeue queue")
	}

	// Requeue dead-letter job
	requeued, err := q.RequeueDeadLetter(ctx, enqueued.JobID)
	if err != nil {
		t.Fatalf("requeue failed: %v", err)
	}
	if requeued.Status != models.JobStatusPending {
		t.Errorf("expected status 'pending' after requeue, got %s", requeued.Status)
	}
	if requeued.Attempt != 0 {
		t.Errorf("expected attempt reset to 0 after requeue, got %d", requeued.Attempt)
	}

	// Verify it can now be dequeued again
	rePop, _ := q.Dequeue(ctx, 50*time.Millisecond)
	if rePop == nil || rePop.JobID != enqueued.JobID {
		t.Fatalf("expected requeued job to be popped")
	}
}

func TestJobQueue_WorkerHeartbeat(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	hb1 := models.WorkerHeartbeat{
		WorkerID:   "worker-alpha",
		Hostname:   "node-1.cloud",
		ActiveJobs: 2,
		Status:     "active",
	}

	hb2 := models.WorkerHeartbeat{
		WorkerID:   "worker-beta",
		Hostname:   "node-2.cloud",
		ActiveJobs: 0,
		Status:     "idle",
	}

	if err := q.RegisterHeartbeat(ctx, hb1, 1*time.Second); err != nil {
		t.Fatalf("register heartbeat 1 failed: %v", err)
	}
	if err := q.RegisterHeartbeat(ctx, hb2, 1*time.Second); err != nil {
		t.Fatalf("register heartbeat 2 failed: %v", err)
	}

	workers, err := q.GetActiveWorkers(ctx)
	if err != nil {
		t.Fatalf("get active workers failed: %v", err)
	}
	if len(workers) != 2 {
		t.Fatalf("expected 2 active workers, got %d", len(workers))
	}

	foundAlpha := false
	for _, w := range workers {
		if w.WorkerID == "worker-alpha" {
			foundAlpha = true
			if w.ActiveJobs != 2 {
				t.Errorf("expected active jobs 2, got %d", w.ActiveJobs)
			}
		}
	}
	if !foundAlpha {
		t.Errorf("worker-alpha not found in active workers list")
	}
}

func TestJobQueue_GracefulShutdown(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	job1, _ := q.Enqueue(ctx, &models.VerificationJob{UserID: "u1", Email: "first@example.com"})
	job2, _ := q.Enqueue(ctx, &models.VerificationJob{UserID: "u2", Email: "second@example.com"})

	// Worker dequeues both jobs (both now in processing status)
	pop1, _ := q.Dequeue(ctx, 50*time.Millisecond)
	pop2, _ := q.Dequeue(ctx, 50*time.Millisecond)

	if pop1.Status != models.JobStatusProcessing || pop2.Status != models.JobStatusProcessing {
		t.Fatalf("expected both jobs in processing status")
	}

	// Worker receives shutdown signal while jobs are in flight
	inFlight := []*models.VerificationJob{pop1, pop2}
	if err := q.GracefulShutdown(ctx, inFlight); err != nil {
		t.Fatalf("graceful shutdown failed: %v", err)
	}

	// Verify both jobs were returned to 'pending'
	j1, _ := q.GetJob(ctx, job1.JobID)
	j2, _ := q.GetJob(ctx, job2.JobID)
	if j1.Status != models.JobStatusPending || j2.Status != models.JobStatusPending {
		t.Errorf("expected in-flight jobs reset to pending status")
	}

	// Verify they can be dequeued by another worker
	nextPop1, _ := q.Dequeue(ctx, 50*time.Millisecond)
	nextPop2, _ := q.Dequeue(ctx, 50*time.Millisecond)
	if nextPop1 == nil || nextPop2 == nil {
		t.Fatalf("expected both returned jobs to be available for dequeue")
	}
}

func TestJobQueue_RedisOutageResilience(t *testing.T) {
	q, mockClient := setupTestQueue()
	ctx := context.Background()

	// Initial healthy check
	if !q.IsHealthy(ctx) {
		t.Errorf("expected queue healthy initially")
	}

	// Enqueue one job successfully
	job, err := q.Enqueue(ctx, &models.VerificationJob{UserID: "u1", Email: "before-crash@example.com"})
	if err != nil {
		t.Fatalf("enqueue failed: %v", err)
	}

	// SIMULATE REDIS OUTAGE: disconnect client
	mockClient.SetConnected(false)

	// Invariant: IsHealthy must report false, not crash
	if q.IsHealthy(ctx) {
		t.Errorf("expected IsHealthy false during outage")
	}

	// Invariant: Enqueue during outage returns ErrRedisUnavailable, DOES NOT PANIC
	_, err = q.Enqueue(ctx, &models.VerificationJob{UserID: "u2", Email: "during-crash@example.com"})
	if !errors.Is(err, ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable during outage, got: %v", err)
	}

	// Invariant: Dequeue during outage returns ErrRedisUnavailable, DOES NOT PANIC
	_, err = q.Dequeue(ctx, 10*time.Millisecond)
	if !errors.Is(err, ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on Dequeue during outage, got: %v", err)
	}

	// Invariant: GetJob during outage returns ErrRedisUnavailable
	_, err = q.GetJob(ctx, job.JobID)
	if !errors.Is(err, ErrRedisUnavailable) {
		t.Fatalf("expected ErrRedisUnavailable on GetJob during outage, got: %v", err)
	}

	// SIMULATE REDIS RESTORATION: reconnect client
	mockClient.SetConnected(true)

	if !q.IsHealthy(ctx) {
		t.Errorf("expected queue healthy after restoration")
	}

	// Dequeue works cleanly after reconnect
	restoredPop, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil || restoredPop == nil {
		t.Fatalf("expected successful dequeue after restoration, got err: %v", err)
	}
	if restoredPop.JobID != job.JobID {
		t.Errorf("expected restored job %s, got %s", job.JobID, restoredPop.JobID)
	}
}

func TestJobQueue_ConcurrentEnqueues(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()
	concurrency := 20

	var wg sync.WaitGroup
	wg.Add(concurrency)

	jobIDs := make([]string, concurrency)
	errorsList := make([]error, concurrency)

	for i := 0; i < concurrency; i++ {
		idx := i
		go func() {
			defer wg.Done()
			j, err := q.Enqueue(ctx, &models.VerificationJob{
				UserID: "usr_concurrent",
				Email:  "concurrent@example.com",
			})
			if err != nil {
				errorsList[idx] = err
			} else {
				jobIDs[idx] = j.JobID
			}
		}()
	}

	wg.Wait()

	for i, err := range errorsList {
		if err != nil {
			t.Fatalf("concurrent enqueue %d failed: %v", i, err)
		}
	}

	// All 20 jobs should be unique
	seen := make(map[string]bool)
	for _, id := range jobIDs {
		if seen[id] {
			t.Errorf("duplicate job ID generated: %s", id)
		}
		seen[id] = true
	}
}

func TestJobQueue_RecoverZombieJobs(t *testing.T) {
	q, _ := setupTestQueue()
	ctx := context.Background()

	// 1. Enqueue job
	job, err := q.Enqueue(ctx, &models.VerificationJob{
		UserID:      "user-zombie",
		Email:       "zombie@example.com",
		MaxAttempts: 3,
	})
	if err != nil {
		t.Fatalf("failed to enqueue: %v", err)
	}

	// 2. Dequeue by worker that will "crash"
	dequeued, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil || dequeued == nil {
		t.Fatalf("expected job to be dequeued")
	}
	if dequeued.Status != models.JobStatusProcessing {
		t.Fatalf("expected job status processing, got %s", dequeued.Status)
	}

	// Verify it shows up in processing jobs
	processing, err := q.GetProcessingJobs(ctx)
	if err != nil || len(processing) != 1 {
		t.Fatalf("expected 1 processing job, got %d", len(processing))
	}

	// 3. Simulate passage of lease timeout (e.g. 10ms lease)
	time.Sleep(20 * time.Millisecond)

	// 4. Recover zombie jobs with lease timeout of 10ms
	recovered, err := q.RecoverZombieJobs(ctx, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("recover zombie jobs failed: %v", err)
	}
	if len(recovered) != 1 {
		t.Fatalf("expected 1 recovered job, got %d", len(recovered))
	}
	if recovered[0].JobID != job.JobID {
		t.Errorf("expected recovered job ID %s, got %s", job.JobID, recovered[0].JobID)
	}

	// 5. Verify job is back in pending and can be dequeued by a healthy worker
	reDequeued, err := q.Dequeue(ctx, 50*time.Millisecond)
	if err != nil || reDequeued == nil {
		t.Fatalf("expected recovered job to be available for dequeue")
	}
	if reDequeued.JobID != job.JobID {
		t.Errorf("expected job ID %s, got %s", job.JobID, reDequeued.JobID)
	}
	if reDequeued.Status != models.JobStatusProcessing {
		t.Errorf("expected status processing, got %s", reDequeued.Status)
	}
}

func TestRESPClient_TLSSchemeAndGracefulDegradation(t *testing.T) {
	// 1. Test TLS rediss:// URL parsing
	tlsClient := NewRESPClient("rediss://:strong_password@upstash-redis.example.com:6380/2", 100*time.Millisecond)
	if !tlsClient.useTLS {
		t.Errorf("expected useTLS to be true for rediss:// scheme")
	}
	if tlsClient.tlsServerName != "upstash-redis.example.com" {
		t.Errorf("expected tlsServerName 'upstash-redis.example.com', got '%s'", tlsClient.tlsServerName)
	}
	if tlsClient.addr != "upstash-redis.example.com:6380" {
		t.Errorf("expected addr 'upstash-redis.example.com:6380', got '%s'", tlsClient.addr)
	}
	if tlsClient.password != "strong_password" {
		t.Errorf("expected password to match parsed value")
	}
	if tlsClient.dbIndex != 2 {
		t.Errorf("expected dbIndex 2, got %d", tlsClient.dbIndex)
	}

	// 2. Test Graceful failure when Redis host is unavailable (does not panic or crash)
	offlineClient := NewRESPClient("redis://127.0.0.1:59999/0", 50*time.Millisecond)
	if offlineClient.IsConnected() {
		t.Errorf("expected offlineClient to not be connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := offlineClient.Ping(ctx)
	if err == nil {
		t.Errorf("expected ping to return error for offline client")
	}
	if !errors.Is(err, ErrRedisUnavailable) {
		t.Errorf("expected ErrRedisUnavailable, got %v", err)
	}

	// 3. Test RedisJobQueue handling of unavailable Redis (graceful error return, no panics)
	q := NewRedisJobQueue(offlineClient, QueueConfig{})
	_, err = q.Enqueue(ctx, &models.VerificationJob{Email: "test@example.com"})
	if !errors.Is(err, ErrRedisUnavailable) {
		t.Errorf("expected ErrRedisUnavailable on Enqueue with offline Redis, got %v", err)
	}

	dequeued, err := q.Dequeue(ctx, 50*time.Millisecond)
	if dequeued != nil || !errors.Is(err, ErrRedisUnavailable) {
		t.Errorf("expected ErrRedisUnavailable on Dequeue with offline Redis, got %v", err)
	}
}

