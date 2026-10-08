# Phase 19: Verification and Domain Change Detection

## Objective
Implement change detection across historical email verifications and domain infrastructure, tracking state transitions (e.g. deliverable → undeliverable, unknown → deliverable, domain MX, SPF, DMARC, provider changes), storing them in `verification_history`, and generating objective, user-friendly explanations without inventing reasons.

## Requirements Breakdown

### 1. State Transitions to Detect
- **Verification Status Changes**:
  - `deliverable` → `undeliverable`
  - `undeliverable` → `deliverable`
  - `unknown` → `deliverable`
  - `unknown` → `undeliverable`
  - (and `risky` transitions)
- **Domain Configuration Changes**:
  - `domain MX change`: Primary or backup MX exchangers modified.
  - `SPF change`: SPF status, record, or mechanism updated.
  - `DMARC change`: DMARC policy (`p=none`, `quarantine`, `reject`) or record updated.
  - `provider change`: Email service provider changed (e.g. Google Workspace → Microsoft 365).

### 2. Explanation Formatting ("Never invent the reason for a change")
- User-friendly multi-line explanation:
  - `"Previous verification: <OldStatus>"`
  - `"Current verification: <NewStatus>"`
  - `"Detected at: <Timestamp>"`
- Factual diagnostics:
  - Factual comparison of SMTP responses, MX hostnames, SPF records, or DMARC tags.
  - Strictly forbidden to invent or speculate reasons (e.g. no "employee left the company" or "domain has spam issues").

### 3. Storage in `verification_history`
- Record historical snapshots and change events linked to user and email/domain.
- Migration `database/migrations/00006_verification_changes_schema.sql`.

### 4. Backend Engine & API
- Package `backend/pkg/changedetect/`:
  - `detector.go`: compares `previous` and `current` verification & domain states, detects transitions, formats standard explanations.
  - Unit tests with table-driven tests for all required transitions.
- Service `backend/internal/services/verification_service.go`:
  - Inject change detector.
  - On reverification or subsequent verification of the same email, look up historical result, run change detection, and persist to `verification_history`.
  - Include `change_detection` in `SingleVerificationResponse`.
- API endpoints:
  - `SingleVerificationResponse` has `change_detection` object.
  - History endpoint returns change indicators.

### 5. Frontend UI
- Display in `VerificationDetailCard`:
  - Dedicated "Verification Change Detected" card/banner when a transition occurred.
  - Prominent display of:
    - `"Previous verification: Deliverable"`
    - `"Current verification: Undeliverable"`
    - `"Detected at: timestamp"`
  - Factual diff badges for status, MX, SPF, DMARC, and Provider.
- Display in `VerificationTable`:
  - Quick badge indicating status shift on reverified emails.

## Verification Checklist
- [x] All required status transitions detected accurately (`deliverable → undeliverable`, `undeliverable → deliverable`, `unknown → deliverable`, `unknown → undeliverable`).
- [x] Domain MX, SPF, DMARC, and provider changes detected and reported factually.
- [x] Required explanation format implemented verbatim.
- [x] Zero fabricated reasons for changes.
- [x] Stored in `verification_history` / change ledger.
- [x] Backend tests passing (`go test ./...`).
- [x] Frontend builds cleanly (`npm run build`) and displays change telemetry.
