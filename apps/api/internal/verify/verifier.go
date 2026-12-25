package verify

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang.org/x/sync/singleflight"

	"pricetape/internal/connectors"
	"pricetape/internal/domain"
)

type OfferStore interface {
	GetOffer(ctx context.Context, id int64) (*domain.Offer, error)
	ApplyVerifiedItem(ctx context.Context, offerID int64, newPrice float64, newStock *int, newInStock bool) (*domain.Offer, bool, error)
}

type Verifier struct {
	store    OfferStore
	registry *connectors.Registry
	cooldown time.Duration
	timeout  time.Duration
	now      func() time.Time
	group    singleflight.Group
}

func New(store OfferStore, registry *connectors.Registry, cooldown, timeout time.Duration) *Verifier {
	if cooldown <= 0 {
		cooldown = 60 * time.Second
	}
	if timeout <= 0 {
		timeout = 2500 * time.Millisecond
	}
	return &Verifier{
		store:    store,
		registry: registry,
		cooldown: cooldown,
		timeout:  timeout,
		now:      time.Now,
	}
}

// VerifyOffer performs non-blocking single-SKU live verification with singleflight dedup,
// 60s per-offer cooldown, hard 2.5s timeout, and graceful cached fallback on upstream issues.
func (v *Verifier) VerifyOffer(ctx context.Context, offerID int64) (*domain.VerifyResult, error) {
	start := v.now()
	offer, err := v.store.GetOffer(ctx, offerID)
	if err != nil {
		return nil, err
	}
	if offer == nil {
		return nil, nil
	}

	if !offer.ShopVerifiable || offer.VerifyRef == "" {
		return &domain.VerifyResult{
			Verified:  false,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "该渠道仅支持定时同步，展示最近观测快照",
			Offer:     *offer,
		}, nil
	}

	if offer.LastVerifiedAt != nil && v.now().Sub(*offer.LastVerifiedAt) < v.cooldown {
		return &domain.VerifyResult{
			Verified:  true,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "60 秒内已核验，返回最新缓存",
			Offer:     *offer,
		}, nil
	}

	key := strconv.FormatInt(offerID, 10)
	resAny, err, _ := v.group.Do(key, func() (any, error) {
		return v.verifyLive(offer, start)
	})
	if err != nil {
		return nil, err
	}
	return resAny.(*domain.VerifyResult), nil
}

func (v *Verifier) verifyLive(offer *domain.Offer, start time.Time) (*domain.VerifyResult, error) {
	conn, ok := v.registry.Get(offer.Platform)
	if !ok {
		return &domain.VerifyResult{
			Verified:  false,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "暂不支持该平台实时核验，返回缓存快照",
			Offer:     *offer,
		}, nil
	}

	// Detached bounded context so one caller canceling does not abort a shared singleflight call.
	reqCtx, cancel := context.WithTimeout(context.Background(), v.timeout)
	defer cancel()

	raw, err := conn.VerifyItem(reqCtx, offer.ShopBaseURL, offer.VerifyRef, offer.SourceKey)
	latency := v.now().Sub(start).Milliseconds()
	if err != nil {
		msg := "上游响应较慢，已回退显示最近快照"
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			msg = "上游核验超时（>2.5s），已回退显示最近快照"
		case errors.Is(err, connectors.ErrWAFOrRateLimited):
			msg = "上游触发频率保护，已回退显示最近快照"
		case errors.Is(err, connectors.ErrItemNotFound):
			msg = "上游未找到该商品，可能已下架，请以原站为准"
		}
		return &domain.VerifyResult{
			Verified:  false,
			Cached:    true,
			LatencyMs: latency,
			Message:   msg,
			Offer:     *offer,
		}, nil
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dbCancel()

	updated, changed, err := v.store.ApplyVerifiedItem(dbCtx, offer.ID, raw.Price, raw.StockCount, raw.InStock)
	if err != nil {
		return nil, fmt.Errorf("persist verified item: %w", err)
	}

	msg := "已实时核验：价格与库存与当前一致"
	if changed {
		if !updated.InStock {
			msg = "已实时核验：商品刚刚售罄"
		} else {
			msg = "已实时核验：价格或库存已更新"
		}
	}
	return &domain.VerifyResult{
		Verified:  true,
		Cached:    false,
		Changed:   changed,
		LatencyMs: v.now().Sub(start).Milliseconds(),
		Message:   msg,
		Offer:     *updated,
	}, nil
}
