package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/backend/pkg/storage"
)

func setupTestBulkService(initialCredits int64) (*DefaultBulkVerificationService, *DefaultVerificationService, *queue.RedisJobQueue) {
	svc, vSvc, q, _ := setupTestBulkServiceWithStorage(initialCredits)
	return svc, vSvc, q
}

func setupTestBulkServiceWithStorage(initialCredits int64) (*DefaultBulkVerificationService, *DefaultVerificationService, *queue.RedisJobQueue, *storage.MockStorageClient) {
	verifySvc := NewVerificationService(VerificationServiceConfig{})
	mockClient := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockClient, queue.QueueConfig{})
	mockStorage := storage.NewMockStorageClient("test-verifier-bucket")

	bulkSvc := NewBulkVerificationService(BulkServiceConfig{
		JobQueue:            jobQueue,
		RedisClient:         mockClient,
		VerificationService: verifySvc,
		Storage:             mockStorage,
	})

	return bulkSvc, verifySvc, jobQueue, mockStorage
}

func TestBulkService_CreateJob_InsufficientCredits(t *testing.T) {
	bulkSvc, verifySvc, _ := setupTestBulkService(10)
	ctx := context.Background()
	userID := "user-poor"
	verifySvc.SetCredits(userID, 5) // Only 5 credits

	emails := []string{"a@test.com", "b@test.com", "c@test.com", "d@test.com", "e@test.com", "f@test.com"} // 6 emails required
	_, err := bulkSvc.CreateBulkJob(ctx, userID, "list.csv", emails, 6, 0)
	if err == nil {
		t.Fatal("expected error due to insufficient credits, got nil")
	}
	if err != ErrInsufficientCredits {
		t.Errorf("expected ErrInsufficientCredits, got: %v", err)
	}

	// Verify credits were NOT deducted
	bal, _ := verifySvc.GetCredits(ctx, userID)
	if bal != 5 {
		t.Errorf("credits should remain 5, got %d", bal)
	}
}

func TestBulkService_CreateJob_SuccessAndReservation(t *testing.T) {
	bulkSvc, verifySvc, jobQueue := setupTestBulkService(100)
	ctx := context.Background()
	userID := "user-rich"
	verifySvc.SetCredits(userID, 50)

	emails := []string{"one@test.com", "two@test.com", "three@test.com"}
	job, err := bulkSvc.CreateBulkJob(ctx, userID, "valid_list.csv", emails, 3, 0)
	if err != nil {
		t.Fatalf("unexpected error creating bulk job: %v", err)
	}

	if job.Status != models.BulkStatusQueued {
		t.Errorf("expected job status 'queued', got '%s'", job.Status)
	}
	if job.TotalRows != 3 {
		t.Errorf("expected 3 total rows, got %d", job.TotalRows)
	}
	if job.CreditsReserved != 3 {
		t.Errorf("expected 3 credits reserved, got %d", job.CreditsReserved)
	}

	// Verify balance was reduced by reserved credits
	bal, _ := verifySvc.GetCredits(ctx, userID)
	if bal != 47 {
		t.Errorf("expected available balance 47, got %d", bal)
	}

	// Verify tasks were enqueued in Redis
	task1, err := jobQueue.Dequeue(ctx, 100*time.Millisecond)
	if err != nil || task1 == nil {
		t.Fatalf("expected task in Redis queue, got %v", err)
	}
	if task1.BulkJobID != job.ID {
		t.Errorf("expected task bulk_job_id %s, got %s", job.ID, task1.BulkJobID)
	}
}

func TestBulkService_ProgressAndRecordResults(t *testing.T) {
	bulkSvc, _, _ := setupTestBulkService(100)
	ctx := context.Background()
	userID := "user-progress"

	emails := []string{"deliverable@test.com", "risky@test.com", "undeliverable@test.com"}
	job, err := bulkSvc.CreateBulkJob(ctx, userID, "progress.csv", emails, 3, 0)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	// Initial progress
	progress, err := bulkSvc.GetJobProgress(ctx, userID, job.ID)
	if err != nil {
		t.Fatalf("failed to get progress: %v", err)
	}
	if progress.ProgressPercentage != 0.0 {
		t.Errorf("expected 0.0 progress, got %f", progress.ProgressPercentage)
	}

	// Record result 1 (deliverable)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:      "deliverable@test.com",
		Status:     "deliverable",
		Score:      95,
		RiskLevel:  "low",
		VerifiedAt: time.Now().UTC(),
	}, false)

	p1, _ := bulkSvc.GetJobProgress(ctx, userID, job.ID)
	if p1.Status != models.BulkStatusProcessing {
		t.Errorf("expected status 'processing', got '%s'", p1.Status)
	}
	if p1.DeliverableCount != 1 {
		t.Errorf("expected 1 deliverable, got %d", p1.DeliverableCount)
	}

	// Record result 2 (risky)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:      "risky@test.com",
		Status:     "risky",
		Score:      50,
		RiskLevel:  "medium",
		VerifiedAt: time.Now().UTC(),
	}, false)

	// Record result 3 (undeliverable)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:      "undeliverable@test.com",
		Status:     "undeliverable",
		Score:      10,
		RiskLevel:  "high",
		VerifiedAt: time.Now().UTC(),
	}, false)

	pFinal, _ := bulkSvc.GetJobProgress(ctx, userID, job.ID)
	if pFinal.Status != models.BulkStatusCompleted {
		t.Errorf("expected status 'completed', got '%s'", pFinal.Status)
	}
	if pFinal.ProgressPercentage != 100.0 {
		t.Errorf("expected 100.0 progress, got %f", pFinal.ProgressPercentage)
	}
	if pFinal.DeliverableCount != 1 || pFinal.RiskyCount != 1 || pFinal.UndeliverableCount != 1 {
		t.Errorf("mismatched category counts: deliverable=%d, risky=%d, undeliverable=%d",
			pFinal.DeliverableCount, pFinal.RiskyCount, pFinal.UndeliverableCount)
	}
}

func TestBulkService_CancelAndRefund(t *testing.T) {
	bulkSvc, verifySvc, _ := setupTestBulkService(100)
	ctx := context.Background()
	userID := "user-cancel"
	verifySvc.SetCredits(userID, 100)

	emails := []string{"1@test.com", "2@test.com", "3@test.com", "4@test.com", "5@test.com"}
	job, err := bulkSvc.CreateBulkJob(ctx, userID, "to_cancel.csv", emails, 5, 0)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	// Balance should be 95 (5 reserved)
	bal, _ := verifySvc.GetCredits(ctx, userID)
	if bal != 95 {
		t.Errorf("expected 95 credits, got %d", bal)
	}

	// Process 2 rows
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:  "1@test.com",
		Status: "deliverable",
	}, false)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:  "2@test.com",
		Status: "deliverable",
	}, false)

	// Now cancel job
	cancelResp, err := bulkSvc.CancelJob(ctx, userID, job.ID)
	if err != nil {
		t.Fatalf("failed to cancel job: %v", err)
	}

	// 5 reserved - 2 used = 3 refunded
	if cancelResp.CreditsRefunded != 3 {
		t.Errorf("expected 3 credits refunded, got %d", cancelResp.CreditsRefunded)
	}
	if cancelResp.Status != models.BulkStatusCancelled {
		t.Errorf("expected status 'cancelled', got '%s'", cancelResp.Status)
	}

	// Available balance should now be 95 + 3 = 98
	balAfter, _ := verifySvc.GetCredits(ctx, userID)
	if balAfter != 98 {
		t.Errorf("expected 98 available credits after refund, got %d", balAfter)
	}

	// Cannot cancel an already completed or failed job
	completedJob, _ := bulkSvc.CreateBulkJob(ctx, userID, "done.csv", []string{"x@test.com"}, 1, 0)
	_ = bulkSvc.RecordJobResult(ctx, completedJob.ID, &models.SingleVerificationResponse{Email: "x@test.com", Status: "deliverable"}, false)
	_, err = bulkSvc.CancelJob(ctx, userID, completedJob.ID)
	if err == nil || err != ErrCannotCancelCompletedJob {
		t.Errorf("expected ErrCannotCancelCompletedJob, got %v", err)
	}
}

func TestBulkService_TenantIsolation(t *testing.T) {
	bulkSvc, _, _ := setupTestBulkService(100)
	ctx := context.Background()

	jobUserA, _ := bulkSvc.CreateBulkJob(ctx, "user-A", "userA.csv", []string{"a@a.com"}, 1, 0)

	// User B tries to view User A's job
	_, err := bulkSvc.GetJob(ctx, "user-B", jobUserA.ID)
	if err == nil || err != ErrUnauthorizedBulkAccess {
		t.Errorf("expected ErrUnauthorizedBulkAccess when User B views User A's job, got: %v", err)
	}

	// User B tries to get progress of User A's job
	_, err = bulkSvc.GetJobProgress(ctx, "user-B", jobUserA.ID)
	if err == nil || err != ErrUnauthorizedBulkAccess {
		t.Errorf("expected ErrUnauthorizedBulkAccess on progress check, got: %v", err)
	}

	// User B tries to cancel User A's job
	_, err = bulkSvc.CancelJob(ctx, "user-B", jobUserA.ID)
	if err == nil || err != ErrUnauthorizedBulkAccess {
		t.Errorf("expected ErrUnauthorizedBulkAccess on cancel, got: %v", err)
	}

	// User B tries to download User A's CSV
	_, _, err = bulkSvc.DownloadResultsCSV(ctx, "user-B", jobUserA.ID)
	if err == nil || err != ErrUnauthorizedBulkAccess {
		t.Errorf("expected ErrUnauthorizedBulkAccess on download, got: %v", err)
	}
}

func TestBulkService_DownloadResultsCSV(t *testing.T) {
	bulkSvc, _, _ := setupTestBulkService(100)
	ctx := context.Background()
	userID := "user-download"

	job, _ := bulkSvc.CreateBulkJob(ctx, userID, "export_test.csv", []string{"one@test.com"}, 1, 0)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:         "one@test.com",
		Status:        "deliverable",
		Score:         99,
		RiskLevel:     "low",
		Reason:        "valid_mailbox",
		Domain:        "test.com",
		Provider:      "standard",
		IsDeliverable: true,
		VerifiedAt:    time.Now().UTC(),
	}, false)

	csvBytes, fileName, err := bulkSvc.DownloadResultsCSV(ctx, userID, job.ID)
	if err != nil {
		t.Fatalf("DownloadResultsCSV failed: %v", err)
	}

	if !strings.HasPrefix(fileName, "verified_") {
		t.Errorf("expected filename prefix 'verified_', got %s", fileName)
	}
	content := string(csvBytes)
	if !strings.Contains(content, "email,status,score") {
		t.Errorf("missing headers in CSV output: %s", content)
	}
	if !strings.Contains(content, "one@test.com") {
		t.Errorf("missing row data in CSV output: %s", content)
	}
}

func TestBulkService_CreateBulkJobWithSource_S3Storage(t *testing.T) {
	bulkSvc, _, _, mockStorage := setupTestBulkServiceWithStorage(100)
	ctx := context.Background()
	userID := "user-s3-test"

	csvData := "email,name\nalpha@example.com,Alpha\nbeta@example.com,Beta\n"
	sourceReader := strings.NewReader(csvData)

	job, err := bulkSvc.CreateBulkJobWithSource(
		ctx,
		userID,
		"customers.csv",
		[]string{"alpha@example.com", "beta@example.com"},
		2,
		0,
		sourceReader,
		int64(len(csvData)),
	)
	if err != nil {
		t.Fatalf("failed to create bulk job with source: %v", err)
	}

	if job.SourceS3Key == "" {
		t.Fatal("expected non-empty SourceS3Key on bulk job")
	}

	expectedPrefix := "uploads/" + userID + "/" + job.ID + "/customers.csv"
	if job.SourceS3Key != expectedPrefix {
		t.Errorf("expected SourceS3Key %s, got %s", expectedPrefix, job.SourceS3Key)
	}

	// Verify object exists in S3 mock storage
	reader, size, _, err := mockStorage.Download(ctx, job.SourceS3Key)
	if err != nil {
		t.Fatalf("failed to download uploaded source from mock storage: %v", err)
	}
	defer reader.Close()

	if size != int64(len(csvData)) {
		t.Errorf("expected size %d, got %d", len(csvData), size)
	}
}

func TestBulkService_DownloadResultsCSV_UploadsToS3(t *testing.T) {
	bulkSvc, _, _, mockStorage := setupTestBulkServiceWithStorage(100)
	ctx := context.Background()
	userID := "user-s3-results"

	job, err := bulkSvc.CreateBulkJob(ctx, userID, "leads.csv", []string{"verified@domain.com"}, 1, 0)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:         "verified@domain.com",
		Status:        "deliverable",
		Score:         98,
		RiskLevel:     "low",
		Reason:        "valid_mailbox",
		Domain:        "domain.com",
		Provider:      "google",
		IsDeliverable: true,
		VerifiedAt:    time.Now().UTC(),
	}, false)

	// Download should generate CSV and persist to S3
	csvBytes, fileName, err := bulkSvc.DownloadResultsCSV(ctx, userID, job.ID)
	if err != nil {
		t.Fatalf("DownloadResultsCSV failed: %v", err)
	}

	if len(csvBytes) == 0 {
		t.Fatal("expected non-empty CSV bytes")
	}

	// Fetch updated job to check ResultS3Key
	updatedJob, err := bulkSvc.GetJob(ctx, userID, job.ID)
	if err != nil {
		t.Fatalf("failed to get updated job: %v", err)
	}

	if updatedJob.ResultS3Key == "" {
		t.Fatal("expected non-empty ResultS3Key on updated job")
	}

	// Verify object in S3
	r, size, _, err := mockStorage.Download(ctx, updatedJob.ResultS3Key)
	if err != nil {
		t.Fatalf("failed to download result from S3 storage: %v", err)
	}
	defer r.Close()

	if size != int64(len(csvBytes)) {
		t.Errorf("expected S3 size %d, got %d", len(csvBytes), size)
	}

	if !strings.HasPrefix(fileName, "verified_") {
		t.Errorf("expected verified_ filename, got %s", fileName)
	}
}

func TestBulkService_GetPresignedDownloadURL(t *testing.T) {
	bulkSvc, _, _, _ := setupTestBulkServiceWithStorage(100)
	ctx := context.Background()
	userID := "user-presign-test"

	job, _ := bulkSvc.CreateBulkJob(ctx, userID, "input.csv", []string{"test@domain.com"}, 1, 0)
	_ = bulkSvc.RecordJobResult(ctx, job.ID, &models.SingleVerificationResponse{
		Email:         "test@domain.com",
		Status:        "deliverable",
		Score:         95,
		RiskLevel:     "low",
		Reason:        "valid_mailbox",
		Domain:        "domain.com",
		IsDeliverable: true,
		VerifiedAt:    time.Now().UTC(),
	}, false)

	// User requesting presigned URL for their job
	resp, err := bulkSvc.GetPresignedDownloadURL(ctx, userID, job.ID, 15*time.Minute)
	if err != nil {
		t.Fatalf("GetPresignedDownloadURL failed: %v", err)
	}

	if resp.DownloadURL == "" {
		t.Fatal("expected non-empty DownloadURL")
	}
	if !strings.Contains(resp.DownloadURL, "X-Amz-Signature=") {
		t.Errorf("expected presigned signature in URL, got: %s", resp.DownloadURL)
	}
	if resp.ExpiresIn != 900 {
		t.Errorf("expected 900 seconds TTL, got %d", resp.ExpiresIn)
	}
	if !strings.HasPrefix(resp.FileName, "verified_") {
		t.Errorf("expected verified_ filename, got: %s", resp.FileName)
	}

	// Unauthorized user cannot obtain presigned URL
	_, err = bulkSvc.GetPresignedDownloadURL(ctx, "attacker-user", job.ID, 15*time.Minute)
	if err == nil || err != ErrUnauthorizedBulkAccess {
		t.Errorf("expected ErrUnauthorizedBulkAccess for attacker, got: %v", err)
	}
}
