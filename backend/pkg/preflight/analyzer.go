package preflight

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// EmailRow is the minimal interface the analyzer needs from each verification result.
// This keeps the preflight package decoupled from internal/models.
type EmailRow struct {
	Status    string // "deliverable", "undeliverable", "risky", "unknown"
	IsDisposable bool
	IsRole       bool
	IsCatchAll   bool
	Freshness    string // "fresh", "aging", "stale"
}

// Analyzer computes a PreFlightReport from a slice of EmailRow values.
type Analyzer struct{}

// NewAnalyzer constructs an Analyzer.
func NewAnalyzer() *Analyzer { return &Analyzer{} }

// Analyze computes the full Campaign Pre-Flight report.
func (a *Analyzer) Analyze(jobID, fileName string, createdAt time.Time, rows []EmailRow) *PreFlightReport {
	total := len(rows)
	now := time.Now().UTC()

	report := &PreFlightReport{
		JobID:       jobID,
		FileName:    fileName,
		CreatedAt:   createdAt,
		GeneratedAt: now,
		Disclaimers: standardDisclaimers(),
	}

	if total == 0 {
		report.Grade = QualityGradeCritical
		report.ReadinessScore = 0
		report.Summary = "No verification results found. Cannot generate a pre-flight report."
		return report
	}

	// ── 1. Count signals ────────────────────────────────────────────────────
	var (
		deliverable, undeliverable, risky, unknown int
		disposable, role, catchAll, stale          int
	)

	for _, r := range rows {
		switch strings.ToLower(r.Status) {
		case "deliverable":
			deliverable++
		case "undeliverable":
			undeliverable++
		case "risky":
			risky++
		default:
			unknown++
		}
		if r.IsDisposable {
			disposable++
		}
		if r.IsRole {
			role++
		}
		if r.IsCatchAll {
			catchAll++
		}
		if strings.ToLower(r.Freshness) == "stale" {
			stale++
		}
	}

	reviewRequired := risky + unknown + stale

	pct := func(n int) float64 {
		return math.Round((float64(n)/float64(total))*10000) / 100
	}

	report.Signals = QualitySignals{
		Total:         total,
		Deliverable:   CategoryBreakdown{Count: deliverable, Percentage: pct(deliverable)},
		Undeliverable: CategoryBreakdown{Count: undeliverable, Percentage: pct(undeliverable)},
		Risky:         CategoryBreakdown{Count: risky, Percentage: pct(risky)},
		Unknown:       CategoryBreakdown{Count: unknown, Percentage: pct(unknown)},
		Disposable:    CategoryBreakdown{Count: disposable, Percentage: pct(disposable)},
		Role:          CategoryBreakdown{Count: role, Percentage: pct(role)},
		CatchAll:      CategoryBreakdown{Count: catchAll, Percentage: pct(catchAll)},
		Stale:         CategoryBreakdown{Count: stale, Percentage: pct(stale)},
		ReviewRequired: CategoryBreakdown{Count: reviewRequired, Percentage: pct(reviewRequired)},
	}

	// ── 2. Readiness score ──────────────────────────────────────────────────
	// Base: deliverable ratio (0–80 pts)
	// Penalty: -10 if disposable > 5%, -5 if role > 10%, -5 if catchAll > 20%
	deliverablePct := float64(deliverable) / float64(total)
	score := int(math.Round(deliverablePct * 80))

	disposablePct := float64(disposable) / float64(total)
	rolePct := float64(role) / float64(total)
	catchAllPct := float64(catchAll) / float64(total)
	stalePct := float64(stale) / float64(total)

	if disposablePct > 0.05 {
		score -= 10
	} else if disposablePct > 0.02 {
		score -= 5
	}
	if rolePct > 0.10 {
		score -= 5
	}
	if catchAllPct > 0.20 {
		score -= 5
	}
	if stalePct > 0.30 {
		score -= 10
	} else if stalePct > 0.10 {
		score -= 5
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	report.ReadinessScore = score

	// ── 3. Grade ─────────────────────────────────────────────────────────────
	switch {
	case score >= 90:
		report.Grade = QualityGradeExcellent
		report.Summary = fmt.Sprintf(
			"Excellent list quality. %.1f%% of addresses passed technical verification.",
			pct(deliverable))
	case score >= 75:
		report.Grade = QualityGradeGood
		report.Summary = fmt.Sprintf(
			"Good list quality. %.1f%% deliverable. Review risky and unknown addresses before sending.",
			pct(deliverable))
	case score >= 55:
		report.Grade = QualityGradeFair
		report.Summary = fmt.Sprintf(
			"Fair list quality. %.1f%% deliverable. Consider removing undeliverable and risky addresses to improve campaign health.",
			pct(deliverable))
	case score >= 35:
		report.Grade = QualityGradePoor
		report.Summary = fmt.Sprintf(
			"Poor list quality. %.1f%% deliverable. Significant cleanup recommended before sending.",
			pct(deliverable))
	default:
		report.Grade = QualityGradeCritical
		report.Summary = fmt.Sprintf(
			"Critical list quality. Only %.1f%% deliverable. Sending is not recommended until major cleanup is performed.",
			pct(deliverable))
	}

	// ── 4. Warnings ──────────────────────────────────────────────────────────
	var warnings []Warning

	// Undeliverable threshold
	undeliverablePct := float64(undeliverable) / float64(total)
	switch {
	case undeliverablePct > 0.20:
		warnings = append(warnings, Warning{
			Code:        "HIGH_UNDELIVERABLE",
			Level:       WarningLevelCritical,
			Title:       "High undeliverable rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are undeliverable. Sending to these addresses will likely result in hard bounces.", pct(undeliverable), undeliverable),
			Suggestion:  "Remove all undeliverable addresses before sending.",
		})
	case undeliverablePct > 0.05:
		warnings = append(warnings, Warning{
			Code:        "ELEVATED_UNDELIVERABLE",
			Level:       WarningLevelWarning,
			Title:       "Elevated undeliverable rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are undeliverable.", pct(undeliverable), undeliverable),
			Suggestion:  "Remove undeliverable addresses to reduce bounce risk.",
		})
	}

	// Risky threshold
	riskyPct := float64(risky) / float64(total)
	switch {
	case riskyPct > 0.15:
		warnings = append(warnings, Warning{
			Code:        "HIGH_RISKY",
			Level:       WarningLevelWarning,
			Title:       "High risky address rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are flagged risky. These may increase spam complaints or bounce rates.", pct(risky), risky),
			Suggestion:  "Review risky addresses and remove those associated with known spam traps or complainers.",
		})
	case riskyPct > 0.05:
		warnings = append(warnings, Warning{
			Code:        "ELEVATED_RISKY",
			Level:       WarningLevelCaution,
			Title:       "Elevated risky address rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are flagged risky.", pct(risky), risky),
			Suggestion:  "Review risky addresses before sending.",
		})
	}

	// Disposable
	switch {
	case disposablePct > 0.10:
		warnings = append(warnings, Warning{
			Code:        "HIGH_DISPOSABLE",
			Level:       WarningLevelWarning,
			Title:       "High disposable address rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are from disposable / temporary mail providers.", pct(disposable), disposable),
			Suggestion:  "Remove disposable addresses. These indicate low-quality signups and hurt sender reputation.",
		})
	case disposablePct > 0.02:
		warnings = append(warnings, Warning{
			Code:        "ELEVATED_DISPOSABLE",
			Level:       WarningLevelCaution,
			Title:       "Elevated disposable address rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) appear to be disposable.", pct(disposable), disposable),
			Suggestion:  "Consider removing disposable addresses.",
		})
	}

	// Role accounts
	if rolePct > 0.10 {
		warnings = append(warnings, Warning{
			Code:        "HIGH_ROLE_ACCOUNTS",
			Level:       WarningLevelCaution,
			Title:       "High proportion of role-based addresses",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are role accounts (e.g. info@, support@, admin@).", pct(role), role),
			Suggestion:  "Role accounts typically have lower engagement. Consider segmenting or removing them.",
		})
	}

	// Catch-all
	if catchAllPct > 0.20 {
		warnings = append(warnings, Warning{
			Code:        "HIGH_CATCH_ALL",
			Level:       WarningLevelCaution,
			Title:       "High catch-all domain rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) are on catch-all domains. Delivery cannot be confirmed for individual addresses on these domains.", pct(catchAll), catchAll),
			Suggestion:  "Treat catch-all addresses with caution. Their actual deliverability cannot be technically verified.",
		})
	}

	// Stale results
	switch {
	case stalePct > 0.30:
		warnings = append(warnings, Warning{
			Code:        "HIGH_STALE",
			Level:       WarningLevelWarning,
			Title:       "High proportion of stale verifications",
			Description: fmt.Sprintf("%.1f%% of results (%d) are stale (verification older than 30 days). Deliverability may have changed since verification.", pct(stale), stale),
			Suggestion:  "Re-verify stale addresses before sending. Email validity changes over time.",
		})
	case stalePct > 0.10:
		warnings = append(warnings, Warning{
			Code:        "ELEVATED_STALE",
			Level:       WarningLevelCaution,
			Title:       "Some verifications are stale",
			Description: fmt.Sprintf("%.1f%% of results (%d) are stale.", pct(stale), stale),
			Suggestion:  "Consider re-verifying stale results for best accuracy.",
		})
	}

	// Unknown
	unknownPct := float64(unknown) / float64(total)
	if unknownPct > 0.10 {
		warnings = append(warnings, Warning{
			Code:        "HIGH_UNKNOWN",
			Level:       WarningLevelCaution,
			Title:       "High unknown address rate",
			Description: fmt.Sprintf("%.1f%% of addresses (%d) could not be verified.", pct(unknown), unknown),
			Suggestion:  "Review unknown addresses. They may indicate issues with the mail server at time of verification.",
		})
	}

	// Sort: critical → warning → caution → info
	levelOrder := map[WarningLevel]int{
		WarningLevelCritical: 0,
		WarningLevelWarning:  1,
		WarningLevelCaution:  2,
		WarningLevelInfo:     3,
	}
	sort.Slice(warnings, func(i, j int) bool {
		return levelOrder[warnings[i].Level] < levelOrder[warnings[j].Level]
	})
	report.Warnings = warnings

	// ── 5. Recommended actions ───────────────────────────────────────────────
	var actions []RecommendedAction
	priority := 1

	if undeliverable > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "remove",
			Title:         "Remove undeliverable addresses",
			Description:   fmt.Sprintf("Remove %d undeliverable addresses (%.1f%%) to reduce hard bounce risk.", undeliverable, pct(undeliverable)),
			AffectedCount: undeliverable,
		})
		priority++
	}
	if stale > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "reverify",
			Title:         "Re-verify stale results",
			Description:   fmt.Sprintf("Re-verify %d addresses (%.1f%%) whose verification results are older than 30 days.", stale, pct(stale)),
			AffectedCount: stale,
		})
		priority++
	}
	if risky > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "review",
			Title:         "Review risky addresses",
			Description:   fmt.Sprintf("Manually review %d risky addresses (%.1f%%) before including them in your campaign.", risky, pct(risky)),
			AffectedCount: risky,
		})
		priority++
	}
	if disposable > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "remove",
			Title:         "Remove disposable addresses",
			Description:   fmt.Sprintf("Remove %d disposable addresses (%.1f%%) from your list.", disposable, pct(disposable)),
			AffectedCount: disposable,
		})
		priority++
	}
	if catchAll > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "review",
			Title:         "Review catch-all domain addresses",
			Description:   fmt.Sprintf("Consider segmenting %d catch-all addresses (%.1f%%) into a lower-priority send group.", catchAll, pct(catchAll)),
			AffectedCount: catchAll,
		})
		priority++
	}
	if role > 0 {
		actions = append(actions, RecommendedAction{
			Priority:      priority,
			Category:      "review",
			Title:         "Review role-based addresses",
			Description:   fmt.Sprintf("Consider segmenting %d role-based addresses (%.1f%%). They typically show lower engagement.", role, pct(role)),
			AffectedCount: role,
		})
	}

	report.RecommendedActions = actions

	return report
}

// standardDisclaimers returns the mandatory accuracy disclaimers that MUST
// be included in every pre-flight report.
func standardDisclaimers() []string {
	return []string{
		"Technical verification confirms that an email address is syntactically valid and that the receiving mail server was reachable and accepted the address at the time of verification. It does NOT guarantee inbox placement.",
		"Deliverable status does not mean the message will reach the recipient's inbox. Spam filters, sender reputation, email content, and recipient engagement all affect final delivery.",
		"Zero-bounce delivery is NEVER guaranteed by any verification service.",
		"Verification results reflect the state of each address at the time the check was performed. Email validity changes over time — stale results may no longer be accurate.",
		"Catch-all domains accept all incoming mail at the server level; individual address deliverability on these domains cannot be confirmed by technical verification.",
		"This report is a technical quality analysis tool only. Sending decisions remain the sole responsibility of the sender.",
	}
}
