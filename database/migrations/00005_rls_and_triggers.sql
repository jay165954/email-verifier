-- ==============================================================================
-- MIGRATION 00005: ROW LEVEL SECURITY (RLS) POLICIES & AUTOMATION TRIGGERS
-- ==============================================================================

-- ------------------------------------------------------------------------------
-- 1. ENABLE ROW LEVEL SECURITY ACROSS ALL TENANT TABLES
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

-- ------------------------------------------------------------------------------
-- 2. TENANT ISOLATION POLICIES (Users can only access their own data)
-- ------------------------------------------------------------------------------

-- Profiles: User can read/update their own profile
CREATE POLICY "Users can view own profile" 
    ON public.profiles FOR SELECT 
    USING (auth.uid() = id);

CREATE POLICY "Users can update own profile" 
    ON public.profiles FOR UPDATE 
    USING (auth.uid() = id);

-- Credits & Transactions
CREATE POLICY "Users can view own credits balance" 
    ON public.credits FOR SELECT 
    USING (auth.uid() = user_id);

CREATE POLICY "Users can view own credit transactions" 
    ON public.credit_transactions FOR SELECT 
    USING (auth.uid() = user_id);

-- API Keys
CREATE POLICY "Users can manage own api keys" 
    ON public.api_keys FOR ALL 
    USING (auth.uid() = user_id);

-- Verification Jobs
CREATE POLICY "Users can manage own verification jobs" 
    ON public.verification_jobs FOR ALL 
    USING (auth.uid() = user_id);

-- Verification Results & Checks
CREATE POLICY "Users can view own verification results" 
    ON public.verification_results FOR SELECT 
    USING (auth.uid() = user_id);

CREATE POLICY "Users can view verification checks for own results" 
    ON public.verification_checks FOR SELECT 
    USING (
        EXISTS (
            SELECT 1 FROM public.verification_results r 
            WHERE r.id = verification_checks.result_id 
              AND r.user_id = auth.uid()
        )
    );

-- Domains & Domain Health (Public read for authenticated users)
CREATE POLICY "Authenticated users can view domain intelligence" 
    ON public.domains FOR SELECT 
    TO authenticated 
    USING (TRUE);

CREATE POLICY "Authenticated users can view domain health" 
    ON public.domain_health FOR SELECT 
    TO authenticated 
    USING (TRUE);

-- Verification History
CREATE POLICY "Users can view own verification history" 
    ON public.verification_history FOR SELECT 
    USING (auth.uid() = user_id);

-- Webhooks & Deliveries
CREATE POLICY "Users can manage own webhooks" 
    ON public.webhooks FOR ALL 
    USING (auth.uid() = user_id);

CREATE POLICY "Users can view deliveries for own webhooks" 
    ON public.webhook_deliveries FOR SELECT 
    USING (
        EXISTS (
            SELECT 1 FROM public.webhooks w 
            WHERE w.id = webhook_deliveries.webhook_id 
              AND w.user_id = auth.uid()
        )
    );

-- Audit Logs: Read-only for account owner
CREATE POLICY "Users can view own audit logs" 
    ON public.audit_logs FOR SELECT 
    USING (auth.uid() = user_id);

-- ------------------------------------------------------------------------------
-- 3. TIMESTAMP UPDATE FUNCTION & TRIGGERS
-- ------------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.handle_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER trg_profiles_updated_at
    BEFORE UPDATE ON public.profiles
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

CREATE OR REPLACE TRIGGER trg_credits_updated_at
    BEFORE UPDATE ON public.credits
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

CREATE OR REPLACE TRIGGER trg_verification_jobs_updated_at
    BEFORE UPDATE ON public.verification_jobs
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

CREATE OR REPLACE TRIGGER trg_verification_results_updated_at
    BEFORE UPDATE ON public.verification_results
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

CREATE OR REPLACE TRIGGER trg_domains_updated_at
    BEFORE UPDATE ON public.domains
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

CREATE OR REPLACE TRIGGER trg_webhooks_updated_at
    BEFORE UPDATE ON public.webhooks
    FOR EACH ROW EXECUTE FUNCTION public.handle_updated_at();

-- ------------------------------------------------------------------------------
-- 4. NEW USER SIGNUP AUTOMATION (Profile creation & Welcome Credits grant)
-- ------------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.handle_new_user()
RETURNS TRIGGER AS $$
BEGIN
    -- 1. Create Profile
    INSERT INTO public.profiles (id, email, full_name)
    VALUES (NEW.id, NEW.email, NEW.raw_user_meta_data->>'full_name');

    -- 2. Initialize Credits Balance (100 free starter credits)
    INSERT INTO public.credits (user_id, balance, reserved, lifetime_purchased, lifetime_consumed)
    VALUES (NEW.id, 100, 0, 0, 0);

    -- 3. Record Initial Credit Grant Transaction
    INSERT INTO public.credit_transactions (user_id, amount, balance_after, type, description)
    VALUES (NEW.id, 100, 100, 'signup_grant', 'Welcome bonus: 100 free verification credits');

    RETURN NEW;
END;
$$ LANGUAGE plpgsql SECURITY DEFINER;

-- Trigger firing on every new Supabase Auth signup
DROP TRIGGER IF EXISTS on_auth_user_created ON auth.users;
CREATE TRIGGER on_auth_user_created
    AFTER INSERT ON auth.users
    FOR EACH ROW EXECUTE FUNCTION public.handle_new_user();
