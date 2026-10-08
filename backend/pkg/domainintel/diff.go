package domainintel

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func generateChangeID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// DetectChanges compares previous and current domain intelligence reports and extracts discrete historical change events
func DetectChanges(oldReport, newReport *DomainIntelligenceReport) []DomainChange {
	if oldReport == nil || newReport == nil {
		return nil
	}

	var changes []DomainChange
	now := time.Now().UTC()
	domain := newReport.Domain

	// 1. Mail Provider Migration
	if oldReport.MailProvider != "" && newReport.MailProvider != "" && oldReport.MailProvider != newReport.MailProvider {
		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "provider_changed",
			FieldName:   "mail_provider",
			OldValue:    oldReport.MailProvider,
			NewValue:    newReport.MailProvider,
			Description: fmt.Sprintf("Mail hosting infrastructure migrated from %s to %s", oldReport.MailProvider, newReport.MailProvider),
			DetectedAt:  now,
		})
	}

	// 2. Primary MX Host Change
	if oldReport.MX.PrimaryHost != newReport.MX.PrimaryHost {
		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "mx_changed",
			FieldName:   "primary_mx",
			OldValue:    oldReport.MX.PrimaryHost,
			NewValue:    newReport.MX.PrimaryHost,
			Description: fmt.Sprintf("Primary MX exchanger updated from '%s' to '%s'", oldReport.MX.PrimaryHost, newReport.MX.PrimaryHost),
			DetectedAt:  now,
		})
	}

	// 3. SPF Configuration Update
	if oldReport.SPF.Present != newReport.SPF.Present || oldReport.SPF.Status != newReport.SPF.Status || oldReport.SPF.RawRecord != newReport.SPF.RawRecord {
		desc := fmt.Sprintf("SPF policy status changed from %s to %s", oldReport.SPF.Status, newReport.SPF.Status)
		if !oldReport.SPF.Present && newReport.SPF.Present {
			desc = "New SPF TXT record published: " + newReport.SPF.RawRecord
		} else if oldReport.SPF.Present && !newReport.SPF.Present {
			desc = "SPF record was removed from DNS"
		}

		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "spf_updated",
			FieldName:   "spf_status",
			OldValue:    oldReport.SPF.Status,
			NewValue:    newReport.SPF.Status,
			Description: desc,
			DetectedAt:  now,
		})
	}

	// 4. DMARC Policy Transition
	if oldReport.DMARC.Present != newReport.DMARC.Present || oldReport.DMARC.Policy != newReport.DMARC.Policy || oldReport.DMARC.Status != newReport.DMARC.Status {
		desc := fmt.Sprintf("DMARC policy updated from 'p=%s' to 'p=%s'", oldReport.DMARC.Policy, newReport.DMARC.Policy)
		if !oldReport.DMARC.Present && newReport.DMARC.Present {
			desc = fmt.Sprintf("DMARC record published with policy 'p=%s'", newReport.DMARC.Policy)
		} else if oldReport.DMARC.Present && !newReport.DMARC.Present {
			desc = "DMARC record was removed from DNS"
		}

		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "dmarc_policy_changed",
			FieldName:   "dmarc_policy",
			OldValue:    oldReport.DMARC.Policy,
			NewValue:    newReport.DMARC.Policy,
			Description: desc,
			DetectedAt:  now,
		})
	}

	// 5. DNS Availability Change
	if oldReport.DNS.Resolves != newReport.DNS.Resolves {
		oldRes := "Resolving"
		if !oldReport.DNS.Resolves {
			oldRes = "Unresolvable"
		}
		newRes := "Resolving"
		if !newReport.DNS.Resolves {
			newRes = "Unresolvable"
		}

		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "dns_status_changed",
			FieldName:   "dns_resolves",
			OldValue:    oldRes,
			NewValue:    newRes,
			Description: fmt.Sprintf("DNS resolution status transitioned to %s", newRes),
			DetectedAt:  now,
		})
	}

	// 6. Catch-All Policy Change
	if oldReport.CatchAll.Status != newReport.CatchAll.Status && oldReport.CatchAll.Status != "unknown" && newReport.CatchAll.Status != "unknown" {
		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "catch_all_changed",
			FieldName:   "catch_all_status",
			OldValue:    oldReport.CatchAll.Status,
			NewValue:    newReport.CatchAll.Status,
			Description: fmt.Sprintf("Catch-all behavior transitioned from %s to %s", oldReport.CatchAll.Status, newReport.CatchAll.Status),
			DetectedAt:  now,
		})
	}

	// 7. Significant Health Score Fluctuation (>= 5 points)
	diff := newReport.Health.Score - oldReport.Health.Score
	if diff >= 5 || diff <= -5 {
		prefix := "+"
		if diff < 0 {
			prefix = ""
		}
		changes = append(changes, DomainChange{
			ID:          generateChangeID(),
			Domain:      domain,
			ChangeType:  "health_score_changed",
			FieldName:   "health_score",
			OldValue:    fmt.Sprintf("%d (%s)", oldReport.Health.Score, oldReport.Health.Grade),
			NewValue:    fmt.Sprintf("%d (%s)", newReport.Health.Score, newReport.Health.Grade),
			Description: fmt.Sprintf("Domain health score adjusted by %s%d points (now %d/100, Grade %s)", prefix, diff, newReport.Health.Score, newReport.Health.Grade),
			DetectedAt:  now,
		})
	}

	return changes
}

// AppendChanges prepends newly detected changes to historical changes, capping at maxItems
func AppendChanges(existing []DomainChange, newChanges []DomainChange, maxItems int) []DomainChange {
	if maxItems <= 0 {
		maxItems = 50
	}
	combined := append(newChanges, existing...)
	if len(combined) > maxItems {
		return combined[:maxItems]
	}
	return combined
}

// FormatRecentChangeSummary provides a human-friendly single sentence
func FormatRecentChangeSummary(c DomainChange) string {
	return strings.TrimSpace(c.Description)
}
