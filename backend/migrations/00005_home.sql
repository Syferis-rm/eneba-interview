-- +goose Up

-- Homepage layout only: which blocks appear, in what order, with what
-- settings. The content itself comes from each block's provider tables below.
CREATE TABLE home_blocks (
    id       serial PRIMARY KEY,
    position integer NOT NULL,
    type     text NOT NULL, -- matches a registered Go provider, e.g. 'hero_banner'
    title    text NOT NULL DEFAULT '',
    enabled  boolean NOT NULL DEFAULT true,
    -- Provider-specific settings, e.g. {"collection": "top-rpg", "limit": 12}.
    config   jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX home_blocks_position_idx ON home_blocks (position) WHERE enabled;

-- ---- banner provider ----
CREATE TABLE banners (
    id        serial PRIMARY KEY,
    title     text NOT NULL,
    subtitle  text NOT NULL DEFAULT '',
    image_url text NOT NULL,
    cta_label text NOT NULL,
    cta_href  text NOT NULL,
    starts_at timestamptz NOT NULL DEFAULT now(),
    ends_at   timestamptz, -- NULL = no end date
    priority  integer NOT NULL DEFAULT 0
);

-- ---- deals provider ----
CREATE TABLE deals (
    id        serial PRIMARY KEY,
    offer_id  bigint NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    badge     text NOT NULL DEFAULT '',
    starts_at timestamptz NOT NULL DEFAULT now(),
    ends_at   timestamptz
);

-- ---- collection provider ----
CREATE TABLE collections (
    slug text PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE collection_items (
    collection_slug text NOT NULL REFERENCES collections (slug) ON DELETE CASCADE,
    product_id      bigint NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    position        integer NOT NULL,
    PRIMARY KEY (collection_slug, product_id)
);

-- best-sellers provider has no table of its own: it aggregates order_items.

-- +goose Down
DROP TABLE collection_items;
DROP TABLE collections;
DROP TABLE deals;
DROP TABLE banners;
DROP TABLE home_blocks;
