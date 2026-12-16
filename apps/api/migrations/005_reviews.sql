-- 005_reviews.sql: Passwordless verified web reviews (store-level and product-level)

-- 1. Review invitation tokens bound to paid/delivered orders
CREATE TABLE IF NOT EXISTS review_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_review_invites_expires_at ON review_invites (expires_at);

-- 2. Verified reviews (product_id NULL = general store review; NOT NULL = product review)
CREATE TABLE IF NOT EXISTS reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    customer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    product_id UUID REFERENCES products(id) ON DELETE CASCADE,
    rating SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment TEXT NOT NULL DEFAULT '',
    author_display_name TEXT NOT NULL,
    store_reply TEXT NOT NULL DEFAULT '',
    store_replied_at TIMESTAMPTZ,
    is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Enforce at most one general store review per order and one review per purchased product per order
CREATE UNIQUE INDEX IF NOT EXISTS idx_reviews_one_store_per_order
    ON reviews (order_id)
    WHERE product_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_reviews_one_product_per_order
    ON reviews (order_id, product_id)
    WHERE product_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_reviews_store_public
    ON reviews (created_at DESC)
    WHERE product_id IS NULL AND is_hidden = FALSE;

CREATE INDEX IF NOT EXISTS idx_reviews_product_public
    ON reviews (product_id, created_at DESC)
    WHERE product_id IS NOT NULL AND is_hidden = FALSE;

-- 3. Enable "reviews" capability flag on store_settings.modules when not yet set
UPDATE store_settings
SET modules = modules || '{"reviews": true}'::jsonb
WHERE NOT (modules ? 'reviews');

-- 4. Ensure new tables inherit the same owner as existing store tables
DO $$
DECLARE
    target_owner TEXT;
BEGIN
    SELECT tableowner INTO target_owner
    FROM pg_tables
    WHERE schemaname = 'public' AND tablename = 'users';

    IF target_owner IS NOT NULL AND target_owner <> current_user THEN
        EXECUTE format('ALTER TABLE public.review_invites OWNER TO %I', target_owner);
        EXECUTE format('ALTER TABLE public.reviews OWNER TO %I', target_owner);
    END IF;
END $$;

