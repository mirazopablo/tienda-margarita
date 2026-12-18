-- 008_promotions.sql: Store promotions and coupon codes engine (percentage, fixed_amount, buy_x_get_y)

-- 1. Promotions & coupons table
CREATE TABLE IF NOT EXISTS promotions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    promo_type TEXT NOT NULL CHECK (promo_type IN ('percentage', 'fixed_amount', 'buy_x_get_y')),
    scope_type TEXT NOT NULL DEFAULT 'store' CHECK (scope_type IN ('store', 'category', 'product', 'variant')),
    target_id UUID,
    channel_scope TEXT NOT NULL DEFAULT 'all' CHECK (channel_scope IN ('all', 'web_only', 'pos_only')),
    code TEXT,
    discount_percent NUMERIC(5,2) CHECK (discount_percent IS NULL OR (discount_percent > 0 AND discount_percent <= 100)),
    discount_cents BIGINT CHECK (discount_cents IS NULL OR discount_cents > 0),
    buy_qty INT CHECK (buy_qty IS NULL OR buy_qty >= 2),
    pay_qty INT CHECK (pay_qty IS NULL OR pay_qty >= 1),
    min_order_cents BIGINT NOT NULL DEFAULT 0 CHECK (min_order_cents >= 0),
    max_uses INT CHECK (max_uses IS NULL OR max_uses > 0),
    uses_count INT NOT NULL DEFAULT 0 CHECK (uses_count >= 0),
    starts_at TIMESTAMPTZ,
    ends_at TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (pay_qty IS NULL OR buy_qty IS NULL OR pay_qty < buy_qty),
    CHECK (scope_type = 'store' OR target_id IS NOT NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_promotions_code_active
    ON promotions (UPPER(code))
    WHERE code IS NOT NULL AND code <> '' AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_promotions_active_channel
    ON promotions (is_active, channel_scope)
    WHERE deleted_at IS NULL;

-- 2. Track applied promotion & coupon code on orders and order_items
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS promotion_id UUID REFERENCES promotions(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS coupon_code TEXT NOT NULL DEFAULT '';

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS promotion_id UUID REFERENCES promotions(id) ON DELETE SET NULL;

-- 3. Enable "promotions" capability flag on store_settings.modules when not yet set
UPDATE store_settings
SET modules = modules || '{"promotions": true}'::jsonb
WHERE NOT (modules ? 'promotions');

-- 4. Ensure new table inherits the same table owner as existing store tables
DO $$
DECLARE
    target_owner TEXT;
BEGIN
    SELECT tableowner INTO target_owner
    FROM pg_tables
    WHERE schemaname = 'public' AND tablename = 'users';

    IF target_owner IS NOT NULL AND target_owner <> current_user THEN
        EXECUTE format('ALTER TABLE public.promotions OWNER TO %I', target_owner);
    END IF;
END $$;

