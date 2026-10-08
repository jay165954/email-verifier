// Package preflight provides Campaign Pre-Flight analysis for completed bulk
// verification jobs. It calculates aggregate quality signals and generates a
// professional report with explicit disclaimers distinguishing technical
// verification from delivery prediction.
package preflight

import "time"

// WarningLevel categorises the severity of a pre-flight warning.
type WarningLevel string

const (
	WarningLevelInfo     WarningLevel = "info"
	WarningLevelCaution  WarningLevel = "caution"
	WarningLevelWarning  WarningLevel = "warning"
	WarningLevelCritical WarningLevel = "critical"
)

// Warning is a single actionable warning surfaced in the pre-flight report.
type Warning struct {
	Code        string       `json:"code"`
	Level       WarningLevel `json:"level"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Suggestion  string       `json:"suggestion,omitempty"`
}

// CategoryBreakdown describes one signal category with count and percentage.
type CategoryBreakdown struct {
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"` // 0.0 – 100.0, rounded to 2 dp
}

// QualitySignals holds every audience signal the analyzer derives from the
// bulk-job results. Fields are split so the UI can render them independently.
type QualitySignals struct {
	Total           int               `json:"total"`
	Deliverable     CategoryBreakdown `json:"deliverable"`
	Undeliverable   CategoryBreakdown `json:"undeliverable"`
	Risky           CategoryBreakdown `json:"risky"`
	Unknown         CategoryBreakdown `json:"unknown"`
	Disposable      CategoryBreakdown `json:"disposable"`
	Role            CategoryBreakdown `json:"role"`
	CatchAll        CategoryBreakdown `json:"catch_all"`
	Stale           CategoryBreakdown `json:"stale"` // freshness == "stale"
	ReviewRequired  CategoryBreakdown `json:"review_required"`
}

// QualityGrade is the overall campaign readiness grade.
type QualityGrade string

const (
	QualityGradeExcellent QualityGrade = "excellent" // ≥ 95 % deliverable
	QualityGradeGood      QualityGrade = "good"       // ≥ 85 %
	QualityGradeFair      QualityGrade = "fair"       // ≥ 70 %
	QualityGradePoor      QualityGrade = "poor"       // ≥ 50 %
	QualityGradeCritical  QualityGrade = "critical"   // < 50 %
)

// RecommendedAction is a concrete review action surfaced in the report.
type RecommendedAction struct {
	Priority    int    `json:"priority"` // 1 = highest
	Category    string `json:"category"` // "remove", "review", "reverify"
	Title       string `json:"title"`
	Description string `json:"description"`
	AffectedCount int  `json:"affected_count"`
}

// PreFlightReport is the complete output produced by the analyzer for one
// completed bulk verification job.
//
// IMPORTANT DISCLAIMERS (embedded in the report):
//   - Technical verification ≠ inbox delivery prediction.
//   - Deliverable status indicates the address appears technically valid and
//     accepting at time of verification; it does NOT guarantee inbox placement.
//   - Results reflect the state at time of verification and may change.
//   - Zero-bounce delivery is NEVER guaranteed.
type PreFlightReport struct {
	// Job metadata
	JobID     string    `json:"job_id"`
	FileName  string    `json:"file_name"`
	CreatedAt time.Time `json:"created_at"`
	GeneratedAt time.Time `json:"generated_at"`

	// Overall readiness
	Grade          QualityGrade `json:"grade"`
	ReadinessScore int          `json:"readiness_score"` // 0 – 100
	Summary        string       `json:"summary"`

	// Detailed signals
	Signals QualitySignals `json:"signals"`

	// Warnings sorted by severity (critical first)
	Warnings []Warning `json:"warnings"`

	// Ordered list of recommended actions
	RecommendedActions []RecommendedAction `json:"recommended_actions"`

	// Mandatory legal / accuracy disclaimers
	Disclaimers []string `json:"disclaimers"`
}
