package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const yunmaoShop = "https://catfk.com/shop/Store1"

type yunmaoMock func(*http.Request) (*http.Response, error)

func (f yunmaoMock) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func yunmaoItem(id int) string {
	return fmt.Sprintf(`{"goods_key":"k%[1]d","link":"https://catfk.com/item/k%[1]d","user":{"link":"https://catfk.com/shop/Store1"},"name":"ChatGPT Plus 月卡","category":{"name":"GPT"},"price":82.5,"market_price":99,"goods_type":"card","extend":{"limit_count":1,"stock_count":3,"show_stock_type":0}}`, id)
}

func yunmaoPage(total int, items ...string) string {
	return fmt.Sprintf(`{"code":1,"data":{"total":%d,"list":[%s]}}`, total, strings.Join(items, ","))
}

func mockYunmao(t *testing.T, responses ...string) *Yunmao {
	calls := 0
	client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
		calls++
		var req struct {
			Token             string
			Current, PageSize int
			GoodsType         string `json:"goods_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Method != "POST" || r.URL.String() != "https://catfk.com/shopApi/Shop/goodsList" || req.Token != "Store1" || req.Current != calls || req.PageSize != 100 || req.GoodsType != "card" || calls > len(responses) {
			t.Fatalf("unexpected request: %s %#v", r.URL, req)
		}
		body := responses[calls-1]
		code := 200
		if body == "limited" {
			code = 429
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
	})})
	y := NewYunmao(client)
	y.interval = 0
	return y
}

func TestYunmaoPublicStock(t *testing.T) {
	var items []string
	for i := range 100 {
		items = append(items, yunmaoItem(i))
	}
	items[1] = strings.Replace(items[1], `"stock_count":3`, `"stock_count":0`, 1)
	items[2] = strings.Replace(items[2], `"show_stock_type":0`, `"show_stock_type":1`, 1)
	y := mockYunmao(t, yunmaoPage(101, items...), yunmaoPage(101, yunmaoItem(100)))
	_, out, err := y.FetchShop(context.Background(), yunmaoShop)
	if err != nil || len(out) != 101 {
		t.Fatalf("full catalog %d: %v", len(out), err)
	}
	a := out[0]
	if a.SourceURL != "https://catfk.com/item/k0" || a.SourceKey == out[100].SourceKey || a.Currency != "CNY" || a.Price != 82.5 || a.StockCount == nil || *a.StockCount != 3 || !a.InStock || out[1].InStock || !out[2].InStock || out[2].StockCount != nil {
		t.Fatalf("unexpected listing %#v", out[:3])
	}
	if _, err := y.VerifyItem(context.Background(), yunmaoShop, "", a.SourceKey); !errors.Is(err, ErrItemNotFound) {
		t.Fatal(err)
	}
}

func TestYunmaoRefusesPartialShops(t *testing.T) {
	a := yunmaoItem(0)
	var items []string
	for i := range 100 {
		items = append(items, yunmaoItem(i))
	}
	first := yunmaoPage(101, items...)
	for _, answers := range [][]string{{"limited"}, {"<html>challenge</html>"}, {`{"code":0}`}, {yunmaoPage(501, a)}, {yunmaoPage(2, a)}, {yunmaoPage(2, a, a)}, {yunmaoPage(1, strings.Replace(a, "Store1", "Other", 1))}, {yunmaoPage(1, strings.Replace(a, "catfk.com/item", "another.example/item", 1))}, {first, "limited"}, {first, yunmaoPage(100, yunmaoItem(100))}, {first, yunmaoPage(101, a)}} {
		_, v, err := mockYunmao(t, answers...).FetchShop(context.Background(), yunmaoShop)
		if err == nil || len(v) > 0 {
			t.Fatalf("published partial shop with %d rows", len(v))
		}
		if (answers[len(answers)-1] == "limited" || strings.HasPrefix(answers[0], "<")) && !errors.Is(err, ErrWAFOrRateLimited) {
			t.Fatalf("lost backoff: %v", err)
		}
	}
	for _, u := range []string{"http://catfk.com/shop/Store1", "https://user@catfk.com/shop/Store1", yunmaoShop + "?token=x", yunmaoShop + "/../foo", "https://catfk.com.example/shop/Store1", "https://127.0.0.1/shop/Store1"} {
		if _, _, err := mockYunmao(t).FetchShop(context.Background(), u); !errors.Is(err, ErrNonPublicURL) {
			t.Fatalf("accepted %q: %v", u, err)
		}
	}
	y := mockYunmao(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	cancel()
	if _, _, err := y.FetchShop(ctx, yunmaoShop); err == nil {
		t.Fatal("canceled request succeeded")
	}
}

func TestYunmaoSubscriptionScope(t *testing.T) {
	rows := []string{yunmaoItem(0)}
	for i, s := range []string{
		"ChatGPT Plus 短信验证码", "Gemini 使用教程", "OpenAI Free 账号", "Codex 额度畅用2H", "GPT Plus 来码 单次", "Gemini Pro 密码：123456", "Codex AI API Key", "Claude Pro buyer@example.org", "Gemini Pro https://example.org", "ChatGPT Plus 体验卡",
		"Muse AI（类似于 SuperGroK bot）", "Grok Plus 8刀", "免费送GPLUS注册机", "GPT Plus 资格账号", "GPT Plus 租两天押金",
		"Gemini Pro 激活链接", "Claude Max额度 | 2000美金", "Claude Pro 7天试用账号", "Perplexity Pro 绿色软件", "Plus 升 Pro",
		"【plus官方直冲】OpenAI Pro200刀正价充值", "GPT Pro 需预约", "ChatGPT Plus 限优惠账号",
	} {
		rows = append(rows, strings.Replace(yunmaoItem(i+1), "ChatGPT Plus 月卡", s, 1))
	}
	rows = append(rows, strings.Replace(yunmaoItem(90), `"limit_count":1`, `"limit_count":5`, 1), strings.Replace(yunmaoItem(91), `"price":82.5`, `"price":2,"currency":"USD"`, 1))
	_, out, err := mockYunmao(t, yunmaoPage(len(rows), rows...)).FetchShop(context.Background(), yunmaoShop)
	if err != nil || len(out) != 1 || out[0].Title != "ChatGPT Plus 月卡" {
		t.Fatalf("leaked unrelated listings: %v %#v", err, out)
	}
}

func TestYunmaoSharedThrottle(t *testing.T) {
	y := mockYunmao(t, "limited")
	for _, shop := range []string{yunmaoShop, "https://catfk.com/shop/Store2"} {
		if _, _, err := y.FetchShop(context.Background(), shop); !errors.Is(err, ErrWAFOrRateLimited) {
			t.Fatalf("shared API was retried: %v", err)
		}
	}
}

func TestYunmaoNoInventedStockOrVariantPrice(t *testing.T) {
	missing := strings.Replace(yunmaoItem(0), `"stock_count":3,`, "", 1)
	multi := strings.Replace(yunmaoItem(1), `"price":82.5`, `"price":10,"multipleoffers":[{}]`, 1)
	spec := strings.Replace(yunmaoItem(2), `"price":82.5`, `"price":10,"spec":[{}]`, 1)
	_, out, err := mockYunmao(t, yunmaoPage(3, missing, multi, spec)).FetchShop(context.Background(), yunmaoShop)
	if err != nil || len(out) != 1 || out[0].InStock || out[0].StockCount != nil {
		t.Fatalf("unverified stock or price %v %#v", err, out)
	}
}

func TestLiandongWzypTeamAndAlreadyVerified(t *testing.T) {
	shopURL := "https://wzyp.cn/shop/K1PKHQ1F"
	client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://wzyp.cn/shopApi/Shop/goodsList" || r.Header.Get("Referer") != shopURL {
			t.Fatalf("unexpected liandong request: %s referer=%s", r.URL, r.Header.Get("Referer"))
		}
		body := yunmaoPage(3,
			`{"goods_key":"9761zo","link":"https://wzyp.cn/item/9761zo","user":{"link":"https://wzyp.cn/shop/K1PKHQ1F","nickname":"Yonnani"},"name":"质保，已接马成品可用6.3｜OpenAI Team 单人独享号（账密+2FA）","description":"<p>含账密与2FA<br/>质保首登</p>","category":{"name":"G Team成品账号"},"price":15.9,"goods_type":"card","extend":{"limit_count":1,"stock_count":12,"show_stock_type":0}}`,
			`{"goods_key":"z1fz5z","link":"https://wzyp.cn/item/z1fz5z","user":{"link":"https://wzyp.cn/shop/K1PKHQ1F","nickname":"Yonnani"},"name":"【1228新号】已接马-- 精品PLUS","category":{"name":"GPT"},"price":40.8,"goods_type":"card","extend":{"limit_count":1,"stock_count":1,"show_stock_type":0}}`,
			`{"goods_key":"c9r1dt","link":"https://wzyp.cn/item/c9r1dt","user":{"link":"https://wzyp.cn/shop/K1PKHQ1F","nickname":"Yonnani"},"name":"美+1长效接马codex绑定注册通用PLUS接马","category":{"name":"接码"},"price":5,"goods_type":"card","extend":{"limit_count":1,"stock_count":80,"show_stock_type":0}}`,
		)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
	})})
	ld := NewLiandong(client)
	ld.interval = 0
	name, out, err := ld.FetchShop(context.Background(), shopURL)
	if err != nil || name != "Yonnani" || len(out) != 2 {
		t.Fatalf("liandong fetch got name=%q len=%d err=%v out=%+v", name, len(out), err, out)
	}
	if out[0].SourceKey != "liandong:9761zo" || out[1].SourceKey != "liandong:z1fz5z" || !strings.Contains(out[0].Description, "质保首登") {
		t.Fatalf("unexpected keys/desc: %+v", out)
	}
	if _, _, err := ld.FetchShop(context.Background(), yunmaoShop); !errors.Is(err, ErrNonPublicURL) {
		t.Fatalf("liandong should reject catfk.com: %v", err)
	}
}

func TestLiandongLargeShopKeywordsMode(t *testing.T) {
	shopURL := "https://wzyp.cn/shop/BIGSHOP1"
	var fullFirst []string
	for i := range 100 {
		fullFirst = append(fullFirst, fmt.Sprintf(`{"goods_key":"g%d","link":"https://wzyp.cn/item/g%d","user":{"link":"%s","nickname":"BigShop"},"name":"随机邮箱号 %d","category":{"name":"邮箱"},"price":3,"goods_type":"card","extend":{"limit_count":1,"stock_count":5,"show_stock_type":0}}`, i, i, shopURL, i))
	}
	seenKW := map[string]int{}
	client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
		var req struct {
			Keywords string `json:"keywords"`
			Current  int    `json:"current"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Keywords == "" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(yunmaoPage(2849, fullFirst...))), Header: http.Header{"Content-Type": {"application/json"}}}, nil
		}
		seenKW[req.Keywords]++
		if req.Keywords == "Claude" || req.Keywords == "Pro" {
			body := yunmaoPage(1, fmt.Sprintf(`{"goods_key":"cl1","link":"https://wzyp.cn/item/cl1","user":{"link":"%s","nickname":"BigShop"},"name":"Claude Pro 月卡独享","category":{"name":"Claude"},"price":138,"goods_type":"card","extend":{"limit_count":1,"stock_count":4,"show_stock_type":0}}`, shopURL))
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":1,"data":{"total":0,"list":[]}}`)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
	})})
	ld := NewLiandong(client)
	ld.interval = 0
	name, out, err := ld.FetchShop(context.Background(), shopURL)
	if err != nil || name != "BigShop" || len(out) != 1 || out[0].SourceKey != "liandong:cl1" {
		t.Fatalf("large shop keywords mode failed: name=%q out=%+v err=%v", name, out, err)
	}
	if len(seenKW) != len(yunmaoSearchKeywords) {
		t.Fatalf("expected %d keywords queried, got %d", len(yunmaoSearchKeywords), len(seenKW))
	}
}

func TestLiandong502HTMLDoesNotLockHostAndProgressiveCooldown(t *testing.T) {
	shop1 := "https://wzyp.cn/shop/S1"
	shop2 := "https://wzyp.cn/shop/S2"
	calls := 0
	client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return &http.Response{
				StatusCode: 502,
				Body:       io.NopCloser(strings.NewReader("<html>502 Bad Gateway</html>")),
				Header:     http.Header{"Content-Type": {"text/html"}},
			}, nil
		case 2:
			body := yunmaoPage(1, `{"goods_key":"k1","link":"https://wzyp.cn/item/k1","user":{"link":"https://wzyp.cn/shop/S2","nickname":"Shop2"},"name":"ChatGPT Plus 月卡","category":{"name":"GPT"},"price":68,"goods_type":"card","extend":{"limit_count":1,"stock_count":5,"show_stock_type":0}}`)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
		case 3, 4, 5:
			return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader("rate limited")), Header: http.Header{"Content-Type": {"text/plain"}}}, nil
		default:
			body := yunmaoPage(1, `{"goods_key":"k2","link":"https://wzyp.cn/item/k2","user":{"link":"https://wzyp.cn/shop/S2","nickname":"Shop2"},"name":"ChatGPT Plus 月卡","category":{"name":"GPT"},"price":68,"goods_type":"card","extend":{"limit_count":1,"stock_count":5,"show_stock_type":0}}`)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}, nil
		}
	})})
	ld := NewLiandong(client)
	ld.interval = 0

	// 1) HTTP 502 HTML must NOT be misclassified as ErrWAFOrRateLimited or lock out subsequent shops.
	if _, _, err := ld.FetchShop(context.Background(), shop1); err == nil || errors.Is(err, ErrWAFOrRateLimited) {
		t.Fatalf("502 HTML should be transient upstream error, got %v", err)
	}
	if name, out, err := ld.FetchShop(context.Background(), shop2); err != nil || name != "Shop2" || len(out) != 1 {
		t.Fatalf("subsequent shop should not be locked out after 502: name=%q len=%d err=%v", name, len(out), err)
	}

	// 2) Progressive host cooldown: 5m -> 15m -> 30m, then reset on success.
	for i, wantMin := range []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute} {
		ld.limitedUntil = time.Time{}
		before := time.Now()
		if _, _, err := ld.FetchShop(context.Background(), shop1); !errors.Is(err, ErrWAFOrRateLimited) {
			t.Fatalf("step %d: expected ErrWAFOrRateLimited, got %v", i+1, err)
		}
		got := ld.limitedUntil.Sub(before)
		if got < wantMin-2*time.Second || got > wantMin+2*time.Second {
			t.Fatalf("step %d: cooldown=%v want ~%v", i+1, got, wantMin)
		}
	}
	ld.limitedUntil = time.Time{}
	if _, _, err := ld.FetchShop(context.Background(), shop2); err != nil {
		t.Fatalf("expected recovery after cooldown: %v", err)
	}
	if ld.limitStreak != 0 {
		t.Fatalf("expected limitStreak reset to 0 after success, got %d", ld.limitStreak)
	}
}

func TestNormalizeShopAPIHostAndPayLdxpAlias(t *testing.T) {
	for _, tc := range []struct {
		in, wantHost, wantPlat string
		wantOK                 bool
	}{
		{"pay.ldxp.cn", "wzyp.cn", "liandong", true},
		{"ldxp.cn", "wzyp.cn", "liandong", true},
		{"WWW.WZYP.CN", "wzyp.cn", "liandong", true},
		{"catfk.com", "catfk.com", "yunmao", true},
		{"example.com", "", "", false},
	} {
		h, p, ok := NormalizeShopAPIHost(tc.in)
		if h != tc.wantHost || p != tc.wantPlat || ok != tc.wantOK {
			t.Fatalf("NormalizeShopAPIHost(%q) = (%q,%q,%v), want (%q,%q,%v)", tc.in, h, p, ok, tc.wantHost, tc.wantPlat, tc.wantOK)
		}
	}

	client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://wzyp.cn/shopApi/Shop/goodsInfo" || r.Header.Get("Referer") != "https://wzyp.cn/item/9761zo" {
			t.Fatalf("unexpected alias resolve request: %s referer=%s", r.URL, r.Header.Get("Referer"))
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"code":1,"data":{"user":{"token":"K1PKHQ1F","nickname":"Yonnani"}}}`)),
			Header:     http.Header{"Content-Type": {"application/json"}},
		}, nil
	})})
	shopURL, shopName, err := ResolveShopByItem(context.Background(), client, "pay.ldxp.cn", "9761zo")
	if err != nil || shopURL != "https://wzyp.cn/shop/K1PKHQ1F" || shopName != "Yonnani" {
		t.Fatalf("ResolveShopByItem(pay.ldxp.cn) = (%q, %q, %v)", shopURL, shopName, err)
	}
}
