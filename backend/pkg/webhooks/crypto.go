package webhooks

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// GenerateSecret produces a cryptographically secure random signing secret
// format: whsec_<48_hex_chars>
func GenerateSecret() (string, error) {
	b := make([]byte, 24) // 192 bits of entropy
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate random secret: %w", err)
	}
	return "whsec_" + hex.EncodeToString(b), nil
}

// SignPayload generates the HMAC-SHA256 signature header matching industry standard (Stripe/GitHub style):
// t=<timestamp>,v1=<signature>
// Signed input string: <timestamp>.<payloadBytes>
func SignPayload(secret string, timestamp int64, payloadBytes []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	signedPayload := fmt.Sprintf("%d.%s", timestamp, string(payloadBytes))
	mac.Write([]byte(signedPayload))
	sigHex := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%d,v1=%s", timestamp, sigHex)
}

// VerifySignature validates a received signature header against a secret and payload
// Checks for timestamp tolerance (e.g. within 300 seconds) to prevent replay attacks
func VerifySignature(secret string, signatureHeader string, payloadBytes []byte, toleranceSeconds int64) bool {
	if secret == "" || signatureHeader == "" || len(payloadBytes) == 0 {
		return false
	}

	var (
		timestampStr string
		signatures   []string
	)

	items := strings.Split(signatureHeader, ",")
	for _, item := range items {
		parts := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		if key == "t" {
			timestampStr = val
		} else if key == "v1" {
			signatures = append(signatures, val)
		}
	}

	if timestampStr == "" || len(signatures) == 0 {
		return false
	}

	ts, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return false
	}

	// Verify timestamp freshness if tolerance is configured (> 0)
	if toleranceSeconds > 0 {
		now := time.Now().Unix()
		diff := int64(math.Abs(float64(now - ts)))
		if diff > toleranceSeconds {
			return false // Timestamp expired (possible replay attack)
		}
	}

	// Compute expected signature
	mac := hmac.New(sha256.New, []byte(secret))
	signedPayload := fmt.Sprintf("%d.%s", ts, string(payloadBytes))
	mac.Write([]byte(signedPayload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))

	for _, sig := range signatures {
		if hmac.Equal([]byte(sig), []byte(expectedSig)) {
			return true
		}
	}

	return false
}

// GenerateEventID produces a unique event ID for idempotency: evt_<uuid>
func GenerateEventID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("evt_%08x%04x%04x%04x%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// GenerateWebhookID produces a unique webhook endpoint ID: whk_<uuid>
func GenerateWebhookID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("whk_%08x%04x%04x%04x%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// GenerateDeliveryID produces a unique delivery attempt ID: dlv_<uuid>
func GenerateDeliveryID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("dlv_%08x%04x%04x%04x%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
