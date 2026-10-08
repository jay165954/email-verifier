package verifier

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateDeterministicRisk_MultipleCombinations(t *testing.T) {
	t.Run("Combination 1: Clean corporate email on tier-1 provider with SPF/DMARC", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			HasSPF:          true,
			HasDMARC:        true,
			DomainAgeDays:   750,
			Provider:        ProviderGoogle,
			VerifiedAt:      time.Now(),
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelLow {
			t.Errorf("expected risk level %s, got %s", RiskLevelLow, out.RiskLevel)
		}
		if out.Status != StatusDeliverable {
			t.Errorf("expected status %s, got %s", StatusDeliverable, out.Status)
		}
		if out.RiskScore > 10 {
			t.Errorf("expected low risk score <= 10 for clean corporate email, got %d", out.RiskScore)
		}
		if out.DeliverabilityScore < 90 {
			t.Errorf("expected high deliverability score >= 90, got %d", out.DeliverabilityScore)
		}

		// Verify reason codes
		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeSMTPAccepted) {
			t.Errorf("missing %s in %s", CodeSMTPAccepted, codesStr)
		}
		if !strings.Contains(codesStr, CodeVerifiedAuth) {
			t.Errorf("missing %s in %s", CodeVerifiedAuth, codesStr)
		}
		if !strings.Contains(codesStr, CodeReputableProvider) {
			t.Errorf("missing %s in %s", CodeReputableProvider, codesStr)
		}
		if !strings.Contains(codesStr, CodeEstablishedDomain) {
			t.Errorf("missing %s in %s", CodeEstablishedDomain, codesStr)
		}
	})

	t.Run("Combination 2: Catch-All domain elevates risk to Medium", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			IsCatchAll:      true,
			CatchAllVerdict: CatchAllTrue,
			DomainAgeDays:   400,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelMedium {
			t.Errorf("expected risk level %s, got %s", RiskLevelMedium, out.RiskLevel)
		}
		if out.Status != StatusRisky {
			t.Errorf("expected status %s, got %s", StatusRisky, out.Status)
		}
		if out.PrimaryReason != ReasonCatchAllDomain {
			t.Errorf("expected primary reason %s, got %s", ReasonCatchAllDomain, out.PrimaryReason)
		}
		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeCatchAllDomain) {
			t.Errorf("missing %s in %s", CodeCatchAllDomain, codesStr)
		}
	})

	t.Run("Combination 3: Role account on Catch-All domain increases risk", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			IsRole:          true,
			IsCatchAll:      true,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelHigh && out.RiskLevel != RiskLevelMedium {
			t.Errorf("expected elevated risk level high or medium, got %s", out.RiskLevel)
		}
		if out.RiskScore < 50 {
			t.Errorf("expected elevated risk score >= 50 for role on catch-all, got %d", out.RiskScore)
		}
		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeRoleAccount) || !strings.Contains(codesStr, CodeCatchAllDomain) {
			t.Errorf("expected both role and catch-all codes, got %s", codesStr)
		}
	})

	t.Run("Combination 4: Newly registered domain (< 30 days)", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			DomainAgeDays:   12,
		}

		out := EvaluateDeterministicRisk(input)

		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeNewDomain) {
			t.Errorf("expected %s in %s", CodeNewDomain, codesStr)
		}
		if out.RiskScore < 15 {
			t.Errorf("expected new domain penalty, got score %d", out.RiskScore)
		}
	})

	t.Run("Combination 5: Stale verification data (> 30 days old)", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			VerifiedAt:      time.Now().Add(-45 * 24 * time.Hour),
		}

		out := EvaluateDeterministicRisk(input)

		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeStaleVerification) {
			t.Errorf("expected %s in %s", CodeStaleVerification, codesStr)
		}
	})

	t.Run("Combination 6: Disposable burner domain", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:    true,
			DomainValid:    true,
			DomainResolves: true,
			HasMX:          true,
			IsDisposable:   true,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelHigh {
			t.Errorf("expected risk level %s, got %s", RiskLevelHigh, out.RiskLevel)
		}
		if out.RiskScore < 90 {
			t.Errorf("expected risk score >= 90 for burner domain, got %d", out.RiskScore)
		}
		if out.PrimaryReason != ReasonDisposableAddress {
			t.Errorf("expected reason %s, got %s", ReasonDisposableAddress, out.PrimaryReason)
		}
	})

	t.Run("Combination 7: Hard bounce (550 User unknown)", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:    true,
			DomainValid:    true,
			DomainResolves: true,
			HasMX:          true,
			SMTPAttempted:  true,
			SMTPRejected:   true,
			SMTPCode:       550,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelHigh {
			t.Errorf("expected risk level %s, got %s", RiskLevelHigh, out.RiskLevel)
		}
		if out.RiskScore != 100 {
			t.Errorf("expected risk score 100, got %d", out.RiskScore)
		}
		if out.DeliverabilityScore != 0 {
			t.Errorf("expected deliverability 0, got %d", out.DeliverabilityScore)
		}
		if out.PrimaryReason != ReasonMailboxRejected {
			t.Errorf("expected reason %s, got %s", ReasonMailboxRejected, out.PrimaryReason)
		}
	})

	t.Run("Combination 8: Greylisting (450) maps to UNKNOWN", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:      true,
			DomainValid:      true,
			DomainResolves:   true,
			HasMX:            true,
			SMTPAttempted:    true,
			SMTPGreylisted:   true,
			SMTPInconclusive: true,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelUnknown {
			t.Errorf("expected risk level %s, got %s", RiskLevelUnknown, out.RiskLevel)
		}
		if out.Status != StatusUnknown {
			t.Errorf("expected status %s, got %s", StatusUnknown, out.Status)
		}
		if out.PrimaryReason != ReasonGreylisted {
			t.Errorf("expected reason %s, got %s", ReasonGreylisted, out.PrimaryReason)
		}
	})

	t.Run("Combination 9: Rate limiting (421) maps to UNKNOWN", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:      true,
			DomainValid:      true,
			DomainResolves:   true,
			HasMX:            true,
			SMTPAttempted:    true,
			RateLimited:      true,
			SMTPInconclusive: true,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelUnknown {
			t.Errorf("expected risk level %s, got %s", RiskLevelUnknown, out.RiskLevel)
		}
		if out.PrimaryReason != ReasonRateLimited {
			t.Errorf("expected reason %s, got %s", ReasonRateLimited, out.PrimaryReason)
		}
	})

	t.Run("Combination 10: TLS Handshake Failure maps to UNKNOWN", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:      true,
			DomainValid:      true,
			DomainResolves:   true,
			HasMX:            true,
			SMTPAttempted:    true,
			TLSFailed:        true,
			SMTPInconclusive: true,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelUnknown {
			t.Errorf("expected risk level %s, got %s", RiskLevelUnknown, out.RiskLevel)
		}
		if out.PrimaryReason != ReasonTLSFailed {
			t.Errorf("expected reason %s, got %s", ReasonTLSFailed, out.PrimaryReason)
		}
	})

	t.Run("Combination 11: Missing SPF and DMARC penalty", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid:     true,
			DomainValid:     true,
			DomainResolves:  true,
			HasMX:           true,
			SMTPAttempted:   true,
			SMTPDeliverable: true,
			HasSPF:          false,
			HasDMARC:        false,
		}

		out := EvaluateDeterministicRisk(input)

		codesStr := strings.Join(out.ReasonCodes, ",")
		if !strings.Contains(codesStr, CodeMissingAuth) {
			t.Errorf("expected %s in %s", CodeMissingAuth, codesStr)
		}
	})

	t.Run("Combination 12: Syntax Invalid", func(t *testing.T) {
		input := RiskInput{
			SyntaxValid: false,
		}

		out := EvaluateDeterministicRisk(input)

		if out.RiskLevel != RiskLevelHigh {
			t.Errorf("expected risk level %s, got %s", RiskLevelHigh, out.RiskLevel)
		}
		if out.RiskScore != 100 {
			t.Errorf("expected risk score 100, got %d", out.RiskScore)
		}
		if out.PrimaryReason != ReasonSyntaxInvalid {
			t.Errorf("expected reason %s, got %s", ReasonSyntaxInvalid, out.PrimaryReason)
		}
	})
}
