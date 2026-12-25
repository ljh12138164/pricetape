package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
)

const (
	demoteAfterInactivity = 72 * time.Hour
	maxBackoff            = 6 * time.Hour
	interShopCooldown     = 400 * time.Millisecond
)

type Options struct {
	TickInterval time.Duration
	HotInterval  time.Duration
	WarmInterval time.Duration
	ColdInterval time.Duration
}

type Scheduler struct {
	store    *db.Store
	registry *connectors.Registry
	opts     Options
	logger   *slog.Logger
}

func New(store *db.Store, registry *connectors.Registry, opts Options, logger *slog.Logger) *Scheduler {
	if opts.TickInterval <= 0 {
		opts.TickInterval = 30 * time.Second
	}
	if opts.HotInterval <= 0 {
		opts.HotInterval = 5 * time.Minute
	}
	if opts.WarmInterval <= 0 {
		opts.WarmInterval = 15 * time.Minute
	}
	if opts.ColdInterval <= 0 {
		opts.ColdInterval = 2 * time.Hour
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{store: store, registry: registry, opts: opts, logger: logger}
}

// Run starts the tiered background refresh loop until ctx is canceled.
func (s *Scheduler) Run(ctx context.Context) {
	s.logger.Info("scheduler started",
		"hot", s.opts.HotInterval, "warm", s.opts.WarmInterval, "cold", s.opts.ColdInterval)
	s.runDue(ctx, false)

	ticker := time.NewTicker(s.opts.TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDue(ctx, false)
		}
	}
}

// RunAllOnce runs a single pass across all enabled shops (used by `pricetape collect`).
func (s *Scheduler) RunAllOnce(ctx context.Context) (okCount, errCount int) {
	return s.runDue(ctx, true)
}

func (s *Scheduler) runDue(ctx context.Context, all bool) (okCount, errCount int) {
	shops, err := s.store.ListDueShops(ctx, all)
	if err != nil {
		s.logger.Error("list due shops failed", "err", err)
		return 0, 1
	}
	if len(shops) == 0 {
		return 0, 0
	}

	affectedSet := make(map[string]struct{})
	for i, sh := range shops {
		if ctx.Err() != nil {
			break
		}
		if i > 0 {
			select {
			case <-ctx.Done():
				return okCount, errCount
			case <-time.After(interShopCooldown):
			}
		}

		affected, err := s.collectShop(ctx, sh)
		if err != nil {
			errCount++
			continue
		}
		okCount++
		for _, slug := range affected {
			affectedSet[slug] = struct{}{}
		}
	}

	if len(affectedSet) > 0 {
		slugs := make([]string, 0, len(affectedSet))
		for slug := range affectedSet {
			slugs = append(slugs, slug)
		}
		if err := s.store.RecomputeAnomalies(ctx, slugs); err != nil {
			s.logger.Warn("recompute anomalies failed", "err", err)
		}
	}
	return okCount, errCount
}

func (s *Scheduler) collectShop(ctx context.Context, sh domain.Shop) ([]string, error) {
	conn, ok := s.registry.Get(sh.Platform)
	if !ok {
		return nil, nil
	}

	start := time.Now()
	shopCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	shopName, rawItems, err := conn.FetchShop(shopCtx, sh.BaseURL)
	durMs := int(time.Since(start).Milliseconds())
	if err != nil {
		nextAt := NextFailureCollectAt(time.Now(), sh.ConsecutiveFails+1, errors.Is(err, connectors.ErrWAFOrRateLimited))
		_ = s.store.RecordShopFailure(ctx, sh.Token, err.Error(), nextAt, durMs)
		s.logger.Warn("shop collect failed",
			"shop", sh.Token, "platform", sh.Platform, "fails", sh.ConsecutiveFails+1,
			"next_at", nextAt.Format(time.RFC3339), "err", err)
		return nil, err
	}

	inputs := make([]db.UpsertOfferInput, 0, len(rawItems))
	anyInStock := false
	for _, raw := range rawItems {
		if raw.Price <= 0 {
			continue
		}
		productSlug := domain.ClassifyProduct(raw.Title, raw.VariantName, raw.CategoryName)
		if productSlug == "" {
			continue
		}
		if raw.InStock {
			anyInStock = true
		}
		inputs = append(inputs, db.UpsertOfferInput{
			SourceKey:     raw.SourceKey,
			VerifyRef:     raw.VerifyRef,
			ProductSlug:   productSlug,
			DeliveryType:  domain.ClassifyDelivery(raw.Title, raw.VariantName, raw.CategoryName),
			Title:         raw.Title,
			VariantName:   raw.VariantName,
			CategoryName:  raw.CategoryName,
			Price:         raw.Price,
			Currency:      raw.Currency,
			StockCount:    raw.StockCount,
			InStock:       raw.InStock,
			AutoDelivery:  raw.AutoDelivery,
			WarrantyLabel: domain.ExtractWarranty(raw.Title, raw.VariantName, raw.Description),
			RiskFlags:     domain.ExtractRiskFlags(raw.Title, raw.VariantName, raw.Description),
			SourceURL:     raw.SourceURL,
		})
	}

	now := time.Now()
	nextTier := NextTier(sh.Tier, anyInStock, sh.LastChangedAt, now)
	nextAt := now.Add(s.tierInterval(nextTier))

	outcome, err := s.store.UpsertShopOffers(ctx, sh, shopName, len(rawItems), inputs, nextTier, nextAt, durMs)
	if err != nil {
		s.logger.Error("persist shop offers failed", "shop", sh.Token, "err", err)
		return nil, err
	}

	s.logger.Info("shop collected",
		"shop", sh.Token, "platform", sh.Platform, "tier", nextTier,
		"raw", len(rawItems), "matched", outcome.OffersUpserted, "changed", outcome.AnyChanged,
		"ms", durMs)
	return outcome.AffectedProducts, nil
}

func (s *Scheduler) tierInterval(tier string) time.Duration {
	switch tier {
	case domain.TierHot:
		return s.opts.HotInterval
	case domain.TierCold:
		return s.opts.ColdInterval
	default:
		return s.opts.WarmInterval
	}
}

// NextTier auto-demotes shops with zero in-stock AI offers and no changes for 72h to cold,
// and promotes cold shops back to warm as soon as stock returns.
func NextTier(currentTier string, anyInStock bool, lastChangedAt *time.Time, now time.Time) string {
	if anyInStock {
		if currentTier == domain.TierCold {
			return domain.TierWarm
		}
		if currentTier == "" {
			return domain.TierWarm
		}
		return currentTier
	}
	if lastChangedAt != nil && now.Sub(*lastChangedAt) >= demoteAfterInactivity {
		return domain.TierCold
	}
	if currentTier == "" {
		return domain.TierWarm
	}
	return currentTier
}

// NextFailureCollectAt computes exponential backoff; WAF/429 errors start from a longer base window.
func NextFailureCollectAt(now time.Time, consecutiveFails int, wafOrRateLimited bool) time.Time {
	base := 5 * time.Minute
	if wafOrRateLimited {
		base = 30 * time.Minute
	}
	shift := consecutiveFails - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 6 {
		shift = 6
	}
	delay := base << shift
	if delay > maxBackoff {
		delay = maxBackoff
	}
	return now.Add(delay)
}
