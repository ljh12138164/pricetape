package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http/httptrace"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
)

const (
	ShopTimeout           = 35 * time.Second
	demoteAfterInactivity = 72 * time.Hour
	maxBackoff            = 6 * time.Hour
	interShopCooldown     = 200 * time.Millisecond
	maxConcurrentShops    = 2
)

type Options struct {
	TickInterval time.Duration
	HotInterval  time.Duration
	WarmInterval time.Duration
	ColdInterval time.Duration
	FXFetcher    func(ctx context.Context) (float64, string, error)
}

type Scheduler struct {
	store    db.Repository
	registry *connectors.Registry
	opts     Options
	logger   *slog.Logger
	lastFX   time.Time
}

func New(store db.Repository, registry *connectors.Registry, opts Options, logger *slog.Logger) *Scheduler {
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
	s.refreshFX(ctx)
	s.runDue(ctx, false)

	ticker := time.NewTicker(s.opts.TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.opts.FXFetcher != nil && time.Since(s.lastFX) >= 12*time.Hour {
				s.refreshFX(ctx)
			}
			s.runDue(ctx, false)
		}
	}
}

func (s *Scheduler) refreshFX(ctx context.Context) {
	if s.opts.FXFetcher == nil {
		return
	}
	fxCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rate, source, err := s.opts.FXFetcher(fxCtx)
	if err != nil {
		s.logger.Warn("fx refresh failed; keeping cached rate", "err", err)
		return
	}
	if err := s.store.UpsertFXRate(fxCtx, "CNY", rate, source); err != nil {
		s.logger.Warn("fx persist failed", "err", err)
		return
	}
	s.lastFX = time.Now()
	s.logger.Info("fx rate updated", "usd_cny", rate, "source", source)
}

// RunAllOnce refreshes enabled shops outside failure backoff.
func (s *Scheduler) RunAllOnce(ctx context.Context) (okCount, errCount int) {
	return s.runDue(ctx, true)
}

func (s *Scheduler) runDue(ctx context.Context, all bool) (okCount, errCount int) {
	// Expiration must not wait for the next upstream retry.
	if err := s.store.ExpireStaleOffers(ctx); err != nil {
		s.logger.Warn("expire stale offers failed", "err", err)
	}
	shops, err := s.store.ListDueShops(ctx, all)
	if err != nil {
		s.logger.Error("list due shops failed", "err", err)
		return 0, 1
	}
	if len(shops) == 0 {
		return 0, 0
	}

	var okAtomic, errAtomic atomic.Int64
	sem := make(chan struct{}, maxConcurrentShops)
	var wg sync.WaitGroup

	for i, sh := range shops {
		if ctx.Err() != nil {
			break
		}
		if i > 0 {
			select {
			case <-ctx.Done():
				wg.Wait()
				return int(okAtomic.Load()), int(errAtomic.Load())
			case <-time.After(interShopCooldown):
			}
		}

		select {
		case <-ctx.Done():
			wg.Wait()
			return int(okAtomic.Load()), int(errAtomic.Load())
		case sem <- struct{}{}:
		}

		wg.Add(1)
		go func(shop domain.Shop) {
			defer wg.Done()
			defer func() { <-sem }()
			affected, err := s.collectShop(ctx, shop)
			if err != nil {
				errAtomic.Add(1)
			} else {
				okAtomic.Add(1)
			}
			if len(affected) > 0 {
				if err := s.store.RecomputeAnomalies(ctx, affected); err != nil {
					s.logger.Warn("recompute anomalies failed", "shop", shop.Token, "err", err)
				}
			}
		}(sh)
	}
	wg.Wait()
	return int(okAtomic.Load()), int(errAtomic.Load())
}

func (s *Scheduler) collectShop(ctx context.Context, sh domain.Shop) ([]string, error) {
	start := time.Now()
	shopCtx, cancel := context.WithTimeout(ctx, ShopTimeout)
	defer cancel()

	var shopName string
	var rawItems []connectors.RawItem
	var err error
	if conn, ok := s.registry.Get(sh.Platform); ok {
		shopName, rawItems, err = fetchShop(shopCtx, conn, sh)
	} else {
		err = errors.New("unsupported shop platform")
	}
	// An empty feed cannot establish freshness for previously collected offers.
	if err == nil && len(rawItems) == 0 && sh.LastCollectedAt != nil {
		err = errors.New("upstream returned an empty catalog")
	}
	durMs := int(time.Since(start).Milliseconds())
	if err != nil {
		nextAt := NextFailureCollectAt(time.Now(), sh.ConsecutiveFails+1, errors.Is(err, connectors.ErrWAFOrRateLimited))
		affected, recErr := s.store.RecordShopFailure(ctx, sh.Token, err.Error(), nextAt, durMs)
		if recErr != nil {
			s.logger.Warn("record shop failure failed", "shop", sh.Token, "err", recErr)
		}
		s.logger.Warn("shop collect failed",
			"shop", sh.Token, "platform", sh.Platform, "fails", sh.ConsecutiveFails+1,
			"deactivated_products", len(affected),
			"next_at", nextAt.Format(time.RFC3339), "err", err)
		return nil, err
	}

	inputs, stats := MatchOffers(rawItems)
	now := time.Now()
	scheduleNext := func(anyInStock, anyChanged bool) (string, time.Time) {
		tier := NextTier(sh.Tier, anyInStock, anyChanged, sh.LastChangedAt, now)
		return tier, now.Add(s.tierInterval(tier))
	}

	outcome, err := s.store.UpsertShopOffers(ctx, sh, shopName, len(rawItems), inputs, scheduleNext, durMs)
	if err != nil {
		s.logger.Error("persist shop offers failed", "shop", sh.Token, "err", err)
		return nil, err
	}

	s.logger.Info("shop collected",
		"shop", sh.Token, "platform", sh.Platform, "tier", outcome.NextTier,
		"raw", len(rawItems), "matched", outcome.OffersUpserted, "match_pct", stats.MatchPct,
		"in_stock", stats.InStock, "invalid_price", stats.InvalidPrice,
		"unmatched", stats.Unmatched, "duplicate", stats.Duplicate,
		"changed", outcome.AnyChanged, "ms", durMs)
	return outcome.AffectedProducts, nil
}

// Allow one fresh DNS lookup and dial for a previously reachable shop.
// Once a connection was handed to HTTP, never repeat the shop or any of its requests.
func fetchShop(ctx context.Context, conn connectors.Connector, sh domain.Shop) (string, []connectors.RawItem, error) {
	var connected atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
	name, items, err := conn.FetchShop(httptrace.WithClientTrace(ctx, trace), sh.BaseURL)
	if err == nil || sh.LastCollectedAt == nil || connected.Load() || ctx.Err() != nil {
		return name, items, err
	}
	var dns *net.DNSError
	var op *net.OpError
	var netErr net.Error
	retryDNS := errors.As(err, &dns) && (dns.IsNotFound || dns.Timeout() || dns.Temporary())
	retryDial := errors.As(err, &op) && op.Op == "dial" && (op.Timeout() || errors.Is(op, syscall.ENETUNREACH))
	retryTLSTimeout := errors.Is(err, connectors.ErrTLSHandshake) && errors.As(err, &netErr) && netErr.Timeout()
	if !retryDNS && !retryDial && !retryTLSTimeout {
		return name, items, err
	}
	select {
	case <-ctx.Done():
		return name, nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return conn.FetchShop(ctx, sh.BaseURL)
	}
}

type MatchStats struct {
	InvalidPrice, Unmatched, Duplicate, InStock int
	MatchPct                                    float64
}

// MatchOffers applies the same pricing, classification and deduplication rules to discovery and collection.
func MatchOffers(rawItems []connectors.RawItem) ([]db.UpsertOfferInput, MatchStats) {
	var stats MatchStats
	seen := make(map[string]bool)
	var inputs []db.UpsertOfferInput
	for _, raw := range rawItems {
		if raw.Price <= 0 || math.IsNaN(raw.Price) || math.IsInf(raw.Price, 0) {
			stats.InvalidPrice++
			continue
		}
		productSlug := domain.ClassifyProduct(raw.Title, raw.VariantName, raw.CategoryName)
		if productSlug == "" {
			stats.Unmatched++
			continue
		}
		if seen[raw.SourceKey] {
			stats.Duplicate++
			continue
		}
		seen[raw.SourceKey] = true
		if raw.InStock {
			stats.InStock++
		}
		inputs = append(inputs, db.UpsertOfferInput{
			SourceKey:     raw.SourceKey,
			VerifyRef:     raw.VerifyRef,
			ProductSlug:   productSlug,
			DeliveryType:  domain.ClassifyDelivery(raw.Title, raw.VariantName, raw.CategoryName),
			Title:         raw.Title,
			VariantName:   raw.VariantName,
			CategoryName:  raw.CategoryName,
			Description:   domain.SanitizeDescription(raw.Description),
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

	if len(rawItems) > 0 {
		stats.MatchPct = math.Round(10000*float64(len(inputs))/float64(len(rawItems))) / 100
	}
	return inputs, stats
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
func NextTier(currentTier string, anyInStock, anyChanged bool, lastChangedAt *time.Time, now time.Time) string {
	if anyInStock {
		if currentTier == domain.TierCold || currentTier == "" {
			return domain.TierWarm
		}
		return currentTier
	}
	if anyChanged {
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
