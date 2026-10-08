# Phase 22: Developer API Endpoints & OpenAPI Documentation

## Objectives
Implement clean, standard developer API endpoints and OpenAPI 3.1.0 specifications:
1. Standard Developer Routes:
   - `POST /api/v1/verify` (Single email verification)
   - `POST /api/v1/bulk` (Batch email verification via JSON or CSV)
   - `GET /api/v1/results/:id` (Get verification result by ID)
   - `GET /api/v1/jobs/:id` (Get bulk verification job progress and status by ID)
   - `GET /api/v1/credits` (Get user's available credits and usage metrics)
2. Developer Quality Standards:
   - Consistent JSON envelope with `request_id`, status, and data
   - Authentication via `Authorization: Bearer API_KEY` or `X-API-Key: API_KEY`
   - Detailed machine-readable error codes (`INVALID_EMAIL`, `VALIDATION_ERROR`, `INSUFFICIENT_CREDITS`, `RATE_LIMIT_EXCEEDED`, `NOT_FOUND`, `UNAUTHORIZED`)
   - Structured field-level validation errors (`errors: [{ field, message, code }]`)
   - Pagination metadata on collection endpoints (`page`, `limit`, `total`, `total_pages`, `has_more`)
   - Standard Rate Limiting headers (`X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`)
   - Safe data isolation: internal database columns (password hashes, raw IDs, Supabase service roles) strictly hidden
3. OpenAPI Documentation:
   - `docs/openapi.yaml` and `docs/openapi.json`
   - Served via `/openapi.json` and `/docs` interactive endpoint.
4. Comprehensive test verification and audit.

## Tasks
- [x] 1. Update response and error models: `internal/models/response.go` with `Code`, `Errors`, and `PaginationMeta`.
- [x] 2. Update middleware: `internal/middleware/errors.go` and `ratelimit.go` to inject rate limit headers and structured validation errors.
- [x] 3. Implement developer routes & handlers in `internal/api/developer.go` and wire into `router.go`.
- [x] 4. Developer endpoints integration tests: `internal/api/developer_test.go` (All tests PASS).
- [x] 5. Generate complete OpenAPI 3.1.0 documentation: `docs/openapi.yaml` and `docs/openapi.json`, plus `/openapi.json` and `/docs` interactive endpoint.
- [x] 6. Ralph Loop Verification (`go test ./...` PASS across 19 packages, `next build` PASS across 20 routes, `bin/api.exe` binary built cleanly).
