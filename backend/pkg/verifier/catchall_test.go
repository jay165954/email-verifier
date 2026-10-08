package verifier

import (
	"context"
	"net"
	"strings"
	"testing"
)

type mockSMTPProber struct {
	response *SMTPResponse
	err      error
}

func (m *mockSMTPProber) ProbeMailbox(ctx context.Context, host string, port int, fromEmail, toEmail string) (*SMTPResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.response, nil
}

func TestCatchAllDetection(t *testing.T) {
	ctx := context.Background()

	dnsMock := &mockDNSResolver{
		mxRecords: map[string][]*net.MX{
			"catchall-domain.com": {
				{Host: "mail.catchall-domain.com.", Pref: 10},
			},
			"strict-domain.com": {
				{Host: "mail.strict-domain.com.", Pref: 10},
			},
			"greylisted-domain.com": {
				{Host: "mail.greylisted-domain.com.", Pref: 10},
			},
			"ratelimited-domain.com": {
				{Host: "mail.ratelimited-domain.com.", Pref: 10},
			},
			"blocked-domain.com": {
				{Host: "mail.blocked-domain.com.", Pref: 10},
			},
			"no-mx-domain.com": nil,
		},
	}

	t.Run("Catch-all confirmed: server accepts randomized probe (250 OK)", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{
				Code:        250,
				Deliverable: true,
				Message:     "2.1.5 Recipient OK",
			},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "catchall-domain.com", "check@verify.com")

		if result.Verdict != CatchAllTrue {
			t.Fatalf("expected verdict %s, got %s", CatchAllTrue, result.Verdict)
		}
		if !result.IsCatchAll {
			t.Errorf("expected IsCatchAll = true")
		}
		if result.Check.Name != "catch_all" {
			t.Errorf("expected check name 'catch_all', got %s", result.Check.Name)
		}
		if result.Check.Status != "warning" {
			t.Errorf("expected check status 'warning' for catch-all domain, got %s", result.Check.Status)
		}
		if !strings.Contains(result.Evidence, "catch-all") {
			t.Errorf("expected evidence to mention catch-all, got: %s", result.Evidence)
		}
		if !strings.Contains(result.ProbeEmail, "verify_probe_") {
			t.Errorf("expected safe randomized probe email, got: %s", result.ProbeEmail)
		}
	})

	t.Run("Not catch-all: server rejects randomized probe (550 User unknown)", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{
				Code:     550,
				Rejected: true,
				Message:  "5.1.1 User unknown",
			},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "strict-domain.com", "check@verify.com")

		if result.Verdict != CatchAllFalse {
			t.Fatalf("expected verdict %s, got %s", CatchAllFalse, result.Verdict)
		}
		if result.IsCatchAll {
			t.Errorf("expected IsCatchAll = false")
		}
		if result.Check.Status != "passed" {
			t.Errorf("expected check status 'passed', got %s", result.Check.Status)
		}
		if !result.Check.Passed {
			t.Errorf("expected Check.Passed = true")
		}
		if !strings.Contains(result.Evidence, "550") {
			t.Errorf("expected evidence to mention response code 550, got: %s", result.Evidence)
		}
	})

	t.Run("Insufficient evidence: server greylisting (450) returns UNKNOWN", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{
				Code:         450,
				Greylisted:   true,
				Inconclusive: true,
				Message:      "4.2.0 Greylisting active",
			},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "greylisted-domain.com", "check@verify.com")

		// SPEC: Never mark catch-all as true based on insufficient evidence
		if result.Verdict != CatchAllUnknown {
			t.Fatalf("CRITICAL: expected verdict %s, got %s", CatchAllUnknown, result.Verdict)
		}
		if result.IsCatchAll {
			t.Errorf("CRITICAL VIOLATION: catch-all must never be true on greylisting!")
		}
		if result.Check.Status != "unknown" {
			t.Errorf("expected check status 'unknown', got %s", result.Check.Status)
		}
		if !strings.Contains(result.Evidence, "Insufficient evidence") {
			t.Errorf("expected evidence to state insufficient evidence, got: %s", result.Evidence)
		}
	})

	t.Run("Insufficient evidence: rate limited (421) returns UNKNOWN", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{
				Code:         421,
				RateLimited:  true,
				Inconclusive: true,
				Message:      "4.7.0 Too many connections",
			},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "ratelimited-domain.com", "check@verify.com")

		if result.Verdict != CatchAllUnknown {
			t.Fatalf("expected verdict %s, got %s", CatchAllUnknown, result.Verdict)
		}
		if result.IsCatchAll {
			t.Errorf("catch-all must not be true on rate limit")
		}
	})

	t.Run("Insufficient evidence: connection blocked / timeout returns UNKNOWN", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{
				Inconclusive: true,
				Blocked:      true,
				Message:      "Connection refused or timed out",
			},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "blocked-domain.com", "check@verify.com")

		if result.Verdict != CatchAllUnknown {
			t.Fatalf("expected verdict %s, got %s", CatchAllUnknown, result.Verdict)
		}
		if result.IsCatchAll {
			t.Errorf("catch-all must not be true on blocked connection")
		}
	})

	t.Run("Missing MX records returns UNKNOWN", func(t *testing.T) {
		prober := &mockSMTPProber{
			response: &SMTPResponse{Code: 250, Deliverable: true},
		}

		result := DetectCatchAllDomain(ctx, dnsMock, prober, "no-mx-domain.com", "check@verify.com")

		if result.Verdict != CatchAllUnknown {
			t.Fatalf("expected verdict %s, got %s", CatchAllUnknown, result.Verdict)
		}
		if result.IsCatchAll {
			t.Errorf("catch-all must not be true when no MX records exist")
		}
	})
}
