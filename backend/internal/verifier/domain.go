package verifier

import (
	"errors"
	"regexp"
	"strings"
)

var (
	tldRegex   = regexp.MustCompile(`^[a-zA-Z]{2,63}$`)
	labelRegex = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
)

// ExtractDomain parses and returns the canonical lowercase domain portion of an email address
func ExtractDomain(email string) (string, error) {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return "", errors.New("empty email address")
	}

	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return "", errors.New("invalid email address format: exactly one '@' required")
	}

	domain := strings.ToLower(strings.TrimSpace(parts[1]))
	domain = strings.TrimSuffix(domain, ".")

	if domain == "" {
		return "", errors.New("domain cannot be empty")
	}

	return domain, nil
}

// ValidateDomain performs structural and RFC compliance checks on a domain name
func ValidateDomain(domain string) (bool, string) {
	trimmed := strings.TrimSpace(strings.ToLower(domain))
	trimmed = strings.TrimSuffix(trimmed, ".")

	if trimmed == "" {
		return false, "domain cannot be empty"
	}

	if len(trimmed) > 253 {
		return false, "domain exceeds maximum allowed length of 253 characters"
	}

	if strings.Contains(trimmed, "_") {
		return false, "domain cannot contain underscore characters"
	}

	labels := strings.Split(trimmed, ".")
	if len(labels) < 2 {
		return false, "domain must contain at least one dot separating labels and TLD"
	}

	for _, label := range labels[:len(labels)-1] {
		if !labelRegex.MatchString(label) {
			return false, "domain label contains invalid characters or misplaced hyphens: " + label
		}
	}

	tld := labels[len(labels)-1]
	if !tldRegex.MatchString(tld) {
		return false, "top-level domain (TLD) must contain only alphabetic characters: " + tld
	}

	return true, ""
}
