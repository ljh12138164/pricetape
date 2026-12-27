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
