-- CineBook Complete PostgreSQL Schema
-- Consolidated authoritative schema equivalent to applying migrations 001 through 005 in order.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Users & RBAC
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(200) NOT NULL,
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT,
    role VARCHAR(20) NOT NULL DEFAULT 'CUSTOMER'
        CHECK (role IN ('CUSTOMER', 'PARTNER', 'PLATFORM_ADMIN')),
    auth_provider TEXT NOT NULL DEFAULT 'local'
        CHECK (auth_provider IN ('local', 'google', 'otp')),
    email_verified BOOLEAN NOT NULL DEFAULT false,
    google_sub TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Cities
CREATE TABLE IF NOT EXISTS cities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_cities_name_lower
    ON cities (LOWER(name));

INSERT INTO cities (name)
VALUES ('Bangalore'), ('Mumbai'), ('Delhi'), ('Hyderabad')
ON CONFLICT DO NOTHING;

-- 3. Movies
CREATE TABLE IF NOT EXISTS movies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title VARCHAR(200) NOT NULL,
    description TEXT,
    duration_minutes INT NOT NULL
        CHECK (duration_minutes > 0),
    language VARCHAR(50) NOT NULL,
    release_date DATE,
    poster_url TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_movies_title
    ON movies(title);

-- 4. Theatres
CREATE TABLE IF NOT EXISTS theatres (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_id UUID NOT NULL
        REFERENCES users(id),
    name VARCHAR(200) NOT NULL,
    address TEXT NOT NULL,
    city VARCHAR(100) NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING_APPROVAL'
        CHECK (status IN ('PENDING_APPROVAL', 'ACTIVE', 'SUSPENDED')),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_theatres_city
    ON theatres(city);

CREATE INDEX IF NOT EXISTS idx_theatres_partner_id
    ON theatres(partner_id);

-- 5. Screens
CREATE TABLE IF NOT EXISTS screens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    theatre_id UUID NOT NULL
        REFERENCES theatres(id)
        ON DELETE CASCADE,
    screen_name VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),

    UNIQUE (theatre_id, screen_name),
    UNIQUE (id, theatre_id)
);

CREATE INDEX IF NOT EXISTS idx_screens_theatre
    ON screens(theatre_id);

-- 6. Physical Seats
CREATE TABLE IF NOT EXISTS seats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    screen_id UUID NOT NULL
        REFERENCES screens(id)
        ON DELETE CASCADE,
    row_label VARCHAR(10) NOT NULL,
    seat_number INT NOT NULL
        CHECK (seat_number > 0),
    seat_type VARCHAR(30) NOT NULL
        CHECK (seat_type IN ('regular', 'premium', 'recliner')),

    UNIQUE (screen_id, row_label, seat_number),
    UNIQUE (screen_id, id)
);

-- 7. Shows
CREATE TABLE IF NOT EXISTS shows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    movie_id UUID NOT NULL
        REFERENCES movies(id),
    screen_id UUID NOT NULL
        REFERENCES screens(id),
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),

    CHECK (end_time > start_time),
    UNIQUE (id, screen_id)
);

CREATE INDEX IF NOT EXISTS idx_shows_movie
    ON shows(movie_id);

CREATE INDEX IF NOT EXISTS idx_shows_screen_time
    ON shows(screen_id, start_time);

-- 8. Show Seat Inventory & Hold Locks
CREATE TABLE IF NOT EXISTS show_seats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    show_id UUID NOT NULL,
    screen_id UUID NOT NULL,
    seat_id UUID NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'available'
        CHECK (status IN ('available', 'held', 'booked')),
    price NUMERIC(10, 2) NOT NULL
        CHECK (price >= 0),
    held_by UUID
        REFERENCES users(id),
    held_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW(),

    FOREIGN KEY (show_id, screen_id)
        REFERENCES shows(id, screen_id),
    FOREIGN KEY (screen_id, seat_id)
        REFERENCES seats(screen_id, id),

    UNIQUE (show_id, seat_id),
    CHECK (
        (status = 'held' AND held_until IS NOT NULL)
        OR
        (status <> 'held' AND held_until IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_show_seats_show_status
    ON show_seats(show_id, status);

CREATE INDEX IF NOT EXISTS idx_show_seats_held_by
    ON show_seats(held_by);

-- 9. Bookings & Booking Seats
CREATE TABLE IF NOT EXISTS bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL
        REFERENCES users(id),
    show_id UUID NOT NULL
        REFERENCES shows(id),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'CONFIRMED', 'FAILED', 'EXPIRED', 'CANCELLED')),
    total_amount NUMERIC(10, 2) NOT NULL
        CHECK (total_amount >= 0),
    seat_count INT NOT NULL DEFAULT 1
        CHECK (seat_count > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_bookings_user
    ON bookings(user_id);

CREATE INDEX IF NOT EXISTS idx_bookings_show
    ON bookings(show_id);

CREATE TABLE IF NOT EXISTS booking_seats (
    booking_id UUID NOT NULL
        REFERENCES bookings(id)
        ON DELETE CASCADE,
    seat_id UUID NOT NULL
        REFERENCES seats(id),

    PRIMARY KEY (booking_id, seat_id)
);

CREATE INDEX IF NOT EXISTS idx_booking_seats_seat
    ON booking_seats(seat_id);

-- 10. Payments (Idempotent Charge & Gateway Tracking)
CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id UUID NOT NULL
        REFERENCES bookings(id),
    idempotency_key TEXT NOT NULL UNIQUE,
    amount NUMERIC(10, 2) NOT NULL
        CHECK (amount >= 0),
    status TEXT NOT NULL DEFAULT 'INITIATED'
        CHECK (status IN ('INITIATED', 'SUCCEEDED', 'FAILED', 'REFUNDED')),
    gateway_ref TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payments_booking
    ON payments(booking_id);

-- 11. Transactional Outbox Events
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'PUBLISHED', 'DEAD_LETTER')),
    attempts INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_pending
    ON outbox_events (status, created_at)
    WHERE status = 'PENDING';
