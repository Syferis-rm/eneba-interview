-- +goose Up

CREATE TABLE platforms (
    id       smallserial PRIMARY KEY,
    slug     text NOT NULL UNIQUE,
    name     text NOT NULL,
    icon_url text
);

CREATE TABLE regions (
    id          smallserial PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    name        text NOT NULL,
    -- Shown on the product page, e.g. "Can be activated in: Europe".
    activation_note text NOT NULL DEFAULT ''
);

-- One row = one sellable SKU (game + platform + region), like an Eneba
-- listing: "Elden Ring Steam Key GLOBAL". Price is NOT here; see offers.
CREATE TABLE products (
    id              bigserial PRIMARY KEY,
    slug            text NOT NULL UNIQUE,
    title           text NOT NULL,
    description     text NOT NULL DEFAULT '',
    cover_url       text,
    -- text + CHECK instead of an ENUM type: adding a kind later is a
    -- one-line constraint change instead of ALTER TYPE.
    kind            text NOT NULL CHECK (kind IN ('game', 'dlc', 'gift_card', 'subscription')),
    platform_id     smallint NOT NULL REFERENCES platforms (id),
    region_id       smallint NOT NULL REFERENCES regions (id),
    msrp_cents      integer CHECK (msrp_cents > 0),
    -- Links the different platform/region SKUs of the same game
    -- (the "other editions" switcher on the product page).
    game_group      text NOT NULL,
    search_aliases  text[] NOT NULL DEFAULT '{}',
    -- Popularity before we have real sales; used for "best sellers" and as
    -- a search ranking tie-breaker.
    seed_popularity integer NOT NULL DEFAULT 0,
    release_date    date,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (game_group, platform_id, region_id)
);
CREATE INDEX products_platform_idx ON products (platform_id);
CREATE INDEX products_region_idx ON products (region_id);

CREATE TABLE sellers (
    id          serial PRIMARY KEY,
    name        text NOT NULL UNIQUE,
    rating      numeric(2, 1) NOT NULL CHECK (rating BETWEEN 0 AND 5),
    sales_count integer NOT NULL DEFAULT 0 CHECK (sales_count >= 0),
    joined_at   date NOT NULL
);

-- An offer is one seller selling one product at one price.
-- One product has many offers; that is what the product page compares.
CREATE TABLE offers (
    id          bigserial PRIMARY KEY,
    product_id  bigint NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    seller_id   integer NOT NULL REFERENCES sellers (id),
    price_cents integer NOT NULL CHECK (price_cents > 0),
    currency    char(3) NOT NULL DEFAULT 'EUR',
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (product_id, seller_id) -- a seller lists a product once
);
CREATE INDEX offers_seller_idx ON offers (seller_id);

CREATE TABLE offer_price_history (
    id          bigserial PRIMARY KEY,
    offer_id    bigint NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    price_cents integer NOT NULL CHECK (price_cents > 0),
    recorded_at timestamptz NOT NULL
);
CREATE INDEX offer_price_history_offer_idx ON offer_price_history (offer_id, recorded_at);

-- Stock is derived from this table (count of available keys) and is never
-- stored as a separate counter that could drift out of sync.
CREATE TABLE digital_keys (
    id             bigserial PRIMARY KEY,
    offer_id       bigint NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    code           text NOT NULL UNIQUE,
    status         text NOT NULL DEFAULT 'available'
                   CHECK (status IN ('available', 'reserved', 'sold')),
    order_id       uuid, -- FK to orders is added in 00004_commerce
    reserved_until timestamptz,
    sold_at        timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    -- A key is attached to an order exactly when it is not available.
    -- Together with the single order_id column this makes it structurally
    -- impossible for one key to belong to two orders.
    CONSTRAINT digital_keys_order_matches_status
        CHECK ((status = 'available') = (order_id IS NULL))
);
-- Partial index: stock counts and key reservation only ever look at
-- available keys of one offer, so index exactly that.
CREATE INDEX digital_keys_available_idx ON digital_keys (offer_id) WHERE status = 'available';
CREATE INDEX digital_keys_order_idx ON digital_keys (order_id) WHERE order_id IS NOT NULL;

-- +goose Down
DROP TABLE digital_keys;
DROP TABLE offer_price_history;
DROP TABLE offers;
DROP TABLE sellers;
DROP TABLE products;
DROP TABLE regions;
DROP TABLE platforms;
