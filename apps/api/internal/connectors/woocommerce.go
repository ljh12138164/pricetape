package connectors

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// WooCommerce reads unauthenticated public WooCommerce Store API v1 catalogs.
type WooCommerce struct {
	client *SafeClient
}

func NewWooCommerce(client *SafeClient) *WooCommerce {
	return &WooCommerce{client: client}
}

func (w *WooCommerce) Platform() string { return "woocommerce" }

type wooProduct struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	Permalink        string `json:"permalink"`
	Description      string `json:"description"`
	ShortDescription string `json:"short_description"`
	IsInStock        bool   `json:"is_in_stock"`
	Prices           struct {
		Price          string `json:"price"`
		CurrencyCode   string `json:"currency_code"`
		CurrencyMinor  int    `json:"currency_minor_unit"`
	} `json:"prices"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
}

func (w *WooCommerce) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := w.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")

	const maxPages = 5
	var items []RawItem
	for page := 1; page <= maxPages; page++ {
		endpoint := fmt.Sprintf("%s/wp-json/wc/store/v1/products?per_page=100&page=%d", origin, page)
		var batch []wooProduct
		if err := w.client.GetJSON(ctx, endpoint, &batch); err != nil {
			return "", nil, err
		}
		if len(batch) == 0 {
			break
		}
		for _, p := range batch {
			if it, ok := wooToRawItem(origin, p); ok {
				items = append(items, it)
			}
		}
		if len(batch) < 100 {
			break
		}
	}
	return "", items, nil
}

func (w *WooCommerce) VerifyItem(ctx context.Context, baseURL, verifyRef, _ string) (*RawItem, error) {
	u, err := w.client.ValidateURL(baseURL)
	if err != nil {
		return nil, err
	}
	id, err := strconv.Atoi(strings.TrimSpace(verifyRef))
	if err != nil || id <= 0 {
		return nil, ErrItemNotFound
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	var prod wooProduct
	if err := w.client.GetJSON(ctx, fmt.Sprintf("%s/wp-json/wc/store/v1/products/%d", origin, id), &prod); err != nil {
		return nil, err
	}
	it, ok := wooToRawItem(origin, prod)
	if !ok {
		return nil, ErrItemNotFound
	}
	return &it, nil
}

func wooToRawItem(origin string, p wooProduct) (RawItem, bool) {
	name := strings.TrimSpace(p.Name)
	if p.ID <= 0 || name == "" {
		return RawItem{}, false
	}
	rawMinor, err := strconv.ParseFloat(strings.TrimSpace(p.Prices.Price), 64)
	if err != nil || rawMinor <= 0 {
		return RawItem{}, false
	}
	unit := p.Prices.CurrencyMinor
	if unit < 0 || unit > 6 {
		unit = 2
	}
	price := rawMinor / math.Pow10(unit)
	cat := ""
	if len(p.Categories) > 0 {
		cat = strings.TrimSpace(p.Categories[0].Name)
	}
	link := strings.TrimSpace(p.Permalink)
	if link == "" {
		link = fmt.Sprintf("%s/?p=%d", origin, p.ID)
	}
	desc := strings.TrimSpace(p.Description)
	if desc == "" {
		desc = strings.TrimSpace(p.ShortDescription)
	}
	idStr := strconv.Itoa(p.ID)
	return RawItem{
		SourceKey:    "woo:" + idStr,
		VerifyRef:    idStr,
		Title:        name,
		CategoryName: cat,
		Description:  desc,
		Price:        price,
		Currency:     normalizeCurrency(p.Prices.CurrencyCode),
		InStock:      p.IsInStock,
		SourceURL:    link,
	}, true
}
