-- 007_current_accounts_and_pricing.sql: List price, in-person special pricing snapshots, and internal current accounts (cuotas + reminders)

-- 1. Optional list/financed price on product_variants (price_cents remains cash/instant price)
ALTER TABLE product_variants
    ADD COLUMN IF NOT EXISTS list_price_cents BIGINT CHECK (list_price_cents >= 0);

-- 2. Order subtotal/discount tracking and current_account payment/status support
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS subtotal_cents BIGINT NOT NULL DEFAULT 0 CHECK (subtotal_cents >= 0),
    ADD COLUMN IF NOT EXISTS discount_cents BIGINT NOT NULL DEFAULT 0 CHECK (discount_cents >= 0);

UPDATE orders
SET subtotal_cents = total_cents
WHERE subtotal_cents = 0 AND total_cents > 0;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('bank_transfer', 'cash', 'transfer', 'mp', 'card', 'current_account'));

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (
    status IN (
        'pending_transfer',
        'receipt_uploaded',
        'fair_pending_review',
        'on_account',
        'paid',
        'preparing',
        'shipped',
        'ready_for_pickup',
        'cancelled'
    )
);

-- 3. In-person special pricing snapshots on order_items
ALTER TABLE order_items
    ADD COLUMN IF NOT EXISTS original_unit_price_cents_snapshot BIGINT CHECK (original_unit_price_cents_snapshot >= 0),
    ADD COLUMN IF NOT EXISTS discount_reason TEXT NOT NULL DEFAULT '';

-- 4. Feature flag on store_settings.modules (disabled by default)
UPDATE store_settings
SET modules = modules || '{"current_accounts": false}'::jsonb
WHERE NOT (modules ? 'current_accounts');

-- 5. Current accounts (internal trusted customer ledger profiles)
CREATE TABLE IF NOT EXISTS current_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    full_name TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT '',
    dni TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_current_accounts_active_name
    ON current_accounts (is_active, full_name);

-- 6. Current account entries (1:1 with orders created on account)
CREATE TABLE IF NOT EXISTS current_account_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES current_accounts(id) ON DELETE RESTRICT,
    order_id UUID NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT,
    pricing_tier TEXT NOT NULL DEFAULT 'list' CHECK (pricing_tier IN ('list', 'cash', 'custom')),
    total_cents BIGINT NOT NULL CHECK (total_cents >= 0),
    paid_cents BIGINT NOT NULL DEFAULT 0 CHECK (paid_cents >= 0 AND paid_cents <= total_cents),
    installments_count INT NOT NULL DEFAULT 1 CHECK (installments_count >= 1 AND installments_count <= 36),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'paid', 'cancelled')),
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ca_entries_account_status
    ON current_account_entries (account_id, status, created_at DESC);

-- 7. Installment schedule (1 installment = single due date in X days; N installments = N due dates)
CREATE TABLE IF NOT EXISTS current_account_installments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id UUID NOT NULL REFERENCES current_account_entries(id) ON DELETE CASCADE,
    installment_number INT NOT NULL CHECK (installment_number >= 1),
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    paid_cents BIGINT NOT NULL DEFAULT 0 CHECK (paid_cents >= 0 AND paid_cents <= amount_cents),
    due_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'partial', 'paid', 'cancelled')),
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (entry_id, installment_number)
);

CREATE INDEX IF NOT EXISTS idx_ca_installments_due_status
    ON current_account_installments (status, due_date);

CREATE INDEX IF NOT EXISTS idx_ca_installments_entry
    ON current_account_installments (entry_id, installment_number);

-- 8. Immutable payment ledger for current accounts (supports cash, transfer, mp, card + optional receipt)
CREATE TABLE IF NOT EXISTS current_account_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES current_accounts(id) ON DELETE RESTRICT,
    entry_id UUID NOT NULL REFERENCES current_account_entries(id) ON DELETE RESTRICT,
    installment_id UUID REFERENCES current_account_installments(id) ON DELETE SET NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    payment_method TEXT NOT NULL CHECK (payment_method IN ('cash', 'transfer', 'mp', 'card')),
    receipt_url TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    recorded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    paid_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ca_payments_account_paid
    ON current_account_payments (account_id, paid_at DESC);

CREATE INDEX IF NOT EXISTS idx_ca_payments_entry_paid
    ON current_account_payments (entry_id, paid_at DESC);

CREATE INDEX IF NOT EXISTS idx_ca_payments_paid_at
    ON current_account_payments (paid_at DESC);

-- 9. Daily reminder idempotency ledger (1 summary notification per store local date)
CREATE TABLE IF NOT EXISTS current_account_reminder_runs (
    run_date DATE PRIMARY KEY,
    overdue_count INT NOT NULL DEFAULT 0,
    due_today_count INT NOT NULL DEFAULT 0,
    due_tomorrow_count INT NOT NULL DEFAULT 0,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. Ensure new tables inherit the same table owner as existing store tables
DO $$
DECLARE
    target_owner TEXT;
BEGIN
    SELECT tableowner INTO target_owner
    FROM pg_tables
    WHERE schemaname = 'public' AND tablename = 'users';

    IF target_owner IS NOT NULL AND target_owner <> current_user THEN
        EXECUTE format('ALTER TABLE public.current_accounts OWNER TO %I', target_owner);
        EXECUTE format('ALTER TABLE public.current_account_entries OWNER TO %I', target_owner);
        EXECUTE format('ALTER TABLE public.current_account_installments OWNER TO %I', target_owner);
        EXECUTE format('ALTER TABLE public.current_account_payments OWNER TO %I', target_owner);
        EXECUTE format('ALTER TABLE public.current_account_reminder_runs OWNER TO %I', target_owner);
    END IF;
END $$;

