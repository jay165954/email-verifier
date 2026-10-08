package verifier

import (
	"strings"
	"testing"
)

func TestValidateSyntax(t *testing.T) {
	validEmails := []string{
		"simple@example.com",
		"very.common@example.com",
		"disposable.style.email.with+symbol@example.com",
		"other.email-with-hyphen@example.com",
		"fully-qualified-domain@example.co.uk",
		"user.name+tag+sorting@example.com",
		"x@example.com",
		"customer/department=shipping@example.com",
		"!def!xyz%abc@example.com",
		"user@subdomain.example.com",
	}

	for _, email := range validEmails {
		valid, reason := ValidateSyntax(email)
		if !valid {
			t.Errorf("ValidateSyntax(%q) expected valid, got invalid with reason: %s", email, reason)
		}
	}

	invalidEmails := []struct {
		email  string
		reason string
	}{
		{"", "email cannot be empty"},
		{"plainaddress", "missing @"},
		{"@no-local-part.com", "empty local part"},
		{"no-domain@", "empty domain"},
		{"user@.com", "domain starts with dot"},
		{".user@example.com", "local starts with dot"},
		{"user.@example.com", "local ends with dot"},
		{"user..name@example.com", "consecutive dots in local"},
		{"user@example..com", "consecutive dots in domain"},
		{"user@-example.com", "domain starts with hyphen"},
		{"user@example-.com", "domain ends with hyphen"},
		{"user@example", "no TLD"},
		{"user@example.c", "TLD too short"},
		{strings.Repeat("a", 65) + "@example.com", "local part too long"},
		{"user@" + strings.Repeat("a", 250) + ".com", "domain too long"},
	}

	for _, tc := range invalidEmails {
		valid, _ := ValidateSyntax(tc.email)
		if valid {
			t.Errorf("ValidateSyntax(%q) expected invalid (%s), got valid", tc.email, tc.reason)
		}
	}
}
