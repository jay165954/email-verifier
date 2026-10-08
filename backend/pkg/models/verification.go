package models

import (
	"time"

	"github.com/emailverifierpro/backend/pkg/changedetect"
)

// VerificationCheck represents a single diagnostic evaluation
type VerificationCheck struct {
	Name       string  `json:"name"`
	Passed     bool    `json:"passed"`
	Status     string  `json:"status"` // "passed", "failed", "warning", "skipped"
	Details    string  `json:"details,omitempty"`
	DurationMs float64 `json:"duration_ms"`
}

// VerifyRequest represents the request body for POST /api/v1/verify
type VerifyRequest struct {
	Email         string `json:"email"`
	ForceReverify bool   `json:"force_reverify,omitempty"` // When true, forces fresh verification even if cached result is fresh
}

// SingleVerificationResponse represents the verification outcome returned by POST /api/v1/verify
type SingleVerificationResponse struct {
	ID                   string              `json:"id,omitempty"`
	UserID               string              `json:"user_id,omitempty"`
	Email                string              `json:"email"`
	Status               string              `json:"status"` // deliverable, undeliverable, risky, unknown
	Score                int                 `json:"score"`  // 0 - 100 deliverability index
	RiskLevel            string              `json:"risk_level"` // low, medium, high, unknown
	RiskScore            int                 `json:"risk_score,omitempty"`
	Reason               string              `json:"reason"`
	ReasonCodes          []string            `json:"reason_codes,omitempty"`
	Checks               []VerificationCheck `json:"checks"`
	Domain               string              `json:"domain"`
	Provider             string              `json:"provider"`
	IsDeliverable        bool                `json:"is_deliverable"`
	IsRisky              bool                `json:"is_risky"`
	IsDisposable         bool                `json:"is_disposable"`
	IsRole               bool                `json:"is_role"`
	IsCatchAll           bool                `json:"is_catch_all"`
	VerifiedAt           time.Time           `json:"verified_at"`
	VerificationDuration float64             `json:"verification_duration"` // Duration in seconds

	// Freshness tracking and staleness disclaimers
	Freshness           string `json:"freshness"`                     // fresh, aging, stale
	FreshnessAgeDays    int    `json:"freshness_age_days"`            // Age in days since verified_at
	FreshnessLabel      string `json:"freshness_label,omitempty"`     // Human-readable freshness label
	StalenessWarning    string `json:"staleness_warning,omitempty"`   // Explicit warning if verification is aging or stale
	AccuracyNotice      string `json:"accuracy_notice,omitempty"`     // Temporal validity disclaimer
	IsCached            bool   `json:"is_cached"`                     // True if returned from recent fresh cache (zero credit charge)
	CreditsDeducted     int    `json:"credits_deducted"`              // 0 for cached replay, 1 for live verification
	NeedsReverification bool   `json:"needs_reverification"`          // True if result is stale and should be reverified

	// Historical verification and domain change detection
	ChangeDetection *changedetect.VerificationChangeReport `json:"change_detection,omitempty"`
}

// VerificationsListResponse represents paginated list of verification records
type VerificationsListResponse struct {
	Verifications []*SingleVerificationResponse `json:"verifications"`
	Total         int                           `json:"total"`
	Limit         int                           `json:"limit"`
	Offset        int                           `json:"offset"`
}

// CreditTransaction represents a single ledger entry in credit_transactions
type CreditTransaction struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	Amount       int64     `json:"amount"` // Negative for deductions, positive for grants/refunds
	BalanceAfter int64     `json:"balance_after"`
	Type         string    `json:"type"` // e.g. "single_verification"
	ReferenceID  string    `json:"reference_id,omitempty"`
	Description  string    `json:"description,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// UserCredits represents the credit balance and counters for a user
type UserCredits struct {
	UserID            string    `json:"user_id"`
	Balance           int64     `json:"balance"`
	Reserved          int64     `json:"reserved"`
	LifetimePurchased int64     `json:"lifetime_purchased"`
	LifetimeConsumed  int64     `json:"lifetime_consumed"`
	UpdatedAt         time.Time `json:"updated_at"`
}
