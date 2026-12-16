-- 006_variant_cost.sql: Optional cost price on product_variants and immutable cost snapshot on order_items

ALTER TABLE product_variants
    ADD COLUMN IF NOT EXISTS cost_cents BIGINT CHECK (cost_cents >= 0);

ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS unit_cost_cents_snapshot BIGINT CHECK (unit_cost_cents_snapshot >= 0);

