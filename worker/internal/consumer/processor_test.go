package consumer

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
	"github.com/emailverifierpro/backend/pkg/verifier"
	"github.com/emailverifierpro/worker/internal/store"
)

type mockPipelineExecutor struct {
	result *verifier.EmailResult
}

func (m *mockPipelineExecutor) Verify(ctx context.Context, rawEmail string) *verifier.EmailResult {
	if m.result != nil {
		return m.result
	}
	return &verifier.EmailResult{
		Email:         rawEmail,
		Status:        verifier.StatusDeliverable,
		Score:         96,
		RiskLevel:     verifier.RiskLevelLow,
		Reason:        verifier.ReasonValid,
		Domain:        "example.com",
		Provider:      "google",
		IsDeliverable: true,
		DurationMs:    15.0,
		VerifiedAt:    time.Now().UTC(),
	}
}

type mockDomainPermitAcquirer struct {
	acquiredDomains []string
	shouldError     bool
}

func (m *mockDomainPermitAcquirer) Acquire(ctx context.Context, domain string) (func(), error) {
	if m.shouldError {
		return nil, errors.New("domain throttle error")
	}
	m.acquiredDomains = append(m.acquiredDomains, domain)
	return func() {}, nil
}

func TestVerificationProcessor_ProcessJob_Success(t *testing.T) {
	pipe := &mockPipelineExecutor{}
	limiter := &mockDomainPermitAcquirer{}
	resStore := store.NewMockResultStore()

	proc := NewVerificationProcessor(pipe, limiter, resStore, nil)

	job := &models.VerificationJob{
		JobID:  "test-job-proc-1",
		UserID: "user-1",
		Email:  "john@example.com",
	}

	resp, err := proc.ProcessJob(context.Background(), job)
	if err != nil {
		t.Fatalf("process job failed: %v", err)
	}

	if resp.Email != "john@example.com" {
		t.Errorf("expected email john@example.com, got %s", resp.Email)
	}
	if resp.Status != "deliverable" || resp.Score != 96 {
		t.Errorf("unexpected status or score: %s, %d", resp.Status, resp.Score)
	}

	// Verify domain permit was acquired
	if len(limiter.acquiredDomains) != 1 || limiter.acquiredDomains[0] != "example.com" {
		t.Errorf("expected domain permit acquired for example.com, got %+v", limiter.acquiredDomains)
	}

	// Verify stored in ResultStore
	if resStore.Results["test-job-proc-1"] == nil {
		t.Errorf("expected result to be stored in ResultStore")
	}
	if resStore.JobStatuses["test-job-proc-1"] != models.JobStatusCompleted {
		t.Errorf("expected job status completed, got %s", resStore.JobStatuses["test-job-proc-1"])
	}
}

func TestVerificationProcessor_ProcessJob_DomainLimiterError(t *testing.T) {
	pipe := &mockPipelineExecutor{}
	limiter := &mockDomainPermitAcquirer{shouldError: true}
	resStore := store.NewMockResultStore()

	proc := NewVerificationProcessor(pipe, limiter, resStore, nil)

	job := &models.VerificationJob{
		JobID: "job-throttled",
		Email: "blocked@domain.com",
	}

	_, err := proc.ProcessJob(context.Background(), job)
	if err == nil {
		t.Fatalf("expected error when domain limiter fails")
	}
}

func TestVerificationProcessor_ProcessJob_NilJobReturnsError(t *testing.T) {
	proc := NewVerificationProcessor(&mockPipelineExecutor{}, nil, nil, nil)
	_, err := proc.ProcessJob(context.Background(), nil)
	if err == nil {
		t.Fatalf("expected error for nil job")
	}
}
