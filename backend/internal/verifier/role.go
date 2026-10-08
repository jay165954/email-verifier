package verifier

import (
	"strings"
	"sync"
)

var (
	roleMu      sync.RWMutex
	rolePrefixes = map[string]struct{}{
		"abuse":         {},
		"accounting":    {},
		"admin":         {},
		"administrator": {},
		"all":           {},
		"billing":       {},
		"careers":       {},
		"compliance":    {},
		"contact":       {},
		"contact-us":    {},
		"corp":          {},
		"customer":      {},
		"customerservice": {},
		"dev":           {},
		"developers":    {},
		"editor":        {},
		"engineering":   {},
		"enquiries":     {},
		"everyone":      {},
		"feedback":      {},
		"finance":       {},
		"general":       {},
		"hello":         {},
		"help":          {},
		"helpdesk":      {},
		"hi":            {},
		"hostmaster":    {},
		"hr":            {},
		"info":          {},
		"information":   {},
		"inquiries":     {},
		"invoice":       {},
		"invoices":      {},
		"it":            {},
		"jobs":          {},
		"legal":         {},
		"mail":          {},
		"mailer-daemon": {},
		"marketing":     {},
		"media":         {},
		"news":          {},
		"noc":           {},
		"office":        {},
		"operations":    {},
		"orders":        {},
		"postbox":       {},
		"postmaster":    {},
		"press":         {},
		"privacy":       {},
		"reception":     {},
		"root":          {},
		"sales":         {},
		"security":      {},
		"service":       {},
		"services":      {},
		"staff":         {},
		"support":       {},
		"team":          {},
		"tech":          {},
		"usenet":        {},
		"users":         {},
		"webmaster":     {},
		"welcome":       {},
	}
)

// IsRoleAccount tests whether an email local-part represents a shared or department mailbox
func IsRoleAccount(localPart string) bool {
	cleaned := strings.ToLower(strings.TrimSpace(localPart))

	// Strip sub-addressing / plus tags (e.g. support+urgent -> support)
	if plusIdx := strings.Index(cleaned, "+"); plusIdx != -1 {
		cleaned = cleaned[:plusIdx]
	}

	roleMu.RLock()
	defer roleMu.RUnlock()

	// Direct match
	if _, found := rolePrefixes[cleaned]; found {
		return true
	}

	// Delimiter-separated match (e.g. sales.team, customer-support, it_help)
	for _, delim := range []string{".", "-", "_"} {
		if strings.Contains(cleaned, delim) {
			subParts := strings.Split(cleaned, delim)
			for _, part := range subParts {
				if _, found := rolePrefixes[part]; found {
					return true
				}
			}
		}
	}

	return false
}
