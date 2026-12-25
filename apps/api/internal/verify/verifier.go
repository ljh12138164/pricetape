package verify

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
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
	store       OfferStore
	registry    *connectors.Registry
	cooldown    time.Duration
	timeout     time.Duration
	now         func() time.Time
	group       singleflight.Group
	attemptMu   sync.Mutex
	lastAttempt map[int64]time.Time
}

func New(store OfferStore, registry *connectors.Registry, cooldown, timeout time.Duration) *Verifier {
	if cooldown <= 0 {
		cooldown = 60 * time.Second
	}
	if timeout <= 0 {
		timeout = 2500 * time.Millisecond
	}
	return &Verifier{
		store:       store,
		registry:    registry,
		cooldown:    cooldown,
		timeout:     timeout,
		now:         time.Now,
		lastAttempt: make(map[int64]time.Time),
	}
}

// VerifyOffer performs non-blocking single-SKU live verification with singleflight dedup,
// 60s per-offer cooldown (for both successful and failed attempts), hard 2.5s timeout,
// and graceful cached fallback on upstream issues.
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

	key := strconv.FormatInt(offerID, 10)
	ch := v.group.DoChan(key, func() (any, error) {
		return v.verifyUnderSingleflight(offerID, start)
	})

	select {
	case <-ctx.Done():
		return &domain.VerifyResult{
			Verified:  false,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "上游核验超时，已回退显示最近快照",
			Offer:     *offer,
		}, nil
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*domain.VerifyResult), nil
	}
}

func (v *Verifier) verifyUnderSingleflight(offerID int64, start time.Time) (*domain.VerifyResult, error) {
	dbReadCtx, dbReadCancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer dbReadCancel()

	offer, err := v.store.GetOffer(dbReadCtx, offerID)
	if err != nil || offer == nil {
		return nil, err
	}

	now := v.now()
	if offer.LastVerifiedAt != nil && now.Sub(*offer.LastVerifiedAt) < v.cooldown {
		return &domain.VerifyResult{
			Verified:  true,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "60 秒内已核验，返回最新缓存",
			Offer:     *offer,
		}, nil
	}
	if v.inFailureCooldown(offerID, now) {
		return &domain.VerifyResult{
			Verified:  false,
			Cached:    true,
			LatencyMs: v.now().Sub(start).Milliseconds(),
			Message:   "上游刚刚核验失败，60 秒冷却中，展示最近快照",
			Offer:     *offer,
		}, nil
	}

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

	reqCtx, cancel := context.WithTimeout(context.Background(), v.timeout)
	defer cancel()

	raw, err := conn.VerifyItem(reqCtx, offer.ShopBaseURL, offer.VerifyRef, offer.SourceKey)
	latency := v.now().Sub(start).Milliseconds()
	if err != nil {
		v.recordFailureAttempt(offerID, v.now())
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

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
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

func (v *Verifier) inFailureCooldown(offerID int64, now time.Time) bool {
	v.attemptMu.Lock()
	defer v.attemptMu.Unlock()
	last, ok := v.lastAttempt[offerID]
	return ok && now.Sub(last) < v.cooldown
}

func (v *Verifier) recordFailureAttempt(offerID int64, now time.Time) {
	v.attemptMu.Lock()
	defer v.attemptMu.Unlock()
	if len(v.lastAttempt) >= 2048 {
		for id, ts := range v.lastAttempt {
			if now.Sub(ts) >= v.cooldown {
				delete(v.lastAttempt, id)
			}
		}
		if len(v.lastAttempt) >= 2048 {
			clear(v.lastAttempt)
		}
	}
	v.lastAttempt[offerID] = now
}
