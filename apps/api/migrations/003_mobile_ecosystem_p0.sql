-- 003_mobile_ecosystem_p0.sql: Mobile ecosystem P0 foundation (auth, RBAC, bootstrap, soft-delete, barcode, multi-images)

-- 1. Accent-insensitive search support
CREATE EXTENSION IF NOT EXISTS unaccent;

-- 2. Extend users role constraint to include staff
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'staff', 'client'));

-- 3. Rotating refresh tokens for persistent mobile sessions (biometrics)
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    family_id UUID NOT NULL,
    device_info TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    replaced_by UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_active ON refresh_tokens (user_id, revoked_at);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family ON refresh_tokens (family_id);

-- 4. Store bootstrap, theming, feature flags, catalog schema & timezone
ALTER TABLE store_settings
    ADD COLUMN IF NOT EXISTS logo_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS storefront_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS branding JSONB NOT NULL DEFAULT '{"primary":"#111827","secondary":"#4B5563","accent":"#2563EB","background":"#FFFFFF"}'::jsonb,
    ADD COLUMN IF NOT EXISTS modules JSONB NOT NULL DEFAULT '{"orders":true,"catalog":true,"multi_images":true,"barcode_scanner":true,"whatsapp_notify":true,"offline_fair_mode":false,"pos_express":false,"bulk_pricing":false,"qr_labels":false,"push_notifications":false}'::jsonb,
    ADD COLUMN IF NOT EXISTS catalog_schema JSONB NOT NULL DEFAULT '{"business_type":"general","attributes":[]}'::jsonb,
    ADD COLUMN IF NOT EXISTS notification_channel TEXT NOT NULL DEFAULT 'telegram',
    ADD COLUMN IF NOT EXISTS timezone TEXT NOT NULL DEFAULT 'America/Argentina/Buenos_Aires';

ALTER TABLE store_settings DROP CONSTRAINT IF EXISTS store_settings_notification_channel_check;
ALTER TABLE store_settings ADD CONSTRAINT store_settings_notification_channel_check
    CHECK (notification_channel IN ('telegram', 'push', 'both'));

-- 5. Soft-delete, barcode, min_stock and incremental sync indexes
ALTER TABLE categories
    ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_products_updated_at ON products (updated_at DESC);

ALTER TABLE product_variants
    ADD COLUMN IF NOT EXISTS barcode TEXT,
    ADD COLUMN IF NOT EXISTS min_stock INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS product_variants_min_stock_check;
ALTER TABLE product_variants ADD CONSTRAINT product_variants_min_stock_check CHECK (min_stock >= 0);

CREATE UNIQUE INDEX IF NOT EXISTS idx_variants_barcode_active
    ON product_variants (barcode)
    WHERE barcode IS NOT NULL AND barcode <> '' AND deleted_at IS NULL;

-- 6. Multi-multimedia primary image flag and ordering
ALTER TABLE product_images
    ADD COLUMN IF NOT EXISTS is_primary BOOLEAN NOT NULL DEFAULT FALSE;

WITH first_images AS (
    SELECT DISTINCT ON (product_id) id
    FROM product_images
    ORDER BY product_id, sort_order ASC, id ASC
)
UPDATE product_images pi
SET is_primary = TRUE
FROM first_images fi
WHERE pi.id = fi.id
  AND NOT EXISTS (
      SELECT 1 FROM product_images existing
      WHERE existing.product_id = pi.product_id AND existing.is_primary = TRUE
  );

CREATE INDEX IF NOT EXISTS idx_images_product_primary_sort
    ON product_images (product_id, is_primary DESC, sort_order ASC);

CREATE UNIQUE INDEX IF NOT EXISTS idx_images_one_primary_per_product
    ON product_images (product_id)
    WHERE is_primary = TRUE;

-- 7. Ensure refresh_tokens inherits the same table owner as existing store tables
DO $$
DECLARE
    target_owner TEXT;
BEGIN
    SELECT tableowner INTO target_owner
    FROM pg_tables
    WHERE schemaname = 'public' AND tablename = 'users';

    IF target_owner IS NOT NULL AND target_owner <> current_user THEN
        EXECUTE format('ALTER TABLE public.refresh_tokens OWNER TO %I', target_owner);
    END IF;
END $$;

