package verifier

import (
	"fmt"
	"time"
)

// ReasonCode constants for explainable machine-readable diagnostics
const (
	CodeSyntaxInvalid      = "SYNTAX_INVALID"
	CodeDomainInvalid      = "DOMAIN_INVALID"
	CodeDomainNotFound     = "DOMAIN_NOT_FOUND"
	CodeNoMXRecords        = "NO_MX_RECORDS"
	CodeMailboxRejected    = "MAILBOX_REJECTED"
	CodeDisposableDomain   = "DISPOSABLE_DOMAIN"
	CodeCatchAllDomain     = "CATCH_ALL_DOMAIN"
	CodeRoleAccount        = "ROLE_ACCOUNT"
	CodeSMTPAccepted       = "SMTP_ACCEPTED"
	CodeSMTPGreylisted     = "SMTP_GREYLISTED"
	CodeSMTPRateLimited    = "SMTP_RATE_LIMITED"
	CodeSMTPBlocked        = "SMTP_BLOCKED"
	CodeTLSHandshakeFailed = "TLS_HANDSHAKE_FAILED"
	CodeSMTPInconclusive   = "SMTP_INCONCLUSIVE"
	CodeNewDomain          = "NEW_DOMAIN"
	CodeEstablishedDomain  = "ESTABLISHED_DOMAIN"
	CodeMissingAuth        = "MISSING_EMAIL_AUTH"
	CodeVerifiedAuth       = "VERIFIED_EMAIL_AUTH"
	CodeReputableProvider  = "REPUTABLE_PROVIDER"
	CodeStaleVerification  = "STALE_VERIFICATION"
)

// RiskInput carries the aggregated outputs of all verification checks
type RiskInput struct {
	// Syntax & Domain structure
	SyntaxValid   bool
	SyntaxDetails string
	DomainValid   bool
	DomainResolves bool
	HasMX         bool
	MXCount       int

	// Flags
	IsDisposable    bool
	IsRole          bool
	IsCatchAll      bool
	CatchAllVerdict CatchAllVerdict // "true", "false", "unknown"

	// SMTP status signals
	SMTPAttempted    bool
	SMTPDeliverable  bool
	SMTPRejected     bool
	SMTPGreylisted   bool
	SMTPInconclusive bool
	SMTPBlocked      bool
	TLSFailed        bool
	RateLimited      bool
	SMTPCode         int

	// Domain reputation & auth signals
	DomainAgeDays int // < 30 = newly registered, >= 365 = established
	HasSPF        bool
	HasDMARC      bool
	IsFreeMail    bool

	// Provider
	Provider string

	// Freshness
	VerifiedAt time.Time
}

// RiskOutput holds the deterministic evaluation outcome with transparent explanations
type RiskOutput struct {
	RiskScore           int                `json:"risk_score"`           // 0 to 100 (0 = clean, 100 = critical risk)
	DeliverabilityScore int                `json:"deliverability_score"` // 0 to 100 (100 = highest deliverability)
	RiskLevel           string             `json:"risk_level"`           // low, medium, high, unknown
	Status              string             `json:"status"`               // deliverable, undeliverable, risky, unknown
	PrimaryReason       VerificationReason `json:"primary_reason"`
	ReasonCodes         []string           `json:"reason_codes"`
	Explanations        []string           `json:"explanations"`
}

// EvaluateDeterministicRisk calculates the risk score, risk level, and explainable reason codes
func EvaluateDeterministicRisk(input RiskInput) RiskOutput {
	var reasonCodes []string
	var explanations []string

	// ==========================================
	// 1. Critical Disqualifiers (High Risk / Undeliverable)
	// ==========================================

	if !input.SyntaxValid {
		return RiskOutput{
			RiskScore:           100,
			DeliverabilityScore: 0,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusUndeliverable,
			PrimaryReason:       ReasonSyntaxInvalid,
			ReasonCodes:         []string{CodeSyntaxInvalid},
			Explanations:        []string{"Email address fails RFC 5321/5322 syntax validation formatting rules."},
		}
	}

	if !input.DomainValid {
		return RiskOutput{
			RiskScore:           100,
			DeliverabilityScore: 0,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusUndeliverable,
			PrimaryReason:       ReasonDomainInvalid,
			ReasonCodes:         []string{CodeDomainInvalid},
			Explanations:        []string{"Domain name violates DNS RFC 1035/1123 label and structure constraints."},
		}
	}

	if !input.DomainResolves {
		return RiskOutput{
			RiskScore:           100,
			DeliverabilityScore: 0,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusUndeliverable,
			PrimaryReason:       ReasonDomainNotFound,
			ReasonCodes:         []string{CodeDomainNotFound},
			Explanations:        []string{"Domain does not resolve to active A or AAAA records in public DNS."},
		}
	}

	if !input.HasMX {
		return RiskOutput{
			RiskScore:           100,
			DeliverabilityScore: 0,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusUndeliverable,
			PrimaryReason:       ReasonNoMXRecords,
			ReasonCodes:         []string{CodeNoMXRecords},
			Explanations:        []string{"Domain has no designated Mail Exchanger (MX) records configured."},
		}
	}

	if input.SMTPAttempted && input.SMTPRejected {
		return RiskOutput{
			RiskScore:           100,
			DeliverabilityScore: 0,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusUndeliverable,
			PrimaryReason:       ReasonMailboxRejected,
			ReasonCodes:         []string{CodeMailboxRejected},
			Explanations:        []string{"Target mail server permanently rejected recipient (mailbox does not exist)."},
		}
	}

	if input.IsDisposable {
		return RiskOutput{
			RiskScore:           95,
			DeliverabilityScore: 10,
			RiskLevel:           RiskLevelHigh,
			Status:              StatusRisky,
			PrimaryReason:       ReasonDisposableAddress,
			ReasonCodes:         []string{CodeDisposableDomain},
			Explanations:        []string{"Domain belongs to a known disposable temporary/burner email provider."},
		}
	}

	// ==========================================
	// 2. Inconclusive Outcomes (Unknown Risk)
	// ==========================================

	if input.SMTPAttempted {
		if input.TLSFailed {
			return RiskOutput{
				RiskScore:           50,
				DeliverabilityScore: 40,
				RiskLevel:           RiskLevelUnknown,
				Status:              StatusUnknown,
				PrimaryReason:       ReasonTLSFailed,
				ReasonCodes:         []string{CodeTLSHandshakeFailed},
				Explanations:        []string{"SMTP STARTTLS handshake aborted or failed encryption negotiation."},
			}
		}

		if input.RateLimited {
			return RiskOutput{
				RiskScore:           50,
				DeliverabilityScore: 40,
				RiskLevel:           RiskLevelUnknown,
				Status:              StatusUnknown,
				PrimaryReason:       ReasonRateLimited,
				ReasonCodes:         []string{CodeSMTPRateLimited},
				Explanations:        []string{"Remote mail server deferred connection due to rate limiting or high load (code 421)."},
			}
		}

		if input.SMTPGreylisted {
			return RiskOutput{
				RiskScore:           45,
				DeliverabilityScore: 45,
				RiskLevel:           RiskLevelUnknown,
				Status:              StatusUnknown,
				PrimaryReason:       ReasonGreylisted,
				ReasonCodes:         []string{CodeSMTPGreylisted},
				Explanations:        []string{"Remote mail server enforced greylisting deferral (code 450/451)."},
			}
		}

		if input.SMTPBlocked {
			return RiskOutput{
				RiskScore:           55,
				DeliverabilityScore: 40,
				RiskLevel:           RiskLevelUnknown,
				Status:              StatusUnknown,
				PrimaryReason:       ReasonSMTPBlocked,
				ReasonCodes:         []string{CodeSMTPBlocked},
				Explanations:        []string{"SMTP probe was blocked by firewall, anti-spam filter, or connection timed out."},
			}
		}

		if input.SMTPInconclusive && !input.SMTPDeliverable {
			return RiskOutput{
				RiskScore:           50,
				DeliverabilityScore: 50,
				RiskLevel:           RiskLevelUnknown,
				Status:              StatusUnknown,
				PrimaryReason:       ReasonInconclusive,
				ReasonCodes:         []string{CodeSMTPInconclusive},
				Explanations:        []string{"Mail server did not return reliable mailbox existence evidence."},
			}
		}
	}

	// ==========================================
	// 3. Deliverable Candidates & Weighted Risk Scoring
	// ==========================================

	if input.SMTPAttempted && input.SMTPDeliverable {
		// Base score for verified recipient
		riskScore := 2
		primaryReason := ReasonValid

		reasonCodes = append(reasonCodes, CodeSMTPAccepted)
		explanations = append(explanations, "Target mail server confirmed recipient mailbox existence (250 OK).")

		// (a) Catch-All Domain (+40 risk)
		if input.IsCatchAll || input.CatchAllVerdict == CatchAllTrue {
			riskScore += 40
			primaryReason = ReasonCatchAllDomain
			reasonCodes = append(reasonCodes, CodeCatchAllDomain)
			explanations = append(explanations, "Domain server accepts all incoming mail, preventing definitive single recipient validation.")
		}

		// (b) Role / Department Account (+25 risk)
		if input.IsRole {
			riskScore += 25
			if primaryReason == ReasonValid {
				primaryReason = ReasonRoleAccountAddress
			}
			reasonCodes = append(reasonCodes, CodeRoleAccount)
			explanations = append(explanations, "Recipient is an operational/department address with shared responsibility.")
		}

		// (c) Domain Age Signals
		if input.DomainAgeDays > 0 && input.DomainAgeDays < 30 {
			riskScore += 15
			reasonCodes = append(reasonCodes, CodeNewDomain)
			explanations = append(explanations, fmt.Sprintf("Domain was registered recently (%d days old).", input.DomainAgeDays))
		} else if input.DomainAgeDays >= 365 {
			riskScore -= 2
			reasonCodes = append(reasonCodes, CodeEstablishedDomain)
			explanations = append(explanations, "Domain has an established history (> 1 year).")
		}

		// (d) Email Authentication Signals (SPF & DMARC)
		if input.HasSPF && input.HasDMARC {
			riskScore -= 3
			reasonCodes = append(reasonCodes, CodeVerifiedAuth)
			explanations = append(explanations, "Domain implements full email security authentication (SPF and DMARC verified).")
		} else if !input.HasSPF && !input.HasDMARC {
			riskScore += 8
			reasonCodes = append(reasonCodes, CodeMissingAuth)
			explanations = append(explanations, "Domain lacks SPF and DMARC authentication records.")
		}

		// (e) Provider Infrastructure
		switch input.Provider {
		case ProviderGoogle, ProviderMicrosoft, ProviderApple, ProviderProton, ProviderFastmail:
			riskScore -= 2
			reasonCodes = append(reasonCodes, CodeReputableProvider)
			explanations = append(explanations, fmt.Sprintf("Hosted on tier-1 enterprise email infrastructure (%s).", input.Provider))
		}

		// (f) Verification Freshness
		if !input.VerifiedAt.IsZero() && time.Since(input.VerifiedAt) > 30*24*time.Hour {
			riskScore += 15
			reasonCodes = append(reasonCodes, CodeStaleVerification)
			explanations = append(explanations, "Verification data is older than 30 days; mailbox status may have changed.")
		}

		// Clamp risk score to [0, 100]
		if riskScore < 0 {
			riskScore = 0
		}
		if riskScore > 100 {
			riskScore = 100
		}

		deliverabilityScore := 100 - riskScore

		// Categorize risk level and status
		riskLevel := RiskLevelLow
		status := StatusDeliverable

		switch {
		case riskScore <= 25:
			riskLevel = RiskLevelLow
			status = StatusDeliverable
		case riskScore <= 65:
			riskLevel = RiskLevelMedium
			status = StatusRisky
		default:
			riskLevel = RiskLevelHigh
			status = StatusRisky
		}

		return RiskOutput{
			RiskScore:           riskScore,
			DeliverabilityScore: deliverabilityScore,
			RiskLevel:           riskLevel,
			Status:              status,
			PrimaryReason:       primaryReason,
			ReasonCodes:         reasonCodes,
			Explanations:        explanations,
		}
	}

	// Baseline fallback when SMTP was skipped
	if input.IsRole {
		return RiskOutput{
			RiskScore:           40,
			DeliverabilityScore: 60,
			RiskLevel:           RiskLevelMedium,
			Status:              StatusRisky,
			PrimaryReason:       ReasonRoleAccountAddress,
			ReasonCodes:         []string{CodeRoleAccount},
			Explanations:        []string{"Recipient is an operational/department address with elevated bounce risk."},
		}
	}

	return RiskOutput{
		RiskScore:           50,
		DeliverabilityScore: 50,
		RiskLevel:           RiskLevelUnknown,
		Status:              StatusUnknown,
		PrimaryReason:       ReasonInconclusive,
		ReasonCodes:         []string{CodeSMTPInconclusive},
		Explanations:        []string{"Mail server verification could not be performed or concluded."},
	}
}

// EvaluateRisk preserves backward compatibility with the legacy pipeline signature
func EvaluateRisk(input RiskInput) (status string, score int, reason VerificationReason) {
	output := EvaluateDeterministicRisk(input)
	return output.Status, output.DeliverabilityScore, output.PrimaryReason
}
