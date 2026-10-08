package freshness

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// FreshnessState defines the temporal validity of a verification record
type FreshnessState string

const (
	StateFresh FreshnessState = "fresh"
	StateAging FreshnessState = "aging"
	StateStale FreshnessState = "stale"
)

// Default windows: 0-7 days fresh, 8-30 days aging, 31+ days stale
const (
	DefaultFreshDays = 7
	DefaultAgingDays = 30
)

// Config defines configurable thresholds for freshness evaluation
type Config struct {
	// FreshDays: Maximum age in days for a result to be considered Fresh (default: 7)
	FreshDays int `json:"fresh_days"`
	// AgingDays: Maximum age in days for a result to be considered Aging before becoming Stale (default: 30)
	AgingDays int `json:"aging_days"`
}

// DefaultConfig returns standard 7/30 day freshness window configuration
func DefaultConfig() Config {
	cfg := Config{
		FreshDays: DefaultFreshDays,
		AgingDays: DefaultAgingDays,
	}

	if envFresh := os.Getenv("FRESHNESS_FRESH_DAYS"); envFresh != "" {
		if val, err := strconv.Atoi(envFresh); err == nil && val > 0 {
			cfg.FreshDays = val
		}
	}

	if envAging := os.Getenv("FRESHNESS_AGING_DAYS"); envAging != "" {
		if val, err := strconv.Atoi(envAging); err == nil && val > cfg.FreshDays {
			cfg.AgingDays = val
		}
	}

	return cfg
}

// Result holds the evaluated freshness state and explainable accuracy disclaimers
type Result struct {
	State               FreshnessState `json:"state"`
	AgeDays             int            `json:"age_days"`
	AgeHours            int            `json:"age_hours"`
	VerifiedAt          time.Time      `json:"verified_at"`
	Label               string         `json:"label"`
	StalenessWarning    string         `json:"staleness_warning,omitempty"`
	AccuracyNotice      string         `json:"accuracy_notice"`
	IsFresh             bool           `json:"is_fresh"`
	IsAging             bool           `json:"is_aging"`
	IsStale             bool           `json:"is_stale"`
	NeedsReverification bool           `json:"needs_reverification"`
}

// Calculate computes the freshness state of a verification record based on its verified_at timestamp
func Calculate(verifiedAt, now time.Time, cfg Config) Result {
	if cfg.FreshDays <= 0 {
		cfg.FreshDays = DefaultFreshDays
	}
	if cfg.AgingDays <= cfg.FreshDays {
		cfg.AgingDays = DefaultAgingDays
	}

	if verifiedAt.IsZero() {
		return Result{
			State:               StateStale,
			AgeDays:             999,
			AgeHours:            999 * 24,
			VerifiedAt:          verifiedAt,
			Label:               "Unknown timestamp (Stale)",
			StalenessWarning:    "Verification timestamp is missing or invalid. Reverification is required.",
			AccuracyNotice:      "This record cannot be confirmed accurate without a valid verification timestamp.",
			IsFresh:             false,
			IsAging:             false,
			IsStale:             true,
			NeedsReverification: true,
		}
	}

	if now.Before(verifiedAt) {
		now = verifiedAt
	}

	duration := now.Sub(verifiedAt)
	ageHours := int(duration.Hours())
	ageDays := int(duration.Hours() / 24)

	var (
		state               FreshnessState
		label               string
		warning             string
		notice              string
		isFresh             bool
		isAging             bool
		isStale             bool
		needsReverification bool
	)

	if ageDays <= cfg.FreshDays {
		state = StateFresh
		isFresh = true
		needsReverification = false
		if ageDays == 0 {
			if ageHours == 0 {
				label = "Verified just now (Fresh)"
			} else {
				label = fmt.Sprintf("Verified %d hours ago (Fresh)", ageHours)
			}
		} else if ageDays == 1 {
			label = "Verified 1 day ago (Fresh)"
		} else {
			label = fmt.Sprintf("Verified %d days ago (Fresh)", ageDays)
		}
		notice = fmt.Sprintf("Verified within the last %d days. Deliverability status reflects current mailbox health.", cfg.FreshDays)
	} else if ageDays <= cfg.AgingDays {
		state = StateAging
		isAging = true
		needsReverification = false
		label = fmt.Sprintf("Verified %d days ago (Aging)", ageDays)
		warning = fmt.Sprintf("Verification is %d days old. Mailbox states degrade over time; deliverability may have evolved.", ageDays)
		notice = "This verification is aging. While likely still reliable, periodic reverification is suggested before high-volume campaigns."
	} else {
		state = StateStale
		isStale = true
		needsReverification = true
		label = fmt.Sprintf("Verified %d days ago (Stale)", ageDays)
		warning = fmt.Sprintf("Verification is %d days old and exceeds the %d-day validity window. Mailbox states, DNS records, and spam rules change frequently.", ageDays, cfg.AgingDays)
		notice = "Do not assume this historical result is still accurate. Mailboxes can be closed, abandoned, or repurposed. Reverification is strongly recommended before sending."
	}

	return Result{
		State:               state,
		AgeDays:             ageDays,
		AgeHours:            ageHours,
		VerifiedAt:          verifiedAt,
		Label:               label,
		StalenessWarning:    warning,
		AccuracyNotice:      notice,
		IsFresh:             isFresh,
		IsAging:             isAging,
		IsStale:             isStale,
		NeedsReverification: needsReverification,
	}
}
