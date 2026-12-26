package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestSafeClientSSRFAndWAF(t *testing.T) {
	prod := NewSafeClient(3 * time.Second)
	badURLs := []string{
		"http://example.com",
		"https://localhost/api",
		"https://127.0.0.1/api",
		"https://10.0.0.1/api",
		"https://192.168.1.10/api",
		"https://example.com:8443/api",
		"https://user:pass@example.com/api",
	}
	for _, u := range badURLs {
		if _, err := prod.ValidateURL(u); !errors.Is(err, ErrNonPublicURL) {
			t.Errorf("ValidateURL(%q) = %v, want ErrNonPublicURL", u, err)
		}
	}

	// Default SafeClient must disable ambient proxy unless PRICETAPE_USE_ENV_PROXY is explicitly enabled.
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7897")
	t.Setenv("PRICETAPE_USE_ENV_PROXY", "")
	strict := NewSafeClient(2 * time.Second)
	if tr, ok := strict.httpClient.Transport.(*http.Transport); !ok || tr.Proxy != nil {
		t.Errorf("expected SafeClient to keep Proxy=nil by default")
	}

	wafSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/403":
			w.WriteHeader(http.StatusForbidden)
		case "/html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><title>Just a moment...</title>"))
		}
	}))
	defer wafSrv.Close()

	tc := NewTestClient(wafSrv.Client())
	var out map[string]any
	if err := tc.GetJSON(context.Background(), wafSrv.URL+"/403", &out); !errors.Is(err, ErrWAFOrRateLimited) {
		t.Errorf("403 error = %v, want ErrWAFOrRateLimited", err)
	}
	if err := tc.GetJSON(context.Background(), wafSrv.URL+"/html", &out); !errors.Is(err, ErrWAFOrRateLimited) {
		t.Errorf("html challenge error = %v, want ErrWAFOrRateLimited", err)
	}
}

func TestDujiaoNextFetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/public/config":
			_, _ = w.Write([]byte(`{"status_code":0,"data":{"brand":{"site_name":"测试柜台"},"currency":"CNY"}}`))
		case "/api/v1/public/categories":
			_, _ = w.Write([]byte(`{"status_code":0,"data":[{"id":1,"name":{"zh-CN":"ChatGPT"}}]}`))
		case "/api/v1/public/products":
			_, _ = w.Write([]byte(`{"status_code":0,"data":[{"id":10,"category_id":1,"slug":"gpt-plus","title":{"zh-CN":"ChatGPT Plus 官方代充"},"price_amount":"118.80","fulfillment_type":"auto","stock_status":"in_stock","skus":[{"id":21,"sku_code":"1M","spec_values":{"zh-CN":"月卡"},"price_amount":"118.80","auto_stock_available":12,"stock_status":"in_stock","is_active":true}]}],"pagination":{"page":1,"total_page":1}}`))
		case "/api/v1/public/products/gpt-plus":
			_, _ = w.Write([]byte(`{"status_code":0,"data":{"id":10,"category_id":1,"slug":"gpt-plus","title":{"zh-CN":"ChatGPT Plus 官方代充"},"price_amount":"115.00","fulfillment_type":"auto","stock_status":"in_stock","skus":[{"id":21,"sku_code":"1M","spec_values":{"zh-CN":"月卡"},"price_amount":"115.00","auto_stock_available":9,"stock_status":"in_stock","is_active":true}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewDujiaoNext(NewTestClient(srv.Client()))
	shopName, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("FetchShop error: %v", err)
	}
	if shopName != "测试柜台" || len(items) != 1 {
		t.Fatalf("got shopName=%q items=%d", shopName, len(items))
	}
	if items[0].Price != 118.80 || items[0].StockCount == nil || *items[0].StockCount != 12 {
		t.Fatalf("unexpected item: %+v", items[0])
	}

	verified, err := c.VerifyItem(context.Background(), srv.URL, "gpt-plus", "gpt-plus:21")
	if err != nil {
		t.Fatalf("VerifyItem error: %v", err)
	}
	if verified.Price != 115.00 || verified.StockCount == nil || *verified.StockCount != 9 {
		t.Fatalf("unexpected verified item: %+v", verified)
	}
}

func TestACGFakaFetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/user/api/index/data" {
			_, _ = w.Write([]byte(`{"code":200,"data":[{"id":4,"name":"Claude"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":[
			{"id":13,"category_id":4,"name":"Claude Pro-三人车","price":50,"status":1,"hide":0,"delivery_way":0,"inventory_hidden":0,"stock":29,"stock_state":3,"tags":["自动发货"]},
			{"id":14,"name":"隐藏商品","price":10,"status":1,"hide":1,"delivery_way":0,"stock":5,"stock_state":1},
			{"id":15,"name":"ChatGPT Plus 代充","price":"118.00","status":1,"hide":0,"delivery_way":0,"stock":"充足","tags":"30天质保,直充"},
			{"id":16,"name":"Cursor Pro 成品号","price":"75","status":1,"hide":0,"delivery_way":0,"stock":"无货","tags":[{"name":"仅首登"}]}
		]}`))
	}))
	defer srv.Close()

	c := NewACGFaka(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("FetchShop error: %v", err)
	}
	if len(items) != 3 || items[0].SourceKey != "acg:13" || !items[0].InStock || *items[0].StockCount != 29 || items[0].CategoryName != "Claude" {
		t.Fatalf("unexpected item[0]: %+v", items)
	}
	if !items[1].InStock || items[1].StockCount != nil || items[1].Description != "30天质保 直充" {
		t.Fatalf("unexpected polymorphic string stock/tags item[1]: %+v", items[1])
	}
	if items[2].InStock || items[2].Description != "仅首登" {
		t.Fatalf("unexpected object tags / out-of-stock item[2]: %+v", items[2])
	}

	v, err := c.VerifyItem(context.Background(), srv.URL, "13", "acg:13")
	if err != nil || v.Price != 50 {
		t.Fatalf("VerifyItem failed: v=%+v err=%v", v, err)
	}
}

func TestPlatform16688FetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/shopApi/shop/detail":
			_, _ = w.Write([]byte(`{"code":1,"data":{"shop_no":"S151675","name":"源头铺"}}`))
		case "/shopApi/goodsCategory/list":
			_, _ = w.Write([]byte(`{"code":1,"data":[{"goods_category_no":"C1","name":"ChatGPT"}]}`))
		case "/shopApi/goods/list":
			_, _ = w.Write([]byte(`{"code":1,"data":{"total":2,"list":[
				{"goods_no":"G1","goods_category_no":"C1","name":"ChatGPT Plus 直充","price":"99.5","stock_available_quantity":-1,"stock_available_status":"normal"},
				{"goods_no":"G2","goods_category_no":"C1","name":"ChatGPT Plus 成品号","price":"45","stock_available_quantity":0,"stock_available_status":"out"}
			]}}`))
		case "/shopApi/goods/detail":
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			_, _ = w.Write([]byte(`{"code":1,"data":{"goods_no":"` + req["goods_no"] + `","name":"ChatGPT Plus 直充","price":"95.0","stock_available_quantity":5,"stock_available_status":"normal"}}`))
		}
	}))
	defer srv.Close()

	c := NewPlatform16688(NewTestClient(srv.Client()))
	name, items, err := c.FetchShop(context.Background(), srv.URL+"/shop/S151675")
	if err != nil {
		t.Fatalf("FetchShop error: %v", err)
	}
	if name != "源头铺" || len(items) != 2 {
		t.Fatalf("unexpected result: name=%q items=%+v", name, items)
	}
	if !items[0].InStock || items[0].StockCount != nil || items[1].InStock {
		t.Fatalf("unexpected stock parsing: %+v", items)
	}
	v, err := c.VerifyItem(context.Background(), srv.URL+"/shop/S151675", "G1", "16688:G1")
	if err != nil || v.Price != 95.0 || v.StockCount == nil || *v.StockCount != 5 {
		t.Fatalf("VerifyItem unexpected: %+v err=%v", v, err)
	}
}

func TestMerchantJSONFetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"shop":{"name":"合作铺"},"items":[{"id":"p1","name":"Cursor Pro 代充","price":128,"currency":"CNY","stock_count":4,"url":"` + "http://" + r.Host + `/buy/p1"}]}`))
	}))
	defer srv.Close()

	c := NewMerchantJSON(NewTestClient(srv.Client()))
	name, items, err := c.FetchShop(context.Background(), srv.URL+"/feed.json")
	if err != nil || name != "合作铺" || len(items) != 1 || *items[0].StockCount != 4 {
		t.Fatalf("unexpected merchant feed: name=%q items=%+v err=%v", name, items, err)
	}
	v, err := c.VerifyItem(context.Background(), srv.URL+"/feed.json", "p1", "feed:p1")
	if err != nil || v.Price != 128 {
		t.Fatalf("VerifyItem failed: %+v err=%v", v, err)
	}
}

func TestSchemaOrgFetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><script type="application/ld+json">{
			"@context":"https://schema.org",
			"@graph":[
				{"@type":"Organization","name":"NeedGPT"},
				{"@type":"ItemList","itemListElement":[
					{"@type":"ListItem","item":{
						"@type":"Product","sku":"G1","name":"ChatGPT Plus 官方直充",
						"offers":{"@type":"Offer","price":"119.00","priceCurrency":"CNY","availability":"https://schema.org/InStock","url":"https://needgpt.cn/item/1"}
					}},
					{"@type":"ListItem","item":{
						"@type":"Product","sku":"G2","name":"Claude Pro 成品号",
						"offers":{"@type":"Offer","price":"145","priceCurrency":"CNY","availability":"https://schema.org/OutOfStock","url":"https://needgpt.cn/item/2"}
					}}
				]}
			]
		}</script></head><body>ok</body></html>`))
	}))
	defer srv.Close()

	c := NewSchemaOrg(NewTestClient(srv.Client()))
	name, items, err := c.FetchShop(context.Background(), srv.URL+"/")
	if err != nil || name != "NeedGPT" || len(items) != 2 {
		t.Fatalf("FetchShop got name=%q items=%+v err=%v", name, items, err)
	}
	if !items[0].InStock || items[0].Price != 119.00 || items[1].InStock {
		t.Fatalf("unexpected parsed items: %+v", items)
	}
	v, err := c.VerifyItem(context.Background(), srv.URL+"/", items[0].VerifyRef, items[0].SourceKey)
	if err != nil || v.Price != 119.00 {
		t.Fatalf("VerifyItem failed: %+v err=%v", v, err)
	}
}

func TestWooCommerceFetchAndVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/wp-json/wc/store/v1/products/7" {
			_, _ = w.Write([]byte(`{"id":7,"name":"Cursor Pro 月付直充","permalink":"https://shop.example.com/p/7","is_in_stock":true,"prices":{"price":"13500","currency_code":"CNY","currency_minor_unit":2},"categories":[{"name":"Cursor"}]}`))
			return
		}
		_, _ = w.Write([]byte(`[{"id":7,"name":"Cursor Pro 月付直充","permalink":"https://shop.example.com/p/7","is_in_stock":true,"prices":{"price":"13900","currency_code":"CNY","currency_minor_unit":2},"categories":[{"name":"Cursor"}]}]`))
	}))
	defer srv.Close()

	c := NewWooCommerce(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil || len(items) != 1 || items[0].Price != 139.00 || !items[0].InStock {
		t.Fatalf("FetchShop unexpected: %+v err=%v", items, err)
	}
	v, err := c.VerifyItem(context.Background(), srv.URL, "7", "woo:7")
	if err != nil || v.Price != 135.00 {
		t.Fatalf("VerifyItem unexpected: %+v err=%v", v, err)
	}
}

func TestLiveSeedSmoke(t *testing.T) {
	if os.Getenv("PRICETAPE_LIVE_SMOKE") != "1" {
		t.Skip("set PRICETAPE_LIVE_SMOKE=1 to run live seed smoke test")
	}
	client := NewSafeClient(12 * time.Second)

	dj := NewDujiaoNext(client)
	name, items, err := dj.FetchShop(context.Background(), "https://knave.asia")
	if err != nil || len(items) == 0 {
		t.Fatalf("dujiao-next live FetchShop failed: name=%q len=%d err=%v", name, len(items), err)
	}
	t.Logf("dujiao-next knave.asia => shop=%q items=%d sample=%q price=%.2f inStock=%v",
		name, len(items), items[0].Title, items[0].Price, items[0].InStock)

	start := time.Now()
	vCtx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	vItem, err := dj.VerifyItem(vCtx, "https://knave.asia", items[0].VerifyRef, items[0].SourceKey)
	if err != nil {
		t.Fatalf("dujiao-next live VerifyItem failed (%v): %v", time.Since(start), err)
	}
	t.Logf("dujiao-next live VerifyItem => %v price=%.2f inStock=%v", time.Since(start), vItem.Price, vItem.InStock)

	acg := NewACGFaka(client)
	name2, items2, err := acg.FetchShop(context.Background(), "https://fk.ybkjs.top")
	if err != nil || len(items2) == 0 {
		t.Fatalf("acg-faka live FetchShop failed: name=%q len=%d err=%v", name2, len(items2), err)
	}
	t.Logf("acg-faka fk.ybkjs.top => shop=%q items=%d sample=%q price=%.2f inStock=%v",
		name2, len(items2), items2[0].Title, items2[0].Price, items2[0].InStock)
}
