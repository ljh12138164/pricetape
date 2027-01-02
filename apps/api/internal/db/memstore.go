package db

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/domain"
)

// MemStore is a thread-safe in-memory Repository for local dev previews (DATABASE_URL=memory)
// when Docker/PostgreSQL is unavailable. Production always uses PostgreSQL 18.
type MemStore struct {
	mu          sync.RWMutex
	products    map[string]config.ProductSeed
	shops       map[string]domain.Shop
	offers      map[int64]*memOffer
	offerByKey  map[string]int64
	history     map[int64][]memHistory
	fx          *domain.FXInfo
	submissions []domain.SubmissionRecord
	nextOfferID int64
	nextHistID  int64
}

type memOffer struct {
	offer    domain.Offer
	isActive bool
}

type memHistory struct {
	id    int64
	point domain.HistoryPoint
}

func NewMemStore() *MemStore {
	return &MemStore{
		products:    make(map[string]config.ProductSeed),
		shops:       make(map[string]domain.Shop),
		offers:      make(map[int64]*memOffer),
		offerByKey:  make(map[string]int64),
		history:     make(map[int64][]memHistory),
		nextOfferID: 1,
		nextHistID:  1,
	}
}

func (m *MemStore) Close()                                {}
func (m *MemStore) Ping(context.Context) error            { return nil }
func (m *MemStore) Migrate(context.Context, string) error { return nil }

func (m *MemStore) SyncCatalog(ctx context.Context, cat config.CatalogFile) error {
	m.mu.Lock()
	now := time.Now()
	for _, p := range cat.Products {
		m.products[p.Slug] = p
	}
	for _, src := range cat.Sources {
		tier := src.Tier
		if tier == "" {
			tier = domain.TierWarm
		}
		if cur, ok := m.shops[src.Token]; ok {
			if cur.Name == "" {
				cur.Name = src.Name
			}
			cur.Platform = src.Platform
			cur.BaseURL = src.BaseURL
			cur.Verifiable = src.Verifiable
			cur.Enabled = src.Enabled
			m.shops[src.Token] = cur
		} else {
			m.shops[src.Token] = domain.Shop{
				Token:         src.Token,
				Name:          src.Name,
				Platform:      src.Platform,
				BaseURL:       src.BaseURL,
				Tier:          tier,
				Verifiable:    src.Verifiable,
				Enabled:       src.Enabled,
				NextCollectAt: now,
			}
		}
	}
	affectedSet := make(map[string]struct{})
	for _, rec := range m.offers {
		if rec.isActive && !m.shopEnabledLocked(rec.offer.ShopToken) {
			rec.isActive = false
			affectedSet[rec.offer.ProductSlug] = struct{}{}
		}
	}
	m.recomputeAnomaliesLocked(affectedSet)
	m.mu.Unlock()
	return nil
}

func (m *MemStore) ListDueShops(_ context.Context, all bool) ([]domain.Shop, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	var out []domain.Shop
	for _, sh := range m.shops {
		if !sh.Enabled {
			continue
		}
		if (all && sh.ConsecutiveFails == 0) || !sh.NextCollectAt.After(now) {
			out = append(out, sh)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NextCollectAt.Equal(out[j].NextCollectAt) {
			return out[i].Token < out[j].Token
		}
		return out[i].NextCollectAt.Before(out[j].NextCollectAt)
	})
	return out, nil
}

func (m *MemStore) UpsertShopOffers(
	_ context.Context,
	shop domain.Shop,
	shopName string,
	itemsSeen int,
	inputs []UpsertOfferInput,
	scheduleNext func(anyInStock, anyChanged bool) (string, time.Time),
	_ int,
) (ShopSyncOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	var outcome ShopSyncOutcome
	affected := make(map[string]struct{})
	seen := make(map[string]struct{}, len(inputs))

	sh, exists := m.shops[shop.Token]
	if !exists {
		sh = shop
		sh.Enabled = true
	}
	if shopName != "" {
		sh.Name = shopName
	}

	for _, in := range inputs {
		key := shop.Token + "\x00" + in.SourceKey
		seen[key] = struct{}{}
		affected[in.ProductSlug] = struct{}{}
		if in.InStock {
			outcome.AnyInStock = true
		}

		riskFlags := append([]string(nil), in.RiskFlags...)
		if riskFlags == nil {
			riskFlags = []string{}
		}
		quick := domain.QuickAnomalyCheck(in.Price, in.Title, in.VariantName)

		if id, ok := m.offerByKey[key]; ok {
			rec := m.offers[id]
			old := rec.offer
			affected[old.ProductSlug] = struct{}{}
			ev := detectChangeEvent(old.Price, in.Price, old.Currency, in.Currency, old.InStock, in.InStock)
			if ev != "" {
				outcome.AnyChanged = true
			}
			rec.isActive = true
			rec.offer.ProductSlug = in.ProductSlug
			rec.offer.DeliveryType = in.DeliveryType
			rec.offer.DeliveryLabel = domain.DeliveryLabel(in.DeliveryType)
			rec.offer.Title = in.Title
			rec.offer.VariantName = in.VariantName
			rec.offer.CategoryName = in.CategoryName
			if in.Description != "" {
				rec.offer.Description = in.Description
			}
			rec.offer.Price = in.Price
			rec.offer.Currency = in.Currency
			rec.offer.StockCount = cloneIntPtr(in.StockCount)
			rec.offer.InStock = in.InStock
			rec.offer.AutoDelivery = in.AutoDelivery
			rec.offer.WarrantyLabel = in.WarrantyLabel
			rec.offer.RiskFlags = riskFlags
			if quick.IsAnomaly {
				rec.offer.IsAnomaly = true
				rec.offer.AnomalyReason = quick.Reason
			}
			rec.offer.SourceURL = in.SourceURL
			rec.offer.VerifyRef = in.VerifyRef
			rec.offer.LastObservedAt = now
			if ev != "" {
				rec.offer.LastChangedAt = now
				m.appendHistoryLocked(id, in.Price, in.Currency, in.StockCount, in.InStock, ev, now)
			}
			outcome.OffersUpserted++
			continue
		}

		id := m.nextOfferID
		m.nextOfferID++
		m.offerByKey[key] = id
		m.offers[id] = &memOffer{
			isActive: true,
			offer: domain.Offer{
				ID:             id,
				ShopToken:      shop.Token,
				ShopName:       sh.Name,
				Platform:       sh.Platform,
				ShopTier:       sh.Tier,
				ShopVerifiable: sh.Verifiable,
				ShopBaseURL:    sh.BaseURL,
				SourceKey:      in.SourceKey,
				ProductSlug:    in.ProductSlug,
				DeliveryType:   in.DeliveryType,
				DeliveryLabel:  domain.DeliveryLabel(in.DeliveryType),
				Title:          in.Title,
				VariantName:    in.VariantName,
				CategoryName:   in.CategoryName,
				Description:    in.Description,
				Price:          in.Price,
				Currency:       in.Currency,
				StockCount:     cloneIntPtr(in.StockCount),
				InStock:        in.InStock,
				AutoDelivery:   in.AutoDelivery,
				WarrantyLabel:  in.WarrantyLabel,
				RiskFlags:      riskFlags,
				IsAnomaly:      quick.IsAnomaly,
				AnomalyReason:  quick.Reason,
				SourceURL:      in.SourceURL,
				VerifyRef:      in.VerifyRef,
				FirstSeenAt:    now,
				LastObservedAt: now,
				LastChangedAt:  now,
			},
		}
		m.appendHistoryLocked(id, in.Price, in.Currency, in.StockCount, in.InStock, "initial", now)
		outcome.OffersUpserted++
		outcome.AnyChanged = true
	}

	if itemsSeen > 0 {
		for _, rec := range m.offers {
			if rec.offer.ShopToken != shop.Token || !rec.isActive {
				continue
			}
			key := shop.Token + "\x00" + rec.offer.SourceKey
			if _, ok := seen[key]; !ok {
				rec.isActive = false
				affected[rec.offer.ProductSlug] = struct{}{}
				outcome.AnyChanged = true
			}
		}
	}

	nextTier, nextCollectAt := scheduleNext(outcome.AnyInStock, outcome.AnyChanged)
	outcome.NextTier = nextTier
	sh.Tier = nextTier
	sh.ConsecutiveFails = 0
	sh.LastError = ""
	sh.LastCollectedAt = &now
	if outcome.AnyChanged || sh.LastChangedAt == nil {
		sh.LastChangedAt = &now
	}
	sh.NextCollectAt = nextCollectAt
	m.shops[shop.Token] = sh

	for slug := range affected {
		outcome.AffectedProducts = append(outcome.AffectedProducts, slug)
	}
	return outcome, nil
}

func (m *MemStore) RecordShopFailure(_ context.Context, token string, errMsg string, nextCollectAt time.Time, _ int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh, ok := m.shops[token]
	if !ok {
		return nil, nil
	}
	sh.ConsecutiveFails++
	sh.LastError = errMsg
	sh.NextCollectAt = nextCollectAt
	m.shops[token] = sh

	return m.expireStaleLocked(token), nil
}

func (m *MemStore) ExpireStaleOffers(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireStaleLocked("")
	return nil
}

func (m *MemStore) expireStaleLocked(token string) []string {
	cutoff := time.Now().Add(-StaleOfferGrace)
	affected := make(map[string]struct{})
	for _, rec := range m.offers {
		sh := m.shops[rec.offer.ShopToken]
		if !rec.isActive || !sh.Enabled || sh.ConsecutiveFails < StaleFailureThreshold || (token != "" && sh.Token != token) {
			continue
		}
		if !freshTime(rec.offer).After(cutoff) {
			rec.isActive = false
			affected[rec.offer.ProductSlug] = struct{}{}
		}
	}
	m.recomputeAnomaliesLocked(affected)
	var slugs []string
	for slug := range affected {
		slugs = append(slugs, slug)
	}
	return slugs
}

func (m *MemStore) RecomputeAnomalies(_ context.Context, productSlugs []string) error {
	slugSet := make(map[string]struct{}, len(productSlugs))
	for _, s := range productSlugs {
		slugSet[s] = struct{}{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recomputeAnomaliesLocked(slugSet)
	return nil
}

func (m *MemStore) recomputeAnomaliesLocked(slugSet map[string]struct{}) {
	if len(slugSet) == 0 {
		return
	}
	var cands []domain.AnomalyCandidate
	for _, rec := range m.offers {
		if !rec.isActive || !m.shopEnabledLocked(rec.offer.ShopToken) {
			continue
		}
		if _, ok := slugSet[rec.offer.ProductSlug]; !ok {
			continue
		}
		cands = append(cands, domain.AnomalyCandidate{
			ID:           rec.offer.ID,
			ProductSlug:  rec.offer.ProductSlug,
			DeliveryType: rec.offer.DeliveryType,
			Title:        rec.offer.Title,
			VariantName:  rec.offer.VariantName,
			Price:        rec.offer.Price,
			Currency:     rec.offer.Currency,
			InStock:      rec.offer.InStock,
		})
	}
	marks := domain.EvaluateAnomalies(cands)
	for id, mark := range marks {
		if rec, ok := m.offers[id]; ok {
			rec.offer.IsAnomaly = mark.IsAnomaly
			rec.offer.AnomalyReason = mark.Reason
		}
	}
}

func (m *MemStore) ListProducts(_ context.Context) ([]domain.ProductSummary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.ProductSummary, 0, len(m.products))
	for _, p := range m.products {
		ps := domain.ProductSummary{
			Slug:             p.Slug,
			Brand:            p.Brand,
			DisplayName:      p.DisplayName,
			Subtitle:         p.Subtitle,
			OfficialPriceUSD: p.OfficialPriceUSD,
			OfficialPeriod:   p.OfficialPeriod,
			OfficialURL:      p.OfficialURL,
			SortOrder:        p.SortOrder,
		}
		var prices []float64
		shopSet := make(map[string]struct{})
		for _, rec := range m.offers {
			if !rec.isActive || !m.shopEnabledLocked(rec.offer.ShopToken) || rec.offer.ProductSlug != p.Slug {
				continue
			}
			ps.OfferCount++
			shopSet[rec.offer.ShopToken] = struct{}{}
			if rec.offer.IsAnomaly {
				ps.AnomalyCount++
			}
			if rec.offer.InStock && !rec.offer.IsAnomaly {
				ps.InStockCount++
				if rec.offer.Currency == "CNY" {
					prices = append(prices, rec.offer.Price)
				}
			}
			ts := freshTime(rec.offer)
			if ps.LatestObservedAt == nil || ts.After(*ps.LatestObservedAt) {
				cp := ts
				ps.LatestObservedAt = &cp
			}
		}
		ps.ShopCount = len(shopSet)
		if len(prices) > 0 {
			sort.Float64s(prices)
			low := prices[0]
			ps.LowestPriceCNY = &low
			mid := len(prices) / 2
			med := prices[mid]
			if len(prices)%2 == 0 {
				med = (prices[mid-1] + prices[mid]) / 2
			}
			ps.MedianPriceCNY = &med
		}
		out = append(out, ps)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Slug < out[j].Slug
	})
	return out, nil
}

func (m *MemStore) ListProductOffers(_ context.Context, f OfferFilter) ([]domain.Offer, error) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))

	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []domain.Offer
	for _, rec := range m.offers {
		if !rec.isActive || !m.shopEnabledLocked(rec.offer.ShopToken) || rec.offer.ProductSlug != f.ProductSlug || (f.AfterID != nil && rec.offer.ID <= *f.AfterID) {
			continue
		}
		of := m.hydratedOfferLocked(rec.offer)
		if f.DeliveryType != "" && f.DeliveryType != "all" && of.DeliveryType != f.DeliveryType {
			continue
		}
		if f.Platform != "" && f.Platform != "all" && of.Platform != f.Platform {
			continue
		}
		if f.InStockOnly && !of.InStock {
			continue
		}
		if !f.IncludeAnomaly && of.IsAnomaly {
			continue
		}
		if q != "" {
			hay := strings.ToLower(of.Title + " " + of.VariantName + " " + of.ShopName)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, of)
	}

	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if f.AfterID != nil {
			return a.ID < b.ID
		}
		switch f.Sort {
		case "freshest":
			ta, tb := freshTime(a), freshTime(b)
			if !ta.Equal(tb) {
				return ta.After(tb)
			}
			return compareOfferPrice(a, b, false)
		case "price_desc":
			if a.InStock != b.InStock {
				return a.InStock
			}
			if a.IsAnomaly != b.IsAnomaly {
				return !a.IsAnomaly
			}
			return compareOfferPrice(a, b, true)
		default:
			if a.InStock != b.InStock {
				return a.InStock
			}
			if a.IsAnomaly != b.IsAnomaly {
				return !a.IsAnomaly
			}
			return compareOfferPrice(a, b, false)
		}
	})

	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (m *MemStore) GetOffer(_ context.Context, id int64) (*domain.Offer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.offers[id]
	if !ok || !rec.isActive || !m.shopEnabledLocked(rec.offer.ShopToken) {
		return nil, nil
	}
	of := m.hydratedOfferLocked(rec.offer)
	return &of, nil
}

func (m *MemStore) ApplyVerifiedItem(ctx context.Context, offerID int64, newPrice float64, newStock *int, newInStock bool) (*domain.Offer, bool, error) {
	m.mu.Lock()
	rec, ok := m.offers[offerID]
	if !ok || !rec.isActive {
		m.mu.Unlock()
		return nil, false, fmt.Errorf("offer %d not found", offerID)
	}
	now := time.Now()
	if newPrice <= 0 {
		newPrice = rec.offer.Price
	}
	ev := detectChangeEvent(rec.offer.Price, newPrice, rec.offer.Currency, rec.offer.Currency, rec.offer.InStock, newInStock)
	changed := ev != ""
	quick := domain.QuickAnomalyCheck(newPrice, rec.offer.Title, rec.offer.VariantName)

	rec.offer.Price = newPrice
	rec.offer.StockCount = cloneIntPtr(newStock)
	rec.offer.InStock = newInStock
	if quick.IsAnomaly {
		rec.offer.IsAnomaly = true
		rec.offer.AnomalyReason = quick.Reason
	}
	rec.offer.LastObservedAt = now
	rec.offer.LastVerifiedAt = &now
	if changed {
		rec.offer.LastChangedAt = now
		m.appendHistoryLocked(offerID, newPrice, rec.offer.Currency, newStock, newInStock, ev, now)
	}
	slug := rec.offer.ProductSlug
	m.mu.Unlock()

	if changed {
		_ = m.RecomputeAnomalies(ctx, []string{slug})
	}
	updated, err := m.GetOffer(ctx, offerID)
	return updated, changed, err
}

func (m *MemStore) GetOfferHistory(_ context.Context, offerID int64, days int) ([]domain.HistoryPoint, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	m.mu.RLock()
	defer m.mu.RUnlock()

	src := m.history[offerID]
	out := make([]domain.HistoryPoint, 0, len(src))
	for _, h := range src {
		if !h.point.RecordedAt.Before(cutoff) {
			out = append(out, h.point)
		}
	}
	if len(out) > 200 {
		out = out[len(out)-200:]
	}
	return out, nil
}

func (m *MemStore) ListRecentFeedEvents(_ context.Context, limit int) ([]domain.FeedEvent, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []domain.FeedEvent
	for offerID, list := range m.history {
		rec, ok := m.offers[offerID]
		if !ok || !rec.isActive || !m.shopEnabledLocked(rec.offer.ShopToken) || rec.offer.IsAnomaly {
			continue
		}
		of := m.hydratedOfferLocked(rec.offer)
		prodName := m.products[of.ProductSlug].DisplayName
		for _, h := range list {
			if h.point.EventType != "price_drop" && h.point.EventType != "restock" {
				continue
			}
			out = append(out, domain.FeedEvent{
				HistoryID:   h.id,
				OfferID:     offerID,
				ProductSlug: of.ProductSlug,
				ProductName: prodName,
				ShopName:    of.ShopName,
				Title:       of.Title,
				Price:       h.point.Price,
				Currency:    h.point.Currency,
				InStock:     h.point.InStock,
				StockCount:  cloneIntPtr(h.point.StockCount),
				EventType:   h.point.EventType,
				SourceURL:   of.SourceURL,
				RecordedAt:  h.point.RecordedAt,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RecordedAt.After(out[j].RecordedAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemStore) appendHistoryLocked(offerID int64, price float64, currency string, stock *int, inStock bool, eventType string, ts time.Time) {
	id := m.nextHistID
	m.nextHistID++
	m.history[offerID] = append(m.history[offerID], memHistory{
		id: id,
		point: domain.HistoryPoint{
			Price:      price,
			Currency:   currency,
			StockCount: cloneIntPtr(stock),
			InStock:    inStock,
			EventType:  eventType,
			RecordedAt: ts,
		},
	})
}

func (m *MemStore) shopEnabledLocked(token string) bool {
	sh, ok := m.shops[token]
	return !ok || sh.Enabled
}

func (m *MemStore) hydratedOfferLocked(of domain.Offer) domain.Offer {
	if sh, ok := m.shops[of.ShopToken]; ok {
		of.ShopName = sh.Name
		of.Platform = sh.Platform
		of.ShopTier = sh.Tier
		of.ShopVerifiable = sh.Verifiable
		of.ShopBaseURL = sh.BaseURL
	}
	flags := make([]string, len(of.RiskFlags))
	copy(flags, of.RiskFlags)
	of.RiskFlags = flags
	of.StockCount = cloneIntPtr(of.StockCount)
	domain.EnrichOfferBilling(&of)
	if hist := m.history[of.ID]; len(hist) > 0 {
		cutoff30 := time.Now().Add(-30 * 24 * time.Hour)
		var allLow, low30 float64
		var hasAll, has30 bool
		samples := 0
		for _, h := range hist {
			if h.point.Price <= 0 {
				continue
			}
			samples++
			if !hasAll || h.point.Price < allLow {
				allLow = h.point.Price
				hasAll = true
			}
			if !h.point.RecordedAt.Before(cutoff30) && (!has30 || h.point.Price < low30) {
				low30 = h.point.Price
				has30 = true
			}
		}
		var pAll, p30 *float64
		if hasAll {
			pAll = &allLow
		}
		if has30 {
			p30 = &low30
		}
		domain.ApplyHistoryStats(&of, pAll, p30, samples)
	}
	return of
}

func freshTime(of domain.Offer) time.Time {
	if of.LastVerifiedAt != nil && of.LastVerifiedAt.After(of.LastObservedAt) {
		return *of.LastVerifiedAt
	}
	return of.LastObservedAt
}

func compareOfferPrice(a, b domain.Offer, desc bool) bool {
	aCNY := a.Currency == "CNY"
	bCNY := b.Currency == "CNY"
	if aCNY != bCNY {
		return aCNY
	}
	if a.Price != b.Price {
		if desc {
			return a.Price > b.Price
		}
		return a.Price < b.Price
	}
	if a.LastObservedAt.Equal(b.LastObservedAt) {
		return a.ID < b.ID
	}
	return a.LastObservedAt.After(b.LastObservedAt)
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (m *MemStore) UpsertFXRate(_ context.Context, currency string, rateToUSD float64, source string) error {
	if !strings.EqualFold(strings.TrimSpace(currency), "CNY") || rateToUSD <= 0 {
		return fmt.Errorf("invalid FX rate")
	}
	now := time.Now().UTC()
	m.mu.Lock()
	m.fx = &domain.FXInfo{
		USDCNY:    math.Round(rateToUSD*10000) / 10000,
		Source:    strings.TrimSpace(source),
		UpdatedAt: &now,
	}
	m.mu.Unlock()
	return nil
}

func (m *MemStore) GetFXInfo(_ context.Context) (domain.FXInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.fx == nil || m.fx.USDCNY <= 0 {
		return domain.FXInfo{USDCNY: domain.DefaultUSDCNYRate, Source: "fallback"}, nil
	}
	return *m.fx, nil
}

func (m *MemStore) CountEnabledShops(_ context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, sh := range m.shops {
		if sh.Enabled {
			n++
		}
	}
	return n, nil
}

func (m *MemStore) FindShopByMatch(_ context.Context, token, canonicalURL, standaloneHost string) (*domain.Shop, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	token = strings.ToLower(strings.TrimSpace(token))
	canonicalURL = strings.ToLower(strings.TrimRight(strings.TrimSpace(canonicalURL), "/"))
	standaloneHost = strings.ToLower(strings.TrimSpace(standaloneHost))

	for _, sh := range m.shops {
		if token != "" && strings.ToLower(sh.Token) == token {
			cp := sh
			return &cp, nil
		}
		if canonicalURL != "" && strings.ToLower(strings.TrimRight(sh.BaseURL, "/")) == canonicalURL {
			cp := sh
			return &cp, nil
		}
		if standaloneHost != "" {
			if u, err := url.Parse(sh.BaseURL); err == nil && strings.EqualFold(u.Hostname(), standaloneHost) {
				cp := sh
				return &cp, nil
			}
		}
	}
	return nil, nil
}

func (m *MemStore) AdmitShop(_ context.Context, shop domain.Shop) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.shops[shop.Token]; exists {
		return nil
	}
	if shop.Tier == "" {
		shop.Tier = domain.TierWarm
	}
	if shop.NextCollectAt.IsZero() {
		shop.NextCollectAt = time.Now()
	}
	m.shops[shop.Token] = shop
	return nil
}

func (m *MemStore) RecordSubmission(_ context.Context, rec domain.SubmissionRecord) error {
	m.mu.Lock()
	m.submissions = append(m.submissions, rec)
	m.mu.Unlock()
	return nil
}
