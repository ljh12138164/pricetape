package submit

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newSeededMemStore(t *testing.T) *db.MemStore {
	t.Helper()
	store := db.NewMemStore()
	err := store.SyncCatalog(context.Background(), config.CatalogFile{
		Products: []config.ProductSeed{
			{Slug: "chatgpt-plus", Brand: "OpenAI", DisplayName: "ChatGPT Plus", OfficialPriceUSD: 20, OfficialPeriod: "month", SortOrder: 10},
		},
		Sources: []config.SourceSeed{
			{Token: "liandong-existing", Name: "已有店铺", Platform: "liandong", BaseURL: "https://wzyp.cn/shop/EXISTING", Tier: "warm", Enabled: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestSubmitAdmitDuplicateRejectAndPending(t *testing.T) {
	store := newSeededMemStore(t)
	client := connectors.NewTestClient(&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "wzyp.cn" && r.URL.Path == "/shopApi/Shop/goodsInfo":
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"code":1,"data":{"user":{"token":"NEWSHOP1","nickname":"测试链动铺"}}}`)),
				Header:     http.Header{"Content-Type": {"application/json"}},
			}, nil
		case r.URL.Host == "wzyp.cn" && r.URL.Path == "/shopApi/Shop/goodsList":
			body := `{"code":1,"data":{"total":1,"list":[{"goods_key":"abc123","link":"https://wzyp.cn/item/abc123","user":{"link":"https://wzyp.cn/shop/NEWSHOP1","nickname":"测试链动铺"},"name":"ChatGPT Plus 月卡独享成品号","category":{"name":"GPT"},"price":68,"goods_type":"card","extend":{"limit_count":1,"stock_count":5,"show_stock_type":0}}]}}`
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": {"application/json"}},
			}, nil
		case r.URL.Host == "waf.example":
			return &http.Response{
				StatusCode: 403,
				Body:       io.NopCloser(strings.NewReader("<html>challenge</html>")),
				Header:     http.Header{"Content-Type": {"text/html"}},
			}, nil
		default:
			return &http.Response{
				StatusCode: 404,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     http.Header{"Content-Type": {"text/plain"}},
			}, nil
		}
	})})

	svc := New(store, client, 15*time.Minute, 2*time.Hour)

	// 1. Valid pay.ldxp.cn item link -> resolves to wzyp.cn/shop/NEWSHOP1, fetches & admits immediately.
	res, err := svc.Submit(context.Background(), domain.SubmissionRequest{
		URL: "https://pay.ldxp.cn/item/abc123",
	}, "203.0.113.1")
	if err != nil {
		t.Fatalf("submit err: %v", err)
	}
	if res.Status != "admitted" || res.ShopToken != "liandong-newshop1" || res.MatchedOffers != 1 || res.InStockOffers != 1 {
		t.Fatalf("unexpected admit result: %+v", res)
	}

	// 2. Submitting same shop again -> duplicate.
	dup, err := svc.Submit(context.Background(), domain.SubmissionRequest{
		URL: "https://wzyp.cn/shop/NEWSHOP1",
	}, "203.0.113.1")
	if err != nil || dup.Status != "duplicate" || dup.ShopToken != "liandong-newshop1" {
		t.Fatalf("expected duplicate, got %+v err=%v", dup, err)
	}

	// 3. WAF-gated standalone store -> pending_review (never bypasses WAF).
	wafRes, err := svc.Submit(context.Background(), domain.SubmissionRequest{
		URL: "https://waf.example",
	}, "203.0.113.1")
	if err != nil || wafRes.Status != "pending_review" {
		t.Fatalf("expected pending_review on WAF, got %+v err=%v", wafRes, err)
	}

	// 4. Invalid URL -> rejected.
	badRes, err := svc.Submit(context.Background(), domain.SubmissionRequest{
		URL: "ftp://bad.example/shop",
	}, "203.0.113.1")
	if err != nil || badRes.Status != "rejected" {
		t.Fatalf("expected rejected on non-http URL, got %+v err=%v", badRes, err)
	}
}
