package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"pricetape/internal/domain"
)

type ACGFaka struct {
	client *SafeClient
}

func NewACGFaka(client *SafeClient) *ACGFaka {
	return &ACGFaka{client: client}
}

func (a *ACGFaka) Platform() string { return "acg-faka" }

type acgCommodity struct {
	ID              int          `json:"id"`
	CategoryID      int          `json:"category_id"`
	Name            string       `json:"name"`
	Description     string       `json:"description"`
	Tags            flexTags     `json:"tags"`
	Price           flexFloat    `json:"price"`
	UserPrice       flexFloat    `json:"user_price"`
	Status          int          `json:"status"`
	Hide            int          `json:"hide"`
	DeliveryWay     int          `json:"delivery_way"`
	InventoryHidden int          `json:"inventory_hidden"`
	Stock           flexStock    `json:"stock"`
	StockState      *int         `json:"stock_state"`
	Category        *struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"category"`
}

type acgCategoryResp struct {
	Code int `json:"code"`
	Data []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"data"`
}

type acgCommodityResp struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Data []acgCommodity `json:"data"`
}

type acgCommodityDetailResp struct {
	Code int          `json:"code"`
	Msg  string       `json:"msg"`
	Data acgCommodity `json:"data"`
}

func (a *ACGFaka) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := a.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")

	var resp acgCommodityResp
	if err := a.client.GetJSON(ctx, origin+"/user/api/index/commodity", &resp); err != nil {
		return "", nil, err
	}
	if resp.Code != 200 {
		return "", nil, fmt.Errorf("acg-faka API error: %s", resp.Msg)
	}

	needCategories := false
	for _, c := range resp.Data {
		if c.ID <= 0 || c.Status != 1 || c.Hide == 1 || strings.TrimSpace(c.Name) == "" {
			continue
		}
		if (c.Category == nil || strings.TrimSpace(c.Category.Name) == "") && c.CategoryID > 0 {
			needCategories = true
			break
		}
	}

	categories := make(map[int]string)
	if needCategories {
		var catResp acgCategoryResp
		if err := a.client.GetJSON(ctx, origin+"/user/api/index/data", &catResp); err != nil {
			if abortAfterMetadataError(ctx, err) {
				return "", nil, err
			}
		} else if catResp.Code == 200 {
			for _, c := range catResp.Data {
				if name := strings.TrimSpace(c.Name); name != "" {
					categories[c.ID] = name
				}
			}
		}
	}

	items := make([]RawItem, 0, len(resp.Data))
	needsDetail := make([]int, 0, 16)
	for _, c := range resp.Data {
		if c.ID <= 0 || c.Status != 1 || c.Hide == 1 || strings.TrimSpace(c.Name) == "" {
			continue
		}
		it := acgToRawItem(origin, categories, c)
		idx := len(items)
		items = append(items, it)
		if strings.TrimSpace(c.Description) == "" && domain.ClassifyProduct(it.Title, it.VariantName, it.CategoryName) != "" {
			needsDetail = append(needsDetail, idx)
		}
	}

	// Many ACG-Faka instances omit `description` from the list endpoint; enrich matched AI items gently.
	const maxDetailEnrich = 15
	enriched := 0
	for _, idx := range needsDetail {
		if enriched >= maxDetailEnrich || ctx.Err() != nil {
			break
		}
		if enriched > 0 {
			select {
			case <-ctx.Done():
				return "", items, nil
			case <-time.After(100 * time.Millisecond):
			}
		}
		detCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		var detResp acgCommodityDetailResp
		err := a.client.GetJSON(detCtx, origin+"/user/api/index/commodityDetail?commodityId="+items[idx].VerifyRef, &detResp)
		cancel()
		if err != nil {
			if errors.Is(err, ErrWAFOrRateLimited) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				break
			}
			enriched++
			continue
		}
		enriched++
		if detResp.Code == 200 {
			if fullDesc := strings.TrimSpace(detResp.Data.Description); fullDesc != "" {
				if existing := strings.TrimSpace(items[idx].Description); existing != "" {
					items[idx].Description = fullDesc + "\n" + existing
				} else {
					items[idx].Description = fullDesc
				}
			}
		}
	}
	// Return empty shopName so curated seed display names in sources.yaml are preserved.
	return "", items, nil
}

func (a *ACGFaka) VerifyItem(ctx context.Context, baseURL, verifyRef, sourceKey string) (*RawItem, error) {
	u, err := a.client.ValidateURL(baseURL)
	if err != nil {
		return nil, err
	}
	targetID, err := strconv.Atoi(strings.TrimSpace(verifyRef))
	if err != nil || targetID <= 0 {
		return nil, ErrItemNotFound
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	var resp acgCommodityResp
	if err := a.client.GetJSON(ctx, origin+"/user/api/index/commodity", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("acg-faka API error: %s", resp.Msg)
	}
	targetStr := strconv.Itoa(targetID)
	for _, c := range resp.Data {
		if c.ID == targetID && c.Status == 1 && c.Hide == 0 {
			it := acgToRawItem(origin, nil, c)
			if it.VerifyRef == targetStr || it.SourceKey == sourceKey {
				return &it, nil
			}
		}
	}
	return nil, ErrItemNotFound
}

func acgToRawItem(origin string, categories map[int]string, c acgCommodity) RawItem {
	price := float64(c.Price)
	if price <= 0 {
		price = float64(c.UserPrice)
	}
	catName := ""
	if c.Category != nil {
		catName = strings.TrimSpace(c.Category.Name)
	}
	if catName == "" && categories != nil {
		catName = categories[c.CategoryID]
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
	case c.Stock.Known:
		if c.Stock.Count != nil {
			s := *c.Stock.Count
			if s < 0 {
				stockCount = nil
				inStock = true
			} else {
				stockCount = &s
				inStock = s > 0
			}
		} else {
			inStock = c.Stock.TextInStock
		}
	case c.StockState != nil && *c.StockState > 0:
		inStock = true
	}

	desc := strings.TrimSpace(c.Description)
	if len(c.Tags) > 0 {
		joined := strings.Join(c.Tags, " ")
		if desc == "" {
			desc = joined
		} else {
			desc = desc + " " + joined
		}
	}

	idStr := strconv.Itoa(c.ID)
	return RawItem{
		SourceKey:    "acg:" + idStr,
		VerifyRef:    idStr,
		Title:        strings.TrimSpace(c.Name),
		CategoryName: catName,
		Description:  desc,
		Price:        price,
		Currency:     "CNY",
		StockCount:   stockCount,
		InStock:      inStock,
		AutoDelivery: c.DeliveryWay == 0,
		SourceURL:    fmt.Sprintf("%s/item/%s", origin, idStr),
	}
}

// flexStock handles ACG-Faka forks returning stock as int (29), numeric string ("29"),
// or human text ("充足", "有货", "库存充足", "缺货", "售罄", "无货").
type flexStock struct {
	Known       bool
	Count       *int
	TextInStock bool
}

func (fs *flexStock) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*fs = flexStock{}
		return nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		*fs = flexStock{Known: true, Count: &n}
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		*fs = flexStock{}
		return nil
	}
	str = strings.TrimSpace(str)
	if str == "" {
		*fs = flexStock{}
		return nil
	}
	if n, err := strconv.Atoi(str); err == nil {
		*fs = flexStock{Known: true, Count: &n}
		return nil
	}
	low := strings.ToLower(str)
	if strings.Contains(low, "无货") || strings.Contains(low, "缺货") || strings.Contains(low, "售罄") || low == "out" || low == "0" {
		z := 0
		*fs = flexStock{Known: true, Count: &z, TextInStock: false}
		return nil
	}
	if strings.Contains(low, "充足") || strings.Contains(low, "有货") || strings.Contains(low, "现货") || strings.Contains(low, "正常") || strings.Contains(low, "不限") || strings.Contains(low, "多") || strings.Contains(low, "少") {
		*fs = flexStock{Known: true, TextInStock: true}
		return nil
	}
	*fs = flexStock{}
	return nil
}

// flexTags accepts JSON string ("a,b"), []string, or []object (extracting name/label/title).
type flexTags []string

func (ft *flexTags) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*ft = nil
		return nil
	}
	var single string
	if err := json.Unmarshal(b, &single); err == nil {
		parts := strings.FieldsFunc(single, func(r rune) bool { return r == ',' || r == '，' || r == '|' })
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		*ft = out
		return nil
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(b, &arr); err != nil {
		*ft = nil
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, elem := range arr {
		var str string
		if err := json.Unmarshal(elem, &str); err == nil {
			if str = strings.TrimSpace(str); str != "" {
				out = append(out, str)
			}
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal(elem, &obj); err == nil {
			for _, key := range []string{"name", "label", "title", "text"} {
				if v, ok := obj[key].(string); ok && strings.TrimSpace(v) != "" {
					out = append(out, strings.TrimSpace(v))
					break
				}
			}
		}
	}
	*ft = out
	return nil
}
