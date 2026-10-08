# System Architecture Specification

## 1. High-Level Architecture Overview

This platform is a production-grade, distributed Email Verification and Email Intelligence SaaS. The system is designed for high-throughput batch verification, sub-second single verification, resilience against mail-server rate limits, and zero tolerance for data loss or credential leaks.

### 1.1 Architecture Topology Diagram

```mermaid
flowchart TD
    subgraph ClientLayer ["Client & Edge Layer"]
        U["End User / Browser / API Client"] -->|HTTPS| CF["Cloudflare (WAF, DDoS, Edge DNS, SSL)"]
        CF -->|Static Assets & SSR UI| VERCEL["Next.js Frontend on Vercel (/frontend)"]
        CF -->|API Requests /api/*| ALB["AWS EC2 / Reverse Proxy (Caddy/Nginx)"]
    end

    subgraph APILayer ["Backend API Layer (AWS EC2 - /backend)"]
        ALB --> GO_API["Go REST API Service"]
        GO_API -->|Auth Verification| SUPA_AUTH["Supabase Auth"]
        GO_API -->|CRUD & Quotas| SUPA_DB[("Supabase PostgreSQL (/database)")]
        GO_API -->|Enqueue Bulk Jobs| REDIS_Q[("Redis Job Queue")]
        GO_API -->|Presigned URLs| S3_BUCKET[("AWS S3 Storage")]
        GO_API -->|Structured Telemetry| CW["AWS CloudWatch"]
    end

    subgraph WorkerLayer ["Async Verification Pipeline (AWS EC2 - /worker)"]
        REDIS_Q -->|Fetch Job Batches| GO_WORKERS["Go Verification Workers"]
        GO_WORKERS -->|Read CSV / Stream Records| S3_BUCKET
        GO_WORKERS -->|Core Engine Checks| ENGINE["Verification Engine"]
        
        subgraph EngineChecks ["Verification Engine Protocols"]
            ENGINE --> DNS_MX["DNS / MX / SPF / DMARC Resolver"]
            ENGINE --> SMTP_MGR["Controlled SMTP State Machine"]
            ENGINE --> RISK["Heuristics & Risk Scoring Engine"]
        end

        SMTP_MGR -->|Port 25 Controlled Ping| MAIL_SERVERS["External Mail Servers (Internet)"]
        DNS_MX -->|DNS Lookups| DNS_SERVERS["Upstream DNS Resolvers"]

        GO_WORKERS -->|Write Enriched Results CSV| S3_BUCKET
        GO_WORKERS -->|Update Job Status & History| SUPA_DB
        GO_WORKERS -->|Audit & Error Logs| CW
    end

    subgraph FeedbackLayer ["Results & Presentation"]
        SUPA_DB -->|Real-time Events / Polling| GO_API
        GO_API -->|Job Status & Presigned Download| VERCEL
        VERCEL -->|Render Dashboard / Download Results| U
    end
```

---

## 2. End-to-End Execution Flow

### 2.1 Single Email Verification Flow (Synchronous)
1. **Request:** User submits an email address via Frontend UI or direct REST API (`POST /api/v1/verify`).
2. **Auth & Rate Limiting:** The Go API validates the Bearer token (Supabase JWT) or hashed API Key (`SHA-256`), checking credit balances in PostgreSQL.
3. **Execution:** The Go API calls the internal `VerificationEngine`:
   - **Syntax:** RFC 5322 regex and grammar check.
   - **Domain & DNS:** Checks domain format, resolves MX/A records, and validates SPF/DMARC.
   - **Disposable & Role:** Checks against high-speed in-memory sets.
   - **Controlled SMTP Handshake:** Opens socket on Port 25, sends `HELO/EHLO`, `MAIL FROM`, and `RCPT TO` to the primary MX server with strict timeouts.
   - **Catch-All Probe:** Tests a randomized non-existent mailbox to detect catch-all policies.
   - **Risk Scoring:** Calculates a weighted deliverability score (0–100%) and categorizes as `VALID`, `RISKY`, `INVALID`, or `UNKNOWN`.
4. **Credit Deduction & Audit:** Deducts 1 credit via an atomic PostgreSQL transaction and appends an audit log.
5. **Response:** Returns the structured JSON verification outcome to the client within < 1.5 seconds.

### 2.2 Bulk Verification Flow (Asynchronous)
1. **File Upload Preparation:** Client requests a secure upload token (`POST /api/v1/jobs/upload-url`). API issues an AWS S3 presigned PUT URL with a 15-minute TTL.
2. **Direct Upload:** Client uploads the CSV/XLSX file directly to `s3://${AWS_S3_BUCKET}/uploads/{job_id}/source.csv`.
3. **Job Creation:** Client notifies API (`POST /api/v1/jobs/start`) with `job_id`, column mapping, and options. API inspects S3 object metadata, validates estimated credits, reserves credits in PostgreSQL, and enqueues a `VerificationJobPayload` into Redis.
4. **Worker Ingestion:** A Go Worker claims the job from the Redis queue using reliable stream processing (`XREADGROUP` / `BRPOPLPUSH`), transitions status to `PROCESSING` in PostgreSQL, and streams rows from S3.
5. **Batched Execution:** Worker chunks email rows into micro-batches, grouping by destination MX domain to enforce per-domain concurrency limits.
6. **Result Assembly & S3 Export:** Worker streams verified rows, attaches diagnostic fields, and writes the output file to `s3://${AWS_S3_BUCKET}/results/{job_id}/verified.csv`.
7. **Completion & Notification:** Worker updates PostgreSQL with final counts (total, valid, risky, invalid, unknown), marks job `COMPLETED`, releases any unused reserved credits, and dispatches a webhook if configured.
8. **Download:** Frontend polls or receives WebSocket/SSE event, requests a presigned download URL (`GET /api/v1/jobs/{job_id}/download`), and streams the file securely from S3.

---

## 3. Strict Component Boundaries & Responsibilities

```
┌────────────────────────────────────────────────────────────────────────┐
│                        FRONTEND (/frontend - Next.js)                  │
│ - Presentation, UI state, form interactions, charts                    │
│ - Supabase Client Auth (anon key only)                                 │
│ - Consumes Go REST API; NEVER connects to Redis, S3 directly, or DB    │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │ HTTPS (Bearer JWT / API Key)
┌───────────────────────────────────▼────────────────────────────────────┐
│                       BACKEND (/backend - Go on AWS EC2)               │
│ - Authentication & Authorization middleware (JWT & Hashed API Keys)    │
│ - Rate limiting, input validation, credit balance pre-checks           │
│ - S3 Presigned URL generator for client uploads/downloads              │
│ - Redis Job Producer (enqueues bulk jobs)                              │
│ - Direct synchronous verification for single requests                  │
└──────────────┬────────────────────┬────────────────────┬───────────────┘
               │                    │                    │
    SQL (pgx)  │       Job Payload  │         Metrics    │
┌──────────────▼─────┐ ┌────────────▼──────┐ ┌───────────▼───────────────┐
│     DATABASE       │ │    REDIS QUEUE    │ │        MONITORING         │
│  (/database - PG)  │ │ - Reliable queues │ │     (AWS CloudWatch)      │
│ - Users & Profiles │ │ - Concurrency sem │ │ - Centralized API logs    │
│ - Hashed API Keys  │ │ - Domain limits   │ │ - Worker telemetry        │
│ - Credit Ledgers   │ │ - Dead-letter Q   │ │ - System alarms / errors  │
│ - Job & Audit Logs │ └────────────┬──────┘ └───────────▲───────────────┘
└────────────────────┘              │                    │
                       Job Consumer │          Telemetry │
┌───────────────────────────────────▼────────────────────┴───────────────┐
│                     WORKER (/worker - Go on AWS EC2)                   │
│ - Decoupled background service (cmd/worker)                            │
│ - Streams input CSV from S3, verifies in parallel                      │
│ - Per-domain rate limiting, backoff, and state machines                │
│ - Streams verified enriched CSV output to S3                           │
│ - Updates Supabase job state, refunds excess credits                   │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │ Raw S3 API
┌───────────────────────────────────▼────────────────────────────────────┐
│                           STORAGE (AWS S3)                             │
│ - Encrypted at rest (SSE-S3 / SSE-KMS)                                 │
│ - /uploads/ (temporary source files, lifecycle rule 7 days)            │
│ - /results/ (verified export files, lifecycle rule 30 days)            │
│ - No public bucket access; access strictly via Presigned URLs          │
└────────────────────────────────────────────────────────────────────────┘
```

---

## 4. Failure Scenarios and Self-Healing Strategies

| Failure Scenario | Impact | Detection Mechanism | Recovery & Mitigation Strategy |
| :--- | :--- | :--- | :--- |
| **Worker Crash / OOM during Bulk Job** | Job stalls halfway through large CSV. | Redis processing timeout / consumer heartbeat expiration in Redis Streams. | Unacknowledged messages are automatically reclaimed by another worker via `XAUTOCLAIM`. Worker resumes from the last committed row index saved in PostgreSQL checkpoints. |
| **Redis Broker Downtime** | Bulk jobs cannot be enqueued or picked up. | API health check failure; Redis client connection timeout. | Circuit breaker opens on API. New single verifications remain operational. Bulk job submissions are queued locally in fallback buffer or cleanly rejected with HTTP 503 and clear retry guidance. Workers enter exponential backoff reconnection. |
| **Supabase Transient Network Drop** | API/Worker unable to query database. | Go `pgxpool` ping failures and error returns. | Connection retry with exponential jitter (3 attempts over 5 seconds). Read-heavy operations use connection pooling; if DB stays unreachable, workers pause batch processing without dropping S3 work in progress. |
| **Mail Server Anti-Abuse (Port 25 block/Drop)** | SMTP handshake hangs or fails. | Socket timeout (strictly set to 5.0 seconds). | The engine cleanly catches timeout, flags `smtp_checked: false` and `reason: "SMTP_CONNECTION_TIMEOUT"`. Result status falls back to explicit **`UNKNOWN`** or **`RISKY`**. Concurrency for that domain is instantly throttled. |
| **SMTP Greylisting / 4xx Temporary Failures** | Mailbox server responds with `450/451 Mailbox temporarily unavailable`. | RFC SMTP reply code parsing (`4xx`). | Engine does NOT mark the address `INVALID`. It tags the record as `RISKY` / `UNKNOWN` with `reason: "GREYLISTED_OR_TEMPORARY_DEFERRED"` and delivers an accurate diagnostic score. |
| **CSV Formula Injection Attack** | Malicious users upload CSVs containing `=CMD\|'`, `+`, `-`, or `@`. | Go CSV parsing and sanitization middleware. | The parser actively sanitizes all string cells. Any cell starting with `=`, `+`, `-`, or `@` is prefixed with a single quote `'` or stripped before export, completely neutralizing execution in Excel/Sheets. |
| **Corrupted / Oversized File Upload** | Invalid headers, multi-gigabyte file causing memory exhaustion. | S3 upload pre-check & streaming chunk validation. | API limits uploads to 50MB (max 500,000 emails per standard batch). Workers stream row-by-row using `bufio.Reader` and `encoding/csv` without buffering the entire file in RAM. Malformed rows are logged to an error report rather than crashing the batch. |
| **Inconclusive Verification** | Domain accepts all mail or drops connections unpredictably. | Catch-all probe match, generic SMTP 250 on random hash. | Returns status **`UNKNOWN`** or **`RISKY`** with detailed flags: `is_catch_all: true`, `deliverability_score: 50`. **Never claims 100% verification accuracy or zero bounce.** |

---

## 5. Security & Boundary Isolation Principles

1. **Zero Secret Leakage:**
   - Supabase `SERVICE_ROLE_KEY`, AWS Access Keys, and Redis credentials exist **only** within AWS EC2 environment variables or AWS Secrets Manager.
   - The Frontend receives only `NEXT_PUBLIC_SUPABASE_URL` and `NEXT_PUBLIC_SUPABASE_ANON_KEY`.
2. **API Key Security:**
   - Raw API keys (`vfy_live_...`) are shown to the user **once** upon creation.
   - The database stores only `key_hash` calculated with `SHA-256`, alongside prefix (`vfy_live_abcd...`) for identification.
3. **Data Retention & Privacy Controls:**
   - Source CSVs in S3 are automatically deleted after 7 days via S3 Bucket Lifecycle Rules.
   - Output CSVs expire after 30 days.
   - Users can trigger an instant purge of verification records and associated files via the Privacy API.
