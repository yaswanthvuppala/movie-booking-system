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

ALTER TABLE theatres
    ALTER COLUMN status SET DEFAULT 'PENDING_APPROVAL';
