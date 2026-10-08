package verifier

import (
	"testing"
)

func TestExtractDomain(t *testing.T) {
	tests := []struct {
		email          string
		expectedDomain string
		expectErr      bool
	}{
		{"alice@example.com", "example.com", false},
		{"BOB@SUB.DOMAIN.ORG.", "sub.domain.org", false},
		{"user+tag@company.co.uk", "company.co.uk", false},
		{"invalid-email", "", true},
		{"@domain.com", "domain.com", false},
		{"user@", "", true},
		{"", "", true},
	}

	for _, tc := range tests {
		domain, err := ExtractDomain(tc.email)
		if tc.expectErr {
			if err == nil {
				t.Errorf("ExtractDomain(%q) expected error, got %q", tc.email, domain)
			}
			continue
		}

		if err != nil {
			t.Errorf("ExtractDomain(%q) unexpected error: %v", tc.email, err)
			continue
		}

		if domain != tc.expectedDomain {
			t.Errorf("ExtractDomain(%q) = %q, expected %q", tc.email, domain, tc.expectedDomain)
		}
	}
}

func TestValidateDomain(t *testing.T) {
	validDomains := []string{
		"example.com",
		"sub.example.com",
		"my-domain.co.uk",
		"google.com",
		"123-abc.org",
	}

	for _, dom := range validDomains {
		valid, reason := ValidateDomain(dom)
		if !valid {
			t.Errorf("ValidateDomain(%q) expected valid, got false: %s", dom, reason)
		}
	}

	invalidDomains := []string{
		"",
		"localhost",
		"domain..com",
		"-domain.com",
		"domain-.com",
		"domain.c",
		"domain.123",
		"invalid_underscore.com",
		"domain.com-",
	}

	for _, dom := range invalidDomains {
		valid, _ := ValidateDomain(dom)
		if valid {
			t.Errorf("ValidateDomain(%q) expected invalid, got true", dom)
		}
	}
}
