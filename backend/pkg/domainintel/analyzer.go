package domainintel

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/verifier"
)

// StandardDKIMSelectors contains common selectors probed when querying discoverable DKIM records
var StandardDKIMSelectors = []string{
	"google",
	"default",
	"k1",
	"s1",
	"selector1",
	"s2017",
	"mail",
	"smtp",
	"api",
}

// DNSResolver provides an abstraction for DNS queries allowing production and mock implementations
type DNSResolver interface {
	LookupMX(ctx context.Context, domain string) ([]*net.MX, error)
	LookupIP(ctx context.Context, host string) ([]net.IP, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// SystemResolver uses Go's standard net.Resolver
type SystemResolver struct {
	resolver *net.Resolver
	timeout  time.Duration
}

// NewSystemResolver constructs a DNS resolver backed by the host operating system
func NewSystemResolver(timeout time.Duration) *SystemResolver {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &SystemResolver{
		resolver: net.DefaultResolver,
		timeout:  timeout,
	}
}

func (s *SystemResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	ctxT, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return s.resolver.LookupMX(ctxT, domain)
}

func (s *SystemResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	ctxT, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return s.resolver.LookupIP(ctxT, "ip", host)
}

func (s *SystemResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	ctxT, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	return s.resolver.LookupTXT(ctxT, name)
}

// Analyzer orchestrates the extraction of reliable signals for a given domain
type Analyzer struct {
	resolver DNSResolver
}

// NewAnalyzer creates a domain intelligence analyzer
func NewAnalyzer(resolver DNSResolver) *Analyzer {
	if resolver == nil {
		resolver = NewSystemResolver(5 * time.Second)
	}
	return &Analyzer{resolver: resolver}
}

// Analyze gathers all verifiable signals and computes the domain intelligence report
func (a *Analyzer) Analyze(
	ctx context.Context,
	domain string,
	history *DomainVerificationHistory,
	isCatchAllObserved *bool,
) (*DomainIntelligenceReport, error) {
	cleanDomain := strings.TrimSpace(strings.ToLower(domain))
	cleanDomain = strings.TrimPrefix(cleanDomain, "@")
	cleanDomain = strings.TrimSuffix(cleanDomain, ".")

	if cleanDomain == "" {
		return nil, fmt.Errorf("empty domain provided")
	}

	report := &DomainIntelligenceReport{
		Domain:        cleanDomain,
		LastCheckedAt: time.Now().UTC(),
		RecentChanges: []DomainChange{},
	}

	// 1. DNS Availability
	report.DNS = a.checkDNS(ctx, cleanDomain)

	// 2. MX Records & MX Provider
	report.MX = a.checkMX(ctx, cleanDomain)
	var mxHostnames []string
	for _, mx := range report.MX.Records {
		mxHostnames = append(mxHostnames, mx.Host)
	}
	report.MXProvider = verifier.DetectProvider(mxHostnames)
	report.MailProvider = report.MXProvider

	// 3. SPF Configuration
	report.SPF = a.checkSPF(ctx, cleanDomain)

	// 4. DMARC Configuration
	report.DMARC = a.checkDMARC(ctx, cleanDomain)

	// 5. Discoverable DKIM Telemetry (probes standard selectors safely)
	report.DKIM = a.probeDKIM(ctx, cleanDomain)

	// 6. Catch-All Likelihood
	report.CatchAll = a.EvaluateCatchAll(cleanDomain, report.MXProvider, isCatchAllObserved, history)

	// 7. Domain Verification History
	if history != nil {
		report.History = *history
	} else {
		report.History = DomainVerificationHistory{
			TotalVerified:      0,
			DeliverableCount:   0,
			UndeliverableCount: 0,
			RiskyCount:         0,
			UnknownCount:       0,
			DeliverabilityRate: 100.0,
		}
	}

	// 8. Domain Health Assessment
	report.Health = CalculateDomainHealth(report)

	return report, nil
}

// checkDNS tests whether the domain name is actively resolving
func (a *Analyzer) checkDNS(ctx context.Context, domain string) DNSAvailability {
	start := time.Now()
	ips, err := a.resolver.LookupIP(ctx, domain)
	elapsed := time.Since(start).Milliseconds()

	if err != nil || len(ips) == 0 {
		return DNSAvailability{
			Resolves:       false,
			ResponseTimeMs: elapsed,
			Error:          "Domain does not resolve to an active IP address (NXDOMAIN or DNS timeout)",
		}
	}

	var ipv4s, ipv6s []string
	for _, ip := range ips {
		if ip.To4() != nil {
			ipv4s = append(ipv4s, ip.String())
		} else {
			ipv6s = append(ipv6s, ip.String())
		}
	}

	return DNSAvailability{
		Resolves:       true,
		ResponseTimeMs: elapsed,
		IPv4Addresses:  ipv4s,
		IPv6Addresses:  ipv6s,
	}
}

// checkMX resolves and prioritizes the domain's Mail Exchangers
func (a *Analyzer) checkMX(ctx context.Context, domain string) MXStatus {
	mxList, err := a.resolver.LookupMX(ctx, domain)
	if err != nil || len(mxList) == 0 {
		// RFC 5321 Fallback: If no MX, check A record
		ips, ipErr := a.resolver.LookupIP(ctx, domain)
		if ipErr == nil && len(ips) > 0 {
			var ipStrs []string
			for _, ip := range ips {
				ipStrs = append(ipStrs, ip.String())
			}
			return MXStatus{
				HasMX: true,
				Records: []MXRecordInfo{
					{
						Host: domain,
						Pref: 0,
						IPs:  ipStrs,
					},
				},
				PrimaryHost: domain,
				PrimaryPref: 0,
				Redundant:   false,
			}
		}

		return MXStatus{
			HasMX:   false,
			Records: []MXRecordInfo{},
			Error:   "No active Mail Exchanger (MX) records found in DNS",
		}
	}

	sort.Slice(mxList, func(i, j int) bool {
		return mxList[i].Pref < mxList[j].Pref
	})

	var records []MXRecordInfo
	for _, mx := range mxList {
		host := strings.TrimSuffix(mx.Host, ".")
		if host == "" {
			continue
		}

		// Resolve MX host IP addresses where possible
		var ips []string
		if hostIPs, err := a.resolver.LookupIP(ctx, host); err == nil {
			for _, hip := range hostIPs {
				ips = append(ips, hip.String())
			}
		}

		records = append(records, MXRecordInfo{
			Host: host,
			Pref: mx.Pref,
			IPs:  ips,
		})
	}

	if len(records) == 0 {
		return MXStatus{
			HasMX:   false,
			Records: []MXRecordInfo{},
			Error:   "MX records could not be cleanly resolved",
		}
	}

	return MXStatus{
		HasMX:       true,
		Records:     records,
		PrimaryHost: records[0].Host,
		PrimaryPref: records[0].Pref,
		Redundant:   len(records) > 1,
	}
}

// checkSPF queries DNS TXT records for SPF policies
func (a *Analyzer) checkSPF(ctx context.Context, domain string) SPFInfo {
	txts, err := a.resolver.LookupTXT(ctx, domain)
	if err != nil || len(txts) == 0 {
		return SPFInfo{
			Present: false,
			Valid:   false,
			Status:  "missing",
			Warnings: []string{
				"No SPF record published. Inbound mail servers may reject or flag outbound emails as spam.",
			},
		}
	}

	var spfRecords []string
	for _, txt := range txts {
		clean := strings.TrimSpace(txt)
		if strings.HasPrefix(clean, "v=spf1") {
			spfRecords = append(spfRecords, clean)
		}
	}

	if len(spfRecords) == 0 {
		return SPFInfo{
			Present: false,
			Valid:   false,
			Status:  "missing",
			Warnings: []string{
				"Domain does not publish an SPF record.",
			},
		}
	}

	// RFC 7208 section 3.2: Domain must not publish multiple SPF records
	if len(spfRecords) > 1 {
		return SPFInfo{
			Present:   true,
			RawRecord: strings.Join(spfRecords, " | "),
			Valid:     false,
			Status:    "invalid_multiple_records",
			Warnings: []string{
				"Multiple SPF records detected. According to RFC 7208, this results in a PermError on recipient servers.",
			},
		}
	}

	record := spfRecords[0]
	parts := strings.Fields(record)
	version := parts[0]

	var mechanisms []string
	var allMechanism string
	var warnings []string

	for _, part := range parts[1:] {
		partLower := strings.ToLower(part)
		if strings.HasSuffix(partLower, "all") {
			allMechanism = partLower
		} else {
			mechanisms = append(mechanisms, part)
		}
	}

	status := "neutral"
	switch allMechanism {
	case "-all":
		status = "enforced_hardfail"
	case "~all":
		status = "softfail"
	case "?all":
		status = "neutral"
	case "+all":
		status = "permissive"
		warnings = append(warnings, "+all mechanism permits any host on the internet to send email on behalf of this domain.")
	default:
		if allMechanism == "" {
			warnings = append(warnings, "No 'all' mechanism specified; default evaluation defaults to neutral (?all).")
		}
	}

	return SPFInfo{
		Present:      true,
		RawRecord:    record,
		Version:      version,
		AllMechanism: allMechanism,
		Mechanisms:   mechanisms,
		Valid:        true,
		Status:       status,
		Warnings:     warnings,
	}
}

// checkDMARC queries DNS TXT records for DMARC policies at _dmarc.<domain>
func (a *Analyzer) checkDMARC(ctx context.Context, domain string) DMARCInfo {
	dmarcDomain := "_dmarc." + domain
	txts, err := a.resolver.LookupTXT(ctx, dmarcDomain)
	if err != nil || len(txts) == 0 {
		return DMARCInfo{
			Present: false,
			Valid:   false,
			Policy:  "missing",
			Status:  "missing",
			Warnings: []string{
				"No DMARC record found at " + dmarcDomain + ". Mailbox providers cannot verify alignment policies.",
			},
		}
	}

	var dmarcRecords []string
	for _, txt := range txts {
		clean := strings.TrimSpace(txt)
		if strings.HasPrefix(clean, "v=DMARC1") {
			dmarcRecords = append(dmarcRecords, clean)
		}
	}

	if len(dmarcRecords) == 0 {
		return DMARCInfo{
			Present: false,
			Valid:   false,
			Policy:  "missing",
			Status:  "missing",
			Warnings: []string{
				"No DMARC record found with v=DMARC1 tag.",
			},
		}
	}

	record := dmarcRecords[0]
	tags := parseDMARCTags(record)

	policy := strings.ToLower(tags["p"])
	subPolicy := strings.ToLower(tags["sp"])
	pctStr := tags["pct"]
	pct := 100
	if pctStr != "" {
		if p, err := strconv.Atoi(pctStr); err == nil && p >= 0 && p <= 100 {
			pct = p
		}
	}

	var ruaList, rufList []string
	if rua := tags["rua"]; rua != "" {
		for _, addr := range strings.Split(rua, ",") {
			trimmed := strings.TrimSpace(addr)
			if trimmed != "" {
				ruaList = append(ruaList, trimmed)
			}
		}
	}
	if ruf := tags["ruf"]; ruf != "" {
		for _, addr := range strings.Split(ruf, ",") {
			trimmed := strings.TrimSpace(addr)
			if trimmed != "" {
				rufList = append(rufList, trimmed)
			}
		}
	}

	var warnings []string
	var status string
	switch policy {
	case "reject":
		status = "enforced_reject"
	case "quarantine":
		status = "enforced_quarantine"
	case "none":
		status = "monitoring_none"
		warnings = append(warnings, "DMARC policy is set to 'none' (monitoring only). Unauthorized mail is not rejected or quarantined.")
	default:
		status = "syntax_error"
		warnings = append(warnings, fmt.Sprintf("Unrecognized or missing DMARC policy tag 'p=%s'", policy))
	}

	if pct < 100 && (policy == "reject" || policy == "quarantine") {
		warnings = append(warnings, fmt.Sprintf("DMARC policy applies to only %d%% of traffic (pct=%d).", pct, pct))
	}

	return DMARCInfo{
		Present:            true,
		RawRecord:          record,
		Policy:             policy,
		SubdomainPolicy:    subPolicy,
		Percentage:         pct,
		ReportingAddresses: ruaList,
		ForensicAddresses:  rufList,
		Valid:              status != "syntax_error",
		Status:             status,
		Warnings:           warnings,
	}
}

// parseDMARCTags splits a DMARC TXT record into key-value pairs
func parseDMARCTags(record string) map[string]string {
	tags := make(map[string]string)
	parts := strings.Split(record, ";")
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		kv := strings.SplitN(trimmed, "=", 2)
		if len(kv) == 2 {
			k := strings.ToLower(strings.TrimSpace(kv[0]))
			v := strings.TrimSpace(kv[1])
			tags[k] = v
		}
	}
	return tags
}

// probeDKIM queries common well-known selectors without fabricating unverifiable data
func (a *Analyzer) probeDKIM(ctx context.Context, domain string) DKIMInfo {
	info := DKIMInfo{
		Status:          "not_discovered",
		ProbedSelectors: StandardDKIMSelectors,
		Note: "DKIM selectors cannot be publicly enumerated from root DNS without prior knowledge. " +
			"Standard selectors were probed; active DKIM keys on private/custom selectors may still exist.",
	}

	for _, sel := range StandardDKIMSelectors {
		recordName := sel + "._domainkey." + domain
		txts, err := a.resolver.LookupTXT(ctx, recordName)
		if err == nil && len(txts) > 0 {
			combined := strings.Join(txts, "")
			if strings.Contains(combined, "v=DKIM1") || strings.Contains(combined, "p=") {
				info.Status = "discovered"
				info.DiscoveredSelector = sel
				info.RawRecord = combined
				info.KeyType = "rsa"
				if strings.Contains(combined, "k=ed25519") {
					info.KeyType = "ed25519"
				}

				// Preview public key
				if idx := strings.Index(combined, "p="); idx != -1 {
					keyPart := combined[idx+2:]
					if end := strings.Index(keyPart, ";"); end != -1 {
						keyPart = keyPart[:end]
					}
					keyPart = strings.TrimSpace(keyPart)
					if len(keyPart) > 16 {
						info.PublicKeyPreview = keyPart[:8] + "..." + keyPart[len(keyPart)-6:]
					} else {
						info.PublicKeyPreview = keyPart
					}
				}
				info.Note = fmt.Sprintf("Verified active DKIM public key discovered on selector '%s'.", sel)
				return info
			}
		}
	}

	return info
}

// EvaluateCatchAll assesses the domain's catch-all mailbox behavior
func (a *Analyzer) EvaluateCatchAll(
	domain string,
	provider string,
	isCatchAllObserved *bool,
	history *DomainVerificationHistory,
) CatchAllLikelihood {
	// If a live verification test specifically observed catch-all behavior:
	if isCatchAllObserved != nil {
		if *isCatchAllObserved {
			return CatchAllLikelihood{
				Status:     "verified_catch_all",
				Confidence: "high",
				Reason:     "Live SMTP catch-all probing confirmed the domain accepts all mailboxes.",
			}
		}
		return CatchAllLikelihood{
			Status:     "verified_not_catch_all",
			Confidence: "high",
			Reason:     "Live SMTP verification confirmed the domain selectively rejects non-existent mailboxes.",
		}
	}

	// Free consumer providers (Gmail, Outlook, Yahoo, Proton) never run catch-all for consumer mail
	switch provider {
	case "Yahoo Mail", "Apple iCloud", "Proton Mail":
		return CatchAllLikelihood{
			Status:     "unlikely",
			Confidence: "high",
			Reason:     provider + " infrastructure default policy rejects non-existent mailboxes.",
		}
	case "Google Workspace", "Microsoft 365":
		// Custom domains on Workspace / M365 can be catch-all, but default is non-catch-all
		return CatchAllLikelihood{
			Status:     "unlikely",
			Confidence: "medium",
			Reason:     "Enterprise mail provider defaults to strict mailbox validation unless explicitly configured as catch-all.",
		}
	}

	if history != nil && history.TotalVerified > 5 {
		if history.UndeliverableCount > 0 {
			return CatchAllLikelihood{
				Status:     "unlikely",
				Confidence: "medium",
				Reason:     fmt.Sprintf("Observed %d bounced/rejected mailboxes in historical verification logs.", history.UndeliverableCount),
			}
		}
		if history.DeliverableCount == history.TotalVerified && history.TotalVerified >= 10 {
			return CatchAllLikelihood{
				Status:     "likely",
				Confidence: "low",
				Reason:     "High verification acceptance rate across all tested mailboxes suggests potential catch-all behavior.",
			}
		}
	}

	return CatchAllLikelihood{
		Status:     "unknown",
		Confidence: "low",
		Reason:     "Insufficient live SMTP probing signals to definitively determine catch-all status.",
	}
}
