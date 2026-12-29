package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type DujiaoNext struct {
	client *SafeClient
}

func NewDujiaoNext(client *SafeClient) *DujiaoNext {
	return &DujiaoNext{client: client}
}

func (d *DujiaoNext) Platform() string { return "dujiao-next" }

type dujiaoConfigResp struct {
	StatusCode int `json:"status_code"`
	Data       struct {
		SiteName string `json:"site_name"`
		Currency string `json:"currency"`
		Brand    struct {
			SiteName string `json:"site_name"`
		} `json:"brand"`
	} `json:"data"`
}

type dujiaoCategory struct {
	ID   int             `json:"id"`
	Name json.RawMessage `json:"name"`
}

type dujiaoCategoriesResp struct {
	StatusCode int              `json:"status_code"`
	Data       []dujiaoCategory `json:"data"`
}

type dujiaoSKU struct {
	ID                  int             `json:"id"`
	SKUCode             string          `json:"sku_code"`
	SpecValues          json.RawMessage `json:"spec_values"`
	PriceAmount         flexFloat       `json:"price_amount"`
	AutoStockAvailable  *int            `json:"auto_stock_available"`
	ManualStockTotal    *int            `json:"manual_stock_total"`
	ManualStockSold     *int            `json:"manual_stock_sold"`
	StockStatus         string          `json:"stock_status"`
	StockQuantityHidden bool            `json:"stock_quantity_hidden"`
	IsSoldOut           bool            `json:"is_sold_out"`
	IsActive            *bool           `json:"is_active"`
}

type dujiaoProduct struct {
	ID                    int             `json:"id"`
	CategoryID            int             `json:"category_id"`
	Slug                  string          `json:"slug"`
	Title                 json.RawMessage `json:"title"`
	Description           json.RawMessage `json:"description"`
	Content               json.RawMessage `json:"content"`
	PriceAmount           flexFloat       `json:"price_amount"`
	FulfillmentType       string          `json:"fulfillment_type"`
	AutoStockAvailable    *int            `json:"auto_stock_available"`
	ManualStockAvailable  *int            `json:"manual_stock_available"`
	StockStatus           string          `json:"stock_status"`
	StockQuantityHidden   bool            `json:"stock_quantity_hidden"`
	IsSoldOut             bool            `json:"is_sold_out"`
	Category              *dujiaoCategory `json:"category"`
	SKUs                  []dujiaoSKU     `json:"skus"`
}

type dujiaoProductsResp struct {
	StatusCode int             `json:"status_code"`
	Msg        string          `json:"msg"`
	Data       []dujiaoProduct `json:"data"`
	Pagination struct {
		Page      int `json:"page"`
		TotalPage int `json:"total_page"`
	} `json:"pagination"`
}

type dujiaoProductDetailResp struct {
	StatusCode int           `json:"status_code"`
	Msg        string        `json:"msg"`
	Data       dujiaoProduct `json:"data"`
}

func (d *DujiaoNext) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := d.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")

	shopName := u.Hostname()
	currency := "CNY"
	var cfgResp dujiaoConfigResp
	if err := d.client.GetJSON(ctx, origin+"/api/v1/public/config", &cfgResp); err != nil {
		if abortAfterMetadataError(ctx, err) {
			return shopName, nil, fmt.Errorf("dujiao-next config: %w", err)
		}
	} else if cfgResp.StatusCode == 0 {
		if n := cleanShopName(cfgResp.Data.Brand.SiteName); n != "" {
			shopName = n
		} else if n := cleanShopName(cfgResp.Data.SiteName); n != "" {
			shopName = n
		}
		if cfgResp.Data.Currency != "" {
			currency = normalizeCurrency(cfgResp.Data.Currency)
		}
	}

	var categories map[int]string
	const maxPages = 10
	var items []RawItem
	for page := 1; page <= maxPages; page++ {
		endpoint := fmt.Sprintf("%s/api/v1/public/products?page=%d&page_size=100", origin, page)
		var resp dujiaoProductsResp
		if err := d.client.GetJSON(ctx, endpoint, &resp); err != nil {
			return shopName, nil, fmt.Errorf("dujiao-next products page %d: %w", page, err)
		}
		if resp.StatusCode != 0 {
			return shopName, nil, fmt.Errorf("dujiao-next API error: %s", resp.Msg)
		}
		for _, p := range resp.Data {
			if categories == nil && p.CategoryID > 0 && (p.Category == nil || localizedText(p.Category.Name) == "") {
				categories, err = d.fetchCategories(ctx, origin)
				if err != nil {
					return shopName, nil, err
				}
			}
			items = append(items, d.expandProduct(origin, currency, categories, p)...)
		}
		if resp.Pagination.TotalPage <= page || len(resp.Data) == 0 {
			break
		}
	}
	return shopName, items, nil
}

func (d *DujiaoNext) fetchCategories(ctx context.Context, origin string) (map[int]string, error) {
	categories := make(map[int]string)
	var catResp dujiaoCategoriesResp
	if err := d.client.GetJSON(ctx, origin+"/api/v1/public/categories", &catResp); err != nil {
		if abortAfterMetadataError(ctx, err) {
			return nil, fmt.Errorf("dujiao-next categories: %w", err)
		}
	} else if catResp.StatusCode == 0 {
		for _, c := range catResp.Data {
			if name := localizedText(c.Name); name != "" {
				categories[c.ID] = name
			}
		}
	}
	return categories, nil
}

func (d *DujiaoNext) VerifyItem(ctx context.Context, baseURL, verifyRef, sourceKey string) (*RawItem, error) {
	u, err := d.client.ValidateURL(baseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(verifyRef) == "" {
		return nil, ErrItemNotFound
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	endpoint := fmt.Sprintf("%s/api/v1/public/products/%s", origin, url.PathEscape(verifyRef))
	var resp dujiaoProductDetailResp
	if err := d.client.GetJSON(ctx, endpoint, &resp); err != nil {
		return nil, err
	}
	if resp.StatusCode != 0 || strings.TrimSpace(resp.Data.Slug) == "" {
		return nil, ErrItemNotFound
	}
	expanded := d.expandProduct(origin, "CNY", nil, resp.Data)
	for i := range expanded {
		if expanded[i].SourceKey == sourceKey {
			return &expanded[i], nil
		}
	}
	if len(expanded) == 1 {
		return &expanded[0], nil
	}
	return nil, ErrItemNotFound
}

func (d *DujiaoNext) expandProduct(origin, currency string, categories map[int]string, p dujiaoProduct) []RawItem {
	slug := strings.TrimSpace(p.Slug)
	title := localizedText(p.Title)
	if slug == "" || title == "" {
		return nil
	}
	catName := ""
	if p.Category != nil {
		catName = localizedText(p.Category.Name)
	}
	if catName == "" && categories != nil {
		catName = categories[p.CategoryID]
	}
	summary := localizedText(p.Description)
	content := localizedText(p.Content)
	desc := summary
	if content != "" {
		desc = content
		if summary != "" {
			prefix := string([]rune(summary)[:min(20, len([]rune(summary)))])
			if prefix != "" && !strings.Contains(content, prefix) {
				desc = summary + "\n\n" + content
			}
		}
	}
	prodURL := fmt.Sprintf("%s/products/%s", origin, url.PathEscape(slug))
	autoDelivery := strings.EqualFold(p.FulfillmentType, "auto")

	activeSKUs := make([]dujiaoSKU, 0, len(p.SKUs))
	for _, s := range p.SKUs {
		if s.IsActive != nil && !*s.IsActive {
			continue
		}
		activeSKUs = append(activeSKUs, s)
	}

	if len(activeSKUs) == 0 {
		stock, inStock := dujiaoProductStock(p)
		return []RawItem{{
			SourceKey:    slug,
			VerifyRef:    slug,
			Title:        title,
			CategoryName: catName,
			Description:  desc,
			Price:        float64(p.PriceAmount),
			Currency:     currency,
			StockCount:   stock,
			InStock:      inStock,
			AutoDelivery: autoDelivery,
			SourceURL:    prodURL,
		}}
	}

	out := make([]RawItem, 0, len(activeSKUs))
	for _, sku := range activeSKUs {
		variant := dujiaoSpecLabel(sku.SpecValues)
		if variant == "" && sku.SKUCode != "" && !strings.EqualFold(sku.SKUCode, "DEFAULT") {
			variant = strings.TrimSpace(sku.SKUCode)
		}
		price := float64(sku.PriceAmount)
		if price <= 0 {
			price = float64(p.PriceAmount)
		}
		stock, inStock := dujiaoSKUStock(p, sku)
		out = append(out, RawItem{
			SourceKey:    fmt.Sprintf("%s:%d", slug, sku.ID),
			VerifyRef:    slug,
			Title:        title,
			VariantName:  variant,
			CategoryName: catName,
			Description:  desc,
			Price:        price,
			Currency:     currency,
			StockCount:   stock,
			InStock:      inStock,
			AutoDelivery: autoDelivery,
			SourceURL:    prodURL,
		})
	}
	return out
}

func dujiaoProductStock(p dujiaoProduct) (*int, bool) {
	if p.IsSoldOut || strings.EqualFold(p.StockStatus, "out_of_stock") {
		z := 0
		return &z, false
	}
	if p.StockQuantityHidden || strings.EqualFold(p.StockStatus, "unlimited") {
		return nil, true
	}
	var count *int
	if strings.EqualFold(p.FulfillmentType, "auto") {
		count = p.AutoStockAvailable
	} else {
		count = p.ManualStockAvailable
	}
	if count != nil {
		c := *count
		if c < 0 {
			return nil, true
		}
		return &c, c > 0
	}
	return nil, strings.EqualFold(p.StockStatus, "in_stock")
}

func dujiaoSKUStock(p dujiaoProduct, sku dujiaoSKU) (*int, bool) {
	if p.IsSoldOut || sku.IsSoldOut || strings.EqualFold(sku.StockStatus, "out_of_stock") {
		z := 0
		return &z, false
	}
	if sku.StockQuantityHidden || strings.EqualFold(sku.StockStatus, "unlimited") {
		return nil, true
	}
	if strings.EqualFold(p.FulfillmentType, "auto") {
		if sku.AutoStockAvailable != nil {
			c := *sku.AutoStockAvailable
			if c < 0 {
				return nil, true
			}
			return &c, c > 0
		}
	} else if sku.ManualStockTotal != nil {
		total := *sku.ManualStockTotal
		if total < 0 {
			return nil, true
		}
		sold := 0
		if sku.ManualStockSold != nil {
			sold = *sku.ManualStockSold
		}
		rem := total - sold
		if rem < 0 {
			rem = 0
		}
		return &rem, rem > 0
	}
	return dujiaoProductStock(p)
}

func localizedText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var plain string
	if err := json.Unmarshal(raw, &plain); err == nil {
		return strings.TrimSpace(plain)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		for _, k := range []string{"zh-CN", "zh-TW", "en-US", "en"} {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		for _, v := range m {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func dujiaoSpecLabel(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return localizedText(raw)
	}
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US", "en"} {
		if _, ok := m[lang]; ok {
			return localizedText(raw)
		}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if val := localizedText(m[k]); val != "" {
			parts = append(parts, val)
		}
	}
	return strings.Join(parts, " / ")
}

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	s = strings.Trim(s, `"`)
	if s == "" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}
