-- 004_mobile_ecosystem_p1.sql: Mobile ecosystem P1 (Fair mode, Express/Offline idempotent orders, Push FCM)

-- 1. Fair mode settings on store_settings
ALTER TABLE store_settings
    ADD COLUMN IF NOT EXISTS fair_mode_active BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS fair_mode_message TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS fair_mode_updated_at TIMESTAMPTZ;

-- 2. Extend orders for offline/express sales, idempotency, channels, and fair review state
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS idempotency_key UUID,
    ADD COLUMN IF NOT EXISTS channel TEXT NOT NULL DEFAULT 'web',
    ADD COLUMN IF NOT EXISTS stock_conflict BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS stock_deducted BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_idempotency_key
    ON orders (idempotency_key)
    WHERE idempotency_key IS NOT NULL;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_channel_check;
ALTER TABLE orders ADD CONSTRAINT orders_channel_check
    CHECK (channel IN ('web', 'pos', 'fair_offline', 'dm'));

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('bank_transfer', 'cash', 'transfer', 'mp', 'card'));

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (
    status IN (
        'pending_transfer',
        'receipt_uploaded',
        'fair_pending_review',
        'paid',
        'preparing',
        'shipped',
        'ready_for_pickup',
        'cancelled'
    )
);

-- 3. Push notification device tokens (FCM)
CREATE TABLE IF NOT EXISTS device_push_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    platform TEXT NOT NULL CHECK (platform IN ('android', 'ios')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_device_push_tokens_user_id ON device_push_tokens (user_id);

-- 4. Ensure new table inherits the same table owner as existing store tables
DO $$
DECLARE
    target_owner TEXT;
BEGIN
    SELECT tableowner INTO target_owner
    FROM pg_tables
    WHERE schemaname = 'public' AND tablename = 'users';

    IF target_owner IS NOT NULL AND target_owner <> current_user THEN
        EXECUTE format('ALTER TABLE public.device_push_tokens OWNER TO %I', target_owner);
    END IF;
END $$;

