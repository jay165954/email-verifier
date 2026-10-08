package changedetect

import (
	"fmt"
	"strings"
	"time"
)

// Capitalize returns the string with the first letter in uppercase
func Capitalize(s string) string {
	if s == "" {
		return ""
	}
	s = strings.TrimSpace(s)
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// DetectChanges compares previous and current verification states and generates objective explanations
func DetectChanges(prev, curr VerificationSnapshot) *VerificationChangeReport {
	report := &VerificationChangeReport{
		HasChanged:        false,
		Email:             curr.Email,
		Domain:            curr.Domain,
		CurrentStatus:     curr.Status,
		CurrentVerifiedAt: curr.VerifiedAt,
		Changes:           []ChangeRecord{},
	}

	if prev.Email == "" && prev.Status == "" {
		return report
	}

	report.PreviousStatus = prev.Status
	prevTime := prev.VerifiedAt
	report.PreviousVerifiedAt = &prevTime

	now := curr.VerifiedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	detectedAtStr := now.UTC().Format(time.RFC3339)

	// 1. Deliverability Status Transitions (e.g. deliverable -> undeliverable, unknown -> deliverable, etc.)
	if strings.ToLower(prev.Status) != strings.ToLower(curr.Status) {
		report.HasChanged = true

		prevTitle := Capitalize(prev.Status)
		currTitle := Capitalize(curr.Status)

		// Assemble factual reason based purely on diagnostic telemetry without speculation
		var factualReason string
		if curr.Reason != "" && curr.Reason != prev.Reason {
			factualReason = fmt.Sprintf("Diagnostic evaluation changed: '%s' (previously '%s')", curr.Reason, prev.Reason)
		} else if curr.Reason != "" {
			factualReason = fmt.Sprintf("Current diagnostic report: '%s'", curr.Reason)
		} else {
			factualReason = fmt.Sprintf("Observed deliverability state transition from %s to %s", prevTitle, currTitle)
		}

		changeRec := ChangeRecord{
			Type:                  ChangeTypeStatus,
			FieldName:             "status",
			PreviousValue:         prev.Status,
			CurrentValue:          curr.Status,
			ExplanationPrevious:   fmt.Sprintf("Previous verification: %s", prevTitle),
			ExplanationCurrent:    fmt.Sprintf("Current verification: %s", currTitle),
			ExplanationDetectedAt: fmt.Sprintf("Detected at: %s", detectedAtStr),
			FactualReason:         factualReason,
			DetectedAt:            now,
		}

		report.Changes = append(report.Changes, changeRec)
		report.FactualDiagnostics = append(report.FactualDiagnostics, factualReason)

		// Set primary explanation lines formatted as requested
		report.ExplanationLines = []string{
			changeRec.ExplanationPrevious,
			changeRec.ExplanationCurrent,
			changeRec.ExplanationDetectedAt,
		}
	}

	// 2. Email Service Provider Changes (e.g. Google Workspace -> Microsoft 365)
	if prev.Provider != "" && curr.Provider != "" && !strings.EqualFold(prev.Provider, curr.Provider) {
		report.HasChanged = true
		factual := fmt.Sprintf("Mail hosting infrastructure migrated from '%s' to '%s'", prev.Provider, curr.Provider)

		changeRec := ChangeRecord{
			Type:                  ChangeTypeProvider,
			FieldName:             "provider",
			PreviousValue:         prev.Provider,
			CurrentValue:          curr.Provider,
			ExplanationPrevious:   fmt.Sprintf("Previous provider: %s", prev.Provider),
			ExplanationCurrent:    fmt.Sprintf("Current provider: %s", curr.Provider),
			ExplanationDetectedAt: fmt.Sprintf("Detected at: %s", detectedAtStr),
			FactualReason:         factual,
			DetectedAt:            now,
		}
		report.Changes = append(report.Changes, changeRec)
		report.FactualDiagnostics = append(report.FactualDiagnostics, factual)
	}

	// 3. Domain MX Record Changes
	if prev.PrimaryMX != "" && curr.PrimaryMX != "" && !strings.EqualFold(prev.PrimaryMX, curr.PrimaryMX) {
		report.HasChanged = true
		factual := fmt.Sprintf("Primary Mail Exchanger (MX) host updated from '%s' to '%s'", prev.PrimaryMX, curr.PrimaryMX)

		changeRec := ChangeRecord{
			Type:                  ChangeTypeDomainMX,
			FieldName:             "primary_mx",
			PreviousValue:         prev.PrimaryMX,
			CurrentValue:          curr.PrimaryMX,
			ExplanationPrevious:   fmt.Sprintf("Previous MX: %s", prev.PrimaryMX),
			ExplanationCurrent:    fmt.Sprintf("Current MX: %s", curr.PrimaryMX),
			ExplanationDetectedAt: fmt.Sprintf("Detected at: %s", detectedAtStr),
			FactualReason:         factual,
			DetectedAt:            now,
		}
		report.Changes = append(report.Changes, changeRec)
		report.FactualDiagnostics = append(report.FactualDiagnostics, factual)
	}

	// 4. SPF Policy Changes
	if prev.SPFStatus != "" && curr.SPFStatus != "" && !strings.EqualFold(prev.SPFStatus, curr.SPFStatus) {
		report.HasChanged = true
		factual := fmt.Sprintf("Sender Policy Framework (SPF) status changed from '%s' to '%s'", prev.SPFStatus, curr.SPFStatus)

		changeRec := ChangeRecord{
			Type:                  ChangeTypeSPF,
			FieldName:             "spf_status",
			PreviousValue:         prev.SPFStatus,
			CurrentValue:          curr.SPFStatus,
			ExplanationPrevious:   fmt.Sprintf("Previous SPF: %s", prev.SPFStatus),
			ExplanationCurrent:    fmt.Sprintf("Current SPF: %s", curr.SPFStatus),
			ExplanationDetectedAt: fmt.Sprintf("Detected at: %s", detectedAtStr),
			FactualReason:         factual,
			DetectedAt:            now,
		}
		report.Changes = append(report.Changes, changeRec)
		report.FactualDiagnostics = append(report.FactualDiagnostics, factual)
	}

	// 5. DMARC Policy Changes
	if prev.DMARCPolicy != "" && curr.DMARCPolicy != "" && !strings.EqualFold(prev.DMARCPolicy, curr.DMARCPolicy) {
		report.HasChanged = true
		factual := fmt.Sprintf("DMARC alignment policy updated from 'p=%s' to 'p=%s'", prev.DMARCPolicy, curr.DMARCPolicy)

		changeRec := ChangeRecord{
			Type:                  ChangeTypeDMARC,
			FieldName:             "dmarc_policy",
			PreviousValue:         prev.DMARCPolicy,
			CurrentValue:          curr.DMARCPolicy,
			ExplanationPrevious:   fmt.Sprintf("Previous DMARC: p=%s", prev.DMARCPolicy),
			ExplanationCurrent:    fmt.Sprintf("Current DMARC: p=%s", curr.DMARCPolicy),
			ExplanationDetectedAt: fmt.Sprintf("Detected at: %s", detectedAtStr),
			FactualReason:         factual,
			DetectedAt:            now,
		}
		report.Changes = append(report.Changes, changeRec)
		report.FactualDiagnostics = append(report.FactualDiagnostics, factual)
	}

	// If status didn't change but domain/infrastructure changed, build explanation lines
	if len(report.ExplanationLines) == 0 && report.HasChanged && len(report.Changes) > 0 {
		first := report.Changes[0]
		report.ExplanationLines = []string{
			first.ExplanationPrevious,
			first.ExplanationCurrent,
			first.ExplanationDetectedAt,
		}
	}

	return report
}
