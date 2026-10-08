-- ==============================================================================
-- MIGRATION 00002: VERIFICATION JOBS, RESULTS & DIAGNOSTIC CHECKS
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- 5. VERIFICATION JOBS TABLE
-- Tracks asynchronous bulk CSV/XLSX processing lifecycles and S3 object keys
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
-- 6. VERIFICATION RESULTS TABLE
-- Individual email verification outcomes with deliverability score & flags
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
    verification_duration REAL, -- Duration in milliseconds
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Primary operational indexes
CREATE INDEX IF NOT EXISTS idx_verification_results_user_id ON public.verification_results(user_id);
CREATE INDEX IF NOT EXISTS idx_verification_results_email ON public.verification_results(email);
CREATE INDEX IF NOT EXISTS idx_verification_results_domain ON public.verification_results(domain);
CREATE INDEX IF NOT EXISTS idx_verification_results_job_id ON public.verification_results(job_id);
CREATE INDEX IF NOT EXISTS idx_verification_results_status ON public.verification_results(status);
CREATE INDEX IF NOT EXISTS idx_verification_results_created_at ON public.verification_results(created_at DESC);

-- Composite query indexes for high-throughput filtering
CREATE INDEX IF NOT EXISTS idx_verification_results_user_status ON public.verification_results(user_id, status);
CREATE INDEX IF NOT EXISTS idx_verification_results_job_status ON public.verification_results(job_id, status);

-- ------------------------------------------------------------------------------
-- 7. VERIFICATION CHECKS TABLE
-- Fine-grained diagnostic breakdown (RFC syntax, MX records, SMTP, SPF, DMARC)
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
    raw_smtp_code INT, -- E.g. 250, 550, 451
    smtp_response TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verification_checks_result_id ON public.verification_checks(result_id);
