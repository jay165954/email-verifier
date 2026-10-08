-- ==============================================================================
-- MIGRATION 00007: CREDIT TRANSACTIONS SAFETY & IDEMPOTENCY
-- ==============================================================================

-- 1. Add metadata column for deep audit trail
ALTER TABLE public.credit_transactions 
ADD COLUMN IF NOT EXISTS metadata JSONB DEFAULT '{}'::jsonb;

-- 2. Add partial unique index on (user_id, reference_id, type) to guarantee
-- that duplicate charges or duplicate refunds cannot occur at the DB engine level.
CREATE UNIQUE INDEX IF NOT EXISTS idx_credit_transactions_idempotency
ON public.credit_transactions (user_id, reference_id, type)
WHERE reference_id IS NOT NULL;

-- 3. Stored Procedure for atomic transaction-safe credit deduction with row lock
CREATE OR REPLACE FUNCTION public.deduct_credits_atomic(
    p_user_id UUID,
    p_amount BIGINT,
    p_type TEXT,
    p_reference_id TEXT,
    p_description TEXT,
    p_metadata JSONB DEFAULT '{}'::jsonb
) RETURNS TABLE (
    success BOOLEAN,
    new_balance BIGINT,
    error_message TEXT
) LANGUAGE plpgsql AS $$
DECLARE
    v_current_balance BIGINT;
    v_new_balance BIGINT;
BEGIN
    IF p_amount <= 0 THEN
        RETURN QUERY SELECT FALSE, 0::BIGINT, 'Deduction amount must be positive'::TEXT;
        RETURN;
    END IF;

    -- Row lock on user credits
    SELECT balance INTO v_current_balance
    FROM public.credits
    WHERE user_id = p_user_id
    FOR UPDATE;

    IF NOT FOUND THEN
        RETURN QUERY SELECT FALSE, 0::BIGINT, 'User credit account not found'::TEXT;
        RETURN;
    END IF;

    IF v_current_balance < p_amount THEN
        RETURN QUERY SELECT FALSE, v_current_balance, 'Insufficient credit balance'::TEXT;
        RETURN;
    END IF;

    v_new_balance := v_current_balance - p_amount;

    -- Update balance and lifetime consumed
    UPDATE public.credits
    SET balance = v_new_balance,
        lifetime_consumed = lifetime_consumed + p_amount,
        updated_at = NOW()
    WHERE user_id = p_user_id;

    -- Record immutable transaction
    INSERT INTO public.credit_transactions (
        user_id,
        amount,
        balance_after,
        type,
        reference_id,
        description,
        metadata,
        created_at
    ) VALUES (
        p_user_id,
        -p_amount,
        v_new_balance,
        p_type,
        p_reference_id,
        p_description,
        p_metadata,
        NOW()
    );

    RETURN QUERY SELECT TRUE, v_new_balance, NULL::TEXT;
END;
$$;
