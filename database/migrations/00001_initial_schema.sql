-- ==============================================================================
-- MIGRATION 00001: INITIAL ENTERPRISE SCHEMA SETUP
-- ==============================================================================

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Profiles
CREATE TABLE IF NOT EXISTS public.profiles (
    id UUID PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE,
    email TEXT NOT NULL UNIQUE,
    full_name TEXT,
    company_name TEXT,
    credits_balance BIGINT NOT NULL DEFAULT 100 CHECK (credits_balance >= 0),
    role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin', 'auditor')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. API Keys
CREATE TABLE IF NOT EXISTS public.api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_prefix VARCHAR(12) NOT NULL,
    key_hash CHAR(64) NOT NULL UNIQUE,
    scopes TEXT[] NOT NULL DEFAULT ARRAY['verify:single', 'verify:bulk', 'domains:read'],
    rate_limit_rpm INT NOT NULL DEFAULT 120,
    is_revoked BOOLEAN NOT NULL DEFAULT FALSE,
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_keys_lookup ON public.api_keys(key_hash) WHERE is_revoked = FALSE;
CREATE INDEX IF NOT EXISTS idx_api_keys_user ON public.api_keys(user_id);

-- 3. Credits Ledger
CREATE TABLE IF NOT EXISTS public.credits_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    amount INT NOT NULL,
    balance_after BIGINT NOT NULL,
    transaction_type TEXT NOT NULL CHECK (transaction_type IN ('signup_grant', 'purchase', 'single_verify', 'bulk_verify', 'refund', 'admin_adjustment')),
    reference_id TEXT,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_credits_ledger_user ON public.credits_ledger(user_id, created_at DESC);

-- 4. Verification Jobs
CREATE TABLE IF NOT EXISTS public.verification_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    s3_input_key TEXT NOT NULL,
    s3_output_key TEXT,
    total_rows INT NOT NULL DEFAULT 0,
    processed_rows INT NOT NULL DEFAULT 0,
    valid_count INT NOT NULL DEFAULT 0,
    risky_count INT NOT NULL DEFAULT 0,
    invalid_count INT NOT NULL DEFAULT 0,
    unknown_count INT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'PROCESSING', 'COMPLETED', 'FAILED', 'CANCELLED')),
    error_message TEXT,
    credits_reserved INT NOT NULL DEFAULT 0,
    credits_deducted INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_jobs_user ON public.verification_jobs(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON public.verification_jobs(status);

-- 5. Verification Records
CREATE TABLE IF NOT EXISTS public.verification_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    job_id UUID REFERENCES public.verification_jobs(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    domain TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('VALID', 'RISKY', 'INVALID', 'UNKNOWN')),
    score SMALLINT NOT NULL CHECK (score >= 0 AND score <= 100),
    syntax_valid BOOLEAN NOT NULL DEFAULT FALSE,
    mx_valid BOOLEAN NOT NULL DEFAULT FALSE,
    smtp_checked BOOLEAN NOT NULL DEFAULT FALSE,
    mailbox_exists BOOLEAN,
    is_disposable BOOLEAN NOT NULL DEFAULT FALSE,
    is_role_account BOOLEAN NOT NULL DEFAULT FALSE,
    is_catch_all BOOLEAN NOT NULL DEFAULT FALSE,
    is_free_provider BOOLEAN NOT NULL DEFAULT FALSE,
    reason TEXT,
    execution_time_ms REAL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_records_user_created ON public.verification_records(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_records_domain ON public.verification_records(domain);
CREATE INDEX IF NOT EXISTS idx_records_job ON public.verification_records(job_id);

-- 6. Domain Intelligence
CREATE TABLE IF NOT EXISTS public.domain_intelligence (
    domain TEXT PRIMARY KEY,
    primary_mx TEXT,
    mx_records JSONB NOT NULL DEFAULT '[]',
    has_spf BOOLEAN NOT NULL DEFAULT FALSE,
    has_dmarc BOOLEAN NOT NULL DEFAULT FALSE,
    is_catch_all BOOLEAN NOT NULL DEFAULT FALSE,
    is_disposable BOOLEAN NOT NULL DEFAULT FALSE,
    is_free_provider BOOLEAN NOT NULL DEFAULT FALSE,
    port_25_accessible BOOLEAN,
    health_score SMALLINT NOT NULL DEFAULT 50,
    last_verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '7 days')
);

-- 7. Audit Logs
CREATE TABLE IF NOT EXISTS public.audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES public.profiles(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    actor_ip TEXT,
    user_agent TEXT,
    details JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_user_created ON public.audit_logs(user_id, created_at DESC);

-- 8. Webhooks
CREATE TABLE IF NOT EXISTS public.webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    secret TEXT NOT NULL,
    events TEXT[] NOT NULL DEFAULT ARRAY['job.completed', 'job.failed'],
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Row Level Security
ALTER TABLE public.profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.credits_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.webhooks ENABLE ROW LEVEL SECURITY;

CREATE POLICY "Users can view own profile" ON public.profiles FOR SELECT USING (auth.uid() = id);
CREATE POLICY "Users can update own profile" ON public.profiles FOR UPDATE USING (auth.uid() = id);
CREATE POLICY "Users manage own api_keys" ON public.api_keys FOR ALL USING (auth.uid() = user_id);
CREATE POLICY "Users view own credits_ledger" ON public.credits_ledger FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users manage own jobs" ON public.verification_jobs FOR ALL USING (auth.uid() = user_id);
CREATE POLICY "Users view own records" ON public.verification_records FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users view own audit_logs" ON public.audit_logs FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users manage own webhooks" ON public.webhooks FOR ALL USING (auth.uid() = user_id);
