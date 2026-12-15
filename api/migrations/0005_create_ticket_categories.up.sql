CREATE TABLE ticket_categories (
    id         UUID        PRIMARY KEY DEFAULT uuidv7(),
    event_id   UUID        NOT NULL REFERENCES events (id),
    name       TEXT        NOT NULL,
    price      BIGINT      NOT NULL CHECK (price >= 0),
    quota      INTEGER     NOT NULL CHECK (quota > 0),
    sold       INTEGER     NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (sold >= 0 AND sold <= quota)
);

CREATE INDEX ticket_categories_event_id_idx ON ticket_categories (event_id);
