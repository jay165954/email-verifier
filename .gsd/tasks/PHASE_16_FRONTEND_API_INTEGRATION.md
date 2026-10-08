# Phase 16: Frontend API Integration & UI Real-Time Experience

## Objective
Connect the Next.js frontend to the real Go API backend. Build production-grade, state-of-the-art Single Verification UI, Bulk Verification UI, Verification Results Table, Result Details Page, and History Page with search, filters, sorting, pagination, CSV/JSON export, and comprehensive loading/error/empty state handling.

---

## Deliverables Checklist

### 1. Backend Verification History Endpoints
- [ ] Implement `ListVerifications` and `GetVerificationResult` in `VerificationService`
- [ ] Implement `GET /api/v1/verifications` (with query params: `limit`, `offset`, `search`, `status`)
- [ ] Implement `GET /api/v1/verifications/{id}` (full verification checks and telemetry)
- [ ] Register routes in `backend/internal/api/router.go`
- [ ] Add unit tests for verifications listing and retrieval

### 2. Frontend API Client & Types (`frontend/lib/`)
- [ ] `frontend/lib/types.ts`: Full TypeScript definitions matching Go backend responses:
  - `SingleVerificationResult`, `VerificationCheck`, `BulkJob`, `BulkProgress`, `PresignedDownloadResponse`, `UserProfile`, `APIResponse<T>`
- [ ] `frontend/lib/api.ts`: Centralized, robust API client:
  - `verifyEmail(email)`
  - `getVerifications(params)`
  - `getVerificationById(id)`
  - `uploadBulkCSV(file)`
  - `getBulkJob(id)`
  - `getBulkJobs()`
  - `cancelBulkJob(id)`
  - `getPresignedDownloadURL(id)`
  - `getMe()`
- [ ] `frontend/next.config.mjs`: Rewrites proxy for `/api/v1/:path*` to `http://localhost:8080/api/v1/:path*`

### 3. Single Verification UI (`frontend/app/(dashboard)/verify/page.tsx`)
- [ ] Connects to real API `POST /api/v1/verify`
- [ ] Interactive state:
  - Validates input format before submission
  - Animated multi-stage loading indicator (Syntax -> DNS -> SMTP -> Risk Engine)
- [ ] Rich Result Card:
  - Deliverable, Undeliverable, Risky, Unknown status badge with tailored icons & colors
  - Overall deliverability score (0-100) with visual meter
  - Detailed reason description
  - Attribute pills: Domain, Provider, Disposable (true/false), Role (true/false), Catch-all (true/false)
  - Latency duration (ms) and Freshness timestamp ("Verified Just Now" / relative time)
  - Diagnostic Checks List (Syntax, DNS, MX, SMTP Handshake, Catch-All, Risk Engine)
  - Action buttons: Copy JSON, Export CSV/JSON, Inspect Details, Verify Another
- [ ] States: Loading skeleton, Error message with retry, Empty state

### 4. Verification Results Table (`frontend/components/verification-table.tsx`)
- [ ] Search: filter by email, domain, provider in real-time
- [ ] Filters: Status tabs (All, Deliverable, Undeliverable, Risky, Unknown) + Risk Level
- [ ] Sorting: Email, Status, Score, Date (ascending / descending)
- [ ] Pagination: Configurable rows per page (10, 25, 50), page numbers, prev/next
- [ ] Export: Export current filtered view to CSV or JSON with safe formatting
- [ ] Clickable row / Inspect action linking to Result Details

### 5. Result Details Page (`frontend/app/(dashboard)/verify/[id]/page.tsx`)
- [ ] Dedicated audit page for a specific verification result ID
- [ ] Complete diagnostic breakdown:
  - Deliverability verdict & explanation
  - Risk engine score breakdown
  - Diagnostic check cards with status, latency ms, and diagnostic messages
  - Raw SMTP handshake & provider detection signals
  - Raw JSON inspector with one-click clipboard copy
  - Loading skeleton, Error 404 state, and back navigation

### 6. Bulk Verification UI (`frontend/app/(dashboard)/bulk/page.tsx`)
- [ ] Connect to real API `POST /api/v1/bulk/verify`
- [ ] Drag-and-drop CSV upload + manual list entry
- [ ] Pre-upload client validation (size limit <= 50MB, `.csv` validation)
- [ ] Real-time progress polling `GET /api/v1/bulk/jobs/{id}`:
  - Progress bar with percentage and estimated remaining
  - Real-time counters: Total, Processed, Deliverable, Undeliverable, Risky, Unknown
  - Credits reserved & credits used
- [ ] Download options:
  - Direct CSV download
  - S3 Presigned Download URL (`GET /api/v1/bulk/jobs/{id}/presigned-download`)
- [ ] Cancel job with automatic credit refund
- [ ] Recent Bulk Batches table with status and download links

### 7. History Page (`frontend/app/(dashboard)/history/page.tsx`)
- [ ] Connect to real API for single verifications and bulk batches
- [ ] Tabbed view: "Single Verifications" and "Bulk Batches"
- [ ] Search, status filtering, sorting, pagination, and CSV export
- [ ] Interactive inspection modal and direct link to result details page
- [ ] Comprehensive Loading, Error with retry, and Empty states
