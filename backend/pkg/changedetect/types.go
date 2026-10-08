package changedetect

import (
	"time"
)

// ChangeType represents the classification of a detected transition
type ChangeType string

const (
	ChangeTypeStatus    ChangeType = "status_changed"
	ChangeTypeDomainMX  ChangeType = "domain_mx_changed"
	ChangeTypeSPF       ChangeType = "spf_changed"
	ChangeTypeDMARC     ChangeType = "dmarc_changed"
	ChangeTypeProvider  ChangeType = "provider_changed"
)

// CheckSnapshot captures fine-grained check status for factual comparison
type CheckSnapshot struct {
	Name        string `json:"name"`
	Passed      bool   `json:"passed"`
	Status      string `json:"status"`
	Description string `json:"description"`
}

// VerificationSnapshot encapsulates verification state at a specific point in time
type VerificationSnapshot struct {
	ID          string          `json:"id,omitempty"`
	Email       string          `json:"email"`
	Domain      string          `json:"domain"`
	Status      string          `json:"status"`
	Score       int             `json:"score"`
	Provider    string          `json:"provider"`
	PrimaryMX   string          `json:"primary_mx,omitempty"`
	SPFStatus   string          `json:"spf_status,omitempty"`
	DMARCPolicy string          `json:"dmarc_policy,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	VerifiedAt  time.Time       `json:"verified_at"`
	Checks      []CheckSnapshot `json:"checks,omitempty"`
}

// ChangeRecord represents a discrete verified change
type ChangeRecord struct {
	Type                  ChangeType `json:"type"`
	FieldName             string     `json:"field_name"`
	PreviousValue         string     `json:"previous_value"`
	CurrentValue          string     `json:"current_value"`
	ExplanationPrevious   string     `json:"explanation_previous"`   // "Previous verification: Deliverable"
	ExplanationCurrent    string     `json:"explanation_current"`    // "Current verification: Undeliverable"
	ExplanationDetectedAt string     `json:"explanation_detected_at"`// "Detected at: 2026-10-05T12:45:00Z"
	FactualReason         string     `json:"factual_reason"`
	DetectedAt            time.Time  `json:"detected_at"`
}

// VerificationChangeReport provides user-friendly summaries and telemetry of changes
type VerificationChangeReport struct {
	HasChanged          bool           `json:"has_changed"`
	Email               string         `json:"email"`
	Domain              string         `json:"domain"`
	PreviousStatus      string         `json:"previous_status,omitempty"`
	CurrentStatus       string         `json:"current_status"`
	PreviousVerifiedAt  *time.Time     `json:"previous_verified_at,omitempty"`
	CurrentVerifiedAt   time.Time      `json:"current_verified_at"`
	ExplanationLines    []string       `json:"explanation_lines,omitempty"` // Formatted 3-line standard explanation
	Changes             []ChangeRecord `json:"changes,omitempty"`
	FactualDiagnostics  []string       `json:"factual_diagnostics,omitempty"`
}
