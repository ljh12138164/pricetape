package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type Platform16688 struct {
	client *SafeClient
}

func NewPlatform16688(client *SafeClient) *Platform16688 {
	return &Platform16688{client: client}
}

func (p *Platform16688) Platform() string { return "16688" }

type resp16688Shop struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		ShopNo string `json:"shop_no"`
		Name   string `json:"name"`
	} `json:"data"`
}

type resp16688Categories struct {
	Code int    `json:"code"`
	Data []struct {
		GoodsCategoryNo string `json:"goods_category_no"`
		Name            string `json:"name"`
	} `json:"data"`
}

type item16688 struct {
	GoodsNo                string    `json:"goods_no"`
	GoodsCategoryNo        string    `json:"goods_category_no"`
	Name                   string    `json:"name"`
	Description            string    `json:"description"`
	Price                  flexFloat `json:"price"`
	StockAvailableQuantity *int      `json:"stock_available_quantity"`
	StockAvailableStatus   string    `json:"stock_available_status"`
}

type resp16688GoodsList struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		List  []item16688 `json:"list"`
		Total int         `json:"total"`
	} `json:"data"`
}

type resp16688GoodsDetail struct {
	Code int       `json:"code"`
	Msg  string    `json:"msg"`
	Data item16688 `json:"data"`
}

func (p *Platform16688) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := p.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	shopCode := extract16688ShopCode(u.Path)
	if shopCode == "" {
		return "", nil, fmt.Errorf("invalid 16688 shop URL %q", baseURL)
	}

	var shopResp resp16688Shop
	if err := p.client.PostJSON(ctx, origin+"/shopApi/shop/detail", map[string]any{"shop_no": shopCode}, &shopResp); err != nil {
		return shopCode, nil, err
	}
	if shopResp.Code != 1 {
		return shopCode, nil, fmt.Errorf("16688 shop/detail error: %s", shopResp.Msg)
	}
	canonicalShop := strings.TrimSpace(shopResp.Data.ShopNo)
	if canonicalShop == "" {
		canonicalShop = shopCode
	}
	shopName := strings.TrimSpace(shopResp.Data.Name)
	if shopName == "" {
		shopName = canonicalShop
	}

	categories := make(map[string]string)
	var catResp resp16688Categories
	if err := p.client.PostJSON(ctx, origin+"/shopApi/goodsCategory/list", map[string]any{"shop_no": canonicalShop}, &catResp); err != nil {
		if errors.Is(err, ErrWAFOrRateLimited) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return shopName, nil, err
		}
	} else if catResp.Code == 1 {
		for _, c := range catResp.Data {
			categories[c.GoodsCategoryNo] = strings.TrimSpace(c.Name)
		}
	}

	const maxPages = 10
	var items []RawItem
	for page := 1; page <= maxPages; page++ {
		var listResp resp16688GoodsList
		payload := map[string]any{
			"shop_no":   canonicalShop,
			"page":      page,
			"page_size": 50,
			"sort":      "default",
		}
		if err := p.client.PostJSON(ctx, origin+"/shopApi/goods/list", payload, &listResp); err != nil {
			return shopName, nil, err
		}
		if listResp.Code != 1 {
			return shopName, nil, fmt.Errorf("16688 goods/list error: %s", listResp.Msg)
		}
		for _, g := range listResp.Data.List {
			if strings.TrimSpace(g.GoodsNo) == "" || strings.TrimSpace(g.Name) == "" {
				continue
			}
			items = append(items, to16688RawItem(origin, categories[g.GoodsCategoryNo], g))
		}
		if len(listResp.Data.List) < 50 || len(items) >= listResp.Data.Total {
			break
		}
	}
	return shopName, items, nil
}

func (p *Platform16688) VerifyItem(ctx context.Context, baseURL, verifyRef, _ string) (*RawItem, error) {
	u, err := p.client.ValidateURL(baseURL)
	if err != nil {
		return nil, err
	}
	goodsNo := strings.TrimSpace(verifyRef)
	if goodsNo == "" {
		return nil, ErrItemNotFound
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	var resp resp16688GoodsDetail
	if err := p.client.PostJSON(ctx, origin+"/shopApi/goods/detail", map[string]any{"goods_no": goodsNo}, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 1 || strings.TrimSpace(resp.Data.GoodsNo) == "" {
		return nil, ErrItemNotFound
	}
	item := to16688RawItem(origin, "", resp.Data)
	return &item, nil
}

func to16688RawItem(origin, categoryName string, g item16688) RawItem {
	status := strings.ToLower(strings.TrimSpace(g.StockAvailableStatus))
	var stockCount *int
	inStock := false
	switch {
	case status == "out" || status == "unavailable" || status == "offline" || status == "closed":
		z := 0
		stockCount = &z
		inStock = false
	case g.StockAvailableQuantity != nil && *g.StockAvailableQuantity == 0:
		z := 0
		stockCount = &z
		inStock = false
	case g.StockAvailableQuantity != nil && *g.StockAvailableQuantity > 0:
		c := *g.StockAvailableQuantity
		stockCount = &c
		inStock = true
	default:
		// Negative quantity (-1) or active non-"out" goods indicate on-demand recharge supply.
		stockCount = nil
		inStock = true
	}

	return RawItem{
		SourceKey:    "16688:" + g.GoodsNo,
		VerifyRef:    g.GoodsNo,
		Title:        strings.TrimSpace(g.Name),
		CategoryName: categoryName,
		Description:  strings.TrimSpace(g.Description),
		Price:        float64(g.Price),
		Currency:     "CNY",
		StockCount:   stockCount,
		InStock:      inStock,
		SourceURL:    fmt.Sprintf("%s/goods/%s", origin, url.PathEscape(g.GoodsNo)),
	}
}

func extract16688ShopCode(path string) string {
	trimmed := strings.Trim(path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 2 && strings.EqualFold(parts[0], "shop") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}
