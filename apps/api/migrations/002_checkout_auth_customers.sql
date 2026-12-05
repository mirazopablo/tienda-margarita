-- 002_checkout_auth_customers.sql: Frictionless customer model, receipt triangulation & order sequence

-- 1. Extend users to support both admins and passwordless client profiles
ALTER TABLE users
    ALTER COLUMN password_hash DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dni TEXT,
    ADD COLUMN IF NOT EXISTS phone TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS address TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'client'));

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_dni_active
    ON users (dni)
    WHERE dni IS NOT NULL AND dni <> '' AND deleted_at IS NULL;

-- 2. Sequential order number helper
CREATE SEQUENCE IF NOT EXISTS order_number_seq START 1;

-- 3. Extend orders with customer reference, DNI and receipt triangulation fields
ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS customer_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS customer_dni TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS transfer_sender_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS receipt_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS receipt_uploaded_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS paid_at TIMESTAMPTZ;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (
    status IN (
        'pending_transfer',
        'receipt_uploaded',
        'paid',
        'preparing',
        'shipped',
        'ready_for_pickup',
        'cancelled'
    )
);

