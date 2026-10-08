package verifier

import (
	"errors"
	"strings"
)

var (
	ErrEmptyInput    = errors.New("email cannot be empty")
	ErrMissingAtSign = errors.New("email must contain an '@' delimiter")
	ErrMultipleAt    = errors.New("email cannot contain multiple '@' delimiters")
)

// NormalizeEmail cleans, lowercases, and splits an email address into local and domain parts
func NormalizeEmail(rawEmail string) (normalized string, localPart string, domain string, err error) {
	trimmed := strings.TrimSpace(rawEmail)
	if trimmed == "" {
		return "", "", "", ErrEmptyInput
	}

	parts := strings.Split(trimmed, "@")
	if len(parts) < 2 {
		return "", "", "", ErrMissingAtSign
	}
	if len(parts) > 2 {
		return "", "", "", ErrMultipleAt
	}

	local := strings.TrimSpace(parts[0])
	dom := strings.TrimSpace(parts[1])

	if local == "" || dom == "" {
		return "", "", "", errors.New("local part and domain must both be non-empty")
	}

	// Lowercase for canonical representation
	local = strings.ToLower(local)
	dom = strings.ToLower(dom)

	// Remove trailing dots from domain if any (FQDN canonicalization)
	dom = strings.TrimSuffix(dom, ".")

	normalized = local + "@" + dom
	return normalized, local, dom, nil
}
