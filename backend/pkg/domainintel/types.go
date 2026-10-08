package domainintel

import (
	"time"
)

// DNSAvailability captures whether the domain name is actively resolvable via DNS
type DNSAvailability struct {
	Resolves       bool     `json:"resolves"`
	ResponseTimeMs int64    `json:"response_time_ms"`
	IPv4Addresses  []string `json:"ipv4_addresses"`
	IPv6Addresses  []string `json:"ipv6_addresses"`
	Error          string   `json:"error,omitempty"`
}

// MXRecordInfo represents a single Mail Exchange record with host and priority
type MXRecordInfo struct {
	Host string   `json:"host"`
	Pref uint16   `json:"pref"`
	IPs  []string `json:"ips,omitempty"`
}

// MXStatus summarizes the domain's mail exchanger configuration
type MXStatus struct {
	HasMX        bool           `json:"has_mx"`
	Records      []MXRecordInfo `json:"records"`
	PrimaryHost  string         `json:"primary_host"`
	PrimaryPref  uint16         `json:"primary_pref"`
	Redundant    bool           `json:"redundant"`
	Error        string         `json:"error,omitempty"`
}

// SPFInfo details the Sender Policy Framework configuration
type SPFInfo struct {
	Present       bool     `json:"present"`
	RawRecord     string   `json:"raw_record,omitempty"`
	Version       string   `json:"version,omitempty"`
	AllMechanism  string   `json:"all_mechanism,omitempty"` // e.g. "-all", "~all", "?all", "+all"
	Mechanisms    []string `json:"mechanisms,omitempty"`
	Valid         bool     `json:"valid"`
	Status        string   `json:"status"` // "enforced_hardfail", "softfail", "neutral", "permissive", "missing", "syntax_error"
	Warnings      []string `json:"warnings,omitempty"`
}

// DMARCInfo details Domain-based Message Authentication, Reporting, and Conformance
type DMARCInfo struct {
	Present            bool     `json:"present"`
	RawRecord          string   `json:"raw_record,omitempty"`
	Policy             string   `json:"policy,omitempty"`            // "reject", "quarantine", "none", "missing"
	SubdomainPolicy    string   `json:"subdomain_policy,omitempty"`  // "reject", "quarantine", "none", ""
	Percentage         int      `json:"percentage,omitempty"`        // 0-100 (pct tag)
	ReportingAddresses []string `json:"reporting_addresses,omitempty"` // rua
	ForensicAddresses  []string `json:"forensic_addresses,omitempty"`  // ruf
	Valid              bool     `json:"valid"`
	Status             string   `json:"status"` // "enforced_reject", "enforced_quarantine", "monitoring_none", "missing", "syntax_error"
	Warnings           []string `json:"warnings,omitempty"`
}

// DKIMInfo provides reliable, discoverable DKIM telemetry without guessing
type DKIMInfo struct {
	Status             string   `json:"status"` // "discovered", "not_discovered", "undetermined"
	ProbedSelectors    []string `json:"probed_selectors"`
	DiscoveredSelector string   `json:"discovered_selector,omitempty"`
	KeyType            string   `json:"key_type,omitempty"` // "rsa", "ed25519"
	PublicKeyPreview   string   `json:"public_key_preview,omitempty"`
	RawRecord          string   `json:"raw_record,omitempty"`
	Note               string   `json:"note"`
}

// CatchAllLikelihood analyzes whether the domain accepts mail for non-existent mailboxes
type CatchAllLikelihood struct {
	Status     string `json:"status"`     // "likely", "unlikely", "verified_catch_all", "verified_not_catch_all", "unknown"
	Confidence string `json:"confidence"` // "high", "medium", "low"
	Reason     string `json:"reason"`
}

// DomainVerificationHistory aggregates verification outcomes for this domain
type DomainVerificationHistory struct {
	TotalVerified      int64      `json:"total_verified"`
	DeliverableCount   int64      `json:"deliverable_count"`
	UndeliverableCount int64      `json:"undeliverable_count"`
	RiskyCount         int64      `json:"risky_count"`
	UnknownCount       int64      `json:"unknown_count"`
	DeliverabilityRate float64    `json:"deliverability_rate"` // 0.0 to 100.0%
	LastVerifiedAt     *time.Time `json:"last_verified_at,omitempty"`
}

// DomainHealth evaluates the overall mail security and deliverability health
type DomainHealth struct {
	Score           int       `json:"score"`  // 0 - 100
	Status          string    `json:"status"` // "healthy", "degraded", "failing", "unknown"
	Grade           string    `json:"grade"`  // "A+", "A", "B", "C", "D", "F"
	Summary         string    `json:"summary"`
	DNSScore        int       `json:"dns_score"`        // Max 25
	MXScore         int       `json:"mx_score"`         // Max 25
	SPFScore        int       `json:"spf_score"`        // Max 20
	DMARCScore      int       `json:"dmarc_score"`      // Max 20
	SecurityScore   int       `json:"security_score"`   // Max 10
	Issues          []string  `json:"issues,omitempty"`
	Recommendations []string  `json:"recommendations,omitempty"`
	LastCheckedAt   time.Time `json:"last_checked_at"`
}

// DomainChange records an observed configuration change over time
type DomainChange struct {
	ID          string    `json:"id"`
	Domain      string    `json:"domain"`
	ChangeType  string    `json:"change_type"` // "mx_changed", "provider_changed", "spf_updated", "dmarc_policy_changed", "health_score_changed", "dns_status_changed"
	FieldName   string    `json:"field_name"`
	OldValue    string    `json:"old_value"`
	NewValue    string    `json:"new_value"`
	Description string    `json:"description"`
	DetectedAt  time.Time `json:"detected_at"`
}

// DomainIntelligenceReport aggregates all telemetry and analysis for a given domain
type DomainIntelligenceReport struct {
	Domain        string                    `json:"domain"`
	MailProvider  string                    `json:"mail_provider"`
	MXProvider    string                    `json:"mx_provider"`
	DNS           DNSAvailability           `json:"dns"`
	MX            MXStatus                  `json:"mx"`
	SPF           SPFInfo                   `json:"spf"`
	DMARC         DMARCInfo                 `json:"dmarc"`
	DKIM          DKIMInfo                  `json:"dkim"`
	CatchAll      CatchAllLikelihood        `json:"catch_all"`
	History       DomainVerificationHistory `json:"history"`
	Health        DomainHealth              `json:"health"`
	RecentChanges []DomainChange            `json:"recent_changes"`
	LastCheckedAt time.Time                 `json:"last_checked_at"`
}

// DomainSummary provides a compact representation for table lists
type DomainSummary struct {
	Domain         string       `json:"domain"`
	MailProvider   string       `json:"mail_provider"`
	HealthScore    int          `json:"health_score"`
	HealthStatus   string       `json:"health_status"`
	HasMX          bool         `json:"has_mx"`
	HasSPF         bool         `json:"has_spf"`
	HasDMARC       bool         `json:"has_dmarc"`
	CatchAllLikely bool         `json:"catch_all_likely"`
	TotalVerified  int64        `json:"total_verified"`
	LastCheckedAt  time.Time    `json:"last_checked_at"`
	Health         DomainHealth `json:"health"`
}
