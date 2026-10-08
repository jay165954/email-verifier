package verifier

import "time"

// Explicit verification states
const (
	StatusDeliverable   = "deliverable"
	StatusUndeliverable = "undeliverable"
	StatusRisky         = "risky"
	StatusUnknown       = "unknown"
)

// VerificationReason specifies human-readable machine-parseable explanations
type VerificationReason string

const (
	ReasonValid               VerificationReason = "valid_mailbox"
	ReasonSyntaxInvalid       VerificationReason = "invalid_syntax"
	ReasonDomainInvalid       VerificationReason = "invalid_domain"
	ReasonDomainNotFound      VerificationReason = "domain_not_found"
	ReasonNoMXRecords         VerificationReason = "no_mx_records"
	ReasonDisposableAddress   VerificationReason = "disposable_email"
	ReasonRoleAccountAddress  VerificationReason = "role_account"
	ReasonMailboxRejected     VerificationReason = "mailbox_rejected"
	ReasonMailboxFull         VerificationReason = "mailbox_full"
	ReasonServerUnavailable   VerificationReason = "smtp_server_unavailable"
	ReasonServerTimeout       VerificationReason = "smtp_timeout"
	ReasonGreylisted          VerificationReason = "smtp_greylisted"
	ReasonCatchAllDomain      VerificationReason = "catch_all_domain"
	ReasonSMTPBlocked         VerificationReason = "smtp_connection_blocked"
	ReasonTLSFailed           VerificationReason = "tls_handshake_failed"
	ReasonRateLimited         VerificationReason = "smtp_rate_limited"
	ReasonInconclusive        VerificationReason = "inconclusive_response"
)

// VerificationCheck represents the evaluation of a specific pipeline stage
type VerificationCheck struct {
	Name       string  `json:"name"`
	Passed     bool    `json:"passed"`
	Status     string  `json:"status"` // "passed", "failed", "warning", "skipped"
	Details    string  `json:"details,omitempty"`
	DurationMs float64 `json:"duration_ms"`
}

// Risk levels
const (
	RiskLevelLow     = "low"
	RiskLevelMedium  = "medium"
	RiskLevelHigh    = "high"
	RiskLevelUnknown = "unknown"
)

// EmailResult encapsulates the final verification verdict and full audit trail
type EmailResult struct {
	Email           string              `json:"email"`
	NormalizedEmail string              `json:"normalized_email"`
	User            string              `json:"user"`
	Domain          string              `json:"domain"`
	Status          string              `json:"status"` // deliverable, undeliverable, risky, unknown
	Reason          VerificationReason  `json:"reason"`
	Score           int                 `json:"score"`      // 0 - 100 deliverability index
	RiskScore       int                 `json:"risk_score"` // 0 - 100 risk index
	RiskLevel       string              `json:"risk_level"` // low, medium, high, unknown
	ReasonCodes     []string            `json:"reason_codes,omitempty"`
	IsDeliverable   bool                `json:"is_deliverable"`
	IsRisky         bool                `json:"is_risky"`
	IsDisposable    bool                `json:"is_disposable"`
	IsRole          bool                `json:"is_role"`
	IsCatchAll      bool                `json:"is_catch_all"`
	Provider        string              `json:"provider"`
	MXRecords       []string            `json:"mx_records"`
	Checks          []VerificationCheck `json:"checks"`
	DurationMs      float64             `json:"duration_ms"`
	VerifiedAt      time.Time           `json:"verified_at"`
}
