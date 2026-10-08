package verifier

import (
	"context"
	"time"
)

// PipelineConfig configures the verification engine pipeline
type PipelineConfig struct {
	DNSResolver DNSResolver
	SMTPProber  SMTPProber
	FromEmail   string
	HeloDomain  string
	Timeout     time.Duration
}

// Pipeline orchestrates the 13-stage email verification workflow
type Pipeline struct {
	cfg PipelineConfig
}

// NewPipeline creates a new configured Pipeline instance
func NewPipeline(cfg PipelineConfig) *Pipeline {
	if cfg.DNSResolver == nil {
		cfg.DNSResolver = NewSystemDNSResolver(cfg.Timeout)
	}
	if cfg.SMTPProber == nil {
		cfg.SMTPProber = NewControlledSMTPProber(cfg.HeloDomain, cfg.FromEmail, cfg.Timeout)
	}
	if cfg.FromEmail == "" {
		cfg.FromEmail = "check@verify.emailverifierpro.com"
	}
	if cfg.HeloDomain == "" {
		cfg.HeloDomain = "verify.emailverifierpro.com"
	}

	return &Pipeline{cfg: cfg}
}

// Verify runs the full 13-step verification pipeline on a target email address
func (p *Pipeline) Verify(ctx context.Context, rawEmail string) *EmailResult {
	start := time.Now()
	checks := make([]VerificationCheck, 0, 10)

	result := &EmailResult{
		Email:      rawEmail,
		Checks:     checks,
		VerifiedAt: time.Now().UTC(),
	}

	// 1. Normalize Email
	normStart := time.Now()
	normalized, localPart, domain, normErr := NormalizeEmail(rawEmail)
	if normErr != nil {
		checks = append(checks, VerificationCheck{
			Name:       "normalization",
			Passed:     false,
			Status:     "failed",
			Details:    normErr.Error(),
			DurationMs: float64(time.Since(normStart).Microseconds()) / 1000.0,
		})
		result.Status = StatusUndeliverable
		result.Reason = ReasonSyntaxInvalid
		result.Score = 0
		result.RiskScore = 100
		result.RiskLevel = RiskLevelHigh
		result.ReasonCodes = []string{CodeSyntaxInvalid}
		result.Checks = checks
		result.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
		return result
	}

	result.NormalizedEmail = normalized
	result.User = localPart
	result.Domain = domain

	checks = append(checks, VerificationCheck{
		Name:       "normalization",
		Passed:     true,
		Status:     "passed",
		Details:    normalized,
		DurationMs: float64(time.Since(normStart).Microseconds()) / 1000.0,
	})

	// 2. Syntax Validation (RFC 5322)
	syntaxStart := time.Now()
	syntaxValid, syntaxMsg := ValidateSyntax(rawEmail)
	checks = append(checks, VerificationCheck{
		Name:       "syntax",
		Passed:     syntaxValid,
		Status:     boolStatus(syntaxValid),
		Details:    syntaxMsg,
		DurationMs: float64(time.Since(syntaxStart).Microseconds()) / 1000.0,
	})
	if !syntaxValid {
		result.Status = StatusUndeliverable
		result.Reason = ReasonSyntaxInvalid
		result.Score = 0
		result.RiskScore = 100
		result.RiskLevel = RiskLevelHigh
		result.ReasonCodes = []string{CodeSyntaxInvalid}
		result.Checks = checks
		result.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
		return result
	}

	// 3 & 4. Domain Extraction & Validation
	domStart := time.Now()
	extractedDom, extErr := ExtractDomain(normalized)
	domValid, domMsg := ValidateDomain(extractedDom)
	domPassed := extErr == nil && domValid
	checks = append(checks, VerificationCheck{
		Name:       "domain",
		Passed:     domPassed,
		Status:     boolStatus(domPassed),
		Details:    domMsg,
		DurationMs: float64(time.Since(domStart).Microseconds()) / 1000.0,
	})
	if !domPassed {
		result.Status = StatusUndeliverable
		result.Reason = ReasonDomainInvalid
		result.Score = 0
		result.RiskScore = 100
		result.RiskLevel = RiskLevelHigh
		result.ReasonCodes = []string{CodeDomainInvalid}
		result.Checks = checks
		result.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
		return result
	}

	// 5. Disposable Email Detection
	dispStart := time.Now()
	isDisposable := IsDisposableDomain(extractedDom)
	result.IsDisposable = isDisposable
	checks = append(checks, VerificationCheck{
		Name:       "disposable",
		Passed:     !isDisposable,
		Status:     passFailWarning(!isDisposable, "warning"),
		Details:    disposableDetail(isDisposable),
		DurationMs: float64(time.Since(dispStart).Microseconds()) / 1000.0,
	})

	// 6. Role Account Detection
	roleStart := time.Now()
	isRole := IsRoleAccount(localPart)
	result.IsRole = isRole
	checks = append(checks, VerificationCheck{
		Name:       "role_account",
		Passed:     !isRole,
		Status:     passFailWarning(!isRole, "warning"),
		Details:    roleDetail(isRole),
		DurationMs: float64(time.Since(roleStart).Microseconds()) / 1000.0,
	})

	// 7 & 8. DNS & MX Lookup
	dnsStart := time.Now()
	mxRecords, mxErr := ResolveMailExchangers(ctx, p.cfg.DNSResolver, extractedDom)
	var mxHosts []string
	for _, rec := range mxRecords {
		mxHosts = append(mxHosts, rec.Host)
	}
	result.MXRecords = mxHosts

	hasMX := mxErr == nil && len(mxRecords) > 0
	checks = append(checks, VerificationCheck{
		Name:       "dns_mx",
		Passed:     hasMX,
		Status:     boolStatus(hasMX),
		Details:    mxDetail(mxHosts, mxErr),
		DurationMs: float64(time.Since(dnsStart).Microseconds()) / 1000.0,
	})

	if !hasMX {
		result.Status = StatusUndeliverable
		result.Reason = ReasonNoMXRecords
		result.Score = 0
		result.RiskScore = 100
		result.RiskLevel = RiskLevelHigh
		result.ReasonCodes = []string{CodeNoMXRecords}
		result.Checks = checks
		result.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
		return result
	}

	// 9. Provider Detection
	providerStart := time.Now()
	provider := DetectProvider(mxHosts)
	result.Provider = provider
	checks = append(checks, VerificationCheck{
		Name:       "provider",
		Passed:     true,
		Status:     "passed",
		Details:    provider,
		DurationMs: float64(time.Since(providerStart).Microseconds()) / 1000.0,
	})

	// 10. Controlled SMTP Verification
	riskInput := RiskInput{
		SyntaxValid:    syntaxValid,
		DomainValid:    domValid,
		DomainResolves: true,
		HasMX:          hasMX,
		IsDisposable:   isDisposable,
		IsRole:         isRole,
		Provider:       provider,
	}

	var isCatchAll bool
	if p.cfg.SMTPProber != nil && len(mxHosts) > 0 && !isDisposable {
		smtpStart := time.Now()
		primaryMX := mxHosts[0]

		smtpResp, _ := p.cfg.SMTPProber.ProbeMailbox(ctx, primaryMX, 25, p.cfg.FromEmail, normalized)
		riskInput.SMTPAttempted = true

		if smtpResp != nil {
			riskInput.SMTPDeliverable = smtpResp.Deliverable
			riskInput.SMTPRejected = smtpResp.Rejected
			riskInput.SMTPGreylisted = smtpResp.Greylisted
			riskInput.SMTPInconclusive = smtpResp.Inconclusive
			riskInput.SMTPBlocked = smtpResp.Blocked
			riskInput.TLSFailed = smtpResp.TLSFailed
			riskInput.RateLimited = smtpResp.RateLimited

			checks = append(checks, VerificationCheck{
				Name:       "smtp",
				Passed:     smtpResp.Deliverable,
				Status:     smtpCheckStatus(smtpResp),
				Details:    smtpResp.Message,
				DurationMs: float64(time.Since(smtpStart).Microseconds()) / 1000.0,
			})

			// 11. Catch-all Analysis (Only if recipient was accepted)
			if smtpResp.Deliverable {
				caResult := DetectCatchAllWithHost(ctx, p.cfg.SMTPProber, primaryMX, 25, extractedDom, p.cfg.FromEmail)
				isCatchAll = caResult.IsCatchAll
				result.IsCatchAll = isCatchAll
				riskInput.IsCatchAll = isCatchAll

				checks = append(checks, caResult.Check)
			}
		}
	}

	// 12. Risk Engine Evaluation
	riskOutput := EvaluateDeterministicRisk(riskInput)

	// 13. Final Result Assembly
	result.Status = riskOutput.Status
	result.Score = riskOutput.DeliverabilityScore
	result.RiskScore = riskOutput.RiskScore
	result.RiskLevel = riskOutput.RiskLevel
	result.Reason = riskOutput.PrimaryReason
	result.ReasonCodes = riskOutput.ReasonCodes
	result.IsDeliverable = (riskOutput.Status == StatusDeliverable)
	result.IsRisky = (riskOutput.Status == StatusRisky)
	result.Checks = checks
	result.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0

	return result
}

func boolStatus(ok bool) string {
	if ok {
		return "passed"
	}
	return "failed"
}

func passFailWarning(ok bool, notOk string) string {
	if ok {
		return "passed"
	}
	return notOk
}

func disposableDetail(isDisp bool) string {
	if isDisp {
		return "Disposable burner email provider detected"
	}
	return "Clean personal/corporate domain"
}

func roleDetail(isRole bool) string {
	if isRole {
		return "Department or shared operational address"
	}
	return "Individual personal mailbox"
}

func catchAllDetail(isCA bool) string {
	if isCA {
		return "Server accepts mail for all non-existent addresses"
	}
	return "Server enforces individual recipient verification"
}

func mxDetail(hosts []string, err error) string {
	if err != nil {
		return err.Error()
	}
	if len(hosts) == 0 {
		return "No MX records found"
	}
	return "MX records verified"
}

func smtpCheckStatus(resp *SMTPResponse) string {
	if resp.Deliverable {
		return "passed"
	}
	if resp.Rejected {
		return "failed"
	}
	if resp.Greylisted || resp.Inconclusive || resp.Blocked || resp.TLSFailed || resp.RateLimited {
		return "unknown"
	}
	return "failed"
}
