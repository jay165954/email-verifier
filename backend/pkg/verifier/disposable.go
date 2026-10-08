package verifier

import (
	"strings"
	"sync"
)

// disposableDomains is an in-memory hash set of known disposable / burner email domains
var (
	disposableMu      sync.RWMutex
	disposableDomains = map[string]struct{}{
		"10minutemail.com":      {},
		"10minutemail.net":      {},
		"20minutemail.com":      {},
		"airmail.news":          {},
		"binkmail.com":          {},
		"burnermail.io":         {},
		"crazymailing.com":      {},
		"discard.email":         {},
		"discardmail.com":       {},
		"disposablemail.com":    {},
		"dispostable.com":       {},
		"dropmail.me":           {},
		"emailfake.com":         {},
		"emailondeck.com":       {},
		"fakeinbox.com":         {},
		"fakemailgenerator.com": {},
		"getairmail.com":        {},
		"generator.email":       {},
		"grr.la":                {},
		"guerrillamail.biz":     {},
		"guerrillamail.com":     {},
		"guerrillamail.de":      {},
		"guerrillamail.net":     {},
		"guerrillamail.org":     {},
		"guerrillamailblock.com":{},
		"inboxkitten.com":       {},
		"jetable.org":           {},
		"kasmail.com":           {},
		"mailcatch.com":         {},
		"maildrop.cc":           {},
		"mailinator.com":        {},
		"mailinator.net":        {},
		"mailinator2.com":       {},
		"mohmal.com":            {},
		"mytemp.email":          {},
		"mytempmail.com":        {},
		"nada.ltd":              {},
		"nada.temp":             {},
		"pokemail.net":          {},
		"safetymail.info":       {},
		"sharklasers.com":       {},
		"spam4.me":              {},
		"spambog.com":           {},
		"spambox.us":            {},
		"temp-mail.org":         {},
		"temp-mail.ru":          {},
		"tempail.com":           {},
		"tempinbox.com":         {},
		"tempmail.com":          {},
		"tempmail.net":          {},
		"tempr.email":           {},
		"throwawaymail.com":     {},
		"trash-mail.at":         {},
		"trashmail.com":         {},
		"trashmail.me":          {},
		"trashmail.net":         {},
		"yopmail.com":           {},
		"yopmail.fr":            {},
		"yopmail.net":           {},
	}
)

// IsDisposableDomain tests whether a domain or its parent domain belongs to a burner/temporary email provider
func IsDisposableDomain(domain string) bool {
	cleaned := strings.ToLower(strings.TrimSpace(domain))
	cleaned = strings.TrimSuffix(cleaned, ".")

	disposableMu.RLock()
	defer disposableMu.RUnlock()

	// Direct match
	if _, found := disposableDomains[cleaned]; found {
		return true
	}

	// Subdomain match (e.g. sub.mailinator.com)
	labels := strings.Split(cleaned, ".")
	if len(labels) > 2 {
		parent := strings.Join(labels[len(labels)-2:], ".")
		if _, found := disposableDomains[parent]; found {
			return true
		}
	}

	return false
}

// RegisterDisposableDomain adds domains dynamically to the blocklist
func RegisterDisposableDomain(domains ...string) {
	disposableMu.Lock()
	defer disposableMu.Unlock()
	for _, d := range domains {
		cleaned := strings.ToLower(strings.TrimSpace(d))
		if cleaned != "" {
			disposableDomains[cleaned] = struct{}{}
		}
	}
}
