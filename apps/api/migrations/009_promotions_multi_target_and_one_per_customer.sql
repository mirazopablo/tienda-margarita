-- 009_promotions_multi_target_and_one_per_customer.sql:
-- 1) Multi-product promotion targets (target_ids UUID[])
-- 2) One-use-per-customer flag (one_per_customer BOOLEAN)

ALTER TABLE promotions
    ADD COLUMN IF NOT EXISTS target_ids UUID[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS one_per_customer BOOLEAN NOT NULL DEFAULT FALSE;

-- Backfill target_ids for existing product-scoped promotions that only used target_id
UPDATE promotions
SET target_ids = ARRAY[target_id]
WHERE scope_type = 'product'
  AND target_id IS NOT NULL
  AND cardinality(target_ids) = 0;

-- Replace the legacy scope/target_id CHECK constraint so product scope can use target_ids
DO $$
DECLARE
    constraint_name TEXT;
BEGIN
    SELECT c.conname INTO constraint_name
    FROM pg_constraint c
    WHERE c.conrelid = 'public.promotions'::regclass
      AND c.contype = 'c'
      AND pg_get_constraintdef(c.oid) LIKE '%target_id IS NOT NULL%';

    IF constraint_name IS NOT NULL THEN
        EXECUTE format('ALTER TABLE public.promotions DROP CONSTRAINT %I', constraint_name);
    END IF;
END $$;

ALTER TABLE promotions
    DROP CONSTRAINT IF EXISTS promotions_scope_target_check;

ALTER TABLE promotions
    ADD CONSTRAINT promotions_scope_target_check
    CHECK (
        scope_type = 'store'
        OR target_id IS NOT NULL
        OR (scope_type = 'product' AND cardinality(target_ids) > 0)
    );

-- Speed up one_per_customer lookups on non-cancelled orders
CREATE INDEX IF NOT EXISTS idx_orders_promotion_active_lookup
    ON orders (promotion_id)
    WHERE promotion_id IS NOT NULL AND status <> 'cancelled';

