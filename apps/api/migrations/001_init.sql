-- PriceTape initial PostgreSQL 18 schema

CREATE TABLE IF NOT EXISTS products (
    slug                TEXT PRIMARY KEY,
    brand               TEXT NOT NULL,
    display_name        TEXT NOT NULL,
    subtitle            TEXT NOT NULL DEFAULT '',
    official_price_usd  NUMERIC(10,2) NOT NULL DEFAULT 0,
    official_period     TEXT NOT NULL DEFAULT 'month',
    official_url        TEXT NOT NULL DEFAULT '',
    sort_order          INTEGER NOT NULL DEFAULT 100
);

CREATE TABLE IF NOT EXISTS shops (
    token               TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    platform            TEXT NOT NULL,
    base_url            TEXT NOT NULL,
    tier                TEXT NOT NULL DEFAULT 'warm',
    verifiable          BOOLEAN NOT NULL DEFAULT TRUE,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    consecutive_fails   INTEGER NOT NULL DEFAULT 0,
    next_collect_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_collected_at   TIMESTAMPTZ,
    last_changed_at     TIMESTAMPTZ,
    last_error          TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shops_due ON shops (enabled, next_collect_at);

CREATE TABLE IF NOT EXISTS offers (
    id                  BIGSERIAL PRIMARY KEY,
    shop_token          TEXT NOT NULL REFERENCES shops(token) ON DELETE CASCADE,
    source_key          TEXT NOT NULL,
    product_slug        TEXT NOT NULL REFERENCES products(slug),
    delivery_type       TEXT NOT NULL,
    title               TEXT NOT NULL,
    variant_name        TEXT NOT NULL DEFAULT '',
    category_name       TEXT NOT NULL DEFAULT '',
    price               NUMERIC(12,2) NOT NULL,
    currency            TEXT NOT NULL DEFAULT 'CNY',
    stock_count         INTEGER,
    in_stock            BOOLEAN NOT NULL DEFAULT FALSE,
    auto_delivery       BOOLEAN NOT NULL DEFAULT FALSE,
    warranty_label      TEXT NOT NULL DEFAULT '',
    risk_flags          TEXT[] NOT NULL DEFAULT '{}',
    is_anomaly          BOOLEAN NOT NULL DEFAULT FALSE,
    anomaly_reason      TEXT NOT NULL DEFAULT '',
    source_url          TEXT NOT NULL,
    verify_ref          TEXT NOT NULL DEFAULT '',
    first_seen_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_observed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_verified_at    TIMESTAMPTZ,
    last_changed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    UNIQUE (shop_token, source_key)
);

CREATE INDEX IF NOT EXISTS idx_offers_product_active ON offers (product_slug, is_active, in_stock, is_anomaly, price);
CREATE INDEX IF NOT EXISTS idx_offers_shop ON offers (shop_token, is_active);

CREATE TABLE IF NOT EXISTS offer_history (
    id                  BIGSERIAL PRIMARY KEY,
    offer_id            BIGINT NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    price               NUMERIC(12,2) NOT NULL,
    currency            TEXT NOT NULL DEFAULT 'CNY',
    stock_count         INTEGER,
    in_stock            BOOLEAN NOT NULL DEFAULT FALSE,
    event_type          TEXT NOT NULL DEFAULT 'observed',
    recorded_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_offer_history_offer_time ON offer_history (offer_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS idx_offer_history_events ON offer_history (recorded_at DESC) WHERE event_type IN ('price_drop', 'restock');

CREATE TABLE IF NOT EXISTS collect_runs (
    id                  BIGSERIAL PRIMARY KEY,
    shop_token          TEXT NOT NULL REFERENCES shops(token) ON DELETE CASCADE,
    status              TEXT NOT NULL,
    items_seen          INTEGER NOT NULL DEFAULT 0,
    offers_upserted     INTEGER NOT NULL DEFAULT 0,
    duration_ms         INTEGER NOT NULL DEFAULT 0,
    error_message       TEXT NOT NULL DEFAULT '',
    started_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_collect_runs_shop_time ON collect_runs (shop_token, started_at DESC);
