CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(200) NOT NULL,

    email VARCHAR(255) NOT NULL UNIQUE,

    password_hash TEXT NOT NULL,

    role VARCHAR(20) NOT NULL DEFAULT 'customer'
        CHECK (role IN ('customer', 'admin')),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


CREATE TABLE bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL
        REFERENCES users(id),

    show_id UUID NOT NULL
        REFERENCES shows(id),

    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (
            status IN ('PENDING', 'CONFIRMED', 'FAILED', 'EXPIRED', 'CANCELLED')
        ),

    total_amount NUMERIC(10, 2) NOT NULL
        CHECK (total_amount >= 0),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    booking_id UUID NOT NULL
        REFERENCES bookings(id),

    idempotency_key VARCHAR(255) NOT NULL UNIQUE,

    amount NUMERIC(10, 2) NOT NULL
        CHECK (amount >= 0),

    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (
            status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'REFUNDED')
        ),

    gateway_ref VARCHAR(255),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


ALTER TABLE show_seats
    ADD COLUMN held_by UUID REFERENCES users(id);


CREATE INDEX idx_bookings_user
ON bookings(user_id);

CREATE INDEX idx_bookings_show
ON bookings(show_id);

CREATE INDEX idx_payments_booking
ON payments(booking_id);

CREATE INDEX idx_show_seats_held_by
ON show_seats(held_by);
