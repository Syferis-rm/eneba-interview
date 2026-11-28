-- +goose Up

-- When a pending order's key reservation ends. Stored on the order (and
-- copied to each key's reserved_until) so one indexed query can find
-- abandoned checkouts and give their keys back, even if Stripe's
-- "session expired" webhook never arrives (e.g. locally without
-- `stripe listen`).
ALTER TABLE orders ADD COLUMN expires_at timestamptz;

-- Only pending orders are ever swept, so only index those.
CREATE INDEX orders_pending_expiry_idx ON orders (expires_at) WHERE status = 'pending';

-- +goose Down
DROP INDEX orders_pending_expiry_idx;
ALTER TABLE orders DROP COLUMN expires_at;
