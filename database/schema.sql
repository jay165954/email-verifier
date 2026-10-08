-- ==============================================================================
-- MASTER CONSOLIDATED SUPABASE POSTGRESQL SCHEMA SNAPSHOT
-- ==============================================================================
-- Covers all 13 required core tables, constraints, indexes, RLS, and triggers:
-- 1. profiles
-- 2. credits
-- 3. credit_transactions
-- 4. api_keys
-- 5. verification_jobs
-- 6. verification_results
-- 7. verification_checks
-- 8. domains
-- 9. domain_health
-- 10. verification_history
-- 11. webhooks
-- 12. webhook_deliveries
-- 13. audit_logs
-- ==============================================================================

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ------------------------------------------------------------------------------
-- 1. PROFILES
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.profiles (
    id UUID PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE,
    email TEXT NOT NULL UNIQUE,
    full_name TEXT,
    company TEXT,
    avatar_url TEXT,
    role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin', 'auditor')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_profiles_email ON public.profiles(email);
CREATE INDEX IF NOT EXISTS idx_profiles_created_at ON public.profiles(created_at DESC);

-- ------------------------------------------------------------------------------
-- 2. CREDITS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.credits (
    user_id UUID PRIMARY KEY REFERENCES public.profiles(id) ON DELETE CASCADE,
    balance BIGINT NOT NULL DEFAULT 100 CHECK (balance >= 0),
    reserved BIGINT NOT NULL DEFAULT 0 CHECK (reserved >= 0),
    lifetime_purchased BIGINT NOT NULL DEFAULT 0 CHECK (lifetime_purchased >= 0),
    lifetime_consumed BIGINT NOT NULL DEFAULT 0 CHECK (lifetime_consumed >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_credits_user_id ON public.credits(user_id);

-- ------------------------------------------------------------------------------
-- 3. CREDIT TRANSACTIONS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.credit_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    amount BIGINT NOT NULL,
    balance_after BIGINT NOT NULL CHECK (balance_after >= 0),
    type TEXT NOT NULL CHECK (type IN (
        'signup_grant',
        'purchase',
        'single_verification',
        'bulk_verification_reserve',
        'bulk_verification_charge',
        'bulk_verification_refund',
        'admin_adjustment'
    )),
    reference_id TEXT,
    description TEXT,
    metadata JSONB DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_credit_transactions_user_id ON public.credit_transactions(user_id);
CREATE INDEX IF NOT EXISTS idx_credit_transactions_created_at ON public.credit_transactions(created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credit_transactions_idempotency 
    ON public.credit_transactions (user_id, reference_id, type) 
    WHERE reference_id IS NOT NULL;

-- ------------------------------------------------------------------------------
-- 4. API KEYS (Hashed with SHA-256)
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_prefix VARCHAR(12) NOT NULL,
    key_hash CHAR(64) NOT NULL UNIQUE,
    scopes TEXT[] NOT NULL DEFAULT ARRAY['verify:single', 'verify:bulk', 'domains:read'],
    rate_limit_rpm INT NOT NULL DEFAULT 120 CHECK (rate_limit_rpm > 0),
    is_revoked BOOLEAN NOT NULL DEFAULT FALSE,
    last_used_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_api_keys_lookup ON public.api_keys(key_hash) WHERE is_revoked = FALSE;
CREATE INDEX IF NOT EXISTS idx_api_keys_user_id ON public.api_keys(user_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_created_at ON public.api_keys(created_at DESC);

-- ------------------------------------------------------------------------------
-- 5. VERIFICATION JOBS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.verification_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    s3_input_key TEXT NOT NULL,
    s3_output_key TEXT,
    total_rows INT NOT NULL DEFAULT 0 CHECK (total_rows >= 0),
    processed_rows INT NOT NULL DEFAULT 0 CHECK (processed_rows >= 0),
    deliverable_count INT NOT NULL DEFAULT 0 CHECK (deliverable_count >= 0),
    undeliverable_count INT NOT NULL DEFAULT 0 CHECK (undeliverable_count >= 0),
    risky_count INT NOT NULL DEFAULT 0 CHECK (risky_count >= 0),
    unknown_count INT NOT NULL DEFAULT 0 CHECK (unknown_count >= 0),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'cancelled')),
    credits_reserved INT NOT NULL DEFAULT 0 CHECK (credits_reserved >= 0),
    credits_used INT NOT NULL DEFAULT 0 CHECK (credits_used >= 0),
    error_message TEXT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verification_jobs_user_id ON public.verification_jobs(user_id);
CREATE INDEX IF NOT EXISTS idx_verification_jobs_status ON public.verification_jobs(status);
CREATE INDEX IF NOT EXISTS idx_verification_jobs_created_at ON public.verification_jobs(created_at DESC);

-- ------------------------------------------------------------------------------
-- 6. VERIFICATION RESULTS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.verification_results (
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

CREATE INDEX IF NOT EXISTS idx_verification_results_user_id ON public.verification_results(user_id);
CREATE INDEX IF NOT EXISTS idx_verification_results_email ON public.verification_results(email);
CREATE INDEX IF NOT EXISTS idx_verification_results_domain ON public.verification_results(domain);
CREATE INDEX IF NOT EXISTS idx_verification_results_job_id ON public.verification_results(job_id);
CREATE INDEX IF NOT EXISTS idx_verification_results_status ON public.verification_results(status);
CREATE INDEX IF NOT EXISTS idx_verification_results_created_at ON public.verification_results(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verification_results_user_status ON public.verification_results(user_id, status);
CREATE INDEX IF NOT EXISTS idx_verification_results_job_status ON public.verification_results(job_id, status);

-- ------------------------------------------------------------------------------
-- 7. VERIFICATION CHECKS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.verification_checks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    result_id UUID NOT NULL REFERENCES public.verification_results(id) ON DELETE CASCADE,
    syntax_valid BOOLEAN NOT NULL DEFAULT FALSE,
    mx_found BOOLEAN NOT NULL DEFAULT FALSE,
    smtp_connectable BOOLEAN,
    mailbox_exists BOOLEAN,
    has_spf BOOLEAN NOT NULL DEFAULT FALSE,
    has_dmarc BOOLEAN NOT NULL DEFAULT FALSE,
    is_honeypot_detected BOOLEAN NOT NULL DEFAULT FALSE,
    raw_smtp_code INT,
    smtp_response TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verification_checks_result_id ON public.verification_checks(result_id);

-- ------------------------------------------------------------------------------
-- 8. DOMAINS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.domains (
    domain TEXT PRIMARY KEY,
    provider TEXT,
    primary_mx TEXT,
    mx_records JSONB NOT NULL DEFAULT '[]',
    has_spf BOOLEAN NOT NULL DEFAULT FALSE,
    has_dmarc BOOLEAN NOT NULL DEFAULT FALSE,
    is_disposable BOOLEAN NOT NULL DEFAULT FALSE,
    is_free_provider BOOLEAN NOT NULL DEFAULT FALSE,
    is_catch_all BOOLEAN NOT NULL DEFAULT FALSE,
    total_verified BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_domains_domain ON public.domains(domain);
CREATE INDEX IF NOT EXISTS idx_domains_provider ON public.domains(provider);
CREATE INDEX IF NOT EXISTS idx_domains_created_at ON public.domains(created_at DESC);

-- ------------------------------------------------------------------------------
-- 9. DOMAIN HEALTH
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.domain_health (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    domain TEXT NOT NULL REFERENCES public.domains(domain) ON DELETE CASCADE,
    health_score SMALLINT NOT NULL CHECK (health_score >= 0 AND health_score <= 100),
    dns_status TEXT NOT NULL CHECK (dns_status IN ('healthy', 'degraded', 'failing', 'unknown')),
    smtp_status TEXT NOT NULL CHECK (smtp_status IN ('accessible', 'throttled', 'blocked', 'unknown')),
    greylisting_detected BOOLEAN NOT NULL DEFAULT FALSE,
    last_checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '7 days'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_domain_health_domain ON public.domain_health(domain);
CREATE INDEX IF NOT EXISTS idx_domain_health_expires_at ON public.domain_health(expires_at);
CREATE INDEX IF NOT EXISTS idx_domain_health_created_at ON public.domain_health(created_at DESC);

-- ------------------------------------------------------------------------------
-- 10. VERIFICATION HISTORY
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.verification_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    channel TEXT NOT NULL CHECK (channel IN ('single_api', 'single_ui', 'bulk_csv')),
    total_emails INT NOT NULL DEFAULT 1 CHECK (total_emails >= 0),
    deliverable_count INT NOT NULL DEFAULT 0 CHECK (deliverable_count >= 0),
    undeliverable_count INT NOT NULL DEFAULT 0 CHECK (undeliverable_count >= 0),
    risky_count INT NOT NULL DEFAULT 0 CHECK (risky_count >= 0),
    unknown_count INT NOT NULL DEFAULT 0 CHECK (unknown_count >= 0),
    period_date DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_channel_date UNIQUE (user_id, channel, period_date)
);

CREATE INDEX IF NOT EXISTS idx_verification_history_user_id ON public.verification_history(user_id);
CREATE INDEX IF NOT EXISTS idx_verification_history_period ON public.verification_history(period_date DESC);
CREATE INDEX IF NOT EXISTS idx_verification_history_created_at ON public.verification_history(created_at DESC);

-- ------------------------------------------------------------------------------
-- 11. WEBHOOKS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    secret_hash CHAR(64) NOT NULL,
    events TEXT[] NOT NULL DEFAULT ARRAY['job.completed', 'job.failed'],
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_webhooks_user_id ON public.webhooks(user_id);
CREATE INDEX IF NOT EXISTS idx_webhooks_created_at ON public.webhooks(created_at DESC);

-- ------------------------------------------------------------------------------
-- 12. WEBHOOK DELIVERIES
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id UUID NOT NULL REFERENCES public.webhooks(id) ON DELETE CASCADE,
    event TEXT NOT NULL,
    payload JSONB NOT NULL,
    response_status INT,
    response_body TEXT,
    delivery_duration_ms INT,
    attempt INT NOT NULL DEFAULT 1 CHECK (attempt > 0),
    status TEXT NOT NULL CHECK (status IN ('delivered', 'failed', 'retrying')),
    next_retry_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_webhook_id ON public.webhook_deliveries(webhook_id);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_status ON public.webhook_deliveries(status);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_created_at ON public.webhook_deliveries(created_at DESC);

-- ------------------------------------------------------------------------------
-- 13. AUDIT LOGS
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES public.profiles(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    actor_ip TEXT,
    user_agent TEXT,
    details JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_user_id ON public.audit_logs(user_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON public.audit_logs(action);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON public.audit_logs(created_at DESC);

-- ------------------------------------------------------------------------------
-- ROW LEVEL SECURITY (RLS) POLICIES
-- ------------------------------------------------------------------------------
ALTER TABLE public.profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.credits ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.credit_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_checks ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.domain_health ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.verification_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.webhooks ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.webhook_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.audit_logs ENABLE ROW LEVEL SECURITY;

CREATE POLICY "Users can view own profile" ON public.profiles FOR SELECT USING (auth.uid() = id);
CREATE POLICY "Users can update own profile" ON public.profiles FOR UPDATE USING (auth.uid() = id);
CREATE POLICY "Users can view own credits balance" ON public.credits FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users can view own credit transactions" ON public.credit_transactions FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users can manage own api keys" ON public.api_keys FOR ALL USING (auth.uid() = user_id);
CREATE POLICY "Users can manage own verification jobs" ON public.verification_jobs FOR ALL USING (auth.uid() = user_id);
CREATE POLICY "Users can view own verification results" ON public.verification_results FOR SELECT USING (auth.uid() = user_id);

CREATE POLICY "Users can view verification checks for own results" 
    ON public.verification_checks FOR SELECT 
    USING (
        EXISTS (
            SELECT 1 FROM public.verification_results r 
            WHERE r.id = verification_checks.result_id 
              AND r.user_id = auth.uid()
        )
    );

CREATE POLICY "Authenticated users can view domain intelligence" ON public.domains FOR SELECT TO authenticated USING (TRUE);
CREATE POLICY "Authenticated users can view domain health" ON public.domain_health FOR SELECT TO authenticated USING (TRUE);
CREATE POLICY "Users can view own verification history" ON public.verification_history FOR SELECT USING (auth.uid() = user_id);
CREATE POLICY "Users can manage own webhooks" ON public.webhooks FOR ALL USING (auth.uid() = user_id);

CREATE POLICY "Users can view deliveries for own webhooks" 
    ON public.webhook_deliveries FOR SELECT 
    USING (
        EXISTS (
            SELECT 1 FROM public.webhooks w 
            WHERE w.id = webhook_deliveries.webhook_id 
              AND w.user_id = auth.uid()
        )
    );

CREATE POLICY "Users can view own audit logs" ON public.audit_logs FOR SELECT USING (auth.uid() = user_id);

-- ------------------------------------------------------------------------------
-- TIMESTAMP TRIGGERS
-- ------------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.handle_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER trg_profiles_updated_at BEFORE UPDATE ON public.profiles FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();
CREATE OR REPLACE TRIGGER trg_credits_updated_at BEFORE UPDATE ON public.credits FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();
CREATE OR REPLACE TRIGGER trg_verification_jobs_updated_at BEFORE UPDATE ON public.verification_jobs FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();
CREATE OR REPLACE TRIGGER trg_verification_results_updated_at BEFORE UPDATE ON public.verification_results FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();
CREATE OR REPLACE TRIGGER trg_domains_updated_at BEFORE UPDATE ON public.domains FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();
CREATE OR REPLACE TRIGGER trg_webhooks_updated_at BEFORE UPDATE ON public.webhooks FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

-- ------------------------------------------------------------------------------
-- NEW USER SIGNUP TRIGGER (Profile + 100 Starter Credits)
-- ------------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.handle_new_user()
RETURNS TRIGGER AS $$
BEGIN
    INSERT INTO public.profiles (id, email, full_name)
    VALUES (NEW.id, NEW.email, NEW.raw_user_meta_data->>'full_name');

    INSERT INTO public.credits (user_id, balance, reserved, lifetime_purchased, lifetime_consumed)
    VALUES (NEW.id, 100, 0, 0, 0);

    INSERT INTO public.credit_transactions (user_id, amount, balance_after, type, description)
    VALUES (NEW.id, 100, 100, 'signup_grant', 'Welcome bonus: 100 free verification credits');

    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;

DROP TRIGGER IF EXISTS on_auth_user_created ON auth.users;
CREATE TRIGGER on_auth_user_created
    AFTER INSERT ON auth.users
    FOR EACH ROW EXECUTE FUNCTION public.handle_new_user();
