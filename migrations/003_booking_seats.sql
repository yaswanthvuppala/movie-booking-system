ALTER TABLE bookings
    ADD COLUMN IF NOT EXISTS seat_count INT NOT NULL DEFAULT 1
        CHECK (seat_count > 0);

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
