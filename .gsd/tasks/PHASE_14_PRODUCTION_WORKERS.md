# Phase 14: Production-Style Go Workers

## Objective
Implement resilient, production-ready Go background workers for email verification with Redis consumption, full 13-stage verification pipeline execution, per-domain concurrency limits, Supabase/database result persistence, crash recovery/reaper, job acknowledgement, exponential backoff retries, dead-letter handling, and structured logging.

## Worker Flow
```
Redis Queue (jobs:pending)
  ↓
Verification Job Dequeued & Acknowledged (jobs:processing)
  ↓
Per-Domain Concurrency Control (rate limiting per MX host)
  ↓
Full Verification Pipeline (13 stages: syntax, DNS, MX, SMTP, catch-all, risk)
  ↓
Supabase / PostgreSQL Persistence (verification_results & verification_jobs)
  ↓
Job Status & Bulk Telemetry Update (completed / retry_delayed / dead_letter)
```

## Requirements Checklist
- [x] Expose verification engine to `pkg/verifier`:
  - Allow `worker` module to access the full verification engine cleanly without Go internal boundary restrictions
- [x] Implement `DomainLimiter` for per-domain concurrency control:
  - Per-domain semaphores preventing socket flood to major providers (Gmail, Outlook, Yahoo)
- [x] Implement Supabase / DB Result Store in `worker/internal/store`:
  - `SupabaseStore`: persists `SingleVerificationResponse` and updates `verification_jobs`
  - Resilient buffer: ensures results are never lost if Supabase is temporarily unreachable
- [x] Implement Crash Recovery / Zombie Reaper in `worker/internal/consumer`:
  - Detect jobs abandoned by crashed workers (expired heartbeat or processing timeout)
  - Safely recover abandoned jobs back to `jobs:pending`
- [x] Implement Production `Dispatcher` in `worker/internal/consumer`:
  - Configurable worker pool concurrency
  - Per-job execution timeout (`context.WithTimeout`)
  - Exponential backoff retry with jitter
  - Dead-letter queue routing after max attempts
  - Structured JSON logging (`log/slog`) with zero secret leakage
  - Graceful shutdown draining in-flight jobs
  - Duplicate processing prevention
- [x] Wire daemon entrypoint in `worker/cmd/worker/main.go`:
  - Environment variable loader (`REDIS_URL`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `WORKER_CONCURRENCY`, `PER_DOMAIN_CONCURRENCY`)
  - Signal handling for graceful termination
- [x] Comprehensive Worker Tests:
  - Worker lifecycle & pool concurrency
  - Per-domain concurrency throttling
  - Crash recovery & zombie job reaper
  - Retries & exponential backoff
  - Dead-letter handling on max attempts
  - Supabase persistence & offline fallback
  - Graceful shutdown without lost results
- [x] Build & verification check (`go test -v ./...` in both `backend` and `worker`)
