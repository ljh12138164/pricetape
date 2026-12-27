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

const yunmaoPageSize = 100

var (
	yunmaoShopURL = regexp.MustCompile(`^https://catfk\.com/shop/([a-zA-Z0-9_-]{1,60})$`)
	yunmaoKey     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	yunmaoPlan    = regexp.MustCompile(`(?i)plus|pro(?:[^a-z]|$)|premium|max|ultra|super[\s-]*grok|grok[\s-]*super|(?:5|10|20|25|50)[x×]|(?:100|200|500)\s*(?:美刀|刀|美元|美金|\$)`)
	yunmaoExclude = regexp.MustCompile(`(?i)接[码碼马🐎]|来码|短信|验证码|验证服务|教程|体验卡|free|api\s*key|额度|类似于|muse|grok[\s-]*plus|注册机|资格账?号|激活链接|试用|押金|绿色软件|需预约|限优惠账号|plus.*pro(?:[^a-z]|$)`)
	yunmaoGPT     = regexp.MustCompile("(?i)gp[.-]t")
	yunmaoPrivate = regexp.MustCompile(`(?i)@|://|[0-9]{9,}|[a-z0-9_-]{24,}|sk-|密码\s*[:：]|订单号|账号\s*[:：]|(?:session|token|key)\s*[:=]`)
)

// All Yunmao storefronts share one API. Serialize page reads across shops.
type Yunmao struct {
	client             *SafeClient
	slot               chan struct{}
	interval           time.Duration
	next, limitedUntil time.Time
}

func NewYunmao(c *SafeClient) *Yunmao {
	return &Yunmao{client: c, slot: make(chan struct{}, 1), interval: time.Second}
}

func (y *Yunmao) Platform() string { return "yunmao" }

type yunmaoListing struct {
	GoodsKey             string `json:"goods_key"`
	GoodsType            string `json:"goods_type"`
	Link, Name, Currency string
	Price                flexFloat
	User                 struct{ Link string }
	Category             struct{ Name string }
	Extend               struct {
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

func (y *Yunmao) page(ctx context.Context, shop string, page int, dst *yunmaoResponse) error {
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
	err := y.client.PostJSON(ctx, "https://catfk.com/shopApi/Shop/goodsList", map[string]any{
		"token": shop, "keywords": "", "category_id": 0, "goods_type": "card", "current": page, "pageSize": yunmaoPageSize,
	}, dst)
	y.next = time.Now().Add(y.interval)
	if errors.Is(err, ErrWAFOrRateLimited) {
		// Match the scheduler's first WAF cooldown across this shared endpoint.
		y.limitedUntil = time.Now().Add(30 * time.Minute)
	}
	if err != nil {
		return err
	}
	if dst.Code != 1 {
		return fmt.Errorf("yunmao catalog unavailable (code %d)", dst.Code)
	}
	return nil
}

func (y *Yunmao) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	match := yunmaoShopURL.FindStringSubmatch(baseURL)
	if match == nil {
		return "", nil, ErrNonPublicURL
	}
	var items []RawItem
	seen := make(map[string]bool)
	total := 0
	for page := 1; ; page++ {
		var r yunmaoResponse
		if err := y.page(ctx, match[1], page, &r); err != nil {
			return "", nil, err
		}
		if page == 1 {
			total = r.Data.Total
		}
		if total <= 0 || total > 5*yunmaoPageSize || r.Data.Total != total || len(r.Data.List) != min(yunmaoPageSize, total-len(seen)) {
			return "", nil, fmt.Errorf("incomplete yunmao catalog on page %d", page)
		}
		for _, v := range r.Data.List {
			if v.User.Link != baseURL || !yunmaoKey.MatchString(v.GoodsKey) || v.Link != "https://catfk.com/item/"+v.GoodsKey || seen[v.GoodsKey] {
				return "", nil, fmt.Errorf("invalid or duplicate yunmao listing on page %d", page)
			}
			seen[v.GoodsKey] = true
			if item, ok := v.subscription(); ok {
				items = append(items, item)
			}
		}
		if len(seen) == total {
			return "", items, nil
		}
	}
}

func (v yunmaoListing) subscription() (RawItem, bool) {
	title := strings.TrimSpace(v.Name)
	category := yunmaoGPT.ReplaceAllString(strings.TrimSpace(v.Category.Name), "GPT")
	// Compare only single-unit card prices without variants or bulk tiers.
	if len(title) > 600 || len(category) > 180 || v.GoodsType != "card" || v.Price <= 0 || (v.Currency != "" && v.Currency != "CNY") || v.Extend.LimitCount != 1 ||
		v.MultipleOffers != nil || v.Spec != nil {
		return RawItem{}, false
	}
	if !yunmaoPlan.MatchString(title) || yunmaoExclude.MatchString(title) || yunmaoPrivate.MatchString(title+" "+category) {
		return RawItem{}, false
	}
	stock := v.Extend.StockCount
	item := RawItem{
		SourceKey: "yunmao:" + v.GoodsKey, Title: title, CategoryName: category,
		Price: float64(v.Price), Currency: "CNY", InStock: stock != nil && *stock > 0,
		AutoDelivery: true, SourceURL: v.Link,
	}
	if v.Extend.ShowStockType != nil && *v.Extend.ShowStockType == 0 && stock != nil && *stock >= 0 {
		item.StockCount = stock
	}
	return item, true
}

// A shop-wide catalog is not a single-SKU live verification endpoint.
func (y *Yunmao) VerifyItem(context.Context, string, string, string) (*RawItem, error) {
	return nil, ErrItemNotFound
}
