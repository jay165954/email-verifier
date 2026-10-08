# Supabase PostgreSQL Database Architecture & Migrations

This directory contains the production database migrations, schema snapshots, and security policies for the **Email Verifier Pro** platform.

---

## 📊 Relational Entity Overview (13 Core Tables)

```mermaid
erDiagram
    profiles ||--o{ credits : has
    profiles ||--o{ credit_transactions : owns
    profiles ||--o{ api_keys : owns
    profiles ||--o{ verification_jobs : submits
    profiles ||--o{ verification_results : owns
    profiles ||--o{ verification_history : aggregates
    profiles ||--o{ webhooks : configures
    profiles ||--o{ audit_logs : logs

    verification_jobs ||--o{ verification_results : contains
    verification_results ||--|| verification_checks : details
    domains ||--o{ domain_health : tracks
    webhooks ||--o{ webhook_deliveries : dispatches
```

| Table Name | Primary Key | Description |
| :--- | :--- | :--- |
| **`profiles`** | `UUID (auth.users.id)` | User metadata, company, and role (user, admin, auditor). |
| **`credits`** | `UUID (user_id)` | Real-time credit balance and reserved allocations for bulk jobs. |
| **`credit_transactions`** | `UUID` | Immutable ledger of credit grants, purchases, usages, and refunds. |
| **`api_keys`** | `UUID` | Cryptographically hashed API keys (`SHA-256`) with scopes and rate limits. |
| **`verification_jobs`** | `UUID` | Bulk verification jobs, S3 keys, row counters, and status lifecycle. |
| **`verification_results`** | `UUID` | Verified email outcomes, status, score, reason, and diagnostic flags. |
| **`verification_checks`** | `UUID` | Diagnostic check results (RFC syntax, MX records, SMTP handshake, SPF, DMARC). |
| **`domains`** | `TEXT (domain)` | Cached domain intelligence, mail exchangers, and provider classifications. |
| **`domain_health`** | `UUID` | Longitudinal domain deliverability tracking, port 25 access, and greylisting. |
| **`verification_history`**| `UUID` | Aggregated daily verification metrics by channel (`single_api`, `single_ui`, `bulk_csv`). |
| **`webhooks`** | `UUID` | Customer-defined webhook endpoints with SHA-256 secret signing keys. |
| **`webhook_deliveries`** | `UUID` | HTTP webhook delivery attempts, status codes, payload, and retry timestamps. |
| **`audit_logs`** | `UUID` | Security-critical audit log of API access, key generation, and administrative actions. |

---

## 🎯 Verification Results Specification

The `verification_results` table is optimized for sub-second indexed queries and bulk exports with the exact schema:

```sql
CREATE TABLE public.verification_results (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    job_id UUID REFERENCES public.verification_jobs(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('deliverable', 'undeliverable', 'risky', 'unknown')),
    reason TEXT,
    score SMALLINT NOT NULL CHECK (score >= 0 AND score <= 100),
    is_deliverable BOOLEAN NOT NULL DEFAULT FALSE,
    is_risky BOOLEAN NOT NULL DEFAULT FALSE,
    is_disposable BOOLEAN NOT NULL DEFAULT FALSE,
    is_role BOOLEAN NOT NULL DEFAULT FALSE,
    is_catch_all BOOLEAN NOT NULL DEFAULT FALSE,
    domain TEXT NOT NULL,
    provider TEXT,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    verification_duration REAL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Supported Status Values
- **`deliverable`**: Syntax valid, MX active, mailbox accepted, catch-all probe rejected.
- **`undeliverable`**: Non-existent domain, no MX, or mailbox explicitly rejected (`550 User Not Found`).
- **`risky`**: Catch-all domain, role inbox (`admin@`, `support@`), or disposable temporary provider.
- **`unknown`**: Mail server unreachable, port 25 blocked by gateway, connection timed out, or greylisted.

---

## ⚡ Indexing Strategy

Comprehensive indexes have been constructed to support high-concurrency ingestion and filtered queries:

- **User Lookups:** `idx_profiles_email`, `idx_credits_user_id`, `idx_api_keys_user_id`, `idx_verification_results_user_id`
- **Email Lookups:** `idx_verification_results_email`
- **Domain Lookups:** `idx_verification_results_domain`, `idx_domains_domain`, `idx_domain_health_domain`
- **Job Associations:** `idx_verification_results_job_id`, `idx_verification_results_job_status`
- **Status Filtering:** `idx_verification_results_status`, `idx_verification_jobs_status`
- **Temporal Sorting:** `created_at DESC` across all transaction, job, and result tables

---

## 🔐 Security & Sensitive Information Isolation

1. **API Keys:**
   - Raw keys are shown to the user **only once** upon generation.
   - The database stores **only** `key_hash = SHA-256(raw_key)` and a harmless prefix (`key_prefix = "vfy_live_9a8b"`).
2. **Webhooks:**
   - Webhook signing secrets are hashed with `SHA-256` before persistence.
3. **Row-Level Security (RLS):**
   - Enabled across **all 13 tables**.
   - Tenant isolation policies ensure users can only query, modify, or export records belonging to their authenticated session (`auth.uid() = user_id`).
4. **Automated User Onboarding:**
   - An automated PostgreSQL trigger on `auth.users` creates the `profiles` record and deposits **100 free verification credits** upon initial registration.

---

## 🚀 Migration Execution Guide

### Option 1: Supabase Dashboard
1. Open your project on [Supabase Dashboard](https://supabase.com/dashboard).
2. Navigate to **SQL Editor**.
3. Paste the contents of [`schema.sql`](file:///c:/Users/JAY/OneDrive/Pictures/Desktop/email-verifier-pro/database/schema.sql) and click **Run**.

### Option 2: Supabase CLI
```bash
supabase db push
```

### Option 3: Direct psql via Connection Pooler
```bash
psql "$DATABASE_URL" -f database/schema.sql
```
