-- Live USD/CNY FX cache and community shop submission audit log

CREATE TABLE IF NOT EXISTS fx_rates (
    currency    TEXT PRIMARY KEY,
    rate_to_usd NUMERIC(12,6) NOT NULL,
    source      TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS shop_submissions (
    id             BIGSERIAL PRIMARY KEY,
    submitted_url  TEXT NOT NULL,
    canonical_url  TEXT NOT NULL DEFAULT '',
    platform       TEXT NOT NULL DEFAULT '',
    shop_token     TEXT NOT NULL DEFAULT '',
    shop_name      TEXT NOT NULL DEFAULT '',
    note           TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL,
    matched_offers INTEGER NOT NULL DEFAULT 0,
    message        TEXT NOT NULL DEFAULT '',
    submitter_ip   TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_shop_submissions_created ON shop_submissions (created_at DESC);
