-- +goose Up

CREATE TABLE carts (
    id         bigserial PRIMARY KEY,
    user_id    uuid NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Cart items point at an offer (a specific seller), not a product.
CREATE TABLE cart_items (
    cart_id           bigint NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    offer_id          bigint NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    quantity          integer NOT NULL CHECK (quantity BETWEEN 1 AND 10),
    -- Price when the item was added. Checkout always uses the current offer
    -- price; this is only kept so the cart can say "price changed".
    added_price_cents integer NOT NULL,
    added_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (cart_id, offer_id)
);

CREATE TABLE orders (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users (id),
    status            text NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'fulfilled', 'expired', 'failed')),
    total_cents       integer NOT NULL CHECK (total_cents >= 0),
    currency          char(3) NOT NULL DEFAULT 'EUR',
    stripe_session_id text UNIQUE,
    created_at        timestamptz NOT NULL DEFAULT now(),
    paid_at           timestamptz
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);

-- Snapshot of what was bought, so later edits to titles, prices or sellers
-- never rewrite a customer's order history.
CREATE TABLE order_items (
    id               bigserial PRIMARY KEY,
    order_id         uuid NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    offer_id         bigint NOT NULL REFERENCES offers (id),
    product_id       bigint NOT NULL REFERENCES products (id),
    product_title    text NOT NULL,
    product_slug     text NOT NULL,
    seller_name      text NOT NULL,
    unit_price_cents integer NOT NULL CHECK (unit_price_cents > 0),
    quantity         integer NOT NULL CHECK (quantity > 0)
);
CREATE INDEX order_items_order_idx ON order_items (order_id);
-- Best-sellers block aggregates recent sales per product.
CREATE INDEX order_items_product_idx ON order_items (product_id);

-- Every Stripe webhook event id we have processed. Inserting with
-- ON CONFLICT DO NOTHING turns duplicate deliveries into no-ops.
CREATE TABLE stripe_events (
    event_id    text PRIMARY KEY,
    type        text NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE digital_keys
    ADD CONSTRAINT digital_keys_order_fk FOREIGN KEY (order_id) REFERENCES orders (id);

-- +goose Down
ALTER TABLE digital_keys DROP CONSTRAINT digital_keys_order_fk;
DROP TABLE stripe_events;
DROP TABLE order_items;
DROP TABLE orders;
DROP TABLE cart_items;
DROP TABLE carts;
