-- ==============================================================================
-- MIGRATION 00003: DOMAIN INTELLIGENCE, DOMAIN HEALTH & VERIFICATION HISTORY
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- 8. DOMAINS TABLE
-- High-speed domain cache tracking mail server infrastructure & security policies
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.domains (
    domain TEXT PRIMARY KEY,
    provider TEXT, -- E.g. "Google Workspace", "Microsoft 365", "ProtonMail"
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
-- 9. DOMAIN HEALTH TABLE
-- Longitudinal tracking of domain deliverability, port 25 availability & greylisting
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
-- 10. VERIFICATION HISTORY TABLE
-- Aggregated daily/channel verification rollups for customer usage charts & trends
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
