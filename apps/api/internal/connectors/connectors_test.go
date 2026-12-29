package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pricetape/internal/config"
)

func TestSafeClientSSRFAndWAF(t *testing.T) {
	prod := NewSafeClient(3 * time.Second)
	badURLs := []string{
		"http://example.com",
		"https://localhost/api",
		"https://127.0.0.1/api",
		"https://127.0.0.1./api",
		"https://shop.internal./api",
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
	t.Setenv("PRICETAPE_USE_ENV_PROXY", "true")
	if tr := NewDirectClient(time.Second).httpClient.Transport.(*http.Transport); tr.Proxy != nil {
		t.Error("discovery must validate DNS directly even when a proxy is configured")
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
	if _, err := tc.GetMarkdown(context.Background(), wafSrv.URL+"/html"); !errors.Is(err, ErrWAFOrRateLimited) {
		t.Errorf("markdown challenge error = %v, want ErrWAFOrRateLimited", err)
	}
}

func TestDujiaoSpecLabelPreservesPlanAndTerm(t *testing.T) {
	for raw, want := range map[string]string{
		`{"term":"月卡","plan":"Pro"}`:           "Pro / 月卡",
		`{"term":{"zh-CN":"月卡"},"plan":"Pro"}`: "Pro / 月卡",
		`{"zh-CN":"月卡","en-US":"monthly"}`:     "月卡",
		`"Plus"`:                               "Plus",
	} {
		if got := dujiaoSpecLabel(json.RawMessage(raw)); got != want {
			t.Errorf("spec %s: got %q, want %q", raw, got, want)
		}
	}
}

func TestDiscoveryStopsOnUnexpectedHTMLAtOptionalEndpoint(t *testing.T) {
	for _, platform := range []string{"acg-faka", "dujiao-next"} {
		t.Run(platform, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte("<html>Check your browser</html>"))
			}))
			defer srv.Close()
			conn, _ := NewRegistry(NewTestClient(srv.Client())).Get(platform)
			_, _, err := conn.FetchShop(context.Background(), srv.URL)
			if !errors.Is(err, ErrWAFOrRateLimited) || calls != 1 {
				t.Fatalf("unexpected HTML: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestShopStopsWhenTLSClosesBeforeHTTP(t *testing.T) {
	for _, platform := range []string{"acg-faka", "dujiao-next", "schema-org"} {
		t.Run(platform, func(t *testing.T) {
			var calls atomic.Int32
			tr := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
				calls.Add(1)
				client, server := net.Pipe()
				go func() {
					defer server.Close()
					// Read the TLS ClientHello, then close without an HTTP response.
					_, _ = server.Read(make([]byte, 32768))
				}()
				return client, nil
			}}
			conn, _ := NewRegistry(NewTestClient(&http.Client{Transport: tr, Timeout: time.Second})).Get(platform)
			_, items, err := conn.FetchShop(context.Background(), "https://shop.example")
			if !errors.Is(err, ErrTLSHandshake) || !errors.Is(err, io.EOF) || calls.Load() != 1 || len(items) != 0 {
				t.Fatalf("early EOF: calls=%d items=%d err=%v", calls.Load(), len(items), err)
			}
		})
	}
}

func TestShopStillCollectsWhenOptionalMetadataIsMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/public/products":
			io.WriteString(w, `{"data":[{"id":1,"slug":"plus","title":"ChatGPT Plus","price_amount":120}]}`)
		case "/user/api/index/commodity":
			io.WriteString(w, `{"code":200,"data":[{"id":1,"name":"ChatGPT Plus","price":120,"status":1}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	for _, platform := range []string{"acg-faka", "dujiao-next"} {
		conn, _ := NewRegistry(NewTestClient(srv.Client())).Get(platform)
		_, items, err := conn.FetchShop(context.Background(), srv.URL)
		if err != nil || len(items) != 1 {
			t.Fatalf("%s: items=%d err=%v", platform, len(items), err)
		}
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

func TestACGFakaSkipsCategoriesWhenEmbedded(t *testing.T) {
	var dataCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/user/api/index/data" {
			dataCalls.Add(1)
			_, _ = w.Write([]byte(`{"code":200,"data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":[
			{"id":1,"category_id":4,"category":{"id":4,"name":"GPT"},"name":"ChatGPT Plus","price":120,"status":1,"hide":0,"stock":5}
		]}`))
	}))
	defer srv.Close()

	c := NewACGFaka(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil || len(items) != 1 || items[0].CategoryName != "GPT" {
		t.Fatalf("FetchShop failed: items=%+v err=%v", items, err)
	}
	if dataCalls.Load() != 0 {
		t.Fatalf("expected /user/api/index/data to be skipped when category is embedded, got %d calls", dataCalls.Load())
	}
}

func TestSafeClientRelayAllowlistAndWAFProtection(t *testing.T) {
	var relayedTarget, gotSecret string
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relayedTarget = r.URL.Query().Get("target")
		gotSecret = r.Header.Get("X-Relay-Secret")
		if relayedTarget == "https://blocked.example/waf" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer relaySrv.Close()

	directHits := 0
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"direct":true}`))
	}))
	defer directSrv.Close()

	tc := NewTestClient(relaySrv.Client())
	tc.ConfigureRelay(relaySrv.URL, "top-secret", []config.SourceSeed{
		{Token: "s1", BaseURL: "https://shop.example", Relay: "cf_worker", Enabled: true},
		{Token: "s2", BaseURL: "https://blocked.example", Relay: "cf_worker", Enabled: true},
		{Token: "s3", BaseURL: "https://disabled.example", Relay: "cf_worker", Enabled: false},
	})

	var out map[string]any
	if err := tc.GetJSON(context.Background(), "https://shop.example/api", &out); err != nil {
		t.Fatalf("relayed GET failed: %v", err)
	}
	if relayedTarget != "https://shop.example/api" || gotSecret != "top-secret" {
		t.Fatalf("unexpected relay params: target=%q secret=%q", relayedTarget, gotSecret)
	}

	// Relayed 403 must still immediately trigger ErrWAFOrRateLimited.
	if err := tc.GetJSON(context.Background(), "https://blocked.example/waf", &out); !errors.Is(err, ErrWAFOrRateLimited) {
		t.Fatalf("expected ErrWAFOrRateLimited on relayed 403, got %v", err)
	}

	// Hosts not opted into cf_worker must go direct.
	if err := tc.GetJSON(context.Background(), directSrv.URL+"/api", &out); err != nil || directHits != 1 {
		t.Fatalf("expected non-relayed host to go direct: hits=%d err=%v", directHits, err)
	}
}

func TestCleanShopName(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"   \t\n":             "",
		"\u2800\u2800":        "",
		"\u200b\u200c\ufeff":  "",
		"lu-box.me":           "lu-box.me",
		"\u280091AIVIP\u200b": "91AIVIP",
		"月饼科技社":               "月饼科技社",
		"---":                 "",
	}
	for in, want := range cases {
		if got := cleanShopName(in); got != want {
			t.Fatalf("cleanShopName(%q) = %q, want %q", in, got, want)
		}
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

func TestFiveBuySubscriptionPricesAndStock(t *testing.T) {
	const origin = "https://5buyai.com"
	const page = origin + "/buy/chatgpt"
	const aggregate = `<script type="application/ld+json">{"@type":"Product","name":"ChatGPT 账号或会员订阅",
		"offers":{"@type":"AggregateOffer","lowPrice":"9.99","highPrice":"68000","priceCurrency":"CNY","availability":"https://schema.org/InStock"}}</script>`
	const choices = `<div class="specification-btn" data-name="账号" data-price="9.99"></div>
		<div class="specification-btn" data-price="90" data-name="Codex Credits 充值"></div>
		<div class="specification-btn" data-price="1" data-name="补差价"></div>
		<div class="specification-btn" data-price="360" data-name="Pro 验证代办"></div>
		<div class="specification-btn specification-btn--rec"
			data-price="165" data-price-usd="20" data-use-usd-price="false" data-name="Plus 月会员"></div>
		<div class="specification-btn specification-btn--soldout" data-soldout="1" data-name="Plus 年会员（缺货）" data-price="1800"></div>`
	_, items := parseSchemaOrgHTML(origin, page, aggregate+choices)
	if len(items) != 2 || items[0].Price != 165 || items[0].Currency != "CNY" || !items[0].InStock || items[0].VariantName != "Plus 月会员" ||
		items[1].InStock || items[1].Price != 1800 || items[1].SourceURL != page || items[0].SourceKey == items[1].SourceKey {
		t.Fatalf("expected individual subscription prices, got %+v", items)
	}
	_, restocked := parseSchemaOrgHTML(origin, page, aggregate+`<div class="specification-btn" data-name="Plus 年会员" data-price="1699"></div>`)
	if len(restocked) != 1 || !restocked[0].InStock || restocked[0].SourceKey != items[1].SourceKey {
		t.Fatalf("restock must preserve the SKU: %+v", restocked)
	}
	if _, missing := parseSchemaOrgHTML(origin, page, aggregate); len(missing) != 0 {
		t.Fatalf("the aggregate minimum must never be used as a subscription price")
	}
}

func TestSchemaProductPagesStayInOneShopAndVerifyOnePage(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Product","sku":"` + r.URL.Path +
			`","name":"ChatGPT Plus","offers":{"@type":"Offer","price":"115","availability":"https://schema.org/InStock"}}</script>`))
	}))
	defer srv.Close()
	shop := config.SourceSeed{Platform: "schema-org", BaseURL: srv.URL + "/base", ProductPaths: []string{"/extra", "/cursor/", "/products/perplexity.html"}}
	c, _ := NewRegistry(NewTestClient(srv.Client()), shop).Get(shop.Platform)
	ctx := context.Background()
	_, items, err := c.FetchShop(ctx, shop.BaseURL)
	if err != nil || len(items) != 4 || items[0].SourceKey == items[1].SourceKey || items[1].SourceURL != srv.URL+"/extra" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	for i, item := range items {
		verified, err := c.VerifyItem(ctx, shop.BaseURL, item.VerifyRef, item.SourceKey)
		if err != nil || verified.SourceKey != item.SourceKey || len(calls) != len(items)+1+i || calls[len(items)+i] != calls[i] {
			t.Fatalf("unexpected verify requests %v, error %v", calls, err)
		}
	}
	if _, err := c.VerifyItem(ctx, shop.BaseURL, "/unlisted", items[0].SourceKey); err == nil || len(calls) != 2*len(items) {
		t.Fatalf("unlisted page must not be requested: %v", calls)
	}
	if _, err := c.VerifyItem(ctx, shop.BaseURL, "/extra", items[0].SourceKey); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("the page alone cannot identify a SKU: %v", err)
	}
}

func TestSchemaProductPagesRejectUnsafePaths(t *testing.T) {
	base := "https://shop.example/base"
	for _, path := range []string{"//other.example/p", "/../p", "/%2fother", "/p?key=1", "/p#x", "https://other.example/p"} {
		c := NewSchemaOrg(NewTestClient(nil))
		c.paths[base] = []string{path}
		if _, _, err := c.fetchPage(context.Background(), base, path); !errors.Is(err, ErrNonPublicURL) {
			t.Errorf("path %q was not rejected: %v", path, err)
		}
	}
}

func TestSchemaProductPagesStopOnChallengeOrMissingData(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusOK} {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Path == "/base" {
				_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Product","name":"ChatGPT Plus","offers":{"price":115}}</script>`))
				return
			}
			w.WriteHeader(status)
		}))
		shop := config.SourceSeed{Platform: "schema-org", BaseURL: srv.URL + "/base", ProductPaths: []string{"/broken", "/later"}}
		c, _ := NewRegistry(NewTestClient(srv.Client()), shop).Get(shop.Platform)
		_, items, err := c.FetchShop(context.Background(), shop.BaseURL)
		srv.Close()
		if err == nil || len(items) != 0 || calls != 2 || (status == http.StatusTooManyRequests && !errors.Is(err, ErrWAFOrRateLimited)) {
			t.Fatalf("status=%d calls=%d items=%+v err=%v", status, calls, items, err)
		}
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

func TestWooCommerceRejectsPartialCatalogOnChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		batch := make([]map[string]any, 100)
		for i := range batch {
			batch[i] = map[string]any{"id": i + 1, "name": "Claude Pro", "prices": map[string]string{"price": "10000"}}
		}
		json.NewEncoder(w).Encode(batch)
	}))
	defer srv.Close()
	c := NewWooCommerce(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if !errors.Is(err, ErrWAFOrRateLimited) || len(items) > 0 {
		t.Fatalf("got %d partial items and error %v", len(items), err)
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

func TestDujiaoCategoriesOnlyWhenMissing(t *testing.T) {
	for _, embedded := range []bool{true, false} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v1/public/config":
				io.WriteString(w, `{"data":{"currency":"USD"}}`)
			case "/api/v1/public/categories":
				calls.Add(1)
				w.WriteHeader(http.StatusTooManyRequests)
			case "/api/v1/public/products":
				category := "null"
				if embedded {
					category = `{"name":"GPT"}`
				}
				io.WriteString(w, `{"data":[{"category_id":1,"slug":"plus","title":"Plus","price_amount":20,"category":`+category+`}]}`)
			}
		}))
		conn := NewDujiaoNext(NewTestClient(srv.Client()))
		_, items, err := conn.FetchShop(context.Background(), srv.URL)
		srv.Close()
		if embedded {
			if err != nil || calls.Load() != 0 || len(items) != 1 || items[0].CategoryName != "GPT" || items[0].Currency != "USD" {
				t.Fatalf("unexpected metadata request: calls=%d items=%+v err=%v", calls.Load(), items, err)
			}
		} else if !errors.Is(err, ErrWAFOrRateLimited) || calls.Load() != 1 || len(items) != 0 {
			t.Fatalf("did not stop on 429: calls=%d items=%d err=%v", calls.Load(), len(items), err)
		}
	}
}

func TestDujiaoNextUsesFullContentDescription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/public/config":
			io.WriteString(w, `{"data":{"currency":"CNY"}}`)
		case "/api/v1/public/products":
			io.WriteString(w, `{"data":[{"id":1,"slug":"gpt-plus","title":{"zh-CN":"ChatGPT Plus 月卡"},"description":{"zh-CN":"简短摘要"},"content":{"zh-CN":"<h3>详细说明</h3><p>完整发货格式与售后规则</p>"},"price_amount":99,"is_sold_out":false,"category":{"name":{"zh-CN":"OpenAI"}}}]}`)
		}
	}))
	defer srv.Close()

	c := NewDujiaoNext(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil || len(items) != 1 {
		t.Fatalf("FetchShop failed: len=%d err=%v", len(items), err)
	}
	if !strings.Contains(items[0].Description, "完整发货格式与售后规则") || !strings.Contains(items[0].Description, "简短摘要") {
		t.Fatalf("expected combined full content and summary, got %q", items[0].Description)
	}
}

func TestACGFakaEnrichesMatchedDescriptionsOnly(t *testing.T) {
	var detailIDs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user/api/index/commodity":
			io.WriteString(w, `{"code":200,"data":[
				{"id":10,"name":"ChatGPT Plus 独享成品号","price":88,"status":1,"hide":0,"stock":5},
				{"id":11,"name":"Netflix 4K 拼车","price":15,"status":1,"hide":0,"stock":5}
			]}`)
		case "/user/api/index/commodityDetail":
			id := r.URL.Query().Get("commodityId")
			detailIDs = append(detailIDs, id)
			io.WriteString(w, `{"code":200,"data":{"id":10,"description":"<p>完整质保30天与使用说明</p>"}}`)
		}
	}))
	defer srv.Close()

	c := NewACGFaka(NewTestClient(srv.Client()))
	_, items, err := c.FetchShop(context.Background(), srv.URL)
	if err != nil || len(items) != 2 {
		t.Fatalf("FetchShop failed: len=%d err=%v", len(items), err)
	}
	if len(detailIDs) != 1 || detailIDs[0] != "10" {
		t.Fatalf("expected commodityDetail only for matched AI item 10, got %v", detailIDs)
	}
	if !strings.Contains(items[0].Description, "完整质保30天与使用说明") {
		t.Fatalf("expected enriched description on item 0, got %q", items[0].Description)
	}
	if items[1].Description != "" {
		t.Fatalf("expected unrelated item 1 description to remain empty, got %q", items[1].Description)
	}
}
