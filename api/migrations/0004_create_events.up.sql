CREATE TABLE events (
    id             UUID        PRIMARY KEY DEFAULT uuidv7(),
    slug           TEXT        NOT NULL UNIQUE,
    name           TEXT        NOT NULL,
    venue          TEXT        NOT NULL,
    starts_at      TIMESTAMPTZ NOT NULL,
    sale_opens_at  TIMESTAMPTZ NOT NULL,
    sale_closes_at TIMESTAMPTZ NOT NULL,
    admission_rate INTEGER     NOT NULL DEFAULT 200 CHECK (admission_rate > 0),
    status         TEXT        NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PUBLISHED', 'CLOSED')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (sale_opens_at < sale_closes_at),
    CHECK (sale_closes_at <= starts_at)
);
