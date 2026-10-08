-- ==============================================================================
-- MIGRATION 00006: VERIFICATION & DOMAIN CHANGE DETECTION LEDGER
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- 11. VERIFICATION CHANGES TABLE
-- Historical transitions in mailbox deliverability and domain mail infrastructure
-- ------------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.verification_changes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.profiles(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    domain TEXT NOT NULL,
    previous_result_id UUID REFERENCES public.verification_results(id) ON DELETE SET NULL,
    current_result_id UUID REFERENCES public.verification_results(id) ON DELETE SET NULL,
    change_type TEXT NOT NULL CHECK (change_type IN (
        'status_changed',
        'domain_mx_changed',
        'spf_changed',
        'dmarc_changed',
        'provider_changed'
    )),
    field_name TEXT NOT NULL,
    previous_value TEXT NOT NULL,
    current_value TEXT NOT NULL,
    explanation_previous TEXT NOT NULL, -- E.g. "Previous verification: Deliverable"
    explanation_current TEXT NOT NULL,  -- E.g. "Current verification: Undeliverable"
    explanation_detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    factual_reason TEXT NOT NULL,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verification_changes_user_id ON public.verification_changes(user_id);
CREATE INDEX IF NOT EXISTS idx_verification_changes_email ON public.verification_changes(email);
CREATE INDEX IF NOT EXISTS idx_verification_changes_domain ON public.verification_changes(domain);
CREATE INDEX IF NOT EXISTS idx_verification_changes_detected_at ON public.verification_changes(detected_at DESC);
