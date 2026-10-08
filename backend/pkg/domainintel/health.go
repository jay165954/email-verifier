package domainintel

import (
	"fmt"
	"time"
)

// CalculateDomainHealth determines the domain's deliverability and security health score
func CalculateDomainHealth(report *DomainIntelligenceReport) DomainHealth {
	var (
		dnsScore      = 0
		mxScore       = 0
		spfScore      = 0
		dmarcScore    = 0
		securityScore = 0
		issues        []string
		recommendations []string
	)

	// 1. DNS Resolution (Max 25 pts)
	if report.DNS.Resolves {
		if report.DNS.ResponseTimeMs < 300 {
			dnsScore = 25
		} else {
			dnsScore = 20
			recommendations = append(recommendations, "DNS resolution latency is elevated (>300ms); consider using an Anycast DNS provider.")
		}
	} else {
		dnsScore = 0
		issues = append(issues, "Domain does not resolve in DNS (NXDOMAIN or query failure).")
		recommendations = append(recommendations, "Configure valid A or AAAA records in authoritative nameservers.")
	}

	// 2. Mail Exchangers (Max 25 pts)
	if report.MX.HasMX && len(report.MX.Records) > 0 {
		if report.MX.Redundant {
			mxScore = 25
		} else {
			mxScore = 20
			recommendations = append(recommendations, "Add a secondary MX record with lower priority to ensure mail server failover redundancy.")
		}
	} else {
		mxScore = 0
		issues = append(issues, "No active Mail Exchanger (MX) records published in DNS.")
		recommendations = append(recommendations, "Publish at least one primary MX record pointing to an active SMTP host.")
	}

	// 3. Sender Policy Framework (Max 20 pts)
	switch report.SPF.Status {
	case "enforced_hardfail":
		spfScore = 20
	case "softfail":
		spfScore = 16
		recommendations = append(recommendations, "Consider upgrading SPF mechanism from softfail (~all) to hardfail (-all) once all outbound mail sources are authorized.")
	case "neutral":
		spfScore = 10
		issues = append(issues, "SPF uses neutral policy (?all), which provides no spoofing protection.")
		recommendations = append(recommendations, "Specify strict -all or ~all mechanism in your SPF record.")
	case "permissive":
		spfScore = 5
		issues = append(issues, "SPF policy is completely permissive (+all), allowing any host on the internet to send mail.")
		recommendations = append(recommendations, "Immediately replace +all with ~all or -all.")
	case "invalid_multiple_records":
		spfScore = 0
		issues = append(issues, "Multiple SPF records published; violates RFC 7208 and causes validation failure on receiving MTAs.")
		recommendations = append(recommendations, "Consolidate multiple SPF records into a single v=spf1 TXT record.")
	default: // missing
		spfScore = 0
		issues = append(issues, "Missing SPF record; domain is vulnerable to outbound email spoofing.")
		recommendations = append(recommendations, "Publish a valid v=spf1 TXT record authorizing your mail sending IPs.")
	}

	// 4. DMARC Policy (Max 20 pts)
	switch report.DMARC.Status {
	case "enforced_reject":
		if report.DMARC.Percentage >= 100 {
			dmarcScore = 20
		} else {
			dmarcScore = 16
			recommendations = append(recommendations, fmt.Sprintf("Increase DMARC pct tag to 100%% (currently %d%%).", report.DMARC.Percentage))
		}
	case "enforced_quarantine":
		if report.DMARC.Percentage >= 100 {
			dmarcScore = 16
		} else {
			dmarcScore = 14
		}
		recommendations = append(recommendations, "Consider advancing DMARC policy from quarantine (p=quarantine) to reject (p=reject).")
	case "monitoring_none":
		dmarcScore = 10
		recommendations = append(recommendations, "DMARC policy is currently in monitoring mode (p=none); graduate to quarantine or reject after verifying alignment.")
	default: // missing or syntax_error
		dmarcScore = 0
		issues = append(issues, "No valid DMARC record found; receiving mailboxes cannot enforce SPF/DKIM alignment.")
		recommendations = append(recommendations, "Create a TXT record at _dmarc."+report.Domain+" with at least 'v=DMARC1; p=none; rua=mailto:...'.")
	}

	// 5. Authentication Hygiene & Discoverable DKIM (Max 10 pts)
	if report.DKIM.Status == "discovered" {
		securityScore = 10
	} else if report.SPF.Valid && report.DMARC.Valid && report.DMARC.Policy != "none" {
		// If SPF and DMARC enforcement are both active, give partial credit for high posture
		securityScore = 6
	}

	// Historical deliverability adjustment
	score := dnsScore + mxScore + spfScore + dmarcScore + securityScore

	if report.History.TotalVerified >= 10 && report.History.DeliverabilityRate < 60.0 {
		score -= 15
		issues = append(issues, fmt.Sprintf("Low historical deliverability rate (%.1f%% deliverable out of %d emails).", report.History.DeliverabilityRate, report.History.TotalVerified))
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	// Status & Grade assignment
	var status string
	var grade string
	switch {
	case score >= 90:
		status = "healthy"
		grade = "A+"
	case score >= 80:
		status = "healthy"
		grade = "A"
	case score >= 70:
		status = "degraded"
		grade = "B"
	case score >= 55:
		status = "degraded"
		grade = "C"
	case score >= 40:
		status = "failing"
		grade = "D"
	default:
		status = "failing"
		grade = "F"
	}

	summary := fmt.Sprintf("Domain health score: %d/100 (%s). Mail Provider: %s. DNS: %s, MX: %s, SPF: %s, DMARC: %s.",
		score, grade, report.MailProvider,
		formatCheck(report.DNS.Resolves),
		formatCheck(report.MX.HasMX),
		report.SPF.Status,
		report.DMARC.Status,
	)

	return DomainHealth{
		Score:           score,
		Status:          status,
		Grade:           grade,
		Summary:         summary,
		DNSScore:        dnsScore,
		MXScore:         mxScore,
		SPFScore:        spfScore,
		DMARCScore:      dmarcScore,
		SecurityScore:   securityScore,
		Issues:          issues,
		Recommendations: recommendations,
		LastCheckedAt:   time.Now().UTC(),
	}
}

func formatCheck(val bool) string {
	if val {
		return "valid"
	}
	return "missing"
}
