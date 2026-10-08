package store

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

func TestSupabaseStore_SaveVerificationResult_OfflineBuffering(t *testing.T) {
	// 1. Create SupabaseStore with no URL (offline mode)
	store := NewSupabaseStore(SupabaseConfig{
		URL:            "",
		ServiceRoleKey: "secret-key",
	})

	job := &models.VerificationJob{
		JobID:  "job-offline-1",
		UserID: "user-offline-1",
		Email:  "test@example.com",
	}

	result := &models.SingleVerificationResponse{
		ID:                   "job-offline-1",
		Email:                "test@example.com",
		Status:               "deliverable",
		Score:                95,
		RiskLevel:            "low",
		Reason:               "valid_mailbox",
		Domain:               "example.com",
		VerifiedAt:           time.Now().UTC(),
		VerificationDuration: 0.1,
	}

	// 2. Save result: should NOT fail and NOT lose data, but buffer in memory
	err := store.SaveVerificationResult(context.Background(), job, result)
	if err != nil {
		t.Fatalf("expected nil error when buffering offline, got: %v", err)
	}

	if store.GetBufferedCount() != 1 {
		t.Errorf("expected 1 buffered record, got %d", store.GetBufferedCount())
	}
}

func TestSupabaseStore_SaveVerificationResult_HTTPSuccess(t *testing.T) {
	var receivedPayload SupabaseResultPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v1/verification_results" {
			t.Errorf("unexpected endpoint path: %s", r.URL.Path)
		}
		if r.Header.Get("apikey") != "test-api-key" {
			t.Errorf("missing or invalid apikey header")
		}

		_ = json.NewDecoder(r.Body).Decode(&receivedPayload)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	store := NewSupabaseStore(SupabaseConfig{
		URL:            server.URL,
		ServiceRoleKey: "test-api-key",
		Timeout:        2 * time.Second,
	})

	job := &models.VerificationJob{
		JobID:  "job-http-1",
		UserID: "user-123",
		Email:  "verified@domain.com",
	}
	result := &models.SingleVerificationResponse{
		ID:                   "res-http-1",
		Email:                "verified@domain.com",
		Status:               "deliverable",
		Score:                99,
		RiskLevel:            "low",
		Reason:               "valid_mailbox",
		Domain:               "domain.com",
		Provider:             "google",
		IsDeliverable:        true,
		VerifiedAt:           time.Now().UTC(),
		VerificationDuration: 0.04,
	}

	err := store.SaveVerificationResult(context.Background(), job, result)
	if err != nil {
		t.Fatalf("save verification result failed: %v", err)
	}

	if store.GetBufferedCount() != 0 {
		t.Errorf("expected 0 buffered records on success, got %d", store.GetBufferedCount())
	}
	if receivedPayload.Email != "verified@domain.com" || receivedPayload.Score != 99 {
		t.Errorf("payload mismatch, received: %+v", receivedPayload)
	}
}

func TestSupabaseStore_SaveVerificationResult_ServerErrorBuffersAndFlushes(t *testing.T) {
	shouldFail := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldFail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	store := NewSupabaseStore(SupabaseConfig{
		URL:            server.URL,
		ServiceRoleKey: "test-api-key",
		Timeout:        2 * time.Second,
	})

	job := &models.VerificationJob{
		JobID:  "job-failover-1",
		UserID: "user-456",
		Email:  "buffered@domain.com",
	}
	result := &models.SingleVerificationResponse{
		ID:                   "res-failover-1",
		Email:                "buffered@domain.com",
		Status:               "deliverable",
		Score:                90,
		Domain:               "domain.com",
		VerifiedAt:           time.Now().UTC(),
		VerificationDuration: 0.05,
	}

	// 1. Initial attempt fails with 500, but data is NOT lost
	err := store.SaveVerificationResult(context.Background(), job, result)
	if err == nil {
		t.Fatalf("expected error on 500 status")
	}

	if store.GetBufferedCount() != 1 {
		t.Fatalf("expected 1 buffered record after failure, got %d", store.GetBufferedCount())
	}

	// 2. Server recovers
	shouldFail = false

	// 3. Flush buffer
	flushErr := store.FlushBuffered(context.Background())
	if flushErr != nil {
		t.Fatalf("flush buffered failed: %v", flushErr)
	}

	if store.GetBufferedCount() != 0 {
		t.Errorf("expected buffer to be emptied after flush, got %d", store.GetBufferedCount())
	}
}

func TestSupabaseStore_UpdateJobStatus(t *testing.T) {
	statusReceived := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload SupabaseJobStatusPayload
		_ = json.NewDecoder(r.Body).Decode(&payload)
		statusReceived = payload.Status
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewSupabaseStore(SupabaseConfig{
		URL:            server.URL,
		ServiceRoleKey: "key-123",
	})

	err := store.UpdateJobStatus(context.Background(), "job-abc", models.JobStatusCompleted, "")
	if err != nil {
		t.Fatalf("update job status failed: %v", err)
	}
	if statusReceived != models.JobStatusCompleted {
		t.Errorf("expected status %s, got %s", models.JobStatusCompleted, statusReceived)
	}
}

func TestMockResultStore_Operations(t *testing.T) {
	mock := NewMockResultStore()
	ctx := context.Background()

	job := &models.VerificationJob{JobID: "m-job-1"}
	res := &models.SingleVerificationResponse{ID: "m-job-1", Email: "mock@test.com"}

	if err := mock.SaveVerificationResult(ctx, job, res); err != nil {
		t.Fatalf("mock save failed: %v", err)
	}
	if err := mock.UpdateJobStatus(ctx, job.JobID, models.JobStatusCompleted, ""); err != nil {
		t.Fatalf("mock update failed: %v", err)
	}

	if mock.Results["m-job-1"] == nil || mock.JobStatuses["m-job-1"] != models.JobStatusCompleted {
		t.Errorf("mock store state incorrect")
	}
}
