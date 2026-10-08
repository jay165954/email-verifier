# Email Verifier Pro — Official API Documentation

Welcome to the **Email Verifier Pro Developer API reference**. This guide details authentication, lifecycle management, rate limits, request/response formats, and core endpoints.

---

## 1. Authorization

All requests to the Email Verifier Pro API must be authenticated. Two authentication mechanisms are supported:

### A. API Key Authentication (Recommended for Headless & Server-to-Server)
Provide your raw API key in either the `X-API-Key` HTTP header or the standard `Authorization: Bearer` header:

```http
X-API-Key: vfy_live_9a8b1c2d3e4f5a6b7c8d9e0f...
```
*or*
```http
Authorization: Bearer vfy_live_9a8b1c2d3e4f5a6b7c8d9e0f...
```

#### Zero-Knowledge Hashed Verification
- Email Verifier Pro **never stores raw API keys in plain text**.
- Upon generation, a cryptographic SHA-256 digest is calculated and persisted in the database.
- When an API request is received, the server computes `SHA-256(request.token)` and verifies it against the active index.
- If the key is revoked, expired, or lacks the necessary scope, the request is immediately rejected.

### B. JWT Bearer Token (For Browser Sessions)
Used by the frontend dashboard:
```http
Authorization: Bearer <supabase_jwt_token>
```

---

## 2. API Key Lifecycle Management

```
[Generate Key] ────────► [Display Once] ────────► [Active Usage]
                                                       │
                           ┌───────────────────────────┴───────────────────────────┐
                           ▼                                                       ▼
                    [Rotate Key]                                             [Revoke Key]
             (Old revoked, new generated)                               (Permanently disabled)
```

1. **Creation**:
   - Keys are created with a user-friendly name, optional scopes, and optional expiration period.
   - The raw token is returned **exactly once** in the creation response.
2. **Key Prefix**:
   - The first 12 characters (`vfy_live_9a8b`) serve as the public identifier.
   - Logs and dashboards display only this prefix.
3. **Optional Scopes**:
   - `verify:single`: Authorizes real-time single email verification.
   - `verify:bulk`: Authorizes CSV file upload and batch job management.
   - `domains:read`: Authorizes DNS, MX, SPF, DMARC, and DKIM intelligence queries.
   - `credits:read`: Authorizes balance queries.
4. **Optional Expiration**:
   - Keys can be set to never expire, or expire in 30, 90, or 365 days. Expired keys return `401 Unauthorized`.
5. **Key Rotation**:
   - `POST /api/v1/keys/{id}/rotate` atomically revokes the existing key and generates a replacement token with identical scopes and name.
6. **Key Revocation**:
   - `POST /api/v1/keys/{id}/revoke` immediately disables the key across all cluster instances.

---

## 3. Rate Limits

Email Verifier Pro enforces rate limits using the **Token Bucket algorithm**:

- **Default API Key Limit**: `120 requests/minute` (customizable per key).
- **Burst Capacity**: `30 requests`.
- **Response Headers**:
  - `Retry-After: <seconds>` (included on `429 Too Many Requests`).

When rate limits are exceeded, the API returns:
```json
{
  "success": false,
  "error": "Too Many Requests",
  "message": "Rate limit exceeded for this API key",
  "status": 429,
  "request_id": "req_9f3a1b2c"
}
```

---

## 4. Standard Request & Response Format

### Request Format
- Content-Type: `application/json` (except bulk CSV multipart uploads).
- Charset: `UTF-8`.

### Response Format
All responses share a consistent top-level JSON envelope:

#### Success Response
```json
{
  "success": true,
  "data": { ... },
  "request_id": "0c2b4e8a-1234-5678-9abc-def012345678"
}
```

#### Error Response
```json
{
  "success": false,
  "error": "Bad Request",
  "message": "Detailed human-readable error description",
  "status": 400,
  "request_id": "0c2b4e8a-1234-5678-9abc-def012345678"
}
```

---

## 5. Endpoints Reference

### 5.1 Verification API

#### Single Email Verification
`POST /api/v1/verify`  
*Scope Required: `verify:single`*

**Request Body:**
```json
{
  "email": "alex@company.com"
}
```

**Response (200 OK):**
```json
{
  "success": true,
  "data": {
    "email": "alex@company.com",
    "status": "deliverable",
    "score": 98,
    "risk_level": "low",
    "reason": "Mailbox exists and accepts incoming mail",
    "domain": "company.com",
    "provider": "Google Workspace",
    "is_deliverable": true,
    "is_risky": false,
    "is_disposable": false,
    "is_role": false,
    "is_catch_all": false,
    "freshness": "fresh",
    "freshness_age_days": 0,
    "verified_at": "2026-10-06T12:00:00Z"
  },
  "request_id": "req_abc123"
}
```

---

### 5.2 Bulk Verification API

#### Submit Bulk CSV Job
`POST /api/v1/bulk/verify`  
*Scope Required: `verify:bulk`*  
*Content-Type: `multipart/form-data`*

Upload a CSV file containing an email column. Backend reserves credits atomically based on row count.

#### Retrieve Job Status
`GET /api/v1/bulk/jobs/{id}`  
Returns real-time progress, processed rows, deliverable/undeliverable counts, and job status (`queued`, `processing`, `completed`, `cancelled`).

#### Cancel Bulk Job
`POST /api/v1/bulk/jobs/{id}/cancel`  
Cancels active processing and **automatically refunds all unused reserved credits** back to your balance.

#### Campaign Pre-Flight Analysis
`GET /api/v1/bulk/jobs/{id}/preflight`  
Computes deliverable signals, risk factors, role accounts, stale addresses, and recommendations before launching an email campaign.

---

### 5.3 API Key Management Endpoints

#### List Active Keys
`GET /api/v1/keys`

**Response (200 OK):**
```json
{
  "success": true,
  "data": {
    "keys": [
      {
        "id": "c1f72834-0123-4567-89ab-cdef01234567",
        "name": "Production Server",
        "key_prefix": "vfy_live_9a8b",
        "scopes": ["verify:single", "verify:bulk"],
        "rate_limit_rpm": 120,
        "is_revoked": false,
        "expires_at": null,
        "last_used_at": "2026-10-06T14:32:10Z",
        "created_at": "2026-10-01T09:00:00Z"
      }
    ],
    "total": 1
  }
}
```

#### Generate New API Key
`POST /api/v1/keys`

**Request Body:**
```json
{
  "name": "CI Pipeline Key",
  "scopes": ["verify:single"],
  "expires_in_days": 90,
  "rate_limit_rpm": 240
}
```

**Response (201 Created):**
```json
{
  "success": true,
  "data": {
    "key": {
      "id": "e4a2910b-5678-90ab-cdef-1234567890ab",
      "name": "CI Pipeline Key",
      "key_prefix": "vfy_live_4d2e",
      "scopes": ["verify:single"],
      "rate_limit_rpm": 240,
      "is_revoked": false,
      "expires_at": "2027-01-04T12:00:00Z",
      "created_at": "2026-10-06T12:00:00Z"
    },
    "raw_key": "vfy_live_4d2e8b9a1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d",
    "warning": "Make sure to copy your API key now as you will not be able to see it again."
  }
}
```

#### Revoke API Key
`POST /api/v1/keys/{id}/revoke`

**Response (200 OK):**
```json
{
  "success": true,
  "data": {
    "success": true,
    "message": "API key successfully revoked",
    "key_id": "e4a2910b-5678-90ab-cdef-1234567890ab"
  }
}
```

#### Rotate API Key
`POST /api/v1/keys/{id}/rotate`  
Immediately disables old key and generates a new replacement raw key.

---

### 5.4 Credits & Billing API

#### Get Balance
`GET /api/v1/credits`  
*Scope Required: `credits:read`*

**Response (200 OK):**
```json
{
  "success": true,
  "data": {
    "user_id": "usr_123",
    "balance": 15420,
    "reserved": 500,
    "available": 15420,
    "lifetime_purchased": 25000,
    "lifetime_consumed": 9580,
    "updated_at": "2026-10-06T12:30:00Z"
  }
}
```

#### Transaction Audit Ledger
`GET /api/v1/credits/transactions?limit=20&offset=0`  
Returns immutable audit records of all grants, charges, and refunds.

---

## 6. HTTP Status Codes & Error Handling

| Code | Status | Meaning |
| :--- | :--- | :--- |
| `200` | OK | Request processed successfully |
| `201` | Created | Resource (e.g. API key, Bulk job) created |
| `400` | Bad Request | Invalid JSON body, malformed email, or parameter validation error |
| `401` | Unauthorized | Missing, expired, or invalid API key / JWT |
| `403` | Forbidden | Key lacks the required scope for this endpoint |
| `404` | Not Found | Requested job or resource does not exist |
| `429` | Too Many Requests | Rate limit exceeded. Check `Retry-After` header |
| `500` | Internal Server Error | Server encountered an unexpected issue |

---

## 7. Security Best Practices

1. **Store Keys in Environment Variables**: Never hardcode keys in client-side code, Git commits, or public scripts.
2. **Use Scoped Keys**: Restrict CI/CD pipelines and microservices to only the minimum scopes needed (e.g. `verify:single`).
3. **Rotate Periodically**: Rotate production keys every 90–180 days using the automated rotation endpoint.
4. **Immediate Revocation**: If an API key is accidentally exposed, revoke it immediately via dashboard or API.
