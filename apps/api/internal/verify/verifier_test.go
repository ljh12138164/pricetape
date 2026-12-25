package verify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pricetape/internal/connectors"
	"pricetape/internal/domain"
)

type fakeStore struct {
	mu    sync.Mutex
	offer domain.Offer
}

func (f *fakeStore) GetOffer(_ context.Context, id int64) (*domain.Offer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.offer.ID {
		return nil, nil
	}
	cp := f.offer
	return &cp, nil
}

func (f *fakeStore) ApplyVerifiedItem(_ context.Context, id int64, price float64, stock *int, inStock bool) (*domain.Offer, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	changed := price != f.offer.Price || inStock != f.offer.InStock
	f.offer.Price = price
	f.offer.StockCount = stock
	f.offer.InStock = inStock
	now := time.Now()
	f.offer.LastVerifiedAt = &now
	f.offer.LastObservedAt = now
	cp := f.offer
	return &cp, changed, nil
}

func TestVerifierSingleflightCooldownAndTimeout(t *testing.T) {
	var hits atomic.Int32
	var sleepDur atomic.Int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if d := time.Duration(sleepDur.Load()); d > 0 {
			time.Sleep(d)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":0,"data":{"id":10,"slug":"gpt-plus","title":{"zh-CN":"ChatGPT Plus"},"price_amount":"109.00","fulfillment_type":"auto","stock_status":"in_stock","skus":[{"id":21,"price_amount":"109.00","auto_stock_available":7,"stock_status":"in_stock","is_active":true}]}}`))
	}))
	defer srv.Close()

	st := &fakeStore{
		offer: domain.Offer{
			ID:             42,
			Platform:       "dujiao-next",
			ShopBaseURL:    srv.URL,
			ShopVerifiable: true,
			SourceKey:      "gpt-plus:21",
			VerifyRef:      "gpt-plus",
			Price:          118.00,
			InStock:        true,
		},
	}

	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	v := New(st, reg, 60*time.Second, 250*time.Millisecond)

	// 1. Singleflight deduplicates 5 concurrent requests into 1 upstream call.
	sleepDur.Store(int64(40 * time.Millisecond))
	var wg sync.WaitGroup
	results := make([]*domain.VerifyResult, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := v.VerifyOffer(context.Background(), 42)
			if err != nil {
				t.Errorf("VerifyOffer err: %v", err)
				return
			}
			results[idx] = res
		}(i)
	}
	wg.Wait()

	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 upstream call via singleflight, got %d", got)
	}
	if results[0] == nil || !results[0].Verified || !results[0].Changed || results[0].Offer.Price != 109.00 {
		t.Fatalf("unexpected live verify result: %+v", results[0])
	}

	// 2. Second immediate call hits 60s cooldown without calling upstream.
	res2, err := v.VerifyOffer(context.Background(), 42)
	if err != nil {
		t.Fatalf("cooldown call err: %v", err)
	}
	if !res2.Verified || !res2.Cached || hits.Load() != 1 {
		t.Fatalf("expected cooldown cache hit without upstream call, got %+v hits=%d", res2, hits.Load())
	}

	// 3. Timeout gracefully falls back to cached offer and triggers 60s failure cooldown.
	st.mu.Lock()
	st.offer.LastVerifiedAt = nil
	st.mu.Unlock()
	sleepDur.Store(int64(400 * time.Millisecond))
	res3, err := v.VerifyOffer(context.Background(), 42)
	if err != nil {
		t.Fatalf("timeout should not return hard error, got %v", err)
	}
	if res3.Verified || !res3.Cached {
		t.Fatalf("expected graceful cached fallback on timeout, got %+v", res3)
	}
	hitsAfterFail := hits.Load()
	res3b, err := v.VerifyOffer(context.Background(), 42)
	if err != nil || res3b.Verified || hits.Load() != hitsAfterFail {
		t.Fatalf("failed verify must enforce cooldown without hammering upstream: res=%+v hits=%d->%d", res3b, hitsAfterFail, hits.Load())
	}

	// 4. Non-verifiable source skips upstream immediately.
	st.mu.Lock()
	st.offer.ShopVerifiable = false
	st.mu.Unlock()
	prevHits := hits.Load()
	res4, err := v.VerifyOffer(context.Background(), 42)
	if err != nil || res4.Verified || hits.Load() != prevHits {
		t.Fatalf("non-verifiable offer should not call upstream: %+v", res4)
	}
}
