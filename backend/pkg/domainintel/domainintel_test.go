package domainintel

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// MockDNSResolver implements DNSResolver for deterministic testing
type MockDNSResolver struct {
	MXRecords  map[string][]*net.MX
	IPRecords  map[string][]net.IP
	TXTRecords map[string][]string
}

func NewMockDNSResolver() *MockDNSResolver {
	return &MockDNSResolver{
		MXRecords:  make(map[string][]*net.MX),
		IPRecords:  make(map[string][]net.IP),
		TXTRecords: make(map[string][]string),
	}
}

func (m *MockDNSResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	if recs, ok := m.MXRecords[domain]; ok {
		return recs, nil
	}
	return nil, errors.New("no such host")
}

func (m *MockDNSResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if ips, ok := m.IPRecords[host]; ok {
		return ips, nil
	}
	return nil, errors.New("no such host")
}

func (m *MockDNSResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	if txts, ok := m.TXTRecords[name]; ok {
		return txts, nil
	}
	return nil, errors.New("no such host")
}

func TestAnalyzer_GoogleWorkspaceHealthy(t *testing.T) {
	mock := NewMockDNSResolver()
	domain := "acme-corp.com"

	// Setup DNS A record
	mock.IPRecords[domain] = []net.IP{net.ParseIP("192.0.2.1")}

	// Setup Google MX records
	mock.MXRecords[domain] = []*net.MX{
		{Host: "aspmx.l.google.com.", Pref: 1},
		{Host: "alt1.aspmx.l.google.com.", Pref: 5},
	}
	mock.IPRecords["aspmx.l.google.com"] = []net.IP{net.ParseIP("142.250.150.27")}
	mock.IPRecords["alt1.aspmx.l.google.com"] = []net.IP{net.ParseIP("142.250.153.27")}

	// Setup strict SPF
	mock.TXTRecords[domain] = []string{
		"v=spf1 include:_spf.google.com -all",
	}

	// Setup enforced DMARC
	mock.TXTRecords["_dmarc."+domain] = []string{
		"v=DMARC1; p=reject; pct=100; rua=mailto:dmarc-reports@acme-corp.com",
	}

	// Setup DKIM on google selector
	mock.TXTRecords["google._domainkey."+domain] = []string{
		"v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA0fakekey",
	}

	analyzer := NewAnalyzer(mock)
	report, err := analyzer.Analyze(context.Background(), domain, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.MailProvider != "Google Workspace" {
		t.Errorf("expected provider 'Google Workspace', got '%s'", report.MailProvider)
	}
	if !report.DNS.Resolves {
		t.Errorf("expected DNS to resolve")
	}
	if !report.MX.HasMX || !report.MX.Redundant {
		t.Errorf("expected redundant MX configuration")
	}
	if report.SPF.Status != "enforced_hardfail" {
		t.Errorf("expected SPF status 'enforced_hardfail', got '%s'", report.SPF.Status)
	}
	if report.DMARC.Status != "enforced_reject" || report.DMARC.Policy != "reject" {
		t.Errorf("expected DMARC policy 'reject', got '%s'", report.DMARC.Policy)
	}
	if report.DKIM.Status != "discovered" || report.DKIM.DiscoveredSelector != "google" {
		t.Errorf("expected discovered DKIM on selector 'google', got '%s'", report.DKIM.Status)
	}
	if report.Health.Status != "healthy" || report.Health.Score < 90 {
		t.Errorf("expected healthy score >= 90, got %d (%s)", report.Health.Score, report.Health.Grade)
	}
}

func TestAnalyzer_UndiscoveredDKIMDisclaimer(t *testing.T) {
	mock := NewMockDNSResolver()
	domain := "custom-mail.org"

	mock.IPRecords[domain] = []net.IP{net.ParseIP("198.51.100.1")}
	mock.MXRecords[domain] = []*net.MX{
		{Host: "mail.custom-mail.org.", Pref: 10},
	}
	mock.IPRecords["mail.custom-mail.org"] = []net.IP{net.ParseIP("198.51.100.25")}

	// SPF with softfail
	mock.TXTRecords[domain] = []string{"v=spf1 mx ~all"}
	// DMARC with quarantine
	mock.TXTRecords["_dmarc."+domain] = []string{"v=DMARC1; p=quarantine; pct=100"}

	// No standard selector DKIM
	analyzer := NewAnalyzer(mock)
	report, err := analyzer.Analyze(context.Background(), domain, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.DKIM.Status != "not_discovered" {
		t.Errorf("expected DKIM status 'not_discovered', got '%s'", report.DKIM.Status)
	}
	if !strings.Contains(report.DKIM.Note, "cannot be publicly enumerated") {
		t.Errorf("expected honest disclaimer in DKIM note, got: %s", report.DKIM.Note)
	}
}

func TestAnalyzer_FailingDomain(t *testing.T) {
	mock := NewMockDNSResolver()
	domain := "abandoned-broken-domain.xyz"

	// No DNS, No MX, No SPF, No DMARC
	analyzer := NewAnalyzer(mock)
	report, err := analyzer.Analyze(context.Background(), domain, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.DNS.Resolves {
		t.Errorf("expected DNS to fail")
	}
	if report.MX.HasMX {
		t.Errorf("expected MX to be missing")
	}
	if report.SPF.Present {
		t.Errorf("expected SPF to be absent")
	}
	if report.DMARC.Present {
		t.Errorf("expected DMARC to be absent")
	}
	if report.Health.Status != "failing" || report.Health.Score > 20 {
		t.Errorf("expected failing health score < 20, got %d (%s)", report.Health.Score, report.Health.Grade)
	}
}

func TestAnalyzer_CatchAllAndHistory(t *testing.T) {
	mock := NewMockDNSResolver()
	domain := "enterprise.io"

	mock.IPRecords[domain] = []net.IP{net.ParseIP("203.0.113.1")}
	mock.MXRecords[domain] = []*net.MX{
		{Host: "mail.protection.outlook.com.", Pref: 0},
	}
	mock.IPRecords["mail.protection.outlook.com"] = []net.IP{net.ParseIP("52.96.1.1")}
	mock.TXTRecords[domain] = []string{"v=spf1 include:spf.protection.outlook.com -all"}
	mock.TXTRecords["_dmarc."+domain] = []string{"v=DMARC1; p=reject"}

	analyzer := NewAnalyzer(mock)

	// Case 1: Live SMTP catch-all observed as true
	catchAllTrue := true
	report1, _ := analyzer.Analyze(context.Background(), domain, nil, &catchAllTrue)
	if report1.CatchAll.Status != "verified_catch_all" {
		t.Errorf("expected 'verified_catch_all', got '%s'", report1.CatchAll.Status)
	}

	// Case 2: Historical record with bounces
	history := &DomainVerificationHistory{
		TotalVerified:      50,
		DeliverableCount:   45,
		UndeliverableCount: 5,
		DeliverabilityRate: 90.0,
	}
	report2, _ := analyzer.Analyze(context.Background(), domain, history, nil)
	if report2.CatchAll.Status != "unlikely" {
		t.Errorf("expected 'unlikely' catch-all with bounce history, got '%s'", report2.CatchAll.Status)
	}
}

func TestDetectChanges_Comprehensive(t *testing.T) {
	t1 := time.Now().Add(-24 * time.Hour)
	t2 := time.Now()

	oldReport := &DomainIntelligenceReport{
		Domain:       "megacorp.com",
		MailProvider: "Google Workspace",
		MX: MXStatus{
			PrimaryHost: "aspmx.l.google.com",
			HasMX:       true,
		},
		SPF: SPFInfo{
			Present:   true,
			Status:    "softfail",
			RawRecord: "v=spf1 include:_spf.google.com ~all",
		},
		DMARC: DMARCInfo{
			Present: true,
			Policy:  "none",
			Status:  "monitoring_none",
		},
		DNS: DNSAvailability{Resolves: true},
		CatchAll: CatchAllLikelihood{
			Status: "unlikely",
		},
		Health: DomainHealth{
			Score: 70,
			Grade: "B",
		},
		LastCheckedAt: t1,
	}

	newReport := &DomainIntelligenceReport{
		Domain:       "megacorp.com",
		MailProvider: "Microsoft 365",
		MX: MXStatus{
			PrimaryHost: "megacorp-com.mail.protection.outlook.com",
			HasMX:       true,
		},
		SPF: SPFInfo{
			Present:   true,
			Status:    "enforced_hardfail",
			RawRecord: "v=spf1 include:spf.protection.outlook.com -all",
		},
		DMARC: DMARCInfo{
			Present: true,
			Policy:  "reject",
			Status:  "enforced_reject",
		},
		DNS: DNSAvailability{Resolves: true},
		CatchAll: CatchAllLikelihood{
			Status: "unlikely",
		},
		Health: DomainHealth{
			Score: 95,
			Grade: "A+",
		},
		LastCheckedAt: t2,
	}

	changes := DetectChanges(oldReport, newReport)
	if len(changes) == 0 {
		t.Fatalf("expected multiple changes detected, got 0")
	}

	hasProviderChange := false
	hasMXChange := false
	hasSPFChange := false
	hasDMARCChange := false
	hasHealthScoreChange := false

	for _, c := range changes {
		switch c.ChangeType {
		case "provider_changed":
			hasProviderChange = true
		case "mx_changed":
			hasMXChange = true
		case "spf_updated":
			hasSPFChange = true
		case "dmarc_policy_changed":
			hasDMARCChange = true
		case "health_score_changed":
			hasHealthScoreChange = true
		}
	}

	if !hasProviderChange {
		t.Errorf("expected provider_changed event")
	}
	if !hasMXChange {
		t.Errorf("expected mx_changed event")
	}
	if !hasSPFChange {
		t.Errorf("expected spf_updated event")
	}
	if !hasDMARCChange {
		t.Errorf("expected dmarc_policy_changed event")
	}
	if !hasHealthScoreChange {
		t.Errorf("expected health_score_changed event")
	}
}
