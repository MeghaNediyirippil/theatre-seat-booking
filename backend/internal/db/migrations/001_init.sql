-- btree_gist lets one exclusion constraint mix "=" on theatre_id with
-- "&&" (overlap) on a time range: it stops two shows overlapping on one screen.
CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;

CREATE TABLE theatres (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    location   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Each theatre has one screen, so the seat layout belongs to the theatre.
-- One row per physical seat lets every theatre have its own layout.
CREATE TABLE seats (
    id          BIGSERIAL PRIMARY KEY,
    theatre_id  BIGINT NOT NULL REFERENCES theatres(id) ON DELETE CASCADE,
    row_label   TEXT   NOT NULL CHECK (row_label ~ '^[A-Z]{1,2}$'),
    seat_number INT    NOT NULL CHECK (seat_number > 0),
    UNIQUE (theatre_id, row_label, seat_number)
);

CREATE TABLE shows (
    id               BIGSERIAL PRIMARY KEY,
    theatre_id       BIGINT NOT NULL REFERENCES theatres(id),
    movie_name       TEXT   NOT NULL CHECK (length(btrim(movie_name)) BETWEEN 1 AND 200),
    starts_at        TIMESTAMPTZ NOT NULL,
    ends_at          TIMESTAMPTZ NOT NULL,
    duration_minutes INT NOT NULL CHECK (duration_minutes BETWEEN 1 AND 600),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    -- One screen per theatre: two shows in the same theatre may not overlap.
    CONSTRAINT shows_no_overlap EXCLUDE USING gist (
        theatre_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    )
);
CREATE INDEX shows_theatre_starts_idx ON shows (theatre_id, starts_at);

-- A booking moves HELD -> CONFIRMED -> CANCELLED, or HELD -> EXPIRED/CANCELLED.
-- Name and phone are only known once the customer confirms at checkout.
CREATE TABLE bookings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    show_id         BIGINT NOT NULL REFERENCES shows(id),
    status          TEXT   NOT NULL CHECK (status IN ('HELD', 'CONFIRMED', 'CANCELLED', 'EXPIRED')),
    customer_name   TEXT,
    customer_phone  TEXT,
    hold_expires_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    confirmed_at    TIMESTAMPTZ,
    cancelled_at    TIMESTAMPTZ,
    CHECK (status <> 'HELD' OR hold_expires_at IS NOT NULL),
    CHECK (status <> 'CONFIRMED' OR (customer_name IS NOT NULL AND customer_phone IS NOT NULL))
);
CREATE INDEX bookings_phone_idx ON bookings (customer_phone);
CREATE INDEX bookings_show_idx  ON bookings (show_id);
CREATE INDEX bookings_held_expiry_idx ON bookings (hold_expires_at) WHERE status = 'HELD';

-- The seats of a booking. show_id is copied here so the partial unique index
-- below can enforce, inside the database, that a seat has at most ONE active
-- (held or confirmed) booking per show. Cancelling or expiring a booking sets
-- is_active = false, which frees the seat while keeping the history.
CREATE TABLE booking_seats (
    booking_id UUID   NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    show_id    BIGINT NOT NULL REFERENCES shows(id),
    seat_id    BIGINT NOT NULL REFERENCES seats(id),
    is_active  BOOLEAN NOT NULL DEFAULT true,
    PRIMARY KEY (booking_id, seat_id)
);
CREATE UNIQUE INDEX booking_seats_one_active_per_seat
    ON booking_seats (show_id, seat_id) WHERE is_active;
