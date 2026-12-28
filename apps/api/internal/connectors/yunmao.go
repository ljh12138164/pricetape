package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	yunmaoPageSize        = 100
	yunmaoMaxFullTotal    = 5 * yunmaoPageSize
	yunmaoMaxCatalogTotal = 20000
	yunmaoMaxKeywordPages = 3
)

var (
	yunmaoKey             = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	yunmaoPlan            = regexp.MustCompile(`(?i)plus|pro(?:[^a-z]|$)|premium|max|ultra|team|business|super[\s-]*grok|grok[\s-]*super|(?:5|10|20|25|50)[x×]|(?:100|200|500)\s*(?:美刀|刀|美元|美金|\$)`)
	yunmaoAlreadyVerified = regexp.MustCompile(`(?i)已接[码碼马🐎]`)
	yunmaoExclude         = regexp.MustCompile(`(?i)接[码碼马🐎]|来码|短信|验证码|验证服务|教程|体验卡|free|api\s*key|额度|类似于|muse|grok[\s-]*plus|注册机|资格账?号|激活链接|试用|押金|绿色软件|需预约|限优惠账号|plus.*pro(?:[^a-z]|$)`)
	yunmaoGPT             = regexp.MustCompile("(?i)gp[.-]t")
	yunmaoPrivate         = regexp.MustCompile(`(?i)@|://|[0-9]{9,}|[a-z0-9_-]{24,}|sk-|密码\s*[:：]|订单号|账号\s*[:：]|(?:session|token|key)\s*[:=]`)
	yunmaoSearchKeywords  = []string{"GPT", "OpenAI", "Plus", "Pro", "Team", "Claude", "Gemini", "Cursor", "Grok", "Perplexity"}
)

// Yunmao fetches public catalogs from Yunmao (catfk.com) and Liandong (wzyp.cn),
// which share the same /shopApi/Shop/goodsList SaaS protocol.
// Each platform instance serializes page reads independently for its own host.
type Yunmao struct {
	client             *SafeClient
	platform           string
	host               string
	shopURL            *regexp.Regexp
	slot               chan struct{}
	interval           time.Duration
	next, limitedUntil time.Time
	limitStreak        int
}

func newShopAPIConnector(c *SafeClient, platform, host string, interval time.Duration) *Yunmao {
	return &Yunmao{
		client:   c,
		platform: platform,
		host:     host,
		shopURL:  regexp.MustCompile(`^https://` + regexp.QuoteMeta(host) + `/shop/([a-zA-Z0-9_-]{1,60})$`),
		slot:     make(chan struct{}, 1),
		interval: interval,
	}
}

func NewYunmao(c *SafeClient) *Yunmao {
	return newShopAPIConnector(c, "yunmao", "catfk.com", time.Second)
}

func NewLiandong(c *SafeClient) *Yunmao {
	return newShopAPIConnector(c, "liandong", "wzyp.cn", 2*time.Second)
}

func (y *Yunmao) Platform() string { return y.platform }

type yunmaoListing struct {
	GoodsKey                          string `json:"goods_key"`
	GoodsType                         string `json:"goods_type"`
	Link, Name, Description, Currency string
	Price                             flexFloat
	User                 struct {
		Link     string
		Nickname string
	}
	Category struct{ Name string }
	Extend   struct {
		StockCount    *int `json:"stock_count"`
		LimitCount    int  `json:"limit_count"`
		ShowStockType *int `json:"show_stock_type"`
	}
	MultipleOffers, Spec *json.RawMessage
}

type yunmaoResponse struct {
	Code int
	Data struct {
		Total int
		List  []yunmaoListing
	}
}

func (y *Yunmao) page(ctx context.Context, shop, baseURL, keywords string, page int, dst *yunmaoResponse) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case y.slot <- struct{}{}:
	}
	defer func() { <-y.slot }()
	if time.Now().Before(y.limitedUntil) {
		return ErrWAFOrRateLimited
	}
	if d := time.Until(y.next); d > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// "token" is the public shop slug from /shop/{slug}.
	headers := map[string]string{
		"Accept":  "application/json, text/plain, */*",
		"Referer": baseURL,
	}
	err := y.client.PostJSONWithHeaders(ctx, "https://"+y.host+"/shopApi/Shop/goodsList", map[string]any{
		"token": shop, "keywords": keywords, "category_id": 0, "goods_type": "card", "current": page, "pageSize": yunmaoPageSize,
	}, headers, dst)
	y.next = time.Now().Add(y.interval)
	if errors.Is(err, ErrWAFOrRateLimited) {
		y.limitStreak++
		cooldown := 5 * time.Minute
		switch {
		case y.limitStreak >= 3:
			cooldown = 30 * time.Minute
		case y.limitStreak == 2:
			cooldown = 15 * time.Minute
		}
		y.limitedUntil = time.Now().Add(cooldown)
	}
	if err != nil {
		return err
	}
	if dst.Code != 1 {
		return fmt.Errorf("%s catalog unavailable (code %d)", y.platform, dst.Code)
	}
	y.limitStreak = 0
	return nil
}

func (y *Yunmao) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	match := y.shopURL.FindStringSubmatch(baseURL)
	if match == nil {
		return "", nil, ErrNonPublicURL
	}
	shopSlug := match[1]
	itemPrefix := "https://" + y.host + "/item/"

	var first yunmaoResponse
	if err := y.page(ctx, shopSlug, baseURL, "", 1, &first); err != nil {
		return "", nil, err
	}
	total := first.Data.Total
	if total <= 0 || total > yunmaoMaxCatalogTotal {
		return "", nil, fmt.Errorf("incomplete %s catalog on page 1", y.platform)
	}

	// Large generalist catalogs (>500 items) use server-side keyword filtering to stay within timeout and rate limits.
	if total > yunmaoMaxFullTotal {
		if len(first.Data.List) != yunmaoPageSize {
			return "", nil, fmt.Errorf("incomplete %s catalog on page 1", y.platform)
		}
		return y.fetchLargeShopByKeywords(ctx, shopSlug, baseURL, itemPrefix, first.Data.List)
	}

	var items []RawItem
	seen := make(map[string]bool)
	shopName := ""

	appendPage := func(pageNum int, r yunmaoResponse) error {
		if r.Data.Total != total || len(r.Data.List) != min(yunmaoPageSize, total-len(seen)) {
			return fmt.Errorf("incomplete %s catalog on page %d", y.platform, pageNum)
		}
		for _, v := range r.Data.List {
			if v.User.Link != baseURL || !yunmaoKey.MatchString(v.GoodsKey) || v.Link != itemPrefix+v.GoodsKey || seen[v.GoodsKey] {
				return fmt.Errorf("invalid or duplicate %s listing on page %d", y.platform, pageNum)
			}
			if shopName == "" {
				shopName = cleanShopName(v.User.Nickname)
			}
			seen[v.GoodsKey] = true
			if item, ok := v.subscription(y.platform); ok {
				items = append(items, item)
			}
		}
		return nil
	}

	if err := appendPage(1, first); err != nil {
		return "", nil, err
	}
	for page := 2; len(seen) < total; page++ {
		var r yunmaoResponse
		if err := y.page(ctx, shopSlug, baseURL, "", page, &r); err != nil {
			return "", nil, err
		}
		if err := appendPage(page, r); err != nil {
			return "", nil, err
		}
	}
	return shopName, items, nil
}

func (y *Yunmao) fetchLargeShopByKeywords(ctx context.Context, shopSlug, baseURL, itemPrefix string, firstPage []yunmaoListing) (string, []RawItem, error) {
	var items []RawItem
	seen := make(map[string]bool)
	shopName := ""

	ingest := func(list []yunmaoListing) error {
		for _, v := range list {
			if v.User.Link != baseURL || !yunmaoKey.MatchString(v.GoodsKey) || v.Link != itemPrefix+v.GoodsKey {
				return fmt.Errorf("invalid %s listing in keyword search", y.platform)
			}
			if shopName == "" {
				shopName = cleanShopName(v.User.Nickname)
			}
			if seen[v.GoodsKey] {
				continue
			}
			seen[v.GoodsKey] = true
			if item, ok := v.subscription(y.platform); ok {
				items = append(items, item)
			}
		}
		return nil
	}

	if err := ingest(firstPage); err != nil {
		return "", nil, err
	}
	for _, kw := range yunmaoSearchKeywords {
		for page := 1; page <= yunmaoMaxKeywordPages; page++ {
			var r yunmaoResponse
			if err := y.page(ctx, shopSlug, baseURL, kw, page, &r); err != nil {
				return "", nil, err
			}
			if err := ingest(r.Data.List); err != nil {
				return "", nil, err
			}
			if len(r.Data.List) < yunmaoPageSize || page*yunmaoPageSize >= r.Data.Total {
				break
			}
		}
	}
	return shopName, items, nil
}

func (v yunmaoListing) subscription(prefix string) (RawItem, bool) {
	title := strings.TrimSpace(v.Name)
	category := yunmaoGPT.ReplaceAllString(strings.TrimSpace(v.Category.Name), "GPT")
	// Compare only single-unit card prices without variants or bulk tiers.
	if len(title) > 600 || len(category) > 180 || v.GoodsType != "card" || v.Price <= 0 || (v.Currency != "" && v.Currency != "CNY") || v.Extend.LimitCount != 1 ||
		v.MultipleOffers != nil || v.Spec != nil {
		return RawItem{}, false
	}
	excludeCheck := yunmaoAlreadyVerified.ReplaceAllString(title, "")
	if !yunmaoPlan.MatchString(title) || yunmaoExclude.MatchString(excludeCheck) || yunmaoPrivate.MatchString(title+" "+category) {
		return RawItem{}, false
	}
	stock := v.Extend.StockCount
	item := RawItem{
		SourceKey: prefix + ":" + v.GoodsKey, Title: title, CategoryName: category,
		Description: v.Description,
		Price:       float64(v.Price), Currency: "CNY", InStock: stock != nil && *stock > 0,
		AutoDelivery: true, SourceURL: v.Link,
	}
	if v.Extend.ShowStockType != nil && *v.Extend.ShowStockType == 0 && stock != nil && *stock >= 0 {
		item.StockCount = stock
	}
	return item, true
}

// NormalizeShopAPIHost maps known Yunmao/Liandong domains (including pay.ldxp.cn)
// to their canonical API host and PriceTape platform slug.
func NormalizeShopAPIHost(host string) (canonicalHost, platform string, ok bool) {
	switch strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), ".")) {
	case "wzyp.cn", "www.wzyp.cn", "pay.ldxp.cn", "ldxp.cn":
		return "wzyp.cn", "liandong", true
	case "catfk.com", "www.catfk.com":
		return "catfk.com", "yunmao", true
	default:
		return "", "", false
	}
}

// ResolveShopByItem resolves a public wzyp.cn (or pay.ldxp.cn) / catfk.com /item/{goods_key} link
// to its canonical /shop/{token} URL and cleaned shop name via /shopApi/Shop/goodsInfo.
func ResolveShopByItem(ctx context.Context, client *SafeClient, host, goodsKey string) (shopURL, shopName string, err error) {
	canonHost, _, ok := NormalizeShopAPIHost(host)
	if !ok || !yunmaoKey.MatchString(goodsKey) {
		return "", "", ErrNonPublicURL
	}
	var resp struct {
		Code int
		Data struct {
			User struct {
				Token    string
				Link     string
				Nickname string
			}
		}
	}
	headers := map[string]string{
		"Accept":  "application/json, text/plain, */*",
		"Referer": "https://" + canonHost + "/item/" + goodsKey,
	}
	if err := client.PostJSONWithHeaders(ctx, "https://"+canonHost+"/shopApi/Shop/goodsInfo", map[string]any{"goods_key": goodsKey}, headers, &resp); err != nil {
		return "", "", err
	}
	if resp.Code != 1 || !yunmaoKey.MatchString(resp.Data.User.Token) {
		return "", "", ErrItemNotFound
	}
	canonical := "https://" + canonHost + "/shop/" + resp.Data.User.Token
	return canonical, cleanShopName(resp.Data.User.Nickname), nil
}

// A shop-wide catalog is not a single-SKU live verification endpoint.
func (y *Yunmao) VerifyItem(context.Context, string, string, string) (*RawItem, error) {
	return nil, ErrItemNotFound
}
