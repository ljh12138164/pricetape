package connectors

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type ACGFaka struct {
	client *SafeClient
}

func NewACGFaka(client *SafeClient) *ACGFaka {
	return &ACGFaka{client: client}
}

func (a *ACGFaka) Platform() string { return "acg-faka" }

type acgCommodity struct {
	ID              int       `json:"id"`
	Name            string    `json:"name"`
	Price           flexFloat `json:"price"`
	UserPrice       flexFloat `json:"user_price"`
	Status          int       `json:"status"`
	Hide            int       `json:"hide"`
	DeliveryWay     int       `json:"delivery_way"`
	InventoryHidden int       `json:"inventory_hidden"`
	Stock           *int      `json:"stock"`
	StockState      *int      `json:"stock_state"`
	Category        *struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"category"`
}

type acgCommodityResp struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Data []acgCommodity `json:"data"`
}

func (a *ACGFaka) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := a.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	var resp acgCommodityResp
	if err := a.client.GetJSON(ctx, origin+"/user/api/index/commodity", &resp); err != nil {
		return u.Hostname(), nil, err
	}
	if resp.Code != 200 {
		return u.Hostname(), nil, fmt.Errorf("acg-faka API error: %s", resp.Msg)
	}

	items := make([]RawItem, 0, len(resp.Data))
	for _, c := range resp.Data {
		if c.ID <= 0 || c.Status != 1 || c.Hide == 1 || strings.TrimSpace(c.Name) == "" {
			continue
		}
		items = append(items, acgToRawItem(origin, c))
	}
	return u.Hostname(), items, nil
}

func (a *ACGFaka) VerifyItem(ctx context.Context, baseURL, verifyRef, sourceKey string) (*RawItem, error) {
	targetID, err := strconv.Atoi(strings.TrimSpace(verifyRef))
	if err != nil || targetID <= 0 {
		return nil, ErrItemNotFound
	}
	_, items, err := a.FetchShop(ctx, baseURL)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].VerifyRef == strconv.Itoa(targetID) || items[i].SourceKey == sourceKey {
			return &items[i], nil
		}
	}
	return nil, ErrItemNotFound
}

func acgToRawItem(origin string, c acgCommodity) RawItem {
	price := float64(c.Price)
	if price <= 0 {
		price = float64(c.UserPrice)
	}
	catName := ""
	if c.Category != nil {
		catName = strings.TrimSpace(c.Category.Name)
	}

	var stockCount *int
	inStock := false
	switch {
	case c.StockState != nil && *c.StockState == 0:
		z := 0
		stockCount = &z
		inStock = false
	case c.InventoryHidden == 1:
		stockCount = nil
		inStock = c.StockState == nil || *c.StockState > 0
	case c.Stock != nil:
		s := *c.Stock
		if s < 0 {
			stockCount = nil
			inStock = true
		} else {
			stockCount = &s
			inStock = s > 0
		}
	case c.StockState != nil && *c.StockState > 0:
		inStock = true
	}

	idStr := strconv.Itoa(c.ID)
	return RawItem{
		SourceKey:    "acg:" + idStr,
		VerifyRef:    idStr,
		Title:        strings.TrimSpace(c.Name),
		CategoryName: catName,
		Price:        price,
		Currency:     "CNY",
		StockCount:   stockCount,
		InStock:      inStock,
		AutoDelivery: c.DeliveryWay == 0,
		SourceURL:    fmt.Sprintf("%s/item/%s", origin, idStr),
	}
}
