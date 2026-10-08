package verifier

import (
	"testing"
)

func TestIsDisposableDomain(t *testing.T) {
	tests := []struct {
		domain     string
		disposable bool
	}{
		{"mailinator.com", true},
		{"MAILINATOR.COM", true},
		{"sub.mailinator.com", true},
		{"10minutemail.com", true},
		{"guerrillamail.com", true},
		{"yopmail.com", true},
		{"trashmail.com", true},
		{"temp-mail.org", true},
		{"google.com", false},
		{"gmail.com", false},
		{"outlook.com", false},
		{"company.org", false},
		{"", false},
	}

	for _, tc := range tests {
		result := IsDisposableDomain(tc.domain)
		if result != tc.disposable {
			t.Errorf("IsDisposableDomain(%q) = %v, expected %v", tc.domain, result, tc.disposable)
		}
	}
}

func TestRegisterDisposableDomain(t *testing.T) {
	customDomain := "super-burner-custom-test.xyz"
	if IsDisposableDomain(customDomain) {
		t.Fatalf("expected %s to initially not be disposable", customDomain)
	}

	RegisterDisposableDomain(customDomain)
	if !IsDisposableDomain(customDomain) {
		t.Fatalf("expected %s to be recognized as disposable after registration", customDomain)
	}
}
