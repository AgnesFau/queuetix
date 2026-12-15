CREATE TABLE order_items (
  id UUID PRIMARY KEY DEFAULT uuidv7(),
  order_id UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
  category_id UUID NOT NULL REFERENCES ticket_categories (id),
  quantity INT NOT NULL CHECK (quantity > 0),
  unit_price BIGINT NOT NULL CHECK (unit_price >= 0),
  CONSTRAINT order_items_order_category UNIQUE (order_id, category_id)
);

CREATE INDEX order_items_category ON order_items (category_id);
