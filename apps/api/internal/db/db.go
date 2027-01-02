package db

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pricetape/internal/config"
	"pricetape/internal/domain"
)

type Repository interface {
	Close()
	Ping(ctx context.Context) error
	Migrate(ctx context.Context, migrationsDir string) error
	SyncCatalog(ctx context.Context, cat config.CatalogFile) error
	ExpireStaleOffers(ctx context.Context) error
	ListDueShops(ctx context.Context, all bool) ([]domain.Shop, error)
	UpsertShopOffers(
		ctx context.Context,
		shop domain.Shop,
		shopName string,
		itemsSeen int,
		inputs []UpsertOfferInput,
		scheduleNext func(anyInStock, anyChanged bool) (tier string, nextCollectAt time.Time),
		durationMs int,
	) (ShopSyncOutcome, error)
	RecordShopFailure(ctx context.Context, token string, errMsg string, nextCollectAt time.Time, durationMs int) ([]string, error)
	RecomputeAnomalies(ctx context.Context, productSlugs []string) error
	ListProducts(ctx context.Context) ([]domain.ProductSummary, error)
	ListProductOffers(ctx context.Context, f OfferFilter) ([]domain.Offer, error)
	GetOffer(ctx context.Context, id int64) (*domain.Offer, error)
	ApplyVerifiedItem(ctx context.Context, offerID int64, newPrice float64, newStock *int, newInStock bool) (*domain.Offer, bool, error)
	GetOfferHistory(ctx context.Context, offerID int64, days int) ([]domain.HistoryPoint, error)
	ListRecentFeedEvents(ctx context.Context, limit int) ([]domain.FeedEvent, error)
	UpsertFXRate(ctx context.Context, currency string, rateToUSD float64, source string) error
	GetFXInfo(ctx context.Context) (domain.FXInfo, error)
	CountEnabledShops(ctx context.Context) (int, error)
	FindShopByMatch(ctx context.Context, token, canonicalURL, standaloneHost string) (*domain.Shop, error)
	AdmitShop(ctx context.Context, shop domain.Shop) error
	RecordSubmission(ctx context.Context, rec domain.SubmissionRecord) error
}

const (
	// Deactivate stale offers after repeated failures once the grace window has elapsed,
	// avoiding churn on intermittent single-run timeouts while preventing dead shops from skewing prices.
	StaleFailureThreshold = 3
	StaleOfferGrace       = 2 * time.Hour
)

type Store struct {
	pool           *pgxpool.Pool
	shopStatsMu    sync.RWMutex
	shopStatsCache map[string]*domain.ShopStabilityStats
	shopStatsExp   time.Time
}

func Open(ctx context.Context, dsn string) (Repository, error) {
	if strings.EqualFold(strings.TrimSpace(dsn), "memory") {
		return NewMemStore(), nil
	}
	pcfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	pcfg.MaxConns = 4
	pcfg.MinConns = 0
	pcfg.MaxConnLifetime = 30 * time.Minute
	pcfg.MaxConnIdleTime = 5 * time.Minute
	if pcfg.ConnConfig.RuntimeParams == nil {
		pcfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	pcfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"

	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Migrate(ctx context.Context, migrationsDir string) error {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("read migrations dir %s: %w", migrationsDir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sqlBytes, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := s.pool.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("exec migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) SyncCatalog(ctx context.Context, cat config.CatalogFile) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, p := range cat.Products {
		_, err := tx.Exec(ctx, `
			INSERT INTO products (slug, brand, display_name, subtitle, official_price_usd, official_period, official_url, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (slug) DO UPDATE SET
				brand = EXCLUDED.brand,
				display_name = EXCLUDED.display_name,
				subtitle = EXCLUDED.subtitle,
				official_price_usd = EXCLUDED.official_price_usd,
				official_period = EXCLUDED.official_period,
				official_url = EXCLUDED.official_url,
				sort_order = EXCLUDED.sort_order`,
			p.Slug, p.Brand, p.DisplayName, p.Subtitle, p.OfficialPriceUSD, p.OfficialPeriod, p.OfficialURL, p.SortOrder,
		)
		if err != nil {
			return fmt.Errorf("upsert product %s: %w", p.Slug, err)
		}
	}

	staggerIdx := 0
	for _, src := range cat.Sources {
		tier := src.Tier
		if tier == "" {
			tier = domain.TierWarm
		}
		offsetSec := 0
		if src.Enabled && (src.Platform == "liandong" || src.Platform == "yunmao") {
			offsetSec = staggerIdx * 15
			staggerIdx++
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO shops (token, name, platform, base_url, tier, verifiable, enabled, next_collect_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW() + ($8 * INTERVAL '1 second'))
			ON CONFLICT (token) DO UPDATE SET
				name = CASE WHEN shops.name = '' THEN EXCLUDED.name ELSE shops.name END,
				platform = EXCLUDED.platform,
				base_url = EXCLUDED.base_url,
				verifiable = EXCLUDED.verifiable,
				enabled = EXCLUDED.enabled`,
			src.Token, src.Name, src.Platform, src.BaseURL, tier, src.Verifiable, src.Enabled, offsetSec,
		)
		if err != nil {
			return fmt.Errorf("upsert shop %s: %w", src.Token, err)
		}
	}

	seenAffected := make(map[string]struct{})
	deactRows, err := tx.Query(ctx, `
		UPDATE offers o SET is_active = FALSE
		FROM shops s
		WHERE o.shop_token = s.token AND o.is_active = TRUE AND s.enabled = FALSE
		RETURNING o.product_slug`)
	if err != nil {
		return fmt.Errorf("deactivate disabled shop offers: %w", err)
	}
	for deactRows.Next() {
		var slug string
		if err := deactRows.Scan(&slug); err != nil {
			deactRows.Close()
			return err
		}
		seenAffected[slug] = struct{}{}
	}
	deactRows.Close()
	if err := deactRows.Err(); err != nil {
		return err
	}

	if len(seenAffected) > 0 {
		affected := make([]string, 0, len(seenAffected))
		for slug := range seenAffected {
			affected = append(affected, slug)
		}
		if err := recomputeAnomaliesTx(ctx, tx, affected); err != nil {
			return fmt.Errorf("recompute anomalies after disabling shops: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) ListDueShops(ctx context.Context, all bool) ([]domain.Shop, error) {
	query := `
		SELECT token, name, platform, base_url, tier, verifiable, enabled,
		       consecutive_fails, next_collect_at, last_collected_at, last_changed_at, last_error
		FROM shops
		WHERE enabled = TRUE`
	if all {
		query += ` AND (consecutive_fails = 0 OR next_collect_at <= NOW())`
	} else {
		query += ` AND next_collect_at <= NOW()`
	}
	query += ` ORDER BY next_collect_at ASC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Shop
	for rows.Next() {
		var sh domain.Shop
		if err := rows.Scan(
			&sh.Token, &sh.Name, &sh.Platform, &sh.BaseURL, &sh.Tier, &sh.Verifiable, &sh.Enabled,
			&sh.ConsecutiveFails, &sh.NextCollectAt, &sh.LastCollectedAt, &sh.LastChangedAt, &sh.LastError,
		); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

type UpsertOfferInput struct {
	SourceKey     string
	VerifyRef     string
	ProductSlug   string
	DeliveryType  string
	Title         string
	VariantName   string
	CategoryName  string
	Description   string
	Price         float64
	Currency      string
	StockCount    *int
	InStock       bool
	AutoDelivery  bool
	WarrantyLabel string
	RiskFlags     []string
	SourceURL     string
}

type ShopSyncOutcome struct {
	OffersUpserted   int
	AnyChanged       bool
	AnyInStock       bool
	NextTier         string
	AffectedProducts []string
}

func (s *Store) UpsertShopOffers(
	ctx context.Context,
	shop domain.Shop,
	shopName string,
	itemsSeen int,
	inputs []UpsertOfferInput,
	scheduleNext func(anyInStock, anyChanged bool) (tier string, nextCollectAt time.Time),
	durationMs int,
) (ShopSyncOutcome, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ShopSyncOutcome{}, err
	}
	defer tx.Rollback(ctx)

	var outcome ShopSyncOutcome
	affected := make(map[string]struct{})
	seenKeys := make([]string, 0, len(inputs))

	for _, in := range inputs {
		seenKeys = append(seenKeys, in.SourceKey)
		affected[in.ProductSlug] = struct{}{}
		if in.InStock {
			outcome.AnyInStock = true
		}

		var existingID int64
		var oldPrice float64
		var oldCurrency, oldProduct string
		var oldInStock bool
		err := tx.QueryRow(ctx, `
			SELECT id, price::double precision, currency, in_stock, product_slug
			FROM offers
			WHERE shop_token = $1 AND source_key = $2`,
			shop.Token, in.SourceKey,
		).Scan(&existingID, &oldPrice, &oldCurrency, &oldInStock, &oldProduct)

		riskFlags := in.RiskFlags
		if riskFlags == nil {
			riskFlags = []string{}
		}
		quickAnomaly := domain.QuickAnomalyCheck(in.Price, in.Title, in.VariantName)

		if err == pgx.ErrNoRows {
			var newID int64
			err = tx.QueryRow(ctx, `
				INSERT INTO offers (
					shop_token, source_key, product_slug, delivery_type, title, variant_name, category_name,
					description, price, currency, stock_count, in_stock, auto_delivery, warranty_label, risk_flags,
					is_anomaly, anomaly_reason,
					source_url, verify_ref, first_seen_at, last_observed_at, last_changed_at, is_active
				) VALUES (
					$1, $2, $3, $4, $5, $6, $7,
					$8, $9, $10, $11, $12, $13, $14, $15,
					$16, $17,
					$18, $19, NOW(), NOW(), NOW(), TRUE
				) RETURNING id`,
				shop.Token, in.SourceKey, in.ProductSlug, in.DeliveryType, in.Title, in.VariantName, in.CategoryName,
				in.Description, in.Price, in.Currency, in.StockCount, in.InStock, in.AutoDelivery, in.WarrantyLabel, riskFlags,
				quickAnomaly.IsAnomaly, quickAnomaly.Reason,
				in.SourceURL, in.VerifyRef,
			).Scan(&newID)
			if err != nil {
				return outcome, fmt.Errorf("insert offer %s: %w", in.SourceKey, err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO offer_history (offer_id, price, currency, stock_count, in_stock, event_type)
				VALUES ($1, $2, $3, $4, $5, 'initial')`,
				newID, in.Price, in.Currency, in.StockCount, in.InStock,
			); err != nil {
				return outcome, err
			}
			outcome.OffersUpserted++
			outcome.AnyChanged = true
			continue
		}
		if err != nil {
			return outcome, err
		}

		affected[oldProduct] = struct{}{}
		eventType := detectChangeEvent(oldPrice, in.Price, oldCurrency, in.Currency, oldInStock, in.InStock)
		if eventType != "" {
			outcome.AnyChanged = true
		}

		_, err = tx.Exec(ctx, `
			UPDATE offers SET
				product_slug = $2,
				delivery_type = $3,
				title = $4,
				variant_name = $5,
				category_name = $6,
				description = CASE WHEN $7 <> '' THEN $7 ELSE description END,
				price = $8,
				currency = $9,
				stock_count = $10,
				in_stock = $11,
				auto_delivery = $12,
				warranty_label = $13,
				risk_flags = $14,
				is_anomaly = CASE WHEN $15 THEN TRUE ELSE is_anomaly END,
				anomaly_reason = CASE WHEN $15 THEN $16 ELSE anomaly_reason END,
				source_url = $17,
				verify_ref = $18,
				last_observed_at = NOW(),
				last_changed_at = CASE WHEN $19 <> '' THEN NOW() ELSE last_changed_at END,
				is_active = TRUE
			WHERE id = $1`,
			existingID, in.ProductSlug, in.DeliveryType, in.Title, in.VariantName, in.CategoryName,
			in.Description, in.Price, in.Currency, in.StockCount, in.InStock, in.AutoDelivery, in.WarrantyLabel, riskFlags,
			quickAnomaly.IsAnomaly, quickAnomaly.Reason,
			in.SourceURL, in.VerifyRef, eventType,
		)
		if err != nil {
			return outcome, fmt.Errorf("update offer %d: %w", existingID, err)
		}
		if eventType != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO offer_history (offer_id, price, currency, stock_count, in_stock, event_type)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				existingID, in.Price, in.Currency, in.StockCount, in.InStock, eventType,
			); err != nil {
				return outcome, err
			}
		}
		outcome.OffersUpserted++
	}

	// Only deactivate vanished items when the upstream actually returned a non-empty shop listing.
	if itemsSeen > 0 {
		var deactRows pgx.Rows
		if len(seenKeys) > 0 {
			deactRows, err = tx.Query(ctx, `
				UPDATE offers SET is_active = FALSE
				WHERE shop_token = $1 AND is_active = TRUE AND NOT (source_key = ANY($2))
				RETURNING product_slug`,
				shop.Token, seenKeys,
			)
		} else {
			deactRows, err = tx.Query(ctx, `
				UPDATE offers SET is_active = FALSE
				WHERE shop_token = $1 AND is_active = TRUE
				RETURNING product_slug`,
				shop.Token,
			)
		}
		if err != nil {
			return outcome, err
		}
		for deactRows.Next() {
			var slug string
			if err := deactRows.Scan(&slug); err != nil {
				deactRows.Close()
				return outcome, err
			}
			affected[slug] = struct{}{}
			outcome.AnyChanged = true
		}
		deactRows.Close()
		if err := deactRows.Err(); err != nil {
			return outcome, err
		}
	}

	nextTier, nextCollectAt := scheduleNext(outcome.AnyInStock, outcome.AnyChanged)
	outcome.NextTier = nextTier

	if _, err := tx.Exec(ctx, `
		UPDATE shops SET
			name = CASE WHEN $2 <> '' THEN $2 ELSE name END,
			tier = $3,
			consecutive_fails = 0,
			last_error = '',
			last_collected_at = NOW(),
			last_changed_at = CASE WHEN $4 THEN NOW() ELSE COALESCE(last_changed_at, NOW()) END,
			next_collect_at = $5
		WHERE token = $1`,
		shop.Token, shopName, nextTier, outcome.AnyChanged, nextCollectAt,
	); err != nil {
		return outcome, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO collect_runs (shop_token, status, items_seen, offers_upserted, duration_ms)
		VALUES ($1, 'ok', $2, $3, $4)`,
		shop.Token, itemsSeen, outcome.OffersUpserted, durationMs,
	); err != nil {
		return outcome, err
	}

	if err := tx.Commit(ctx); err != nil {
		return outcome, err
	}

	for slug := range affected {
		outcome.AffectedProducts = append(outcome.AffectedProducts, slug)
	}
	return outcome, nil
}

func (s *Store) RecordShopFailure(ctx context.Context, token string, errMsg string, nextCollectAt time.Time, durationMs int) ([]string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	var newFails int
	if err := tx.QueryRow(ctx, `
		UPDATE shops SET
			consecutive_fails = consecutive_fails + 1,
			last_error = $2,
			next_collect_at = $3
		WHERE token = $1
		RETURNING consecutive_fails`,
		token, errMsg, nextCollectAt,
	).Scan(&newFails); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO collect_runs (shop_token, status, duration_ms, error_message)
		VALUES ($1, 'error', $2, $3)`,
		token, durationMs, errMsg,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	// Keep the failure and cooldown even if price recomputation must be retried.
	if newFails < StaleFailureThreshold {
		return nil, nil
	}
	return s.expireStaleOffers(ctx, token)
}

func (s *Store) ExpireStaleOffers(ctx context.Context) error {
	_, err := s.expireStaleOffers(ctx, "")
	return err
}

func (s *Store) expireStaleOffers(ctx context.Context, token string) ([]string, error) {
	const stale = `o.shop_token = s.token AND s.enabled AND o.is_active
		AND s.consecutive_fails >= $1
		AND GREATEST(o.last_observed_at, o.last_verified_at) <= $2`
	cutoff := time.Now().Add(-StaleOfferGrace)
	rows, err := s.pool.Query(ctx, `
		SELECT o.shop_token, array_agg(DISTINCT o.product_slug)
		FROM offers o, shops s WHERE `+stale+` AND ($3 = '' OR o.shop_token = $3)
		GROUP BY o.shop_token`, StaleFailureThreshold, cutoff, token)
	if err != nil {
		return nil, err
	}
	type expiredShop struct {
		Token    string
		Products []string
	}
	shops, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expiredShop])
	if err != nil {
		return nil, err
	}
	var affected []string
	var failures error
	for _, sh := range shops {
		var changed bool
		// Recheck after locking. A refresh or single-item verification may have won the race.
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := lockProducts(ctx, tx, sh.Products); err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `
				UPDATE offers o SET is_active = FALSE FROM shops s
				WHERE `+stale+` AND o.shop_token = $3 AND o.product_slug = ANY($4)`,
				StaleFailureThreshold, cutoff, sh.Token, sh.Products)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
			changed = true
			return recomputeAnomaliesTx(ctx, tx, sh.Products)
		})
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("expire %s: %w", sh.Token, err))
			continue
		}
		if changed {
			affected = append(affected, sh.Products...)
		}
	}
	return affected, failures
}

// Lock only overlapping price groups, always in slug order, before reading medians.
func lockProducts(ctx context.Context, tx pgx.Tx, slugs []string) error {
	_, err := tx.Exec(ctx, `SELECT slug FROM products WHERE slug = ANY($1) ORDER BY slug FOR NO KEY UPDATE`, slugs)
	return err
}

func (s *Store) RecomputeAnomalies(ctx context.Context, productSlugs []string) error {
	if len(productSlugs) == 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockProducts(ctx, tx, productSlugs); err != nil {
			return err
		}
		return recomputeAnomaliesTx(ctx, tx, productSlugs)
	})
}

func recomputeAnomaliesTx(ctx context.Context, tx pgx.Tx, productSlugs []string) error {
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.product_slug, o.delivery_type, o.title, o.variant_name, o.price::double precision, o.currency, o.in_stock,
		       o.is_anomaly, o.anomaly_reason
		FROM offers o
		JOIN shops s ON s.token = o.shop_token
		WHERE o.is_active = TRUE AND s.enabled = TRUE AND o.product_slug = ANY($1)
		ORDER BY o.id`,
		productSlugs,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	var cands []domain.AnomalyCandidate
	var previous []domain.AnomalyMark
	for rows.Next() {
		var c domain.AnomalyCandidate
		var old domain.AnomalyMark
		if err := rows.Scan(&c.ID, &c.ProductSlug, &c.DeliveryType, &c.Title, &c.VariantName, &c.Price, &c.Currency, &c.InStock, &old.IsAnomaly, &old.Reason); err != nil {
			return err
		}
		cands = append(cands, c)
		previous = append(previous, old)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	marks := domain.EvaluateAnomalies(cands)

	for i, c := range cands {
		m := marks[c.ID]
		if previous[i] == m {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE offers SET is_anomaly = $2, anomaly_reason = $3
			WHERE id = $1 AND (is_anomaly IS DISTINCT FROM $2 OR anomaly_reason IS DISTINCT FROM $3)`,
			c.ID, m.IsAnomaly, m.Reason,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListProducts(ctx context.Context) ([]domain.ProductSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT
			p.slug, p.brand, p.display_name, p.subtitle,
			p.official_price_usd::double precision, p.official_period, p.official_url, p.sort_order,
			MIN(CASE WHEN o.is_active AND s.enabled AND o.in_stock AND NOT o.is_anomaly AND o.currency = 'CNY' THEN o.price::double precision END) AS lowest_cny,
			PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY o.price::double precision)
				FILTER (WHERE o.is_active AND s.enabled AND o.in_stock AND NOT o.is_anomaly AND o.currency = 'CNY') AS median_cny,
			COUNT(o.id) FILTER (WHERE o.is_active AND s.enabled) AS offer_count,
			COUNT(o.id) FILTER (WHERE o.is_active AND s.enabled AND o.in_stock AND NOT o.is_anomaly) AS in_stock_count,
			COUNT(o.id) FILTER (WHERE o.is_active AND s.enabled AND o.is_anomaly) AS anomaly_count,
			COUNT(DISTINCT o.shop_token) FILTER (WHERE o.is_active AND s.enabled) AS shop_count,
			MAX(GREATEST(o.last_observed_at, COALESCE(o.last_verified_at, o.last_observed_at))) FILTER (WHERE o.is_active AND s.enabled) AS latest_observed_at
		FROM products p
		LEFT JOIN offers o ON o.product_slug = p.slug AND o.is_active = TRUE
		LEFT JOIN shops s ON s.token = o.shop_token AND s.enabled = TRUE
		GROUP BY p.slug
		ORDER BY p.sort_order ASC, p.slug ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ProductSummary
	for rows.Next() {
		var ps domain.ProductSummary
		if err := rows.Scan(
			&ps.Slug, &ps.Brand, &ps.DisplayName, &ps.Subtitle,
			&ps.OfficialPriceUSD, &ps.OfficialPeriod, &ps.OfficialURL, &ps.SortOrder,
			&ps.LowestPriceCNY, &ps.MedianPriceCNY,
			&ps.OfferCount, &ps.InStockCount, &ps.AnomalyCount, &ps.ShopCount, &ps.LatestObservedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ps)
	}
	return out, rows.Err()
}

type OfferFilter struct {
	ProductSlug    string
	DeliveryType   string
	Platform       string
	InStockOnly    bool
	IncludeAnomaly bool
	Query          string
	Sort           string // price_asc | price_desc | freshest
	Limit          int
	AfterID        *int64 // Stable ID order for reading an entire product across multiple pages.
	Compact        bool   // Omit raw description and verify_ref for fast list responses.
}

func (s *Store) ListProductOffers(ctx context.Context, f OfferFilter) ([]domain.Offer, error) {
	if f.Limit <= 0 || f.Limit > 2000 {
		f.Limit = 100
	}
	args := []any{f.ProductSlug}
	conds := []string{"o.is_active = TRUE", "s.enabled = TRUE", "o.product_slug = $1"}

	if f.DeliveryType != "" && f.DeliveryType != "all" {
		args = append(args, f.DeliveryType)
		conds = append(conds, fmt.Sprintf("o.delivery_type = $%d", len(args)))
	}
	if f.Platform != "" && f.Platform != "all" {
		args = append(args, f.Platform)
		conds = append(conds, fmt.Sprintf("s.platform = $%d", len(args)))
	}
	if f.InStockOnly {
		conds = append(conds, "o.in_stock = TRUE")
	}
	if !f.IncludeAnomaly {
		conds = append(conds, "o.is_anomaly = FALSE")
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+q+"%")
		conds = append(conds, fmt.Sprintf("(o.title ILIKE $%d OR o.variant_name ILIKE $%d OR s.name ILIKE $%d)", len(args), len(args), len(args)))
	}

	// Match the ID-ordered cursor feed when price and timestamp tie on the prerendered page.
	orderBy := "o.in_stock DESC, o.is_anomaly ASC, (o.currency = 'CNY') DESC, o.price ASC, o.last_observed_at DESC, o.id ASC"
	switch f.Sort {
	case "price_desc":
		orderBy = "o.in_stock DESC, o.is_anomaly ASC, (o.currency = 'CNY') DESC, o.price DESC"
	case "freshest":
		orderBy = "GREATEST(o.last_observed_at, COALESCE(o.last_verified_at, o.last_observed_at)) DESC, (o.currency = 'CNY') DESC, o.price ASC"
	}

	if f.AfterID != nil {
		args = append(args, *f.AfterID)
		conds = append(conds, fmt.Sprintf("o.id > $%d", len(args)))
		orderBy = "o.id ASC"
	}
	descCol := "o.description"
	verifyRefCol := "o.verify_ref"
	if f.Compact {
		descCol = "''"
		verifyRefCol = "''"
	}
	args = append(args, f.Limit)
	query := fmt.Sprintf(`
		SELECT
			o.id, o.shop_token, s.name, s.platform, s.tier, s.verifiable,
			o.source_key, o.product_slug, o.delivery_type, o.title, o.variant_name, o.category_name, %s,
			o.price::double precision, o.currency, o.stock_count, o.in_stock, o.auto_delivery,
			o.warranty_label, o.risk_flags, o.is_anomaly, o.anomaly_reason,
			o.source_url, %s, s.base_url,
			o.first_seen_at, o.last_observed_at, o.last_verified_at, o.last_changed_at
		FROM offers o
		JOIN shops s ON s.token = o.shop_token
		WHERE %s
		ORDER BY %s
		LIMIT $%d`, descCol, verifyRefCol, strings.Join(conds, " AND "), orderBy, len(args))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Offer
	for rows.Next() {
		of, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, of)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.enrichOffersMeta(ctx, out)
	return out, nil
}

func (s *Store) GetOffer(ctx context.Context, id int64) (*domain.Offer, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT
			o.id, o.shop_token, s.name, s.platform, s.tier, s.verifiable,
			o.source_key, o.product_slug, o.delivery_type, o.title, o.variant_name, o.category_name, o.description,
			o.price::double precision, o.currency, o.stock_count, o.in_stock, o.auto_delivery,
			o.warranty_label, o.risk_flags, o.is_anomaly, o.anomaly_reason,
			o.source_url, o.verify_ref, s.base_url,
			o.first_seen_at, o.last_observed_at, o.last_verified_at, o.last_changed_at
		FROM offers o
		JOIN shops s ON s.token = o.shop_token
		WHERE o.id = $1 AND o.is_active = TRUE AND s.enabled = TRUE`, id)
	of, err := scanOffer(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	single := []domain.Offer{of}
	s.enrichOffersMeta(ctx, single)
	return &single[0], nil
}

func (s *Store) ApplyVerifiedItem(ctx context.Context, offerID int64, newPrice float64, newStock *int, newInStock bool) (*domain.Offer, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	var oldPrice float64
	var oldInStock bool
	var currency, productSlug, title, variantName string
	if err := tx.QueryRow(ctx, `
		SELECT price::double precision, in_stock, currency, product_slug, title, variant_name
		FROM offers WHERE id = $1 AND is_active = TRUE FOR UPDATE`, offerID,
	).Scan(&oldPrice, &oldInStock, &currency, &productSlug, &title, &variantName); err != nil {
		return nil, false, err
	}

	if newPrice <= 0 {
		newPrice = oldPrice
	}
	eventType := detectChangeEvent(oldPrice, newPrice, currency, currency, oldInStock, newInStock)
	changed := eventType != ""
	quickAnomaly := domain.QuickAnomalyCheck(newPrice, title, variantName)

	if _, err := tx.Exec(ctx, `
		UPDATE offers SET
			price = $2,
			stock_count = $3,
			in_stock = $4,
			is_anomaly = CASE WHEN $5 THEN TRUE ELSE is_anomaly END,
			anomaly_reason = CASE WHEN $5 THEN $6 ELSE anomaly_reason END,
			last_observed_at = NOW(),
			last_verified_at = NOW(),
			last_changed_at = CASE WHEN $7 <> '' THEN NOW() ELSE last_changed_at END
		WHERE id = $1`,
		offerID, newPrice, newStock, newInStock, quickAnomaly.IsAnomaly, quickAnomaly.Reason, eventType,
	); err != nil {
		return nil, false, err
	}

	if changed {
		if _, err := tx.Exec(ctx, `
			INSERT INTO offer_history (offer_id, price, currency, stock_count, in_stock, event_type)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			offerID, newPrice, currency, newStock, newInStock, eventType,
		); err != nil {
			return nil, false, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	if changed {
		_ = s.RecomputeAnomalies(ctx, []string{productSlug})
	}
	updated, err := s.GetOffer(ctx, offerID)
	return updated, changed, err
}

func (s *Store) GetOfferHistory(ctx context.Context, offerID int64, days int) ([]domain.HistoryPoint, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT price::double precision, currency, stock_count, in_stock, event_type, recorded_at
		FROM offer_history
		WHERE offer_id = $1 AND recorded_at >= NOW() - ($2 * INTERVAL '1 day')
		ORDER BY recorded_at ASC
		LIMIT 200`, offerID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.HistoryPoint
	for rows.Next() {
		var h domain.HistoryPoint
		if err := rows.Scan(&h.Price, &h.Currency, &h.StockCount, &h.InStock, &h.EventType, &h.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) ListRecentFeedEvents(ctx context.Context, limit int) ([]domain.FeedEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT
			h.id, o.id, o.product_slug, p.display_name, s.name,
			o.title, h.price::double precision, h.currency, h.in_stock, h.stock_count,
			h.event_type, o.source_url, h.recorded_at
		FROM offer_history h
		JOIN offers o ON o.id = h.offer_id
		JOIN products p ON p.slug = o.product_slug
		JOIN shops s ON s.token = o.shop_token
		WHERE h.event_type IN ('price_drop', 'restock')
		  AND o.is_active = TRUE AND s.enabled = TRUE AND o.is_anomaly = FALSE
		ORDER BY h.recorded_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.FeedEvent
	for rows.Next() {
		var e domain.FeedEvent
		if err := rows.Scan(
			&e.HistoryID, &e.OfferID, &e.ProductSlug, &e.ProductName, &e.ShopName,
			&e.Title, &e.Price, &e.Currency, &e.InStock, &e.StockCount,
			&e.EventType, &e.SourceURL, &e.RecordedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanOffer(row scanner) (domain.Offer, error) {
	var of domain.Offer
	err := row.Scan(
		&of.ID, &of.ShopToken, &of.ShopName, &of.Platform, &of.ShopTier, &of.ShopVerifiable,
		&of.SourceKey, &of.ProductSlug, &of.DeliveryType, &of.Title, &of.VariantName, &of.CategoryName, &of.Description,
		&of.Price, &of.Currency, &of.StockCount, &of.InStock, &of.AutoDelivery,
		&of.WarrantyLabel, &of.RiskFlags, &of.IsAnomaly, &of.AnomalyReason,
		&of.SourceURL, &of.VerifyRef, &of.ShopBaseURL,
		&of.FirstSeenAt, &of.LastObservedAt, &of.LastVerifiedAt, &of.LastChangedAt,
	)
	if err != nil {
		return of, err
	}
	of.DeliveryLabel = domain.DeliveryLabel(of.DeliveryType)
	if of.RiskFlags == nil {
		of.RiskFlags = []string{}
	}
	domain.EnrichOfferBilling(&of)
	return of, nil
}

func (s *Store) enrichOffersMeta(ctx context.Context, offers []domain.Offer) {
	if len(offers) == 0 {
		return
	}
	ids := make([]int64, 0, len(offers))
	shopSet := make(map[string]struct{}, len(offers))
	shopTokens := make([]string, 0, len(offers))
	for _, of := range offers {
		ids = append(ids, of.ID)
		if _, seen := shopSet[of.ShopToken]; !seen {
			shopSet[of.ShopToken] = struct{}{}
			shopTokens = append(shopTokens, of.ShopToken)
		}
	}

	// 1. Batched per-offer historical lows (scoped strictly to returned offer IDs).
	type histAgg struct {
		allLow  *float64
		low30d  *float64
		samples int
	}
	histByID := make(map[int64]histAgg, len(ids))
	if hRows, err := s.pool.Query(ctx, `
		SELECT
			offer_id,
			MIN(price::double precision) AS all_low,
			MIN(price::double precision) FILTER (WHERE recorded_at >= NOW() - INTERVAL '30 days') AS low_30d,
			COUNT(*)::int AS samples
		FROM offer_history
		WHERE offer_id = ANY($1) AND price > 0
		GROUP BY offer_id`, ids); err == nil {
		for hRows.Next() {
			var oid int64
			var agg histAgg
			if hRows.Scan(&oid, &agg.allLow, &agg.low30d, &agg.samples) == nil {
				histByID[oid] = agg
			}
		}
		hRows.Close()
	}

	// 2. Cached objective shop stability stats (60s TTL across all enabled shops to avoid 200k-row collect_runs scans per request).
	statsByShop := s.getShopStabilityStats(ctx)

	for i := range offers {
		if agg, ok := histByID[offers[i].ID]; ok {
			domain.ApplyHistoryStats(&offers[i], agg.allLow, agg.low30d, agg.samples)
		}
		if st, ok := statsByShop[offers[i].ShopToken]; ok {
			offers[i].ShopStats = st
		}
	}
}

func (s *Store) getShopStabilityStats(ctx context.Context) map[string]*domain.ShopStabilityStats {
	now := time.Now()
	s.shopStatsMu.RLock()
	if s.shopStatsCache != nil && now.Before(s.shopStatsExp) {
		cached := s.shopStatsCache
		s.shopStatsMu.RUnlock()
		return cached
	}
	s.shopStatsMu.RUnlock()

	statsByShop := make(map[string]*domain.ShopStabilityStats, 400)
	sRows, err := s.pool.Query(ctx, `
		WITH run_stats AS (
			SELECT
				shop_token,
				COUNT(*)::int AS total_7d,
				COUNT(*) FILTER (WHERE status = 'ok')::int AS ok_7d
			FROM collect_runs
			WHERE started_at >= NOW() - INTERVAL '7 days'
			GROUP BY shop_token
		),
		offer_stats AS (
			SELECT
				shop_token,
				COUNT(*)::int AS active_cnt,
				COUNT(*) FILTER (WHERE in_stock)::int AS stock_cnt,
				COUNT(*) FILTER (WHERE is_anomaly)::int AS anom_cnt
			FROM offers
			WHERE is_active = TRUE
			GROUP BY shop_token
		)
		SELECT
			s.token,
			GREATEST(1, FLOOR(EXTRACT(EPOCH FROM (NOW() - s.created_at)) / 86400)::int) AS tracked_days,
			COALESCE(r.total_7d, 0),
			COALESCE(r.ok_7d, 0),
			COALESCE(o.active_cnt, 0),
			COALESCE(o.stock_cnt, 0),
			COALESCE(o.anom_cnt, 0)
		FROM shops s
		LEFT JOIN run_stats r ON r.shop_token = s.token
		LEFT JOIN offer_stats o ON o.shop_token = s.token
		WHERE s.enabled = TRUE`)
	if err != nil {
		return statsByShop
	}
	for sRows.Next() {
		var tok string
		var tracked, total7d, ok7d, activeCnt, stockCnt, anomCnt int
		if sRows.Scan(&tok, &tracked, &total7d, &ok7d, &activeCnt, &stockCnt, &anomCnt) == nil {
			st := &domain.ShopStabilityStats{
				TrackedDays:   tracked,
				CollectRuns7d: total7d,
			}
			if total7d >= 3 {
				r := math.Round((float64(ok7d)/float64(total7d))*1000) / 10
				st.CollectSuccessRate7d = &r
			}
			if activeCnt > 0 {
				sr := math.Round((float64(stockCnt)/float64(activeCnt))*1000) / 10
				ar := math.Round((float64(anomCnt)/float64(activeCnt))*1000) / 10
				st.InStockRate = &sr
				st.AnomalyRate = &ar
			}
			statsByShop[tok] = st
		}
	}
	sRows.Close()

	s.shopStatsMu.Lock()
	s.shopStatsCache = statsByShop
	s.shopStatsExp = time.Now().Add(60 * time.Second)
	s.shopStatsMu.Unlock()
	return statsByShop
}

func detectChangeEvent(oldPrice, newPrice float64, oldCurrency, newCurrency string, oldInStock, newInStock bool) string {
	const eps = 0.005
	switch {
	case !oldInStock && newInStock:
		return "restock"
	case oldInStock && !newInStock:
		return "out_of_stock"
	case oldCurrency == newCurrency && newPrice+eps < oldPrice:
		return "price_drop"
	case oldCurrency == newCurrency && newPrice-eps > oldPrice:
		return "price_up"
	default:
		if oldCurrency != newCurrency || math.Abs(newPrice-oldPrice) > eps {
			return "observed"
		}
		return ""
	}
}

func (s *Store) UpsertFXRate(ctx context.Context, currency string, rateToUSD float64, source string) error {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" || rateToUSD <= 0 {
		return fmt.Errorf("invalid FX rate")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO fx_rates (currency, rate_to_usd, source, updated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (currency) DO UPDATE SET
			rate_to_usd = EXCLUDED.rate_to_usd,
			source = EXCLUDED.source,
			updated_at = NOW()`,
		currency, rateToUSD, strings.TrimSpace(source),
	)
	return err
}

func (s *Store) GetFXInfo(ctx context.Context) (domain.FXInfo, error) {
	var rate float64
	var source string
	var updatedAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT rate_to_usd::double precision, source, updated_at
		FROM fx_rates
		WHERE currency = 'CNY'`,
	).Scan(&rate, &source, &updatedAt)
	if err == pgx.ErrNoRows || rate <= 0 {
		return domain.FXInfo{USDCNY: domain.DefaultUSDCNYRate, Source: "fallback"}, nil
	}
	if err != nil {
		return domain.FXInfo{USDCNY: domain.DefaultUSDCNYRate, Source: "fallback"}, err
	}
	return domain.FXInfo{
		USDCNY:    math.Round(rate*10000) / 10000,
		Source:    source,
		UpdatedAt: &updatedAt,
	}, nil
}

func (s *Store) CountEnabledShops(ctx context.Context) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM shops WHERE enabled = TRUE`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) FindShopByMatch(ctx context.Context, token, canonicalURL, standaloneHost string) (*domain.Shop, error) {
	token = strings.TrimSpace(token)
	canonicalURL = strings.TrimRight(strings.TrimSpace(canonicalURL), "/")
	standaloneHost = strings.ToLower(strings.TrimSpace(standaloneHost))

	var sh domain.Shop
	err := s.pool.QueryRow(ctx, `
		SELECT token, name, platform, base_url, tier, verifiable, enabled,
		       consecutive_fails, next_collect_at, last_collected_at, last_changed_at, last_error
		FROM shops
		WHERE ($1 <> '' AND LOWER(token) = LOWER($1))
		   OR ($2 <> '' AND LOWER(RTRIM(base_url, '/')) = LOWER($2))
		   OR ($3 <> '' AND LOWER(base_url) ~ ('^https?://' || $3 || '(/|$)'))
		LIMIT 1`,
		token, canonicalURL, strings.ReplaceAll(standaloneHost, ".", `\.`),
	).Scan(
		&sh.Token, &sh.Name, &sh.Platform, &sh.BaseURL, &sh.Tier, &sh.Verifiable, &sh.Enabled,
		&sh.ConsecutiveFails, &sh.NextCollectAt, &sh.LastCollectedAt, &sh.LastChangedAt, &sh.LastError,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

func (s *Store) AdmitShop(ctx context.Context, shop domain.Shop) error {
	tier := shop.Tier
	if tier == "" {
		tier = domain.TierWarm
	}
	nextAt := shop.NextCollectAt
	if nextAt.IsZero() {
		nextAt = time.Now()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO shops (token, name, platform, base_url, tier, verifiable, enabled, next_collect_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (token) DO NOTHING`,
		shop.Token, shop.Name, shop.Platform, shop.BaseURL, tier, shop.Verifiable, shop.Enabled, nextAt,
	)
	return err
}

func (s *Store) RecordSubmission(ctx context.Context, rec domain.SubmissionRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO shop_submissions (
			submitted_url, canonical_url, platform, shop_token, shop_name,
			note, status, matched_offers, message, submitter_ip
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		rec.SubmittedURL, rec.CanonicalURL, rec.Platform, rec.ShopToken, rec.ShopName,
		rec.Note, rec.Status, rec.MatchedOffers, rec.Message, rec.SubmitterIP,
	)
	return err
}
