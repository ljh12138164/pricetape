package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"pricetape/internal/domain"
)

func wantsMarkdown(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/markdown")
}

func (s *Server) tryServeMarkdownNegotiated(w http.ResponseWriter, r *http.Request) bool {
	p := strings.TrimSuffix(r.URL.Path, "/")
	if p == "" {
		s.handleMarkdownHome(w, r)
		return true
	}
	if rest, ok := strings.CutPrefix(p, "/products/"); ok && rest != "" && !strings.Contains(rest, "/") {
		slug := strings.TrimSuffix(rest, ".md")
		if slug != "" {
			s.serveMarkdownProduct(w, r, slug)
			return true
		}
	}
	return false
}

func (s *Server) handleMarkdownHome(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	products, err := s.backend.ListProducts(ctx)
	if err != nil {
		http.Error(w, "failed to load products", http.StatusInternalServerError)
		return
	}

	var b strings.Builder
	b.WriteString("# PriceTape · AI 订阅实时比价\n\n")
	b.WriteString("> 实时抓取公开非 WAF 第三方 AI 订阅店铺报价（ChatGPT / Claude / Cursor / Gemini / Grok / Perplexity）。只读行情索引，不经手交易，下单前请以原店实价为准。\n\n")
	fmt.Fprintf(&b, "- 更新时间: `%s`\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "- 官网页面: %s/\n", s.publicSiteURL)
	fmt.Fprintf(&b, "- Atom 降价/补货订阅: %s/atom.xml\n", s.publicSiteURL)
	fmt.Fprintf(&b, "- 四区价格对比指南: %s/guides/chatgpt-regions/\n", s.publicSiteURL)
	fmt.Fprintf(&b, "- 防封避坑自检指南: %s/guides/ban-risk-check/\n", s.publicSiteURL)
	fmt.Fprintf(&b, "- JSON API: %s/api/v1/products\n\n", s.publicSiteURL)

	b.WriteString("## 产品行情总览\n\n")
	b.WriteString("| 产品 | 品牌 | 官方定价 | 最低价 (CNY) | 中位价 (CNY) | 在售报价 | 覆盖店铺 | Markdown 详情 |\n")
	b.WriteString("| --- | --- | --- | ---: | ---: | ---: | ---: | --- |\n")
	for _, p := range products {
		low := "-"
		if p.LowestPriceCNY != nil {
			low = fmt.Sprintf("¥%.2f", *p.LowestPriceCNY)
		}
		med := "-"
		if p.MedianPriceCNY != nil {
			med = fmt.Sprintf("¥%.2f", *p.MedianPriceCNY)
		}
		official := fmt.Sprintf("$%.2f/%s", p.OfficialPriceUSD, p.OfficialPeriod)
		detailURL := fmt.Sprintf("%s/products/%s.md", s.publicSiteURL, p.Slug)
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %d | [查看报价](%s) |\n",
			mdCell(p.DisplayName), mdCell(p.Brand), mdCell(official), low, med, p.InStockCount, p.ShopCount, detailURL)
	}

	b.WriteString("\n## 各产品实时低价精选（每项前 5 条在售非异常）\n")
	for _, p := range products {
		offers, err := s.backend.ListProductOffers(ctx, OfferQuery{
			ProductSlug:    p.Slug,
			InStockOnly:    true,
			IncludeAnomaly: false,
			Sort:           "price_asc",
			Limit:          5,
		})
		if err != nil || len(offers) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s ([完整列表](%s/products/%s.md))\n\n", p.DisplayName, s.publicSiteURL, p.Slug)
		writePriceTapeOffersTable(&b, offers)
	}

	writeMarkdown(w, s.publicSiteURL+"/", s.publicSiteURL+"/index.md", b.String())
}

func (s *Server) handleMarkdownProductFile(w http.ResponseWriter, r *http.Request) {
	file := strings.TrimSpace(r.PathValue("file"))
	slug, ok := strings.CutSuffix(file, ".md")
	if !ok || slug == "" {
		http.NotFound(w, r)
		return
	}
	s.serveMarkdownProduct(w, r, slug)
}

func (s *Server) serveMarkdownProduct(w http.ResponseWriter, r *http.Request, slug string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	products, err := s.backend.ListProducts(ctx)
	if err != nil {
		http.Error(w, "failed to load products", http.StatusInternalServerError)
		return
	}
	var prod *domain.ProductSummary
	for i := range products {
		if products[i].Slug == slug {
			prod = &products[i]
			break
		}
	}
	if prod == nil {
		http.NotFound(w, r)
		return
	}

	q := r.URL.Query()
	limit := 100
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, convErr := parsePositiveInt(raw, 200); convErr == nil {
			limit = n
		}
	}
	filter := OfferQuery{
		ProductSlug:    slug,
		DeliveryType:   strings.TrimSpace(q.Get("delivery_type")),
		Platform:       strings.TrimSpace(q.Get("platform")),
		InStockOnly:    parseBoolDefault(q.Get("in_stock"), true),
		IncludeAnomaly: parseBoolDefault(q.Get("include_anomaly"), false),
		Query:          strings.TrimSpace(q.Get("q")),
		Sort:           strings.TrimSpace(q.Get("sort")),
		Limit:          limit,
	}
	offers, err := s.backend.ListProductOffers(ctx, filter)
	if err != nil {
		http.Error(w, "failed to load offers", http.StatusInternalServerError)
		return
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s 实时报价 — PriceTape\n\n", prod.DisplayName)
	if prod.Subtitle != "" {
		fmt.Fprintf(&b, "> %s\n\n", prod.Subtitle)
	}
	low := "-"
	if prod.LowestPriceCNY != nil {
		low = fmt.Sprintf("¥%.2f", *prod.LowestPriceCNY)
	}
	med := "-"
	if prod.MedianPriceCNY != nil {
		med = fmt.Sprintf("¥%.2f", *prod.MedianPriceCNY)
	}
	fmt.Fprintf(&b, "- 品牌: %s · 官方锚点: `$%.2f/%s`\n", prod.Brand, prod.OfficialPriceUSD, prod.OfficialPeriod)
	fmt.Fprintf(&b, "- 在售非异常最低价: **%s** · 中位价: **%s** · 在售 %d 条（共 %d 家店）\n", low, med, prod.InStockCount, prod.ShopCount)
	fmt.Fprintf(&b, "- 返回总览: [PriceTape 首页 Markdown](%s/index.md) · JSON: %s/api/v1/products/%s/offers\n\n", s.publicSiteURL, s.publicSiteURL, slug)

	if len(offers) == 0 {
		b.WriteString("当前筛选条件下暂无匹配报价。\n")
	} else {
		fmt.Fprintf(&b, "## 报价列表（展示 %d 条）\n\n", len(offers))
		writePriceTapeOffersTable(&b, offers)
	}

	canonicalURL := fmt.Sprintf("%s/products/%s/", s.publicSiteURL, slug)
	mdURL := fmt.Sprintf("%s/products/%s.md", s.publicSiteURL, slug)
	writeMarkdown(w, canonicalURL, mdURL, b.String())
}

func writePriceTapeOffersTable(b *strings.Builder, offers []domain.Offer) {
	b.WriteString("| 价格 | 交付形态 | 商品标题 | 店铺 | 库存 | 质保/风险 | 更新时间 (UTC) | 原店链接 |\n")
	b.WriteString("| ---: | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, o := range offers {
		priceText := fmt.Sprintf("%s%.2f", currencySymbol(o.Currency), o.Price)
		delivery := o.DeliveryLabel
		if delivery == "" {
			delivery = domain.DeliveryLabel(o.DeliveryType)
		}
		title := o.Title
		if o.VariantName != "" && !strings.Contains(title, o.VariantName) {
			title = title + " · " + o.VariantName
		}
		stock := "缺货"
		if o.InStock {
			stock = "有货"
			if o.StockCount != nil {
				stock = fmt.Sprintf("余 %d", *o.StockCount)
			}
		}
		notes := make([]string, 0, 2)
		if o.WarrantyLabel != "" {
			notes = append(notes, o.WarrantyLabel)
		}
		if len(o.RiskFlags) > 0 {
			notes = append(notes, strings.Join(o.RiskFlags, ","))
		}
		noteText := "-"
		if len(notes) > 0 {
			noteText = strings.Join(notes, " / ")
		}
		ts := o.LastObservedAt
		if o.LastVerifiedAt != nil && o.LastVerifiedAt.After(ts) {
			ts = *o.LastVerifiedAt
		}
		tsText := "-"
		if !ts.IsZero() {
			tsText = ts.UTC().Format("2006-01-02 15:04")
		}
		linkText := "-"
		if strings.HasPrefix(o.SourceURL, "https://") || strings.HasPrefix(o.SourceURL, "http://") {
			linkText = fmt.Sprintf("[去店铺](%s)", o.SourceURL)
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			priceText, mdCell(delivery), mdCell(title), mdCell(o.ShopName), stock, mdCell(noteText), tsText, linkText)
	}
}

func writeMarkdown(w http.ResponseWriter, canonicalURL, contentLocation, body string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Vary", "Accept")
	w.Header().Set("Cache-Control", "public, max-age=30")
	if canonicalURL != "" {
		w.Header().Set("Link", fmt.Sprintf("<%s>; rel=\"canonical\"", canonicalURL))
	}
	if contentLocation != "" {
		w.Header().Set("Content-Location", contentLocation)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.TrimSpace(s)
	if s == "" {
		return "-"
	}
	return s
}

func parsePositiveInt(raw string, maxVal int) (int, error) {
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid int")
		}
		n = n*10 + int(r-'0')
		if n > maxVal {
			return maxVal, nil
		}
	}
	if n <= 0 {
		return 0, fmt.Errorf("non-positive")
	}
	return n, nil
}
