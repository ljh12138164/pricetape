package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"pricetape/internal/domain"
)

type Backend interface {
	Ping(ctx context.Context) error
	ListProducts(ctx context.Context) ([]domain.ProductSummary, error)
	ListProductOffers(ctx context.Context, filter OfferQuery) ([]domain.Offer, error)
	GetOffer(ctx context.Context, id int64) (*domain.Offer, error)
	GetOfferHistory(ctx context.Context, offerID int64, days int) ([]domain.HistoryPoint, error)
	ListRecentFeedEvents(ctx context.Context, limit int) ([]domain.FeedEvent, error)
	VerifyOffer(ctx context.Context, offerID int64) (*domain.VerifyResult, error)
	GetFXInfo(ctx context.Context) (domain.FXInfo, error)
	CountEnabledShops(ctx context.Context) (int, error)
	SubmitShop(ctx context.Context, req domain.SubmissionRequest, clientIP string) (domain.SubmissionResult, error)
}

type OfferQuery struct {
	ProductSlug    string
	DeliveryType   string
	Platform       string
	InStockOnly    bool
	IncludeAnomaly bool
	Query          string
	Sort           string
	Limit          int
	AfterID        *int64
	Compact        bool
}

type cachedOffersEntry struct {
	body []byte
	exp  time.Time
}

type Server struct {
	backend          Backend
	publicSiteURL    string
	limiter          *ipRateLimiter
	submitLimiter    *ipRateLimiter
	mux              *http.ServeMux
	productsMu       sync.Mutex
	productsCache    []domain.ProductSummary
	fxCache          domain.FXInfo
	totalShopsCache  int
	eventsCache      []domain.FeedEvent
	productsCacheExp time.Time
	offersMu         sync.RWMutex
	offersCache      map[string]cachedOffersEntry
}

func NewServer(backend Backend, publicSiteURL string, verifyRatePerMin int) *Server {
	if verifyRatePerMin <= 0 {
		verifyRatePerMin = 20
	}
	s := &Server{
		backend:       backend,
		publicSiteURL: strings.TrimRight(publicSiteURL, "/"),
		limiter:       newIPRateLimiter(verifyRatePerMin, time.Minute),
		submitLimiter: newIPRateLimiter(5, time.Hour),
		mux:           http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && wantsMarkdown(r) && s.tryServeMarkdownNegotiated(w, r) {
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/products", s.handleProducts)
	s.mux.HandleFunc("GET /api/v1/products/{slug}/offers", s.handleProductOffers)
	s.mux.HandleFunc("GET /api/v1/offers/{id}", s.handleOfferDetail)
	s.mux.HandleFunc("GET /api/v1/offers/{id}/history", s.handleOfferHistory)
	s.mux.HandleFunc("POST /api/v1/offers/{id}/verify", s.handleOfferVerify)
	s.mux.HandleFunc("POST /api/v1/submissions", s.handleSubmitShop)
	s.mux.HandleFunc("GET /atom.xml", s.handleAtom)
	s.mux.HandleFunc("GET /llms.txt", s.handleLLMs)
	s.mux.HandleFunc("GET /index.md", s.handleMarkdownHome)
	s.mux.HandleFunc("GET /products/{file}", s.handleMarkdownProductFile)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.backend.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "degraded", "error": "db unavailable"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) listProductsSnapshot(ctx context.Context) ([]domain.ProductSummary, domain.FXInfo, int, []domain.FeedEvent, error) {
	now := time.Now()
	s.productsMu.Lock()
	if s.productsCache != nil && now.Before(s.productsCacheExp) {
		products := s.productsCache
		fx := s.fxCache
		totalShops := s.totalShopsCache
		events := s.eventsCache
		s.productsMu.Unlock()
		return products, fx, totalShops, events, nil
	}
	s.productsMu.Unlock()

	items, err := s.backend.ListProducts(ctx)
	if err != nil {
		return nil, domain.FXInfo{}, 0, nil, err
	}
	if items == nil {
		items = []domain.ProductSummary{}
	}
	fx, fxErr := s.backend.GetFXInfo(ctx)
	if fxErr != nil || fx.USDCNY <= 0 {
		fx = domain.FXInfo{USDCNY: domain.DefaultUSDCNYRate, Source: "fallback"}
	}
	totalShops, _ := s.backend.CountEnabledShops(ctx)
	events, _ := s.backend.ListRecentFeedEvents(ctx, 4)
	if events == nil {
		events = []domain.FeedEvent{}
	}

	s.productsMu.Lock()
	s.productsCache = items
	s.fxCache = fx
	s.totalShopsCache = totalShops
	s.eventsCache = events
	s.productsCacheExp = time.Now().Add(15 * time.Second)
	s.productsMu.Unlock()
	return items, fx, totalShops, events, nil
}

func (s *Server) listProductsCached(ctx context.Context) ([]domain.ProductSummary, error) {
	items, _, _, _, err := s.listProductsSnapshot(ctx)
	return items, err
}

func (s *Server) invalidateProductsCache() {
	s.productsMu.Lock()
	s.productsCache = nil
	s.productsCacheExp = time.Time{}
	s.productsMu.Unlock()
	s.offersMu.Lock()
	s.offersCache = nil
	s.offersMu.Unlock()
}

func (s *Server) handleProducts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items, fx, totalShops, events, err := s.listProductsSnapshot(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to load products"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=15")
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at":  time.Now().UTC().Format(time.RFC3339),
		"products":      items,
		"fx":            fx,
		"total_shops":   totalShops,
		"recent_events": events,
	})
}

func (s *Server) handleProductOffers(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.PathValue("slug"))
	if slug == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing product slug"})
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 2000 {
		limit = 100
	}
	filter := OfferQuery{
		ProductSlug:    slug,
		DeliveryType:   strings.TrimSpace(q.Get("delivery_type")),
		Platform:       strings.TrimSpace(q.Get("platform")),
		InStockOnly:    parseBoolDefault(q.Get("in_stock"), false),
		IncludeAnomaly: parseBoolDefault(q.Get("include_anomaly"), false),
		Query:          strings.TrimSpace(q.Get("q")),
		Sort:           strings.TrimSpace(q.Get("sort")),
		Limit:          limit,
		Compact:        parseBoolDefault(q.Get("compact"), false),
	}
	if q.Has("after_id") {
		id, err := strconv.ParseInt(q.Get("after_id"), 10, 64)
		if err != nil || id < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid after_id"})
			return
		}
		filter.AfterID = &id
	}

	cacheKey := slug + "|" + r.URL.RawQuery
	now := time.Now()
	s.offersMu.RLock()
	if entry, ok := s.offersCache[cacheKey]; ok && now.Before(entry.exp) {
		s.offersMu.RUnlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=15")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(entry.body)
		return
	}
	s.offersMu.RUnlock()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	offers, err := s.backend.ListProductOffers(ctx, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to load offers"})
		return
	}
	if offers == nil {
		offers = []domain.Offer{}
	}
	page := map[string]any{
		"product_slug": slug,
		"count":        len(offers),
		"offers":       offers,
	}
	if filter.AfterID != nil && len(offers) == limit {
		page["next_after_id"] = offers[len(offers)-1].ID
	}
	rawBody, err := json.Marshal(page)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to encode offers"})
		return
	}
	s.offersMu.Lock()
	if s.offersCache == nil || len(s.offersCache) >= 64 {
		s.offersCache = make(map[string]cachedOffersEntry, 32)
	}
	s.offersCache[cacheKey] = cachedOffersEntry{body: rawBody, exp: time.Now().Add(30 * time.Second)}
	s.offersMu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=15")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(rawBody)
}

func (s *Server) handleOfferDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid offer id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	offer, err := s.backend.GetOffer(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to load offer"})
		return
	}
	if offer == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "offer not found"})
		return
	}
	history, err := s.backend.GetOfferHistory(ctx, id, 30)
	if err != nil || history == nil {
		history = []domain.HistoryPoint{}
	}
	fx, fxErr := s.backend.GetFXInfo(ctx)
	if fxErr != nil || fx.USDCNY <= 0 {
		fx = domain.FXInfo{USDCNY: domain.DefaultUSDCNYRate, Source: "fallback"}
	}
	w.Header().Set("Cache-Control", "public, max-age=15")
	writeJSON(w, http.StatusOK, map[string]any{
		"offer":   offer,
		"history": history,
		"fx":      fx,
	})
}

func (s *Server) handleOfferHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid offer id"})
		return
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 30
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	points, err := s.backend.GetOfferHistory(ctx, id, days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to load history"})
		return
	}
	if points == nil {
		points = []domain.HistoryPoint{}
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"offer_id": id,
		"days":     days,
		"history":  points,
	})
}

func (s *Server) handleOfferVerify(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid offer id"})
		return
	}
	clientIP := extractClientIP(r)
	if !s.limiter.Allow(clientIP) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "核验请求过于频繁，请稍后再试"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	res, err := s.backend.VerifyOffer(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to verify offer"})
		return
	}
	if res == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "offer not found"})
		return
	}
	if res.Changed {
		s.invalidateProductsCache()
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSubmitShop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	clientIP := extractClientIP(r)
	if !s.submitLimiter.Allow(clientIP) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "提交过于频繁，每小时最多提交 5 次，请稍后再试"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req domain.SubmissionRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式无效或内容过大"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	res, err := s.backend.SubmitShop(ctx, req, clientIP)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "提交处理失败，请稍后重试"})
		return
	}
	if res.Status == "admitted" {
		s.invalidateProductsCache()
	}
	writeJSON(w, http.StatusOK, res)
}

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title   string      `xml:"title"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Link    atomLink    `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}

type atomEntry struct {
	ID      string   `xml:"id"`
	Title   string   `xml:"title"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
	Summary string   `xml:"summary"`
}

func (s *Server) handleAtom(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	events, err := s.backend.ListRecentFeedEvents(ctx, 30)
	if err != nil {
		http.Error(w, "failed to render feed", http.StatusInternalServerError)
		return
	}

	updated := time.Now().UTC()
	if len(events) > 0 {
		updated = events[0].RecordedAt.UTC()
	}
	feed := atomFeed{
		Title:   "PriceTape · AI 订阅降价与补货快讯",
		ID:      s.publicSiteURL + "/atom.xml",
		Updated: updated.Format(time.RFC3339),
		Link:    atomLink{Href: s.publicSiteURL + "/", Rel: "alternate"},
		Entries: make([]atomEntry, 0, len(events)),
	}
	for _, ev := range events {
		tag := "补货"
		if ev.EventType == "price_drop" {
			tag = "降价"
		}
		stockText := "售罄"
		if ev.InStock {
			stockText = "有货"
			if ev.StockCount != nil {
				stockText = fmt.Sprintf("库存 %d", *ev.StockCount)
			}
		}
		sym := currencySymbol(ev.Currency)
		feed.Entries = append(feed.Entries, atomEntry{
			ID:      fmt.Sprintf("%s/offers/%d#h-%d", s.publicSiteURL, ev.OfferID, ev.HistoryID),
			Title:   fmt.Sprintf("[%s] %s · %s%.2f (%s)", tag, ev.ProductName, sym, ev.Price, ev.ShopName),
			Updated: ev.RecordedAt.UTC().Format(time.RFC3339),
			Link:    atomLink{Href: ev.SourceURL},
			Summary: fmt.Sprintf("%s | %s | %s %.2f | %s", ev.Title, ev.ShopName, ev.Currency, ev.Price, stockText),
		})
	}

	out, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		http.Error(w, "marshal feed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(out)
}

func (s *Server) handleLLMs(w http.ResponseWriter, r *http.Request) {
	u := s.publicSiteURL
	body := fmt.Sprintf(`# PriceTape

> Real-time AI subscription price comparison across verified public non-WAF stores (ChatGPT, Claude, Cursor, Gemini, Grok, Perplexity). Read-only price index; no checkout or credential storage.

## Pages
- [Home](%s/): Live AI subscription price comparison board.
- [ChatGPT Plus](%s/products/chatgpt-plus/): ChatGPT Plus direct recharge, accounts, and shared seats.
- [ChatGPT Pro](%s/products/chatgpt-pro/): ChatGPT Pro subscription offers.
- [Claude Pro](%s/products/claude-pro/): Claude Pro subscription offers.
- [Claude Max](%s/products/claude-max/): Claude Max 5x / 20x subscription offers.
- [Cursor Pro](%s/products/cursor-pro/): Cursor Pro / Ultra subscription offers.
- [Google AI Pro (Gemini)](%s/products/gemini-pro/): Gemini AI Pro / Ultra and family plans.
- [SuperGrok / X Premium](%s/products/grok-premium/): SuperGrok and X Premium+ offers.
- [Perplexity Pro](%s/products/perplexity-pro/): Perplexity Pro monthly and annual offers.

## Markdown Views
- [Live Index Markdown](%s/index.md): Live Markdown summary and top in-stock quotes (also served on `+"`/`"+` and `+"`/products/{slug}/`"+` with `+"`Accept: text/markdown`"+`).
- [ChatGPT Plus Markdown](%s/products/chatgpt-plus.md): Live in-stock Markdown table for ChatGPT Plus (same pattern for all slugs).
- [Claude Max Markdown](%s/products/claude-max.md): Live in-stock Markdown table for Claude Max.
- [Cursor Pro Markdown](%s/products/cursor-pro.md): Live in-stock Markdown table for Cursor Pro.

## Public API & Feeds
- [Products Summary JSON](%s/api/v1/products): Canonical product summaries, official USD anchors, lowest & median CNY in-stock prices.
- [Product Offers JSON](%s/api/v1/products/chatgpt-plus/offers?in_stock=true&include_anomaly=false): Filtered comparable offers (`+"`/api/v1/products/{slug}/offers`"+`).
- [Single Offer Detail JSON](%s/api/v1/offers/1): Single offer detail with 30-day price & stock history (`+"`/api/v1/offers/{id}`"+`).
- [Price History JSON](%s/api/v1/offers/1/history?days=30): Recorded price and stock change events (`+"`/api/v1/offers/{id}/history`"+`).
- [Atom 1.0 Feed](%s/atom.xml): Recent price drops and restocks.
- `+"`POST %s/api/v1/offers/{id}/verify`"+`: On-demand single-SKU live verification (60s cooldown, 2.5s timeout, rate limited).
`, u, u, u, u, u, u, u, u, u, u, u, u, u, u, u, u, u, u, u)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(body))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func parseBoolDefault(raw string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	default:
		return def
	}
}

func currencySymbol(cur string) string {
	switch strings.ToUpper(strings.TrimSpace(cur)) {
	case "USD":
		return "$"
	case "CNY", "":
		return "¥"
	default:
		return cur + " "
	}
}

func extractClientIP(r *http.Request) string {
	// Trust X-Real-IP set unconditionally by Nginx from $remote_addr; never trust spoofable leftmost X-Forwarded-For.
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

const maxRateLimiterEntries = 2048

type ipRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]rateWindow
}

type rateWindow struct {
	count int
	reset time.Time
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]rateWindow),
	}
}

func (l *ipRateLimiter) Allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if w, ok := l.entries[ip]; ok {
		if now.After(w.reset) {
			l.entries[ip] = rateWindow{count: 1, reset: now.Add(l.window)}
			return true
		}
		if w.count >= l.limit {
			return false
		}
		w.count++
		l.entries[ip] = w
		return true
	}

	if len(l.entries) >= maxRateLimiterEntries {
		for k, v := range l.entries {
			if now.After(v.reset) {
				delete(l.entries, k)
			}
		}
		if len(l.entries) >= maxRateLimiterEntries {
			// Hard cap memory under spoofed-IP flood while failing closed.
			return false
		}
	}
	l.entries[ip] = rateWindow{count: 1, reset: now.Add(l.window)}
	return true
}
