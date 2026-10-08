package verifier

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// CatchAllVerdict represents the three explicit catch-all states
type CatchAllVerdict string

const (
	CatchAllTrue    CatchAllVerdict = "true"
	CatchAllFalse   CatchAllVerdict = "false"
	CatchAllUnknown CatchAllVerdict = "unknown"
)

// CatchAllResult encapsulates the full diagnostic verdict and evidence
type CatchAllResult struct {
	Verdict    CatchAllVerdict   `json:"verdict"`     // "true", "false", "unknown"
	IsCatchAll bool              `json:"is_catch_all"` // true ONLY when Verdict == CatchAllTrue
	Evidence   string            `json:"evidence"`
	ProbeEmail string            `json:"probe_email,omitempty"`
	ProbeCode  int               `json:"probe_code,omitempty"`
	Check      VerificationCheck `json:"check"`
}

// DetectCatchAllDomain executes the 5-step catch-all evaluation workflow for a domain:
// 1. Verify MX
// 2. Generate a safe randomized test mailbox
// 3. Perform controlled SMTP verification
// 4. Compare response behavior
// 5. Determine whether the domain appears catch-all (true, false, unknown)
func DetectCatchAllDomain(ctx context.Context, dnsResolver DNSResolver, prober SMTPProber, domain, fromEmail string) CatchAllResult {
	start := time.Now()
	cleanDomain := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))

	// Step 1: Verify MX records for domain
	mxRecords, err := ResolveMailExchangers(ctx, dnsResolver, cleanDomain)
	if err != nil || len(mxRecords) == 0 {
		duration := float64(time.Since(start).Microseconds()) / 1000.0
		evidence := "Cannot verify catch-all status: no valid MX records found for domain"
		if err != nil {
			evidence = fmt.Sprintf("MX lookup failed: %v", err)
		}
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}
	}

	primaryMX := mxRecords[0].Host
	return DetectCatchAllWithHost(ctx, prober, primaryMX, 25, cleanDomain, fromEmail)
}

// DetectCatchAllWithHost evaluates catch-all status against a known MX host
func DetectCatchAllWithHost(ctx context.Context, prober SMTPProber, host string, port int, domain, fromEmail string) CatchAllResult {
	start := time.Now()
	cleanDomain := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))

	// Step 2: Generate a safe randomized test mailbox with high entropy
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	randomLocal := "verify_probe_" + hex.EncodeToString(b)
	probeEmail := fmt.Sprintf("%s@%s", randomLocal, cleanDomain)

	if prober == nil {
		duration := float64(time.Since(start).Microseconds()) / 1000.0
		evidence := "SMTP prober unconfigured: catch-all status unknown"
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}
	}

	// Step 3: Perform controlled SMTP verification with timeouts and rate limits
	resp, err := prober.ProbeMailbox(ctx, host, port, fromEmail, probeEmail)
	duration := float64(time.Since(start).Microseconds()) / 1000.0

	// Step 4: Compare response behavior
	if err != nil {
		evidence := fmt.Sprintf("SMTP probe connection failed: %v (catch-all unknown)", err)
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}
	}

	if resp == nil {
		evidence := "Nil SMTP response received (catch-all unknown)"
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}
	}

	// Step 5: Determine whether domain appears catch-all (Never mark true on insufficient evidence)
	switch {
	// Inconclusive conditions: timeouts, greylisting, blocks, rate limits, TLS issues
	case resp.Inconclusive || resp.Blocked || resp.Greylisted || resp.RateLimited || resp.TLSFailed:
		reasonText := "inconclusive response"
		if resp.Greylisted {
			reasonText = "server greylisting active"
		} else if resp.RateLimited {
			reasonText = "server rate limit / 421 busy"
		} else if resp.Blocked {
			reasonText = "connection blocked / timed out"
		} else if resp.TLSFailed {
			reasonText = "TLS handshake failed"
		}

		evidence := fmt.Sprintf("Insufficient evidence: %s (code %d: %s). Catch-all cannot be definitively confirmed.", reasonText, resp.Code, resp.Message)
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			ProbeCode:  resp.Code,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}

	// Server explicitly accepted randomized address -> Catch-All True
	case resp.Deliverable && (resp.Code == 250 || resp.Code == 251):
		evidence := fmt.Sprintf("Server accepted randomized test mailbox (%s) with code %d: domain is configured as catch-all.", probeEmail, resp.Code)
		return CatchAllResult{
			Verdict:    CatchAllTrue,
			IsCatchAll: true,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			ProbeCode:  resp.Code,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false, // Flagged because catch-all poses delivery risk
				Status:     "warning",
				Details:    evidence,
				DurationMs: duration,
			},
		}

	// Server explicitly rejected randomized address -> Catch-All False
	case resp.Rejected || (resp.Code >= 550 && resp.Code <= 554):
		evidence := fmt.Sprintf("Server rejected randomized test mailbox with code %d (%s): domain enforces individual mailbox verification.", resp.Code, resp.Message)
		return CatchAllResult{
			Verdict:    CatchAllFalse,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			ProbeCode:  resp.Code,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     true,
				Status:     "passed",
				Details:    evidence,
				DurationMs: duration,
			},
		}

	default:
		evidence := fmt.Sprintf("Non-conclusive response code %d (%s). Catch-all unknown.", resp.Code, resp.Message)
		return CatchAllResult{
			Verdict:    CatchAllUnknown,
			IsCatchAll: false,
			Evidence:   evidence,
			ProbeEmail: probeEmail,
			ProbeCode:  resp.Code,
			Check: VerificationCheck{
				Name:       "catch_all",
				Passed:     false,
				Status:     "unknown",
				Details:    evidence,
				DurationMs: duration,
			},
		}
	}
}

// DetectCatchAll provides backward compatibility returning (isCatchAll, error)
func DetectCatchAll(ctx context.Context, prober SMTPProber, host string, port int, domain, fromEmail string) (bool, error) {
	result := DetectCatchAllWithHost(ctx, prober, host, port, domain, fromEmail)
	return result.IsCatchAll, nil
}
