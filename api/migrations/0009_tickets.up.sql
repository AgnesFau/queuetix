CREATE TABLE tickets (
  id UUID PRIMARY KEY DEFAULT uuidv7(),
  order_id UUID NOT NULL REFERENCES orders (id),
  category_id UUID NOT NULL REFERENCES ticket_categories (id),
  user_id UUID NOT NULL REFERENCES users (id),
  code TEXT NOT NULL CHECK (code <> ''),
  status TEXT NOT NULL DEFAULT 'VALID' CHECK (status IN ('VALID', 'USED')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT tickets_code UNIQUE (code)
);

CREATE INDEX tickets_order ON tickets (order_id);
CREATE INDEX tickets_user_created ON tickets (user_id, created_at DESC);
CREATE INDEX tickets_category ON tickets (category_id);
