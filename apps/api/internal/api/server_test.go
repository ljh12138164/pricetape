package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pricetape/internal/domain"
)

type stubBackend struct {
	lastQuery     OfferQuery
	productsCalls int
	verifyChanged bool
}

func (s *stubBackend) Ping(context.Context) error { return nil }
func (s *stubBackend) ListProducts(context.Context) ([]domain.ProductSummary, error) {
	s.productsCalls++
	low := 99.0
	return []domain.ProductSummary{{Slug: "chatgpt-plus", DisplayName: "ChatGPT Plus", LowestPriceCNY: &low, InStockCount: 3}}, nil
}
func (s *stubBackend) ListProductOffers(_ context.Context, q OfferQuery) ([]domain.Offer, error) {
	s.lastQuery = q
	return []domain.Offer{{ID: 1, ProductSlug: q.ProductSlug, Price: 99, Currency: "CNY", InStock: true}}, nil
}
func (s *stubBackend) GetOffer(_ context.Context, id int64) (*domain.Offer, error) {
	if id != 1 {
		return nil, nil
	}
	return &domain.Offer{ID: 1, ProductSlug: "chatgpt-plus", ShopName: "测试铺", Title: "ChatGPT Plus 代充", Price: 99, Currency: "CNY", InStock: true}, nil
}
func (s *stubBackend) GetOfferHistory(context.Context, int64, int) ([]domain.HistoryPoint, error) {
	return []domain.HistoryPoint{{Price: 99, Currency: "CNY", InStock: true, EventType: "initial", RecordedAt: time.Now()}}, nil
}
func (s *stubBackend) ListRecentFeedEvents(context.Context, int) ([]domain.FeedEvent, error) {
	return []domain.FeedEvent{{
		HistoryID: 7, OfferID: 1, ProductSlug: "chatgpt-plus", ProductName: "ChatGPT Plus",
		ShopName: "测试铺", Title: "ChatGPT Plus 代充", Price: 99, Currency: "CNY",
		InStock: true, EventType: "price_drop", SourceURL: "https://example.com/item/1", RecordedAt: time.Now(),
	}}, nil
}
func (s *stubBackend) VerifyOffer(_ context.Context, id int64) (*domain.VerifyResult, error) {
	return &domain.VerifyResult{Verified: true, Changed: s.verifyChanged, Message: "ok", Offer: domain.Offer{ID: id, Price: 99}}, nil
}
func (s *stubBackend) GetFXInfo(context.Context) (domain.FXInfo, error) {
	now := time.Now().UTC()
	return domain.FXInfo{USDCNY: 7.19, Source: "frankfurter.dev", UpdatedAt: &now}, nil
}
func (s *stubBackend) CountEnabledShops(context.Context) (int, error) {
	return 354, nil
}
func (s *stubBackend) SubmitShop(_ context.Context, req domain.SubmissionRequest, _ string) (domain.SubmissionResult, error) {
	return domain.SubmissionResult{Status: "admitted", Message: "ok", CanonicalURL: req.URL, MatchedOffers: 2}, nil
}

func TestAPIEndpointsAndRateLimit(t *testing.T) {
	be := &stubBackend{}
	srv := NewServer(be, "https://price.ljhboard.cn", 2)
	h := srv.Handler()

	// /health
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/health status=%d", rec.Code)
	}

	// /api/v1/products/{slug}/offers query params
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products/chatgpt-plus/offers?in_stock=true&include_anomaly=false&delivery_type=direct_recharge&sort=freshest", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("offers status=%d", rec.Code)
	}
	if !be.lastQuery.InStockOnly || be.lastQuery.IncludeAnomaly || be.lastQuery.DeliveryType != "direct_recharge" || be.lastQuery.Sort != "freshest" {
		t.Fatalf("unexpected parsed query: %+v", be.lastQuery)
	}

	// /api/v1/offers/{id}/verify rate limiting (limit=2/min) cannot be bypassed via spoofed X-Forwarded-For.
	for i := 1; i <= 3; i++ {
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/offers/1/verify", nil)
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("X-Real-IP", "203.0.113.10")
		req.Header.Set("X-Forwarded-For", "198.51.100."+string(rune('0'+i))+", 203.0.113.10")
		h.ServeHTTP(rec, req)
		if i <= 2 && rec.Code != http.StatusOK {
			t.Fatalf("verify #%d status=%d, want 200", i, rec.Code)
		}
		if i == 3 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("verify #3 status=%d, want 429 (spoofed XFF bypassed limiter)", rec.Code)
		}
	}

	// /atom.xml parses cleanly as Atom XML
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/atom.xml", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/atom+xml") {
		t.Fatalf("atom status=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var parsed atomFeed
	if err := xml.Unmarshal(rec.Body.Bytes(), &parsed); err != nil || len(parsed.Entries) != 1 {
		t.Fatalf("invalid atom xml: err=%v entries=%d", err, len(parsed.Entries))
	}

	// /llms.txt
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "https://price.ljhboard.cn/api/v1/products") {
		t.Fatalf("unexpected llms.txt: code=%d", rec.Code)
	}

	// /api/v1/products JSON check (includes live fx, total_shops, recent_events)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products", nil))
	var prodResp struct {
		Products     []domain.ProductSummary `json:"products"`
		FX           domain.FXInfo           `json:"fx"`
		TotalShops   int                     `json:"total_shops"`
		RecentEvents []domain.FeedEvent      `json:"recent_events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &prodResp); err != nil || len(prodResp.Products) != 1 || prodResp.FX.USDCNY != 7.19 || prodResp.TotalShops != 354 || len(prodResp.RecentEvents) != 1 {
		t.Fatalf("products JSON err=%v resp=%+v", err, prodResp)
	}

	// POST /api/v1/submissions body cap + rate limit (5/hr)
	bigBody := `{"url":"https://wzyp.cn/shop/` + strings.Repeat("a", 5000) + `"}`
	rec = httptest.NewRecorder()
	reqBig := httptest.NewRequest(http.MethodPost, "/api/v1/submissions", strings.NewReader(bigBody))
	reqBig.Header.Set("X-Real-IP", "203.0.113.55")
	h.ServeHTTP(rec, reqBig)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized submit status=%d, want 400", rec.Code)
	}
	for i := 1; i <= 5; i++ {
		rec = httptest.NewRecorder()
		reqSub := httptest.NewRequest(http.MethodPost, "/api/v1/submissions", strings.NewReader(`{"url":"https://wzyp.cn/shop/K1PKHQ1F"}`))
		reqSub.Header.Set("X-Real-IP", "203.0.113.55")
		h.ServeHTTP(rec, reqSub)
		if i <= 4 && rec.Code != http.StatusOK {
			t.Fatalf("submit #%d status=%d, want 200", i, rec.Code)
		}
		if i == 5 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("submit #5 status=%d, want 429", rec.Code)
		}
	}

	// /api/v1/offers/{id} detail + 404 + 400
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/offers/1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ChatGPT Plus 代充"`) {
		t.Fatalf("offer detail status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/offers/999", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing offer status=%d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/offers/bad", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid offer id status=%d, want 400", rec.Code)
	}
}

func TestOfferCursor(t *testing.T) {
	be := &stubBackend{}
	h := NewServer(be, "https://price.ljhboard.cn", 2).Handler()
	const path = "/api/v1/products/chatgpt-pro/offers?limit=1&after_id="
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+"0", nil))
	var page struct {
		NextID int64 `json:"next_after_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || page.NextID != 1 {
		t.Fatalf("missing cursor on full page: %s", rec.Body)
	}
	for _, value := range []string{"-1", "invalid", "9223372036854775808"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+value, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("after_id=%s returned %d", value, rec.Code)
		}
	}
}

func TestProductsCacheAndVerifyInvalidation(t *testing.T) {
	be := &stubBackend{verifyChanged: true}
	h := NewServer(be, "https://price.ljhboard.cn", 5).Handler()

	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("products status=%d", rec.Code)
		}
	}
	if be.productsCalls != 1 {
		t.Fatalf("expected cached ListProducts (1 call), got %d", be.productsCalls)
	}

	// A verify that changed price/stock invalidates the products cache immediately
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/offers/1/verify", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("verify status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products", nil))
	if rec.Code != http.StatusOK || be.productsCalls != 2 {
		t.Fatalf("expected cache invalidation after changed verify, calls=%d", be.productsCalls)
	}
}
