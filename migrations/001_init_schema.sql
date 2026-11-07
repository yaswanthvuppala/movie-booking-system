
CREATE TABLE movies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    title VARCHAR(200) NOT NULL,
    description TEXT,

    duration_minutes INT NOT NULL
        CHECK (duration_minutes > 0),

    language VARCHAR(50) NOT NULL,

    release_date DATE,

    created_at TIMESTAMPTZ DEFAULT NOW()
);


CREATE TABLE theatres (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    name VARCHAR(200) NOT NULL,

    address TEXT NOT NULL,

    city VARCHAR(100) NOT NULL,

    created_at TIMESTAMPTZ DEFAULT NOW()
);


CREATE TABLE screens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    theatre_id UUID NOT NULL
        REFERENCES theatres(id)
        ON DELETE CASCADE,

    screen_name VARCHAR(100) NOT NULL,

    created_at TIMESTAMPTZ DEFAULT NOW(),

    UNIQUE(theatre_id, screen_name),

    UNIQUE(id, theatre_id)
);



CREATE TABLE seats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    screen_id UUID NOT NULL
        REFERENCES screens(id)
        ON DELETE CASCADE,

    row_label VARCHAR(10) NOT NULL,

    seat_number INT NOT NULL
        CHECK (seat_number > 0),

    seat_type VARCHAR(30) NOT NULL
        CHECK (
            seat_type IN ('regular', 'premium', 'recliner')
        ),

    UNIQUE(screen_id, row_label, seat_number),

    UNIQUE(screen_id, id)
);


CREATE TABLE shows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    movie_id UUID NOT NULL
        REFERENCES movies(id),

    screen_id UUID NOT NULL
        REFERENCES screens(id),

    start_time TIMESTAMPTZ NOT NULL,

    end_time TIMESTAMPTZ NOT NULL,

    created_at TIMESTAMPTZ DEFAULT NOW(),

    CHECK (end_time > start_time),

    UNIQUE(id, screen_id)
);



CREATE TABLE show_seats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    show_id UUID NOT NULL,

    screen_id UUID NOT NULL,

    seat_id UUID NOT NULL,

    status VARCHAR(20) NOT NULL DEFAULT 'available'
        CHECK (
            status IN ('available', 'held', 'booked')
        ),

    price NUMERIC(10, 2) NOT NULL
        CHECK (price >= 0),

    held_until TIMESTAMPTZ,

    created_at TIMESTAMPTZ DEFAULT NOW(),

    FOREIGN KEY (show_id, screen_id)
        REFERENCES shows(id, screen_id),

    FOREIGN KEY (screen_id, seat_id)
        REFERENCES seats(screen_id, id),

    UNIQUE(show_id, seat_id),

    CHECK (
        (status = 'held' AND held_until IS NOT NULL)
        OR
        (status <> 'held' AND held_until IS NULL)
    )
);



CREATE INDEX idx_movies_title
ON movies(title);

CREATE INDEX idx_theatres_city
ON theatres(city);

CREATE INDEX idx_screens_theatre
ON screens(theatre_id);

CREATE INDEX idx_shows_movie
ON shows(movie_id);

CREATE INDEX idx_shows_screen_time
ON shows(screen_id, start_time);

CREATE INDEX idx_show_seats_show_status
ON show_seats(show_id, status);
