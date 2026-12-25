package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type MerchantJSON struct {
	client *SafeClient
}

func NewMerchantJSON(client *SafeClient) *MerchantJSON {
	return &MerchantJSON{client: client}
}

func (m *MerchantJSON) Platform() string { return "merchant-json" }

type merchantFeedEnvelope struct {
	Shop struct {
		Name string `json:"name"`
	} `json:"shop"`
	Items []merchantFeedItem `json:"items"`
}

type merchantFeedItem struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Variant      string    `json:"variant"`
	Category     string    `json:"category"`
	Description  string    `json:"description"`
	Price        flexFloat `json:"price"`
	Currency     string    `json:"currency"`
	Stock        *int      `json:"stock"`
	StockCount   *int      `json:"stock_count"`
	InStock      *bool     `json:"in_stock"`
	AutoDelivery bool      `json:"auto_delivery"`
	URL          string    `json:"url"`
}

func (m *MerchantJSON) FetchShop(ctx context.Context, feedURL string) (string, []RawItem, error) {
	u, err := m.client.ValidateURL(feedURL)
	if err != nil {
		return "", nil, err
	}
	var raw json.RawMessage
	if err := m.client.GetJSON(ctx, feedURL, &raw); err != nil {
		return u.Hostname(), nil, err
	}

	shopName := u.Hostname()
	var feedItems []merchantFeedItem

	var env merchantFeedEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && env.Items != nil {
		if n := strings.TrimSpace(env.Shop.Name); n != "" {
			shopName = n
		}
		feedItems = env.Items
	} else if err := json.Unmarshal(raw, &feedItems); err != nil {
		return shopName, nil, fmt.Errorf("invalid merchant-json feed: %w", err)
	}

	items := make([]RawItem, 0, len(feedItems))
	for _, it := range feedItems {
		id := strings.TrimSpace(it.ID)
		name := strings.TrimSpace(it.Name)
		if id == "" || name == "" || strings.TrimSpace(it.URL) == "" {
			continue
		}
		if _, err := m.client.ValidateURL(it.URL); err != nil {
			continue
		}
		stock := it.StockCount
		if stock == nil {
			stock = it.Stock
		}
		inStock := true
		if it.InStock != nil {
			inStock = *it.InStock
		} else if stock != nil {
			inStock = *stock > 0
		}
		items = append(items, RawItem{
			SourceKey:    "feed:" + id,
			VerifyRef:    id,
			Title:        name,
			VariantName:  strings.TrimSpace(it.Variant),
			CategoryName: strings.TrimSpace(it.Category),
			Description:  strings.TrimSpace(it.Description),
			Price:        float64(it.Price),
			Currency:     normalizeCurrency(it.Currency),
			StockCount:   stock,
			InStock:      inStock,
			AutoDelivery: it.AutoDelivery,
			SourceURL:    strings.TrimSpace(it.URL),
		})
	}
	return shopName, items, nil
}

func (m *MerchantJSON) VerifyItem(ctx context.Context, feedURL, verifyRef, sourceKey string) (*RawItem, error) {
	_, items, err := m.FetchShop(ctx, feedURL)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].VerifyRef == verifyRef || items[i].SourceKey == sourceKey {
			return &items[i], nil
		}
	}
	return nil, ErrItemNotFound
}
