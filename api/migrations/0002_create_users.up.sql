CREATE TABLE users (
    id            UUID        PRIMARY KEY DEFAULT uuidv7(),
    email         TEXT        NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash TEXT,
    google_sub    TEXT        UNIQUE,
    name          TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
