# Technical Decisions & Architectural Decision Records (ADRs)

This document records the foundational architectural decisions, technical justifications, trade-offs, and invariants for the Email Verification and Intelligence SaaS platform.

---

## ADR 001: Separation of REST API and Verification Workers

### Context
Bulk email verification files can contain from 10,000 to over 500,000 email addresses. Running bulk verification synchronously inside HTTP request handlers causes HTTP socket timeouts (gateway 504), memory exhaustion (OOM), and starves the server of CPU threads needed for interactive user requests.

### Decision
Decouple the backend into two distinct Go services:
1. **API Service (`/backend`):** Lightweight, stateless REST API handling authentication, input validation, credit checks, job lifecycle triggers, and single-email synchronous verifications (< 1.5s).
2. **Worker Daemon (`/worker`):** Autonomous background consumer that pulls bulk jobs from Redis, throttles connections, and streams results without holding HTTP connections open.

### Consequences
- **Pros:** Scaled independently (workers scale horizontally based on Redis queue depth; API scales based on HTTP traffic). High-volume bulk jobs cannot degrade UI responsiveness.
- **Cons:** Requires a distributed message queue (Redis) and state coordination via PostgreSQL.

---

## ADR 002: Redis for Job Queueing, Rate Limiting & Concurrency Control

### Context
The platform requires a high-throughput queue with fast atomic operations to support:
- Bulk job dispatching with worker crash recovery.
- Per-domain SMTP concurrency rate limiting (e.g., maximum 3 simultaneous socket connections to Google MX servers).
- API client rate limiting.

### Decision
Use **Redis** (leveraging Redis Streams and Hashes):
1. **Redis Streams (`XADD`, `XREADGROUP`, `XACK`, `XAUTOCLAIM`):** Provides at-least-once message delivery, explicit consumer acknowledgment, and automatic reclamation of stalled jobs if a worker container crashes.
2. **Redis Leaky Bucket / Token Bucket:** Enforces per-domain connection throttles across all distributed worker instances.

### Consequences
- **Pros:** Sub-millisecond latency, atomic counters, and native support for distributed locking and reliable streams.
- **Cons:** In-memory store; requires persistence (AOF/RDB) enabled to prevent job loss during restarts.

---

## ADR 003: Supabase PostgreSQL for Core Relational Data & Ledgering

### Context
The platform manages relational entities requiring strict ACID guarantees: user accounts, credits ledger, API key metadata, verification jobs, and audit logs. A failure in credit deduction or job state transition could lead to free service abuse or lost customer records.

### Decision
Use **Supabase PostgreSQL** as the single source of truth for:
- User identity (integrated with Supabase Auth).
- Transactional credit deduction (using PostgreSQL `SELECT ... FOR UPDATE` row-level locks or atomic stored procedures to prevent race conditions).
- Job metadata, verification history, domain intelligence cache, and audit logs.
- Row-Level Security (RLS) policies ensuring users can only read their own verification batches and API keys.

### Consequences
- **Pros:** Strong consistency, ACID compliance for financial/credit transactions, rich SQL indexing, and tight integration with Supabase Auth JWTs.
- **Cons:** Connection pooling must be managed (using PgBouncer or Go `pgxpool`) to prevent connection exhaustion.

---

## ADR 004: Direct S3 Presigned URLs for Bulk CSV Ingestion & Export

### Context
Uploading 50MB–200MB CSV files through the Go API server consumes significant network ingress bandwidth, memory buffers, and EC2 compute cycles.

### Decision
Use **AWS S3 Presigned URLs**:
1. **Upload:** Client requests a presigned `PUT` URL from the API. The browser or client uploads the CSV directly to S3. The API only receives a lightweight job initiation payload containing the S3 object key.
2. **Worker Streaming:** Workers read the CSV using chunked HTTP range requests or S3 `GetObject` streams, processing row-by-row without loading the full file into memory.
3. **Export & Download:** Workers upload the enriched result CSV directly to S3 via multipart streaming. Clients download results directly from S3 using presigned `GET` URLs with a 15-minute expiration.

### Consequences
- **Pros:** Zero file payload passes through API server memory; infinite horizontal file bandwidth handled entirely by AWS S3 infrastructure.
- **Cons:** Requires client-side two-step upload flow (request presigned URL -> upload to S3 -> confirm job start).

---

## ADR 005: Controlled SMTP State Machine & Per-Domain Throttling

### Context
Connecting to mail exchangers (Port 25) without strict concurrency controls leads to immediate IP blacklisting by major providers (Google, Microsoft, Yahoo), triggering Spamhaus or Proofpoint blocks.

### Decision
Implement a **Controlled SMTP State Machine** in Go (`/worker/internal/engine/smtp`):
1. **Strict Concurrency Caps:** Limit simultaneous connections to any single MX domain (default: 3 concurrent sockets per domain).
2. **Strict Timeouts:** 5.0-second socket connect timeout; 3.0-second command timeout.
3. **Graceful Handshake:** Sends `EHLO/HELO` -> `MAIL FROM:<verify@example.com>` -> `RCPT TO:<target@domain.com>` -> `RSET` -> `QUIT`. Never issues the `DATA` command to avoid sending actual email.
4. **Catch-All Probing:** If `RCPT TO` succeeds, a second probe is sent with a randomized alphanumeric address (`probe_9f8a2b@domain.com`). If both accept, the domain is flagged as `CATCH_ALL` (`RISKY`).
5. **Greylisting & 4xx Handling:** 4xx temporary deferral codes are classified as `RISKY / UNKNOWN` (temporary hold), never as `INVALID`.

### Consequences
- **Pros:** Protects EC2 IP reputation, eliminates mailbox spamming, and produces accurate deliverability signals.
- **Cons:** Mail servers behind Secure Email Gateways (Mimecast, Barracuda) may still block port 25 or accept all addresses blindly; the system must gracefully acknowledge this with an `UNKNOWN` status.

---

## ADR 006: Explicit "Unknown" States (Zero False Precision)

### Context
Many low-quality verification tools claim "100% verification accuracy" or "zero bounce guarantee". In reality, email protocol physics make this impossible due to catch-all domains, greylisting, anti-spam honeypots, and firewalls that discard RCPT probes.

### Decision
Adopt the **Zero False Precision** principle:
1. Four explicit verification statuses:
   - **`VALID`:** Syntax valid, MX records active, mailbox explicitly accepted, catch-all probe rejected.
   - **`INVALID`:** Syntax malformed, MX does not exist, disposable burner domain, or mailbox explicitly rejected with `550 User Not Found`.
   - **`RISKY`:** Role-based address (`admin@`, `support@`), catch-all domain, or greylisted server.
   - **`UNKNOWN`:** Mail server unreachable, port 25 blocked by gateway, connection timed out, or anti-spam challenge encountered.
2. **Deliverability Score (0–100%):** A probabilistic health score reflecting bounce risk rather than binary certainty.
3. **No False Marketing Claims:** All UI text, API docs, and error messages strictly prohibit stating "100% accuracy" or "zero bounce".

### Consequences
- **Pros:** Builds enterprise trust, prevents unexpected bounces for marketing teams, and accurately reflects real-world email infrastructure.
- **Cons:** Requires user education on what `UNKNOWN` and `RISKY` mean for their campaigns.

---

## ADR 007: CloudWatch for Centralized Observability & Telemetry

### Context
A distributed system with API servers, queue consumers, and third-party network probes requires unified logging and alerting to diagnose IP blocks, worker stalls, and security incidents.

### Decision
Use **AWS CloudWatch**:
1. **Structured JSON Logs:** Emitted by Go API and Workers with standard attributes (`trace_id`, `user_id`, `job_id`, `domain`, `status_code`, `latency_ms`).
2. **Metrics:** Custom CloudWatch metrics for:
   - `JobsQueued`, `JobsCompleted`, `JobsFailed`.
   - `SMTPConnectLatency`, `SMTPTimeoutCount`, `SMTPGreylistCount`.
   - `CreditsConsumedTotal`.
3. **Alarms:** Automated alerts for:
   - Worker dead-letter queue growth.
   - API error rate (5xx) > 1% over 5 minutes.
   - Unusual spike in SMTP connection timeouts (signaling IP blacklisting).

### Consequences
- **Pros:** Native AWS integration on EC2, centralized log search, and real-time operational alerting.
- **Cons:** Requires CloudWatch IAM role attached to EC2 instances and agent configuration.

---

## ADR 008: Cryptographic API Key Management (SHA-256 Hashing)

### Context
API keys grant access to automated verification and user credit balances. Storing raw API keys in the database poses a major vulnerability in the event of database exposure.

### Decision
Implement **Cryptographic One-Way Hashing for API Keys**:
1. Keys are generated using 32 bytes of cryptographically secure randomness with a recognizable prefix: `vfy_live_[32_char_hex]`.
2. The raw key is returned to the user **only once** at creation time.
3. The database stores only:
   - `key_hash`: `SHA-256(raw_key)`
   - `key_prefix`: First 12 characters (for user identification in the UI)
   - `name`: User-defined label
   - `scopes`: Allowed actions (`verify:single`, `verify:bulk`, `domains:read`)
   - `rate_limit`: Max requests per minute
4. Authentication middleware hashes incoming `X-API-Key` headers with `SHA-256` and looks up the active hash in PostgreSQL.

### Consequences
- **Pros:** Even with full database access, an attacker cannot extract usable API keys.
- **Cons:** Lost keys cannot be recovered; users must regenerate them.
