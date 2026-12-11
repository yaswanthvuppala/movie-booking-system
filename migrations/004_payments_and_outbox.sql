-- Ensure payments supports INITIATED, SUCCEEDED, FAILED, REFUNDED and TEXT idempotency_key
CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id UUID NOT NULL REFERENCES bookings(id),
    idempotency_key TEXT NOT NULL UNIQUE,
    amount NUMERIC(10, 2) NOT NULL CHECK (amount >= 0),
    status TEXT NOT NULL DEFAULT 'INITIATED'
        CHECK (status IN ('INITIATED', 'SUCCEEDED', 'FAILED', 'REFUNDED')),
    gateway_ref TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE payments
    DROP CONSTRAINT IF EXISTS payments_status_check;

UPDATE payments
SET status = 'INITIATED'
WHERE status = 'PENDING';

ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS gateway_ref TEXT;

ALTER TABLE payments
    ALTER COLUMN idempotency_key TYPE TEXT,
    ALTER COLUMN gateway_ref TYPE TEXT,
    ALTER COLUMN status TYPE TEXT,
    ALTER COLUMN status SET DEFAULT 'INITIATED';

ALTER TABLE payments
    ADD CONSTRAINT payments_status_check
        CHECK (status IN ('INITIATED', 'SUCCEEDED', 'FAILED', 'REFUNDED'));

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_indexes
        WHERE schemaname = current_schema()
          AND tablename = 'payments'
          AND indexdef ILIKE '%(idempotency_key)%'
    ) THEN
        ALTER TABLE payments ADD CONSTRAINT payments_idempotency_key_unique UNIQUE (idempotency_key);
    END IF;
END $$;

-- Transactional Outbox table for reliable asynchronous event publishing
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'PUBLISHED', 'DEAD_LETTER')),
    attempts INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_pending
ON outbox_events (status, created_at)
WHERE status = 'PENDING';
