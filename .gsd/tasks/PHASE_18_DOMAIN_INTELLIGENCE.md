# Phase 18: Domain Intelligence & Domain Health Tracking

## Objective
Implement comprehensive domain intelligence for email domains, collecting reliable DNS, MX, SPF, DMARC, discoverable DKIM, and provider signals. Establish a deterministic `domain_health` evaluation model, track historical domain infrastructure changes, and present rich domain health and audit timelines in the UI without claiming unverifiable facts.

## Requirements Breakdown

### 1. Reliable Domain Signal Collection
- **DNS Availability**: A/AAAA record resolution, latency, NXDOMAIN detection.
- **MX Records**: Priority, hostnames, IP address resolution, redundancy validation.
- **MX Provider & Mail Provider**: Map infrastructure to recognized enterprise and public mail hosts (Google Workspace, Microsoft 365, Proton, Zoho, Fastmail, Amazon SES, Mimecast, Proofpoint, Cloudflare, Custom).
- **SPF (Sender Policy Framework)**: Query DNS TXT records for `v=spf1 ...`. Parse mechanisms (`include:`, `ip4:`, `ip6:`, `redirect:`, `all`, `~all`, `-all`, `?all`), determine validity.
- **DMARC (Domain-based Message Authentication)**: Query DNS TXT records at `_dmarc.<domain>`. Parse policy (`p=none`, `p=quarantine`, `p=reject`), percentage (`pct`), reporting tags (`rua`, `ruf`), and enforcement status.
- **Discoverable DKIM Information**: Probe well-known/standard selectors (`google`, `default`, `k1`, `s1`, `selector1`, `s2017`, `mail`, `smtp`). If found, extract key type and public key preview. If not found, explicitly state "Undiscovered on standard selectors" with zero false claims.
- **Domain Verification History**: Aggregate counts of verified emails (total, deliverable, undeliverable, risky, unknown, deliverability rate).
- **Catch-All Likelihood**: Calculated from verification signals (`likely`, `unlikely`, `verified_catch_all`, `unknown`).

### 2. Domain Health Calculation (`domain_health`)
- Score: 0-100 deterministic health score.
  - DNS health: up to 25 pts
  - MX configuration & redundancy: up to 25 pts
  - SPF configuration & strictness: up to 20 pts
  - DMARC enforcement: up to 20 pts (reject/quarantine vs none)
  - DKIM discoverability / auth hygiene: up to 10 pts
  - Deductions for high bounce rate or NXDOMAIN.
- Status: `healthy` (80-100), `degraded` (50-79), `failing` (0-49), `unknown`.

### 3. Historical Change Tracking
- Record `domain_changes` events whenever domain attributes change (MX host changes, provider switch, SPF record updates, DMARC policy transitions, health score fluctuations).
- Fields: `id`, `domain`, `change_type`, `field_name`, `old_value`, `new_value`, `description`, `detected_at`.
- Provide audit trail of recent changes.

### 4. Backend Endpoints & Architecture
- Package `backend/pkg/domainintel/`:
  - `analyzer.go`: queries DNS resolver (MX, TXT for SPF, TXT for DMARC, TXT for standard DKIM selectors).
  - `health.go`: deterministic health score calculation.
  - `diff.go`: compare snapshots and generate discrete `domain_change` events.
  - `types.go`: request/response and entity types.
  - Unit tests with mock DNS resolvers.
- Service `backend/internal/services/domain_service.go`:
  - Domain cache, refresh logic, history tracking, and change recording.
- Handlers in `backend/internal/api/domains.go`:
  - `GET /api/v1/domains/{domain}`
  - `POST /api/v1/domains/{domain}/refresh`
  - `GET /api/v1/domains`
  - Route registration in `backend/internal/api/router.go`.
  - Comprehensive unit/integration tests in `backend/internal/api/domains_test.go`.

### 5. Frontend UI Surfaces
- Display:
  - Domain Health score & status ring
  - Mail Provider badge
  - MX Status & records breakdown table
  - SPF policy, raw record, & mechanism pills
  - DMARC policy (reject/quarantine/none) & alignment status
  - Catch-All likelihood badge
  - Recent historical changes timeline with diff badges
- Dedicated Domain Intelligence view in frontend:
  - Interactive domain intelligence drawer/card in verification detail page (`/verify/[id]` & `/verify`).
  - Domain explorer page `/domains` and `/domains/[domain]`.
  - Navigation link in sidebar.

## Verification Checklist
- [ ] Domain signals collected cleanly without inventing facts.
- [ ] Mock DNS unit test suite covers SPF, DMARC, DKIM, MX, health score calculation, and change detection.
- [ ] Historical changes properly detected and appended when domain records shift.
- [ ] Backend API endpoints tested and verified with `go test ./...`.
- [ ] Frontend builds cleanly with rich UI displaying health, provider, MX, SPF, DMARC, catch-all, and historical changes.
