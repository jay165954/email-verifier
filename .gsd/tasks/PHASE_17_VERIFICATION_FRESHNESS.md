# Phase 17: Verification Freshness Tracking & Controlled Reverification

## Objectives
1. Implement configurable verification freshness windows (`fresh`, `aging`, `stale`).
2. Track `verified_at` and compute relative age, freshness states, and explainable staleness warnings.
3. Prevent misleading users by explicitly warning when a verification is aging or stale (not implying that old results are still accurate).
4. Implement smart cache reuse to avoid unnecessary credit deductions when verifying emails that are already fresh (<= 7 days).
5. Allow users to force reverification or reverify stale/aging emails with 1 click.
6. Display freshness clearly across all UI surfaces (table, detail card, single verify, history).

## Deliverables
- [ ] `backend/pkg/freshness/freshness.go`: Freshness calculator, configurable windows (`FreshMaxDays`, `AgingMaxDays`), and warning generators.
- [ ] `backend/pkg/freshness/freshness_test.go`: Unit tests for freshness boundaries (0d, 7d, 8d, 30d, 31d, custom windows).
- [ ] Models update: `models.SingleVerificationResponse` & `models.VerifyRequest` with freshness fields and `force_reverify`.
- [ ] Service update: `DefaultVerificationService` supporting smart caching of fresh records (0 credits deducted) and forced reverification (1 credit deducted).
- [ ] API endpoints:
  - `POST /api/v1/verify` supporting `force_reverify`.
  - `POST /api/v1/verifications/{id}/reverify` for 1-click reverification by record ID.
- [ ] API unit tests: `backend/internal/api/verify_test.go` and `verifications_test.go`.
- [ ] Frontend integration:
  - `frontend/lib/types.ts` & `frontend/lib/api.ts`
  - `frontend/components/verification-table.tsx` with freshness badge, filter, and reverify button.
  - `frontend/components/verification-detail-card.tsx` with freshness badge, staleness alert, and reverify button.
  - `frontend/app/(dashboard)/verify/page.tsx` & `/verify/[id]/page.tsx` with freshness feedback.
- [ ] Full regression tests for Go backend and Next.js frontend build.
