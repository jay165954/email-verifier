# Phase 21: API Key Management & Hashed Verification

## Objectives
Implement enterprise-grade API key lifecycle management:
1. Cryptographic Key Engine (`pkg/apikeys`):
   - Secure generation of `vfy_live_<random_bytes>` keys.
   - SHA-256 one-way hashing before any storage or comparison.
   - Show-key-once architecture (raw key discarded immediately after response).
   - Prefix extraction (`vfy_live_...`) for identification without secrecy compromise.
   - Scopes validation (`verify:single`, `verify:bulk`, `domains:read`).
   - Optional expiration support (`expires_at`).
   - Revocation & seamless key rotation.
2. Hashed Key Authentication & Middleware:
   - Dual authentication middleware supporting both Supabase JWT and Hashed API Keys (`X-API-Key` or `Authorization: Bearer vfy_...`).
   - Per-key token bucket rate limiting.
   - Scope enforcement on protected endpoints.
   - Safe audit usage logging with zero secrets.
3. API Endpoints (`/api/v1/keys`):
   - `POST /api/v1/keys` (Create API key)
   - `GET /api/v1/keys` (List key metadata)
   - `POST /api/v1/keys/{id}/revoke` (Revoke key)
   - `POST /api/v1/keys/{id}/rotate` (Rotate key)
4. Comprehensive Unit & Concurrency Tests (`pkg/apikeys` & `internal/api`).
5. Frontend UI Integration (`frontend/app/(dashboard)/api/page.tsx` & `frontend/lib/api.ts`).
6. Developer Documentation (`docs/API_DOCUMENTATION.md`).

## Tasks
- [x] 1. Backend models & types: `backend/pkg/apikeys/types.go`
- [x] 2. Backend key store & cryptographic engine: `backend/pkg/apikeys/store.go` and `backend/pkg/apikeys/service.go`
- [x] 3. Unit tests: `backend/pkg/apikeys/service_test.go` (7/7 tests pass)
- [x] 4. Authentication Middleware update: Dual auth via JWT and Hashed API Key with rate limiting and secret-free audit logging in `backend/internal/middleware/auth.go`
- [x] 5. API Handlers: `backend/internal/api/apikeys.go` and route registrations in `router.go`
- [x] 6. API Integration tests: `backend/internal/api/apikeys_test.go` (4/4 tests pass)
- [x] 7. Frontend API client & types: Updated `frontend/lib/types.ts` and `frontend/lib/api.ts`
- [x] 8. Frontend UI: Upgraded `frontend/app/(dashboard)/api/page.tsx` with live key listing, creation modal with scopes & expiration, show-key-once modal, rotation, revocation, and code snippets
- [x] 9. Complete API Documentation: Created `docs/API_DOCUMENTATION.md` covering Authorization, Endpoints, Formats, Errors, Rate Limits, and Key Lifecycle
- [x] 10. Ralph Loop Verification & CodeRabbit Security audit: `go test ./...` 100% PASS and `tsc --noEmit` 0 errors.

## Status: COMPLETE
