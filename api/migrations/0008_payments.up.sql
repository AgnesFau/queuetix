CREATE TABLE payments (
  id UUID PRIMARY KEY DEFAULT uuidv7(),
  order_id UUID NOT NULL REFERENCES orders (id),
  provider TEXT NOT NULL CHECK (provider <> ''),
  provider_txn_id TEXT NOT NULL CHECK (provider_txn_id <> ''),
  transaction_status TEXT NOT NULL CHECK (transaction_status <> ''),
  raw_payload JSONB NOT NULL,
  received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT payments_txn_status UNIQUE (provider_txn_id, transaction_status)
);

CREATE INDEX payments_order ON payments (order_id);
