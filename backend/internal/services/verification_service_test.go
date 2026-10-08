package services

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/verifier"
)

type mockTestDNS struct {
	mxRecords map[string][]*net.MX
}

func (m *mockTestDNS) LookupMX(ctx context.Context, name string) ([]*net.MX, error) {
	name = strings.TrimSuffix(name, ".")
	if recs, ok := m.mxRecords[name]; ok {
		return recs, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name}
}

func (m *mockTestDNS) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	return []net.IP{net.ParseIP("192.0.2.1")}, nil
}

type mockTestSMTP struct{}

func (m *mockTestSMTP) ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*verifier.SMTPResponse, error) {
	if strings.Contains(toEmail, "verify_probe_") || strings.Contains(toEmail, "probe_nonexistent_") {
		return &verifier.SMTPResponse{Code: 550, Rejected: true, Message: "550 User unknown"}, nil
	}
	if strings.Contains(toEmail, "rejected") {
		return &verifier.SMTPResponse{Code: 550, Rejected: true, Message: "550 Mailbox not found"}, nil
	}
	return &verifier.SMTPResponse{Code: 250, Deliverable: true, Message: "250 OK recipient valid"}, nil
}

func createTestVerificationService() *DefaultVerificationService {
	dns := &mockTestDNS{
		mxRecords: map[string][]*net.MX{
			"example.com": {
				{Host: "mail.example.com.", Pref: 10},
			},
			"gmail.com": {
				{Host: "gmail-smtp-in.l.google.com.", Pref: 5},
			},
		},
	}
	smtp := &mockTestSMTP{}
	pipeline := verifier.NewPipeline(verifier.PipelineConfig{
		DNSResolver: dns,
		SMTPProber:  smtp,
		FromEmail:   "verify@test.com",
		HeloDomain:  "test.com",
		Timeout:     500 * time.Millisecond,
	})

	return NewVerificationService(VerificationServiceConfig{
		Pipeline: pipeline,
	})
}

func TestVerificationService_InitialCredits(t *testing.T) {
	svc := createTestVerificationService()
	ctx := context.Background()

	balance, err := svc.GetCredits(ctx, "user-123")
	if err != nil {
		t.Fatalf("unexpected error getting credits: %v", err)
	}
	if balance != 100 {
		t.Fatalf("expected initial balance 100, got %d", balance)
	}
}

func TestVerificationService_InsufficientCredits(t *testing.T) {
	svc := createTestVerificationService()
	ctx := context.Background()

	// Set balance to 0
	svc.SetCredits("user-broke", 0)

	resp, isReplay, err := svc.VerifyEmail(ctx, "user-broke", "test@example.com", "key-zero")
	if err == nil {
		t.Fatalf("expected error ErrInsufficientCredits, got nil")
	}
	if err != ErrInsufficientCredits {
		t.Fatalf("expected ErrInsufficientCredits, got: %v", err)
	}
	if resp != nil {
		t.Fatalf("expected nil response when credits insufficient")
	}
	if isReplay {
		t.Fatalf("expected isReplay = false")
	}

	// Verify credits were NOT deducted (must still be 0)
	balance, _ := svc.GetCredits(ctx, "user-broke")
	if balance != 0 {
		t.Fatalf("balance changed from 0 to %d", balance)
	}

	// Verify no transaction was recorded
	txs := svc.GetTransactions(ctx, "user-broke")
	if len(txs) != 0 {
		t.Fatalf("expected 0 transactions, got %d", len(txs))
	}
}

func TestVerificationService_SuccessfulVerificationAndCreditDeduction(t *testing.T) {
	svc := createTestVerificationService()
	ctx := context.Background()
	userID := "user-normal"

	initialBalance, _ := svc.GetCredits(ctx, userID)
	if initialBalance != 100 {
		t.Fatalf("expected initial balance 100, got %d", initialBalance)
	}

	resp, isReplay, err := svc.VerifyEmail(ctx, userID, "valid@example.com", "idemp-001")
	if err != nil {
		t.Fatalf("unexpected verification error: %v", err)
	}
	if isReplay {
		t.Fatalf("expected isReplay = false on initial verification")
	}
	if resp == nil {
		t.Fatalf("expected non-nil response")
	}

	// Verify all required response fields are populated
	if resp.Email != "valid@example.com" {
		t.Errorf("expected email 'valid@example.com', got '%s'", resp.Email)
	}
	if resp.Status != verifier.StatusDeliverable {
		t.Errorf("expected status '%s', got '%s'", verifier.StatusDeliverable, resp.Status)
	}
	if resp.Score <= 0 {
		t.Errorf("expected score > 0, got %d", resp.Score)
	}
	if resp.RiskLevel == "" {
		t.Errorf("expected risk_level to be populated")
	}
	if resp.Reason == "" {
		t.Errorf("expected reason to be populated")
	}
	if len(resp.Checks) == 0 {
		t.Errorf("expected checks to be non-empty")
	}
	if resp.Domain != "example.com" {
		t.Errorf("expected domain 'example.com', got '%s'", resp.Domain)
	}
	if resp.VerifiedAt.IsZero() {
		t.Errorf("expected non-zero verified_at")
	}

	// Verify credit deduction: 100 - 1 = 99
	newBalance, _ := svc.GetCredits(ctx, userID)
	if newBalance != 99 {
		t.Fatalf("expected balance 99 after 1 deduction, got %d", newBalance)
	}

	// Verify transaction entry
	txs := svc.GetTransactions(ctx, userID)
	if len(txs) != 1 {
		t.Fatalf("expected exactly 1 transaction, got %d", len(txs))
	}
	if txs[0].Amount != -1 {
		t.Errorf("expected transaction amount -1, got %d", txs[0].Amount)
	}
	if txs[0].BalanceAfter != 99 {
		t.Errorf("expected balance_after 99, got %d", txs[0].BalanceAfter)
	}
	if txs[0].Type != "single_verification" {
		t.Errorf("expected type 'single_verification', got '%s'", txs[0].Type)
	}

	// Verify database persistence lookup
	saved, err := svc.GetVerificationResult(ctx, resp.ID)
	if err != nil {
		t.Fatalf("failed to retrieve saved verification result: %v", err)
	}
	if saved.Email != resp.Email || saved.ID != resp.ID {
		t.Errorf("retrieved result does not match saved record")
	}
}

func TestVerificationService_IdempotencyNoDoubleDeduction(t *testing.T) {
	svc := createTestVerificationService()
	ctx := context.Background()
	userID := "user-idemp"
	idempKey := "unique-idemp-key-xyz"

	// First call: fresh verification
	resp1, isReplay1, err1 := svc.VerifyEmail(ctx, userID, "hello@example.com", idempKey)
	if err1 != nil {
		t.Fatalf("first call failed: %v", err1)
	}
	if isReplay1 {
		t.Fatalf("expected first call isReplay = false")
	}

	balance1, _ := svc.GetCredits(ctx, userID)
	if balance1 != 99 {
		t.Fatalf("expected balance 99, got %d", balance1)
	}

	// Second call: REPLAY with exact same idempotency key
	resp2, isReplay2, err2 := svc.VerifyEmail(ctx, userID, "hello@example.com", idempKey)
	if err2 != nil {
		t.Fatalf("second call failed: %v", err2)
	}
	if !isReplay2 {
		t.Fatalf("expected second call isReplay = true")
	}

	// CRITICAL INVARIANT: Balance must NOT decrease further!
	balance2, _ := svc.GetCredits(ctx, userID)
	if balance2 != 99 {
		t.Fatalf("CRITICAL ERROR: Balance deducted twice on idempotency key! Expected 99, got %d", balance2)
	}

	// Verify that response content matches
	if resp1.ID != resp2.ID {
		t.Errorf("expected identical result ID on replay: %s vs %s", resp1.ID, resp2.ID)
	}
	if resp1.Status != resp2.Status {
		t.Errorf("expected identical status on replay")
	}

	// Transaction count must still be exactly 1
	txs := svc.GetTransactions(ctx, userID)
	if len(txs) != 1 {
		t.Fatalf("expected 1 transaction in ledger, got %d", len(txs))
	}
}

func TestVerificationService_ConcurrentIdempotentRequests(t *testing.T) {
	svc := createTestVerificationService()
	ctx := context.Background()
	userID := "user-concurrency"
	idempKey := "shared-concurrent-key"
	concurrentCalls := 10

	var wg sync.WaitGroup
	wg.Add(concurrentCalls)

	responses := make([]*models.SingleVerificationResponse, concurrentCalls)
	errorsList := make([]error, concurrentCalls)

	for i := 0; i < concurrentCalls; i++ {
		idx := i
		go func() {
			defer wg.Done()
			resp, _, err := svc.VerifyEmail(ctx, userID, "concurrent@example.com", idempKey)
			responses[idx] = resp
			errorsList[idx] = err
		}()
	}

	wg.Wait()

	// Verify all returned without error
	for i, err := range errorsList {
		if err != nil {
			t.Fatalf("call %d returned error: %v", i, err)
		}
	}

	// Verify all received the exact same result ID
	firstID := responses[0].ID
	for i, r := range responses {
		if r.ID != firstID {
			t.Errorf("call %d received different result ID: %s vs %s", i, r.ID, firstID)
		}
	}

	// CRITICAL INVARIANT: Exactly 1 credit deducted despite 10 concurrent requests!
	balance, _ := svc.GetCredits(ctx, userID)
	if balance != 99 {
		t.Fatalf("CRITICAL RACE CONDITION: Expected balance 99, got %d (deducted %d times)", balance, 100-balance)
	}

	txs := svc.GetTransactions(ctx, userID)
	if len(txs) != 1 {
		t.Fatalf("expected exactly 1 transaction in ledger, got %d", len(txs))
	}
}
