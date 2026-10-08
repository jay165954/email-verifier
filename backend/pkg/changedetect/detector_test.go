package changedetect

import (
	"strings"
	"testing"
	"time"
)

func TestDetectChanges_RequiredTransitions(t *testing.T) {
	t1 := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name               string
		prevStatus         string
		currStatus         string
		expectedPrevExp    string
		expectedCurrExp    string
		expectedDetectedAt string
	}{
		{
			name:               "deliverable → undeliverable",
			prevStatus:         "deliverable",
			currStatus:         "undeliverable",
			expectedPrevExp:    "Previous verification: Deliverable",
			expectedCurrExp:    "Current verification: Undeliverable",
			expectedDetectedAt: "Detected at: 2026-10-05T12:00:00Z",
		},
		{
			name:               "undeliverable → deliverable",
			prevStatus:         "undeliverable",
			currStatus:         "deliverable",
			expectedPrevExp:    "Previous verification: Undeliverable",
			expectedCurrExp:    "Current verification: Deliverable",
			expectedDetectedAt: "Detected at: 2026-10-05T12:00:00Z",
		},
		{
			name:               "unknown → deliverable",
			prevStatus:         "unknown",
			currStatus:         "deliverable",
			expectedPrevExp:    "Previous verification: Unknown",
			expectedCurrExp:    "Current verification: Deliverable",
			expectedDetectedAt: "Detected at: 2026-10-05T12:00:00Z",
		},
		{
			name:               "unknown → undeliverable",
			prevStatus:         "unknown",
			currStatus:         "undeliverable",
			expectedPrevExp:    "Previous verification: Unknown",
			expectedCurrExp:    "Current verification: Undeliverable",
			expectedDetectedAt: "Detected at: 2026-10-05T12:00:00Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev := VerificationSnapshot{
				Email:      "user@corp.com",
				Domain:     "corp.com",
				Status:     tt.prevStatus,
				Reason:     "Initial check outcome",
				VerifiedAt: t1,
			}
			curr := VerificationSnapshot{
				Email:      "user@corp.com",
				Domain:     "corp.com",
				Status:     tt.currStatus,
				Reason:     "Subsequent check outcome",
				VerifiedAt: t2,
			}

			report := DetectChanges(prev, curr)
			if !report.HasChanged {
				t.Fatalf("expected HasChanged to be true")
			}
			if len(report.ExplanationLines) != 3 {
				t.Fatalf("expected 3 explanation lines, got %d", len(report.ExplanationLines))
			}

			if report.ExplanationLines[0] != tt.expectedPrevExp {
				t.Errorf("expected line 1 '%s', got '%s'", tt.expectedPrevExp, report.ExplanationLines[0])
			}
			if report.ExplanationLines[1] != tt.expectedCurrExp {
				t.Errorf("expected line 2 '%s', got '%s'", tt.expectedCurrExp, report.ExplanationLines[1])
			}
			if report.ExplanationLines[2] != tt.expectedDetectedAt {
				t.Errorf("expected line 3 '%s', got '%s'", tt.expectedDetectedAt, report.ExplanationLines[2])
			}

			// Ensure reason does not speculate
			if len(report.FactualDiagnostics) == 0 {
				t.Errorf("expected factual diagnostics to be present")
			}
			for _, diag := range report.FactualDiagnostics {
				if strings.Contains(strings.ToLower(diag), "might") || strings.Contains(strings.ToLower(diag), "probably") {
					t.Errorf("factual diagnosis must not contain speculation: %s", diag)
				}
			}
		})
	}
}

func TestDetectChanges_DomainInfrastructure(t *testing.T) {
	t1 := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	prev := VerificationSnapshot{
		Email:       "contact@enterprise.com",
		Domain:      "enterprise.com",
		Status:      "deliverable",
		Provider:    "Google Workspace",
		PrimaryMX:   "aspmx.l.google.com",
		SPFStatus:   "softfail",
		DMARCPolicy: "none",
		VerifiedAt:  t1,
	}

	curr := VerificationSnapshot{
		Email:       "contact@enterprise.com",
		Domain:      "enterprise.com",
		Status:      "deliverable", // Status remained deliverable, but infra changed!
		Provider:    "Microsoft 365",
		PrimaryMX:   "enterprise-com.mail.protection.outlook.com",
		SPFStatus:   "enforced_hardfail",
		DMARCPolicy: "reject",
		VerifiedAt:  t2,
	}

	report := DetectChanges(prev, curr)
	if !report.HasChanged {
		t.Fatalf("expected HasChanged = true when infrastructure shifts")
	}

	hasProvider := false
	hasMX := false
	hasSPF := false
	hasDMARC := false

	for _, chg := range report.Changes {
		switch chg.Type {
		case ChangeTypeProvider:
			hasProvider = true
			if chg.PreviousValue != "Google Workspace" || chg.CurrentValue != "Microsoft 365" {
				t.Errorf("unexpected provider values: %v -> %v", chg.PreviousValue, chg.CurrentValue)
			}
		case ChangeTypeDomainMX:
			hasMX = true
			if chg.PreviousValue != "aspmx.l.google.com" || chg.CurrentValue != "enterprise-com.mail.protection.outlook.com" {
				t.Errorf("unexpected MX values: %v -> %v", chg.PreviousValue, chg.CurrentValue)
			}
		case ChangeTypeSPF:
			hasSPF = true
			if chg.PreviousValue != "softfail" || chg.CurrentValue != "enforced_hardfail" {
				t.Errorf("unexpected SPF values: %v -> %v", chg.PreviousValue, chg.CurrentValue)
			}
		case ChangeTypeDMARC:
			hasDMARC = true
			if chg.PreviousValue != "none" || chg.CurrentValue != "reject" {
				t.Errorf("unexpected DMARC values: %v -> %v", chg.PreviousValue, chg.CurrentValue)
			}
		}
	}

	if !hasProvider {
		t.Errorf("expected provider change detected")
	}
	if !hasMX {
		t.Errorf("expected domain MX change detected")
	}
	if !hasSPF {
		t.Errorf("expected SPF change detected")
	}
	if !hasDMARC {
		t.Errorf("expected DMARC change detected")
	}
}
