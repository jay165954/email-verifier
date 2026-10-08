# Phase 20: Credit System Implementation

## Objectives
Implement a robust, production-ready credit system with:
1. Two database tables: `credits` and `credit_transactions` (schema, migrations, constraints).
2. Backend core engine (`pkg/credits`):
   - Balance tracking (`balance`, `reserved`, `lifetime_purchased`, `lifetime_consumed`).
   - Transaction safety with concurrency control (prevent race conditions).
   - Atomic credit deduction, reservation, release, and refund.
   - Strict constraint enforcement: zero negative balance (`balance >= 0`).
   - Idempotency & deduplication: prevent double charging with reference IDs.
   - Immutable audit trail in `credit_transactions`.
   - Backend cost calculation for single & bulk verifications (never trust frontend).
   - Package catalog for secure purchases (backend-enforced pricing).
3. Backend API handlers & Router:
   - `GET /api/v1/credits`
   - `GET /api/v1/credits/packages`
   - `GET /api/v1/credits/transactions`
   - `POST /api/v1/credits/estimate` & `POST /api/v1/credits/calculate-bulk`
   - `POST /api/v1/credits/purchase`
4. Integration with existing services:
   - VerificationService and BulkVerificationService unified with the credit engine.
5. Unit tests with comprehensive race condition & concurrency tests.
6. Frontend integration:
   - `frontend/lib/api.ts` credit methods.
   - `frontend/app/(dashboard)/credits/page.tsx` connected to live backend data.

## Tasks
- [x] 1. SQL migration & database schema: Created `database/migrations/00007_credit_transactions_safety.sql` and updated `database/schema.sql` with `metadata JSONB`, `idx_credit_transactions_idempotency` partial unique index, and atomic stored procedures.
- [x] 2. Backend models & types: Created `backend/pkg/credits/types.go` with account models, ledger transaction types, official package catalog, and bulk estimation models.
- [x] 3. Backend credit engine & repository: Created `backend/pkg/credits/store.go` and `backend/pkg/credits/service.go` with striped per-user mutexes, non-negative balance checks, and idempotent deduping.
- [x] 4. Backend unit tests: Created `backend/pkg/credits/service_test.go` (7/7 tests pass including 50-thread concurrent race condition safety).
- [x] 5. Backend HTTP API handlers: Created `backend/internal/api/credits.go` and registered in `backend/internal/api/router.go`.
- [x] 6. Backend API integration tests: Created `backend/internal/api/credits_test.go` (4/4 tests pass).
- [x] 7. Frontend API client & types: Updated `frontend/lib/types.ts` and `frontend/lib/api.ts`.
- [x] 8. Frontend UI: Upgraded `frontend/app/(dashboard)/credits/page.tsx` with live ledger sync, bulk cost calculator, server-validated package purchases, and audit trail.
- [x] 9. Ralph Loop Verification: `go test ./...` 100% PASS and `tsc --noEmit` 0 errors.
- [x] 10. CodeRabbit Quality & Security audit: Verified zero client-trusted credit numbers, zero negative balances, and double-charge prevention.

## Status: COMPLETE
