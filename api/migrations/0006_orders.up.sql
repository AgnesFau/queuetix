CREATE TABLE orders (
  id UUID PRIMARY KEY DEFAULT uuidv7(),
  user_id UUID NOT NULL REFERENCES users (id),
  event_id UUID NOT NULL REFERENCES events (id),
  status TEXT NOT NULL DEFAULT 'PENDING'
    CHECK (status IN ('PENDING', 'PAID', 'EXPIRED', 'FAILED', 'CANCELLED', 'PAID_LATE')),
  total_amount BIGINT NOT NULL CHECK (total_amount >= 0),
  expires_at TIMESTAMPTZ NOT NULL,
  idempotency_key TEXT NOT NULL CHECK (idempotency_key <> ''),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  paid_at TIMESTAMPTZ,
  CONSTRAINT orders_user_idempotency_key UNIQUE (user_id, idempotency_key)
);

CREATE UNIQUE INDEX orders_one_pending_per_event ON orders (user_id, event_id) WHERE status = 'PENDING';
CREATE INDEX orders_user_created ON orders (user_id, created_at DESC);
CREATE INDEX orders_event ON orders (event_id);
