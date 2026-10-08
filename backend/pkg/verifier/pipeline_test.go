package verifier

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

type pipelineMockProber struct {
	responses map[string]*SMTPResponse
}

func (m *pipelineMockProber) ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*SMTPResponse, error) {
	if strings.Contains(toEmail, "verify_probe_") || strings.Contains(toEmail, "probe_nonexistent_") {
		// Catch-all check: if mock has catch-all set
		if resp, ok := m.responses["catch_all"]; ok {
			return resp, nil
		}
		// Default: reject nonexistent address
		return &SMTPResponse{Code: 550, Rejected: true}, nil
	}

	if resp, ok := m.responses[toEmail]; ok {
		return resp, nil
	}

	return &SMTPResponse{Code: 250, Deliverable: true, Message: "2.1.5 Recipient OK"}, nil
}

func setupTestPipeline() (*Pipeline, *mockDNSResolver, *pipelineMockProber) {
	dnsMock := &mockDNSResolver{
		mxRecords: map[string][]*net.MX{
			"example.com": {
				{Host: "mail.example.com.", Pref: 10},
			},
			"gmail.com": {
				{Host: "gmail-smtp-in.l.google.com.", Pref: 5},
			},
			"mailinator.com": {
				{Host: "mail.mailinator.com.", Pref: 10},
			},
			"no-mx-domain.xyz": nil,
		},
		ipRecords: map[string][]net.IP{
			"example.com": {net.ParseIP("93.184.216.34")},
		},
	}

	smtpMock := &pipelineMockProber{
		responses: make(map[string]*SMTPResponse),
	}

	pipe := NewPipeline(PipelineConfig{
		DNSResolver: dnsMock,
		SMTPProber:  smtpMock,
		FromEmail:   "verifier@test.com",
		HeloDomain:  "test.com",
		Timeout:     1 * time.Second,
	})

	return pipe, dnsMock, smtpMock
}

func TestPipeline_Deliverable(t *testing.T) {
	pipe, _, _ := setupTestPipeline()
	ctx := context.Background()

	result := pipe.Verify(ctx, "john.doe@example.com")

	if result.Status != StatusDeliverable {
		t.Fatalf("expected status %s, got %s (reason: %s)", StatusDeliverable, result.Status, result.Reason)
	}
	if !result.IsDeliverable {
		t.Errorf("expected IsDeliverable = true")
	}
	if result.Score < 90 {
		t.Errorf("expected score >= 90, got %d", result.Score)
	}
	if result.Reason != ReasonValid {
		t.Errorf("expected reason %s, got %s", ReasonValid, result.Reason)
	}
	if len(result.Checks) == 0 {
		t.Errorf("expected populated checks array")
	}
}

func TestPipeline_InvalidSyntax(t *testing.T) {
	pipe, _, _ := setupTestPipeline()
	ctx := context.Background()

	result := pipe.Verify(ctx, "invalid..syntax@")

	if result.Status != StatusUndeliverable {
		t.Fatalf("expected status %s, got %s", StatusUndeliverable, result.Status)
	}
	if result.Reason != ReasonSyntaxInvalid {
		t.Errorf("expected reason %s, got %s", ReasonSyntaxInvalid, result.Reason)
	}
	if result.Score != 0 {
		t.Errorf("expected score 0, got %d", result.Score)
	}
}

func TestPipeline_NoMX(t *testing.T) {
	pipe, _, _ := setupTestPipeline()
	ctx := context.Background()

	result := pipe.Verify(ctx, "user@no-mx-domain.xyz")

	if result.Status != StatusUndeliverable {
		t.Fatalf("expected status %s, got %s", StatusUndeliverable, result.Status)
	}
	if result.Reason != ReasonNoMXRecords {
		t.Errorf("expected reason %s, got %s", ReasonNoMXRecords, result.Reason)
	}
}

func TestPipeline_Disposable(t *testing.T) {
	pipe, _, _ := setupTestPipeline()
	ctx := context.Background()

	result := pipe.Verify(ctx, "burner@mailinator.com")

	if result.Status != StatusRisky {
		t.Fatalf("expected status %s, got %s", StatusRisky, result.Status)
	}
	if !result.IsDisposable {
		t.Errorf("expected IsDisposable = true")
	}
	if result.Reason != ReasonDisposableAddress {
		t.Errorf("expected reason %s, got %s", ReasonDisposableAddress, result.Reason)
	}
}

func TestPipeline_RoleAccount(t *testing.T) {
	pipe, _, _ := setupTestPipeline()
	ctx := context.Background()

	result := pipe.Verify(ctx, "support@example.com")

	if result.Status != StatusRisky {
		t.Fatalf("expected status %s, got %s", StatusRisky, result.Status)
	}
	if !result.IsRole {
		t.Errorf("expected IsRole = true")
	}
	if result.Reason != ReasonRoleAccountAddress {
		t.Errorf("expected reason %s, got %s", ReasonRoleAccountAddress, result.Reason)
	}
}

func TestPipeline_SMTPRejected(t *testing.T) {
	pipe, _, smtpMock := setupTestPipeline()
	ctx := context.Background()

	smtpMock.responses["ghost@example.com"] = &SMTPResponse{
		Code:     550,
		Rejected: true,
		Message:  "5.1.1 User does not exist",
	}

	result := pipe.Verify(ctx, "ghost@example.com")

	if result.Status != StatusUndeliverable {
		t.Fatalf("expected status %s, got %s", StatusUndeliverable, result.Status)
	}
	if result.Reason != ReasonMailboxRejected {
		t.Errorf("expected reason %s, got %s", ReasonMailboxRejected, result.Reason)
	}
	if result.Score != 0 {
		t.Errorf("expected score 0, got %d", result.Score)
	}
}

func TestPipeline_SMTPGreylisted_ReturnsUnknown(t *testing.T) {
	pipe, _, smtpMock := setupTestPipeline()
	ctx := context.Background()

	smtpMock.responses["busy@example.com"] = &SMTPResponse{
		Code:         450,
		Greylisted:   true,
		Inconclusive: true,
		Message:      "4.2.0 Greylisted, try again later",
	}

	result := pipe.Verify(ctx, "busy@example.com")

	// CRITICAL SPEC REQUIREMENT: Greylisting must return UNKNOWN
	if result.Status != StatusUnknown {
		t.Fatalf("CRITICAL REQUIREMENT FAILED: expected status %s, got %s", StatusUnknown, result.Status)
	}
	if result.Reason != ReasonGreylisted {
		t.Errorf("expected reason %s, got %s", ReasonGreylisted, result.Reason)
	}
}

func TestPipeline_CatchAll(t *testing.T) {
	pipe, _, smtpMock := setupTestPipeline()
	ctx := context.Background()

	// Configure catch_all probe response to return 250 (accepting bogus address)
	smtpMock.responses["catch_all"] = &SMTPResponse{
		Code:        250,
		Deliverable: true,
	}

	result := pipe.Verify(ctx, "someone@example.com")

	if result.Status != StatusRisky {
		t.Fatalf("expected status %s, got %s", StatusRisky, result.Status)
	}
	if !result.IsCatchAll {
		t.Errorf("expected IsCatchAll = true")
	}
	if result.Reason != ReasonCatchAllDomain {
		t.Errorf("expected reason %s, got %s", ReasonCatchAllDomain, result.Reason)
	}
}
