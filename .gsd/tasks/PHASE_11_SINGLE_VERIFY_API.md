# Phase 11: Single Email Verification API (POST /api/v1/verify)

## Status: COMPLETED

## Objective
Implement `POST /api/v1/verify` endpoint for single email verification with full authentication, input validation, rate limiting, credit checking, transaction-safe credit deduction, idempotency support, structured errors, database persistence, and comprehensive unit tests.

## Requirements & Implementation Verification
- [x] Analyze codebase, schema, pipeline, models, and middleware
- [x] Define data models (`VerifyRequest`, `SingleVerificationResponse`, `CreditTransaction`, `UserCredits`) in `backend/internal/models/verification.go`
- [x] Implement `VerificationService` in `backend/internal/services/verification_service.go` with atomic credit deduction, transaction tracking, database persistence, and idempotency store
- [x] Implement `VerifyHandler` in `backend/internal/api/verify.go`:
  - [x] Authentication enforcement (401 on unauthenticated)
  - [x] Input validation (400 on malformed JSON, empty/invalid email, CRLF injection, max length 254 chars; 0 credits deducted)
  - [x] Rate limiting (429 on rate limit exceeded; 0 credits deducted)
  - [x] Credit checking (402 on insufficient credits; 0 credits deducted)
  - [x] Transaction-safe credit deduction (atomic balance decrement, transaction record logged)
  - [x] Idempotency support via `Idempotency-Key` / `X-Idempotency-Key` (cached replay returns 200, 0 additional credits deducted)
  - [x] In-flight singleflight lock to prevent duplicate deductions under concurrent requests
  - [x] Pipeline execution (`verifier.Pipeline.Verify`)
  - [x] Database persistence (verification results, verification checks, credit transaction)
  - [x] Complete response schema matching all 13 required fields:
    - `email`, `status`, `score`, `risk_level`, `reason`, `checks`, `domain`, `provider`, `is_disposable`, `is_role`, `is_catch_all`, `verified_at`, `verification_duration`
- [x] Wire `POST /api/v1/verify` into `backend/internal/api/router.go` and `backend/cmd/api/main.go`
- [x] Write unit and integration tests in `backend/internal/api/verify_test.go` and `backend/internal/services/verification_service_test.go`
- [x] 100% tests passing across all packages (`go test -v ./...`) and clean build (`go build -v ./...`)
