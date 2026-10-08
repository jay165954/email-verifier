# Webhook Events & Integration Guide

Email Verifier Pro provides real-time HTTP POST webhook notifications when asynchronous verification workflows, bulk jobs, or account events take place.

---

## 1. Webhook Security & HMAC Signatures

### Secret Management
- When creating a webhook endpoint via `POST /api/v1/webhooks`, a cryptographically secure signing secret (`whsec_<48_hex_chars>`) is generated with 192 bits of entropy.
- **Security Policy:** The secret is returned **only once** upon creation or secret rotation (`POST /api/v1/webhooks/:id/rotate`). Secrets are never stored in plain text, never displayed in `GET /api/v1/webhooks` or delivery logs, and never logged to audit trails.

### Signature Header Format
Every webhook delivery contains standard security headers:
- `X-Verifier-Signature`: `t=1728240000,v1=9a8b7c6d5e4f...`
- `X-Verifier-Event-ID`: Unique event identifier (e.g., `evt_7a8b9c...`)
- `X-Verifier-Event`: Name of the event (e.g., `verification.completed`)
- `Idempotency-Key`: Matches `X-Verifier-Event-ID` for deduplication

The signature `v1` is computed using HMAC-SHA256 over `<timestamp>.<raw_json_payload>`:
$$\text{Signature} = \text{HMAC-SHA256}(\text{secret}, \text{timestamp} + "." + \text{payload})$$

---

## 2. Delivery Reliability & Retries

| Feature | Specification |
| :--- | :--- |
| **HTTP Timeout** | 10 seconds per delivery attempt |
| **Max Attempts** | 5 attempts |
| **Exponential Backoff** | Attempt 1: 5s &bull; Attempt 2: 30s &bull; Attempt 3: 2m &bull; Attempt 4: 15m &bull; Attempt 5: 1h |
| **Circuit Breaker** | Automatically disables webhook after 10 consecutive failures |
| **Manual Retry** | Redelivery on demand via `POST /api/v1/webhooks/deliveries/:id/retry` |
| **Idempotency** | Every event contains a persistent `id` for duplicate suppression |

---

## 3. Supported Events & Payload Examples

### Event: `verification.completed`
Fired when a single email verification finishes.
```json
{
  "id": "evt_9a4f8b2c1d0e",
  "event": "verification.completed",
  "timestamp": 1728240000,
  "data": {
    "id": "res_12345678",
    "email": "sarah.connor@cyberdyne.com",
    "status": "deliverable",
    "score": 98,
    "risk_level": "low",
    "reason": "Email address exists and is deliverable",
    "is_deliverable": true,
    "is_risky": false,
    "is_disposable": false,
    "is_role": false,
    "is_catch_all": false,
    "domain": "cyberdyne.com",
    "provider": "Google Workspace",
    "verified_at": "2026-10-06T21:30:00Z",
    "verification_duration": 0.34,
    "freshness": "fresh",
    "is_cached": false
  }
}
```

---

### Event: `bulk.completed`
Fired when a batch/bulk CSV verification job completes.
```json
{
  "id": "evt_3c5d7e9f1a2b",
  "event": "bulk.completed",
  "timestamp": 1728240000,
  "data": {
    "job_id": "job_94a8f102",
    "file_name": "q3_leads.csv",
    "status": "completed",
    "total_emails": 10000,
    "processed_count": 10000,
    "deliverable_count": 8450,
    "undeliverable_count": 1120,
    "risky_count": 310,
    "unknown_count": 120,
    "progress_percent": 100.0,
    "credits_consumed": 10000,
    "credits_refunded": 0,
    "download_url": "https://api.emailverifierpro.com/api/v1/bulk/jobs/job_94a8f102/download"
  }
}
```

---

### Event: `verification.failed`
Fired when a verification operation encounters a fatal engine or syntax error.
```json
{
  "id": "evt_4e6f8a0b2c3d",
  "event": "verification.failed",
  "timestamp": 1728240000,
  "data": {
    "email": "invalid@@syntax..com",
    "error_code": "INVALID_SYNTAX",
    "error_message": "Email address contains consecutive periods or illegal symbols",
    "credits_deducted": 0,
    "failed_at": "2026-10-06T21:30:00Z"
  }
}
```

---

### Event: `domain.changed`
Fired when domain health monitoring detects security or DNS changes (MX server rotation, SPF/DMARC degradation).
```json
{
  "id": "evt_8b0c2d4e6f1a",
  "event": "domain.changed",
  "timestamp": 1728240000,
  "data": {
    "domain": "enterprise-corp.com",
    "previous_status": "healthy",
    "new_status": "warning",
    "changes": [
      {
        "field": "dmarc_record",
        "old_value": "v=DMARC1; p=reject",
        "new_value": "v=DMARC1; p=none",
        "severity": "medium",
        "message": "DMARC policy softened from reject to none"
      }
    ],
    "detected_at": "2026-10-06T21:30:00Z"
  }
}
```

---

### Event: `credits.low`
Fired when credit balance drops below warning threshold.
```json
{
  "id": "evt_1a3b5c7d9e0f",
  "event": "credits.low",
  "timestamp": 1728240000,
  "data": {
    "current_balance": 150,
    "reserved": 50,
    "available": 100,
    "threshold": 500,
    "purchase_url": "https://app.emailverifierpro.com/credits"
  }
}
```

---

## 4. Signature Verification Implementation Examples

### Node.js / Express
```javascript
const crypto = require("crypto");

function verifyWebhook(payloadRawBody, signatureHeader, secret, toleranceSeconds = 300) {
  const parts = signatureHeader.split(",");
  let timestamp, signature;
  
  for (const part of parts) {
    const [key, val] = part.trim().split("=");
    if (key === "t") timestamp = val;
    if (key === "v1") signature = val;
  }
  
  if (!timestamp || !signature) return false;

  // Prevent replay attacks
  const now = Math.floor(Date.now() / 1000);
  if (Math.abs(now - parseInt(timestamp, 10)) > toleranceSeconds) {
    return false;
  }

  const expectedSig = crypto
    .createHmac("sha256", secret)
    .update(`${timestamp}.${payloadRawBody}`)
    .digest("hex");

  return crypto.timingSafeEqual(Buffer.from(signature), Buffer.from(expectedSig));
}
```

### Python
```python
import hmac
import hashlib
import time

def verify_webhook(payload_bytes: bytes, signature_header: str, secret: str, tolerance_seconds: int = 300) -> bool:
    items = dict(item.strip().split("=", 1) for item in signature_header.split(","))
    timestamp = items.get("t")
    received_sig = items.get("v1")

    if not timestamp or not received_sig:
        return False

    # Check replay tolerance
    if abs(time.time() - int(timestamp)) > tolerance_seconds:
        return False

    signed_payload = f"{timestamp}.".encode("utf-8") + payload_bytes
    expected_sig = hmac.new(secret.encode("utf-8"), signed_payload, hashlib.sha256).hexdigest()

    return hmac.compare_digest(received_sig, expected_sig)
```

### Go
```go
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func VerifyWebhookSignature(secret, sigHeader string, payload []byte, toleranceSec int64) bool {
	var timestampStr, receivedSig string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 {
			if kv[0] == "t" {
				timestampStr = kv[1]
			} else if kv[0] == "v1" {
				receivedSig = kv[1]
			}
		}
	}

	ts, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil || math.Abs(float64(time.Now().Unix()-ts)) > float64(toleranceSec) {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.%s", ts, string(payload))))
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(receivedSig), []byte(expected))
}
```
