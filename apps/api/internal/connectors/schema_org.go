package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var jsonLDScriptRe = regexp.MustCompile(`(?is)<script[^>]*type=["']application/ld\+json["'][^>]*>(.*?)</script>`)

// SchemaOrg extracts public Product / Service / Offer catalogs from standard Schema.org JSON-LD blocks.
type SchemaOrg struct {
	client *SafeClient
}

func NewSchemaOrg(client *SafeClient) *SchemaOrg {
	return &SchemaOrg{client: client}
}

func (s *SchemaOrg) Platform() string { return "schema-org" }

func (s *SchemaOrg) FetchShop(ctx context.Context, baseURL string) (string, []RawItem, error) {
	u, err := s.client.ValidateURL(baseURL)
	if err != nil {
		return "", nil, err
	}
	origin := strings.TrimRight(u.Scheme+"://"+u.Host, "/")
	pageHTML, err := s.client.GetHTML(ctx, baseURL)
	if err != nil {
		return "", nil, err
	}

	shopName, items := parseSchemaOrgHTML(origin, baseURL, pageHTML)
	return shopName, items, nil
}

func (s *SchemaOrg) VerifyItem(ctx context.Context, baseURL, verifyRef, sourceKey string) (*RawItem, error) {
	_, items, err := s.FetchShop(ctx, baseURL)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].SourceKey == sourceKey || items[i].VerifyRef == verifyRef {
			return &items[i], nil
		}
	}
	return nil, ErrItemNotFound
}

func parseSchemaOrgHTML(origin, pageURL, pageHTML string) (string, []RawItem) {
	matches := jsonLDScriptRe.FindAllStringSubmatch(pageHTML, -1)
	var shopName string
	var items []RawItem
	seen := make(map[string]struct{})

	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		raw := strings.TrimSpace(html.UnescapeString(m[1]))
		if raw == "" {
			continue
		}
		var doc any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			continue
		}
		walkSchemaNode(doc, origin, pageURL, &shopName, &items, seen)
	}
	return shopName, items
}

func walkSchemaNode(node any, origin, pageURL string, shopName *string, items *[]RawItem, seen map[string]struct{}) {
	switch v := node.(type) {
	case []any:
		for _, elem := range v {
			walkSchemaNode(elem, origin, pageURL, shopName, items, seen)
		}
	case map[string]any:
		if graph, ok := v["@graph"]; ok {
			walkSchemaNode(graph, origin, pageURL, shopName, items, seen)
		}
		typ := schemaType(v["@type"])
		switch typ {
		case "organization", "website", "store":
			if *shopName == "" {
				if n := strVal(v["name"]); n != "" {
					*shopName = n
				}
			}
		case "itemlist", "offercatalog":
			if elems, ok := v["itemListElement"]; ok {
				walkSchemaNode(elems, origin, pageURL, shopName, items, seen)
			}
		case "listitem":
			if item, ok := v["item"]; ok {
				walkSchemaNode(item, origin, pageURL, shopName, items, seen)
			}
		case "product", "service":
			extractSchemaProduct(v, origin, pageURL, items, seen)
		}
	}
}

func extractSchemaProduct(m map[string]any, origin, pageURL string, items *[]RawItem, seen map[string]struct{}) {
	prodName := strVal(m["name"])
	if prodName == "" {
		return
	}
	prodDesc := strVal(m["description"])
	prodSKU := strVal(m["sku"])
	prodCat := strVal(m["category"])
	prodURL := resolveSchemaURL(origin, pageURL, strVal(m["url"]))

	offersRaw := collectSchemaOffers(m["offers"])
	if catalog, ok := m["hasOfferCatalog"].(map[string]any); ok {
		offersRaw = append(offersRaw, collectSchemaOffers(catalog["itemListElement"])...)
	}
	if len(offersRaw) == 0 {
		return
	}

	for idx, off := range offersRaw {
		price, ok := parseSchemaPrice(off["price"])
		if !ok || price <= 0 {
			price, ok = parseSchemaPrice(off["lowPrice"])
		}
		if !ok || price <= 0 {
			continue
		}
		variant := strVal(off["name"])
		if strings.EqualFold(variant, prodName) {
			variant = ""
		}
		offerURL := resolveSchemaURL(origin, prodURL, strVal(off["url"]))
		cur := normalizeCurrency(strVal(off["priceCurrency"]))
		inStock := schemaAvailabilityInStock(strVal(off["availability"]))
		keySeed := prodSKU
		if keySeed == "" {
			keySeed = prodName
		}
		if variant != "" {
			keySeed = keySeed + "|" + variant
		} else if len(offersRaw) > 1 {
			keySeed = fmt.Sprintf("%s|#%d", keySeed, idx)
		}
		sum := sha256.Sum256([]byte(keySeed))
		shortHash := hex.EncodeToString(sum[:8])
		sourceKey := "schema:" + shortHash
		if _, dup := seen[sourceKey]; dup {
			continue
		}
		seen[sourceKey] = struct{}{}

		*items = append(*items, RawItem{
			SourceKey:    sourceKey,
			VerifyRef:    shortHash,
			Title:        prodName,
			VariantName:  variant,
			CategoryName: prodCat,
			Description:  prodDesc,
			Price:        price,
			Currency:     cur,
			InStock:      inStock,
			SourceURL:    offerURL,
		})
	}
}

func collectSchemaOffers(raw any) []map[string]any {
	switch v := raw.(type) {
	case map[string]any:
		if nested, ok := v["offers"]; ok {
			return collectSchemaOffers(nested)
		}
		if item, ok := v["item"].(map[string]any); ok {
			return collectSchemaOffers(item)
		}
		return []map[string]any{v}
	case []any:
		var out []map[string]any
		for _, elem := range v {
			out = append(out, collectSchemaOffers(elem)...)
		}
		return out
	default:
		return nil
	}
}

func schemaType(raw any) string {
	switch t := raw.(type) {
	case string:
		return strings.ToLower(strings.TrimSpace(t))
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				return strings.ToLower(strings.TrimSpace(s))
			}
		}
	}
	return ""
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func parseSchemaPrice(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, n > 0
	case string:
		s := strings.TrimSpace(strings.TrimLeft(n, "¥￥$"))
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && f > 0
	default:
		return 0, false
	}
}

func schemaAvailabilityInStock(avail string) bool {
	low := strings.ToLower(avail)
	if low == "" {
		return true
	}
	if strings.Contains(low, "outofstock") || strings.Contains(low, "discontinued") || strings.Contains(low, "soldout") {
		return false
	}
	return true
}

func resolveSchemaURL(origin, fallback, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fallback
	}
	if u.IsAbs() {
		if u.Scheme == "https" {
			return u.String()
		}
		return fallback
	}
	base, err := url.Parse(origin)
	if err != nil {
		return fallback
	}
	return base.ResolveReference(u).String()
}
