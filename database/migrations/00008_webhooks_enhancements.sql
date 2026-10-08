-- ==============================================================================
-- MIGRATION 00008: WEBHOOK ENHANCEMENTS (RELIABILITY, RETRIES & CIRCUIT BREAKING)
-- ==============================================================================

-- 1. Extend webhooks table with failure counters and circuit breaker reason
ALTER TABLE public.webhooks
    ADD COLUMN IF NOT EXISTS failure_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS disabled_reason TEXT;

-- 2. Extend webhook_deliveries table with event_id (idempotency key) and error details
ALTER TABLE public.webhook_deliveries
    ADD COLUMN IF NOT EXISTS event_id TEXT,
    ADD COLUMN IF NOT EXISTS max_attempts INT NOT NULL DEFAULT 5,
    ADD COLUMN IF NOT EXISTS error_message TEXT;

-- 3. Idempotency and lookup indexes
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_event_id ON public.webhook_deliveries(event_id);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_next_retry ON public.webhook_deliveries(status, next_retry_at) 
    WHERE status = 'retrying';

-- 4. Audit table entry for webhook lifecycle actions
COMMENT ON TABLE public.webhooks IS 'Customer registered webhook endpoints with HMAC-SHA256 signing and circuit-breaker auto-disable';
COMMENT ON TABLE public.webhook_deliveries IS 'Immutable audit ledger of webhook HTTP deliveries, retry backoffs, and response telemetry';
