package verifier

import (
	"net/mail"
	"regexp"
	"strings"
)

var (
	// RFC 5322 compliant regex for common address parsing
	atomRegex = regexp.MustCompile(`^[a-zA-Z0-9!#$%&'*+/=?^_` + "`" + `{|}~-]+$`)
)

// ValidateSyntax performs strict RFC 5321/5322 syntax validation on an email address
func ValidateSyntax(email string) (bool, string) {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return false, "email cannot be empty"
	}

	// 1. Length constraints (RFC 5321)
	if len(trimmed) > 254 {
		return false, "email exceeds maximum length of 254 characters"
	}

	// 2. Parse using standard library mail.ParseAddress
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return false, "invalid email address formatting"
	}

	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return false, "email must contain exactly one '@' character"
	}

	local := parts[0]
	domain := parts[1]

	// 3. Local part length constraints
	if len(local) == 0 {
		return false, "local part cannot be empty"
	}
	if len(local) > 64 {
		return false, "local part exceeds maximum length of 64 characters"
	}

	// 4. Dot constraints in local part
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") {
		return false, "local part cannot start or end with a period"
	}
	if strings.Contains(local, "..") {
		return false, "local part cannot contain consecutive periods"
	}

	// 5. Verify local part characters if not quoted
	if !strings.HasPrefix(local, `"`) || !strings.HasSuffix(local, `"`) {
		localSegments := strings.Split(local, ".")
		for _, seg := range localSegments {
			if !atomRegex.MatchString(seg) {
				return false, "local part contains invalid characters"
			}
		}
	}

	// 6. Domain part length constraints
	if len(domain) == 0 {
		return false, "domain cannot be empty"
	}
	if len(domain) > 255 {
		return false, "domain exceeds maximum length of 255 characters"
	}

	// 7. Domain dot and segment constraints
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return false, "domain cannot start or end with a period"
	}
	if strings.Contains(domain, "..") {
		return false, "domain cannot contain consecutive periods"
	}

	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false, "domain must include a top-level domain (TLD)"
	}

	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return false, "domain label must be between 1 and 63 characters"
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false, "domain label cannot start or end with a hyphen"
		}
	}

	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false, "top-level domain must be at least 2 characters long"
	}

	return true, ""
}
