package netsec

import (
	"context"
	"net"
	"testing"
)

func TestIsRestrictedIP(t *testing.T) {
	tests := []struct {
		ip       string
		expected bool
	}{
		{"127.0.0.1", true},
		{"127.0.1.5", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true}, // AWS Metadata
		{"169.254.1.1", true},
		{"0.0.0.0", true},
		{"100.64.0.1", true},      // CGNAT
		{"192.0.2.1", true},       // TEST-NET-1
		{"::1", true},             // IPv6 Loopback
		{"::", true},              // IPv6 Unspecified
		{"fe80::1", true},         // IPv6 Link-Local
		{"fc00::1", true},         // IPv6 Unique Local
		{"8.8.8.8", false},        // Public DNS
		{"1.1.1.1", false},        // Public DNS
		{"142.250.190.46", false}, // Google Public IP
	}

	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		got := IsRestrictedIP(ip)
		if got != tc.expected {
			t.Errorf("IsRestrictedIP(%s) = %v; want %v", tc.ip, got, tc.expected)
		}
	}
}

func TestValidateTargetHost(t *testing.T) {
	ctx := context.Background()

	// Should reject loopback / metadata IP literals
	if err := ValidateTargetHost(ctx, "127.0.0.1"); err == nil {
		t.Errorf("expected error for 127.0.0.1, got nil")
	}

	if err := ValidateTargetHost(ctx, "169.254.169.254:25"); err == nil {
		t.Errorf("expected error for 169.254.169.254:25, got nil")
	}

	if err := ValidateTargetHost(ctx, "localhost"); err == nil {
		t.Errorf("expected error for localhost, got nil")
	}

	if err := ValidateTargetHost(ctx, "sub.localhost"); err == nil {
		t.Errorf("expected error for sub.localhost, got nil")
	}

	// Should accept valid public hostname
	if err := ValidateTargetHost(ctx, "google.com"); err != nil {
		t.Logf("google.com validation (may require internet): %v", err)
	}
}

func TestValidateWebhookURLForSSRF(t *testing.T) {
	ctx := context.Background()

	// Prohibited URLs
	badURLs := []string{
		"http://127.0.0.1:8080/hook",
		"http://localhost/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5:9000/api",
		"http://192.168.1.100/webhook",
		"ftp://example.com/webhook",
		"file:///etc/passwd",
	}

	for _, u := range badURLs {
		if err := ValidateWebhookURLForSSRF(ctx, u); err == nil {
			t.Errorf("expected SSRF error for %s, got nil", u)
		}
	}
}
