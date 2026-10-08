# Phase 24: Admin Dashboard

## Original Prompt
> Build the admin dashboard.
>
> Admin-only access.
>
> Pages:
> - /admin
> - /admin/users
> - /admin/jobs
> - /admin/verification
> - /admin/credits
> - /admin/api-usage
> - /admin/logs
> - /admin/system
>
> Metrics:
> - users
> - active users
> - verification volume
> - failed jobs
> - queue depth
> - API usage
> - credit usage
> - system health
>
> Do not expose sensitive user data unnecessarily.
>
> Protect every admin route server-side.

---

## Objective
Build a secure, production-grade Admin Dashboard accessible only to users with `role = "admin"` in the Supabase `users` table.

All admin routes must be:
- Protected at the **Next.js middleware** level (server-side role check)
- Protected at the **Go backend** level (admin-role JWT middleware)
- Never expose raw sensitive fields: `email`, `password_hash`, `supabase_user_id`, `stripe_customer_id`, etc.

---

## Architecture

```
frontend/app/(admin)/
+-- layout.tsx                    # Admin shell layout with sidebar
+-- page.tsx                      # /admin -> Overview Dashboard
+-- users/
|   +-- page.tsx                  # /admin/users -> User Management
+-- jobs/
|   +-- page.tsx                  # /admin/jobs -> Verification Job Queue Monitor
+-- verification/
|   +-- page.tsx                  # /admin/verification -> Global Verification Analytics
+-- credits/
|   +-- page.tsx                  # /admin/credits -> Credit Usage & Transactions
+-- api-usage/
|   +-- page.tsx                  # /admin/api-usage -> API Key Usage Metrics
+-- logs/
|   +-- page.tsx                  # /admin/logs -> Audit Log Viewer
+-- system/
    +-- page.tsx                  # /admin/system -> System Health Monitor
```

---

## Deliverables Checklist

### 1. Middleware - Admin Route Protection
- [ ] Add `/admin` prefix to `PROTECTED_ROUTES` in `frontend/middleware.ts`
- [ ] Add `/admin/:path*` to middleware `config.matcher`
- [ ] Add admin-role check: fetch user role from Supabase session claims or `x-user-role` cookie
- [ ] Redirect non-admin users to `/dashboard` with an `unauthorized=true` query param

### 2. Backend - Admin API Endpoints (`backend/internal/api/admin.go`)
- [ ] Admin JWT middleware: verify `role = "admin"` from JWT claims; return 403 otherwise
- [ ] `GET /api/v1/admin/stats` - platform-wide summary metrics:
  - `total_users`, `active_users_24h`, `total_verifications`, `verifications_24h`
  - `failed_jobs_24h`, `queue_depth`, `total_api_calls_24h`, `total_credits_consumed`
  - `system_health`: redis ping latency, db ping latency, worker heartbeat age
- [ ] `GET /api/v1/admin/users` - paginated user list (safe fields only):
  - `id`, `display_name`, `role`, `credit_balance`, `created_at`, `last_active_at`
  - Query params: `limit`, `offset`, `search`, `role`
  - NEVER return: `email`, `supabase_user_id`, `stripe_customer_id`
- [ ] `GET /api/v1/admin/jobs` - all verification jobs across all users
- [ ] `GET /api/v1/admin/verification` - global verification analytics
- [ ] `GET /api/v1/admin/credits` - platform-wide credit analytics
- [ ] `GET /api/v1/admin/api-usage` - API key usage across platform
- [ ] `GET /api/v1/admin/logs` - audit log viewer (paginated, sanitized)
- [ ] `GET /api/v1/admin/system` - live system health (Redis, DB, Worker, queue depths)
- [ ] Register all routes in `backend/internal/api/router.go` under admin middleware
- [ ] Unit tests for admin middleware and each endpoint

### 3. Frontend API Client (`frontend/lib/api.ts`)
- [ ] `AdminStats` type + `getAdminStats()` -> `GET /api/v1/admin/stats`
- [ ] `AdminUser` type + `getAdminUsers(params)` -> `GET /api/v1/admin/users`
- [ ] `AdminJob` type + `getAdminJobs(params)` -> `GET /api/v1/admin/jobs`
- [ ] `AdminVerificationAnalytics` + `getAdminVerificationAnalytics()` -> `GET /api/v1/admin/verification`
- [ ] `AdminCreditAnalytics` + `getAdminCreditAnalytics()` -> `GET /api/v1/admin/credits`
- [ ] `AdminApiUsage` + `getAdminApiUsage()` -> `GET /api/v1/admin/api-usage`
- [ ] `AuditLog` + `getAdminLogs(params)` -> `GET /api/v1/admin/logs`
- [ ] `SystemHealth` + `getAdminSystemHealth()` -> `GET /api/v1/admin/system`

### 4. Admin Layout (`frontend/app/(admin)/layout.tsx`)
- [ ] Dark-themed sidebar with nav links to all 8 admin pages
- [ ] Admin badge / role indicator in header
- [ ] Active route highlighting
- [ ] Collapsible sidebar for narrow viewports

### 5. /admin - Overview Dashboard
- [ ] 8 KPI cards: Total Users, Active Users (24h), Verifications (24h), Failed Jobs, Queue Depth, API Calls (24h), Credits Consumed, System Status
- [ ] Mini sparkline charts per KPI (last 7 days trend)
- [ ] System Health summary panel (Redis, DB, Worker - green/yellow/red indicators)
- [ ] Top 5 recent failed jobs with quick-inspect link
- [ ] Auto-refresh every 30 seconds

### 6. /admin/users - User Management
- [ ] Paginated table: ID (truncated), Display Name, Role, Credits, Joined, Last Active
- [ ] Search by display name; Filter by role (user / admin)
- [ ] No raw email, no Supabase UID, no payment info visible

### 7. /admin/jobs - Job Queue Monitor
- [ ] Paginated table: Job ID, Status badge, Total/Processed/Failed counts, Created At, Updated At
- [ ] Filter by status: pending, processing, completed, failed, dead_letter
- [ ] Queue depth meter for jobs:pending, jobs:processing, jobs:dead_letter

### 8. /admin/verification - Verification Analytics
- [ ] Volume bar chart: verifications per day (last 30 days)
- [ ] Status donut chart: Deliverable / Undeliverable / Risky / Unknown
- [ ] Top 10 verified domains table; Average deliverability score gauge

### 9. /admin/credits - Credit Analytics
- [ ] Total credits sold, consumed, refunded KPI cards
- [ ] Credit consumption trend (line chart, last 30 days)
- [ ] Top 10 credit consumers (display name + amount, no email)

### 10. /admin/api-usage - API Usage Metrics
- [ ] Total API calls (24h / 7d / 30d) KPI cards; Error rate percentage
- [ ] API call volume trend chart; Top consumers by key prefix (truncated)

### 11. /admin/logs - Audit Log Viewer
- [ ] Paginated log table: Timestamp, Event Type, Metadata summary
- [ ] Filter by event type and date range
- [ ] Expandable row for full metadata JSON (sanitized - no PII)

### 12. /admin/system - System Health Monitor
- [ ] Live ping latency cards: Redis, PostgreSQL, Worker
- [ ] Color-coded: green (< 50ms), yellow (50-200ms), red (> 200ms)
- [ ] Queue depth gauges; Go runtime panel: goroutines, heap alloc, GC pauses
- [ ] Manual refresh button + last-updated timestamp

---

## Security Requirements
- Admin role MUST be verified server-side on every request
- All backend admin endpoints protected by Go `AdminOnly` middleware checking JWT `role` claim
- No raw email addresses, payment data, or Supabase internal IDs in any admin API response
- Audit log metadata must be pre-sanitized to remove PII before storage
- Rate-limit admin endpoints (max 60 req/min per admin user)

---

## Non-Goals (Out of Scope for This Phase)
- Admin ability to delete or modify user accounts (read-only dashboard)
- Manual credit adjustments via UI (future phase)
- Impersonation / login-as-user feature
- Billing / payment management

---

## Status
- [ ] Phase Started
- [ ] Backend admin endpoints implemented
- [ ] Admin middleware (Go) implemented
- [ ] Frontend API client admin functions added
- [ ] Middleware admin route protection updated
- [ ] Admin layout created
- [ ] All 8 pages implemented
- [ ] Unit tests passing
- [ ] Phase Complete
