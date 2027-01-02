-- Performance indexes for shop stability stats and active product offer sorting
CREATE INDEX IF NOT EXISTS idx_collect_runs_started_shop_status
    ON collect_runs (started_at DESC, shop_token) INCLUDE (status);

CREATE INDEX IF NOT EXISTS idx_offers_active_product_sort
    ON offers (product_slug, in_stock DESC, is_anomaly ASC, price ASC, id ASC)
    WHERE is_active = TRUE;
