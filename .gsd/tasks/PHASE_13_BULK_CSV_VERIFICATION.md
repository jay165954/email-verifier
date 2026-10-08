# Phase 13: Bulk CSV Verification Engine

## Objective
Implement asynchronous bulk CSV email verification powered by Redis queue workers, with strict security sanitization (CSV injection prevention, size limits, format validation), email normalization and deduplication, atomic credit reservation, real-time progress tracking, safe cancellation/refunds, and CSV result export.

## Requirements Checklist
- [x] Define bulk job models & DTOs in `backend/pkg/models/bulk.go`:
  - `BulkVerificationJob`: `job_id`, `user_id`, `file_name`, `total_rows`, `processed_rows`, `deliverable_count`, `undeliverable_count`, `risky_count`, `unknown_count`, `status` (`queued`, `processing`, `completed`, `failed`, `cancelled`), `credits_reserved`, `credits_used`, `created_at`, `updated_at`
  - `BulkUploadResponse`, `BulkJobProgress`, `BulkCancelResponse`
- [x] Implement CSV Parser and Sanitizer (`backend/pkg/csvutil/parser.go`):
  - Column auto-detection (find `email` column header or fallback)
  - Normalization and deduplication
  - Size limitation (max 10MB / max 50,000 rows)
  - CSV injection prevention (escape `=, +, -, @, \t, \r` prefixes)
  - Malformed row handling
- [x] Implement `BulkVerificationService` (`backend/internal/services/bulk_service.go`):
  - Credit check and atomic reservation
  - Create job in `queued` status
  - Enqueue individual tasks to Redis queue
  - Track progress and update aggregate counters
  - Job cancellation with credit refund
  - Generate safe sanitized CSV export for download
- [x] Implement HTTP Endpoints in `backend/internal/api/bulk.go`:
  - `POST /api/v1/bulk/verify`: upload & validate CSV, reserve credits, enqueue tasks (returns 202 Accepted)
  - `GET /api/v1/bulk/jobs`: list user's bulk jobs
  - `GET /api/v1/bulk/jobs/{id}`: get job progress & metrics
  - `POST /api/v1/bulk/jobs/{id}/cancel`: cancel job and refund unused credits
  - `GET /api/v1/bulk/jobs/{id}/download`: download verified CSV with anti-injection protections
- [x] Register routes in `backend/internal/api/router.go`
- [x] Integrate background worker batch processing in `worker/internal/consumer/dispatcher.go`
- [x] Connect frontend `frontend/app/(dashboard)/bulk/page.tsx` and `dashboard/page.tsx`
- [x] Write unit & integration tests covering:
  - CSV parsing, column detection, deduplication, invalid row skipping
  - CSV injection escaping
  - Credit reservation and insufficient credit rejection (402)
  - Asynchronous task queuing and worker processing
  - Progress tracking
  - Safe cancellation with partial credit refund
  - CSV download endpoint with correct headers and sanitized output
  - Unauthorized access prevention (user isolation)
- [x] Verify clean builds and passing tests (`go test -v ./...` in both `backend` and `worker`)
