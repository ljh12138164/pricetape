package submit

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
	"pricetape/internal/scheduler"
)

var (
	sharedShopPath = regexp.MustCompile(`^/shop/([a-zA-Z0-9_-]{1,60})$`)
	sharedItemPath = regexp.MustCompile(`^/item/([a-zA-Z0-9_-]{1,64})$`)
	tokenSanitizer = regexp.MustCompile(`[^a-z0-9._-]+`)
)

type Service struct {
	store        db.Repository
	client       *connectors.SafeClient
	registry     *connectors.Registry
	warmInterval time.Duration
	coldInterval time.Duration
	probeSem     chan struct{}
}

func New(store db.Repository, client *connectors.SafeClient, warmInterval, coldInterval time.Duration) *Service {
	if warmInterval <= 0 {
		warmInterval = 15 * time.Minute
	}
	if coldInterval <= 0 {
		coldInterval = 2 * time.Hour
	}
	return &Service{
		store:        store,
		client:       client,
		registry:     connectors.NewRegistry(client),
		warmInterval: warmInterval,
		coldInterval: coldInterval,
		probeSem:     make(chan struct{}, 2),
	}
}

func (s *Service) Submit(ctx context.Context, req domain.SubmissionRequest, clientIP string) (domain.SubmissionResult, error) {
	rawURL := strings.TrimSpace(req.URL)
	nameHint := truncateRunes(cleanText(req.Name), 60)
	note := truncateRunes(cleanText(req.Note), 240)
	reqPlatform := normalizeRequestedPlatform(req.Platform)

	if rawURL == "" {
		return s.reject(ctx, rawURL, "", "", note, clientIP, "请填写公开店铺或商品链接")
	}
	u, err := s.client.ValidateURL(rawURL)
	if err != nil {
		return s.reject(ctx, rawURL, "", "", note, clientIP, "仅支持公开 HTTPS 链接（不支持 http、内网地址或带凭证的链接）")
	}

	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	cleanPath := strings.TrimSuffix(u.Path, "/")

	var (
		canonicalURL   string
		token          string
		standaloneHost string
		candidates     []string
		resolvedName   string
		is16688Host    = host == "16688.com.cn" || host == "www.16688.com.cn"
	)

	if canonHost, sharedPlat, isShared := connectors.NormalizeShopAPIHost(host); isShared {
		if m := sharedShopPath.FindStringSubmatch(cleanPath); m != nil {
			slug := m[1]
			canonicalURL = fmt.Sprintf("https://%s/shop/%s", canonHost, slug)
			token = sharedPlat + "-" + sanitizeTokenPart(slug)
			candidates = []string{sharedPlat}
		} else if m := sharedItemPath.FindStringSubmatch(cleanPath); m != nil {
			if err := s.acquireProbe(ctx); err != nil {
				return domain.SubmissionResult{Status: "rejected", Message: "当前验证通道繁忙，请几秒后再试"}, nil
			}
			resolveCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			shopURL, shopName, resolveErr := connectors.ResolveShopByItem(resolveCtx, s.client, canonHost, m[1])
			cancel()
			s.releaseProbe()
			if resolveErr != nil {
				if errors.Is(resolveErr, connectors.ErrWAFOrRateLimited) {
					return s.pending(ctx, rawURL, "", sharedPlat, nameHint, note, clientIP, "该平台暂时触发了访问限制，已记入待审核队列，暂不自动收录。")
				}
				return s.reject(ctx, rawURL, "", sharedPlat, note, clientIP, "未能从该商品链接解析出所属店铺，请核对链接是否有效或直接粘贴 /shop/ 店铺页链接。")
			}
			su, err := url.Parse(shopURL)
			if err != nil {
				return s.reject(ctx, rawURL, "", sharedPlat, note, clientIP, "商品所属店铺链接格式异常，无法自动收录。")
			}
			sm := sharedShopPath.FindStringSubmatch(strings.TrimSuffix(su.Path, "/"))
			if sm == nil {
				return s.reject(ctx, rawURL, "", sharedPlat, note, clientIP, "商品所属店铺链接格式异常，无法自动收录。")
			}
			canonicalURL = fmt.Sprintf("https://%s/shop/%s", canonHost, sm[1])
			token = sharedPlat + "-" + sanitizeTokenPart(sm[1])
			candidates = []string{sharedPlat}
			resolvedName = shopName
		} else {
			return s.reject(ctx, rawURL, "", sharedPlat, note, clientIP, "链动小铺 / 云猫寄售请填写具体的店铺页（/shop/xxx）或商品页（/item/xxx）链接。")
		}
	} else if is16688Host || reqPlatform == "16688" {
		m := sharedShopPath.FindStringSubmatch(cleanPath)
		if m == nil {
			return s.reject(ctx, rawURL, "", "16688", note, clientIP, "16688 请填写具体的店铺链接（如 https://www.16688.com.cn/shop/xxxxx）。")
		}
		canonicalURL = fmt.Sprintf("%s://%s/shop/%s", u.Scheme, host, m[1])
		token = "16688-" + sanitizeTokenPart(m[1])
		candidates = []string{"16688"}
	} else {
		if reqPlatform == "liandong" || reqPlatform == "yunmao" {
			return s.reject(ctx, rawURL, "", reqPlatform, note, clientIP, "所选来源类型与域名不匹配：链动小铺请填 wzyp.cn / pay.ldxp.cn，云猫寄售请填 catfk.com。")
		}
		canonicalURL = fmt.Sprintf("%s://%s", u.Scheme, host)
		standaloneHost = host
		switch reqPlatform {
		case "dujiao-next", "acg-faka", "woocommerce":
			candidates = []string{reqPlatform}
			token = reqPlatform + "-" + sanitizeTokenPart(host)
		default:
			candidates = []string{"dujiao-next", "acg-faka", "woocommerce"}
		}
	}

	// Deduplicate against already configured or previously admitted shops before external catalog fetch.
	existing, err := s.store.FindShopByMatch(ctx, token, canonicalURL, standaloneHost)
	if err != nil {
		return domain.SubmissionResult{}, fmt.Errorf("check duplicate shop: %w", err)
	}
	if existing != nil {
		msg := fmt.Sprintf("该店铺已收录（%s），系统会自动持续更新报价，无需重复提交。", existing.Name)
		_ = s.store.RecordSubmission(ctx, domain.SubmissionRecord{
			SubmittedURL: rawURL,
			CanonicalURL: existing.BaseURL,
			Platform:     existing.Platform,
			ShopToken:    existing.Token,
			ShopName:     existing.Name,
			Note:         note,
			Status:       "duplicate",
			Message:      msg,
			SubmitterIP:  clientIP,
		})
		return domain.SubmissionResult{
			Status:       "duplicate",
			Message:      msg,
			Platform:     existing.Platform,
			ShopToken:    existing.Token,
			ShopName:     existing.Name,
			CanonicalURL: existing.BaseURL,
		}, nil
	}

	if err := s.acquireProbe(ctx); err != nil {
		return domain.SubmissionResult{Status: "rejected", Message: "当前验证通道繁忙，请几秒后再试"}, nil
	}
	defer s.releaseProbe()

	probeCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	var (
		matchedPlat  string
		fetchedName  string
		fetchedItems []connectors.RawItem
		hitWAF       bool
		sawAnyOK     bool
		start        = time.Now()
	)

	for _, plat := range candidates {
		if probeCtx.Err() != nil {
			break
		}
		conn, ok := s.registry.Get(plat)
		if !ok {
			continue
		}
		shopName, items, fetchErr := conn.FetchShop(probeCtx, canonicalURL)
		if fetchErr != nil {
			if errors.Is(fetchErr, connectors.ErrWAFOrRateLimited) {
				hitWAF = true
				break
			}
			continue
		}
		sawAnyOK = true
		if len(items) > 0 {
			matchedPlat = plat
			fetchedName = shopName
			fetchedItems = items
			break
		}
	}

	if hitWAF {
		return s.pending(ctx, rawURL, canonicalURL, reqPlatform, firstNonEmpty(resolvedName, nameHint), note, clientIP,
			"该站点触发了访问限制或人机验证，已记入待审核队列，暂不自动收录。")
	}
	if matchedPlat == "" {
		if sawAnyOK {
			return s.reject(ctx, rawURL, canonicalURL, reqPlatform, note, clientIP,
				"已访问该店铺，但未识别到支持的 AI 订阅商品（ChatGPT / Claude / Cursor / Gemini / Grok / Perplexity）。")
		}
		return s.pending(ctx, rawURL, canonicalURL, reqPlatform, firstNonEmpty(resolvedName, nameHint), note, clientIP,
			"暂未能自动识别该站点类型或抓取超时，已记入待审核队列，后续人工核验。")
	}

	inputs, stats := scheduler.MatchOffers(fetchedItems)
	if len(inputs) == 0 {
		return s.reject(ctx, rawURL, canonicalURL, matchedPlat, note, clientIP,
			"已访问该店铺，但未识别到支持的 AI 订阅商品（ChatGPT / Claude / Cursor / Gemini / Grok / Perplexity）。")
	}

	if token == "" {
		token = matchedPlat + "-" + sanitizeTokenPart(host)
	}
	displayName := firstNonEmpty(fetchedName, resolvedName, nameHint, host)
	tier := domain.TierWarm
	nextInterval := s.warmInterval
	if len(fetchedItems) > 500 {
		tier = domain.TierCold
		nextInterval = s.coldInterval
	}
	verifiable := matchedPlat != "liandong" && matchedPlat != "yunmao"
	now := time.Now()

	shop := domain.Shop{
		Token:         token,
		Name:          displayName,
		Platform:      matchedPlat,
		BaseURL:       canonicalURL,
		Tier:          tier,
		Verifiable:    verifiable,
		Enabled:       true,
		NextCollectAt: now.Add(nextInterval),
	}
	if err := s.store.AdmitShop(ctx, shop); err != nil {
		return domain.SubmissionResult{}, fmt.Errorf("admit shop: %w", err)
	}

	durMs := int(time.Since(start).Milliseconds())
	scheduleNext := func(anyInStock, anyChanged bool) (string, time.Time) {
		return tier, now.Add(nextInterval)
	}
	outcome, err := s.store.UpsertShopOffers(ctx, shop, shop.Name, len(fetchedItems), inputs, scheduleNext, durMs)
	if err != nil {
		return domain.SubmissionResult{}, fmt.Errorf("ingest admitted shop offers: %w", err)
	}
	if len(outcome.AffectedProducts) > 0 {
		_ = s.store.RecomputeAnomalies(ctx, outcome.AffectedProducts)
	}

	msg := fmt.Sprintf("验证通过并已收录「%s」，同步 %d 条 AI 报价（%d 条有货）。", shop.Name, outcome.OffersUpserted, stats.InStock)
	_ = s.store.RecordSubmission(ctx, domain.SubmissionRecord{
		SubmittedURL:  rawURL,
		CanonicalURL:  canonicalURL,
		Platform:      matchedPlat,
		ShopToken:     shop.Token,
		ShopName:      shop.Name,
		Note:          note,
		Status:        "admitted",
		MatchedOffers: outcome.OffersUpserted,
		Message:       msg,
		SubmitterIP:   clientIP,
	})

	return domain.SubmissionResult{
		Status:        "admitted",
		Message:       msg,
		Platform:      matchedPlat,
		ShopToken:     shop.Token,
		ShopName:      shop.Name,
		CanonicalURL:  canonicalURL,
		MatchedOffers: outcome.OffersUpserted,
		InStockOffers: stats.InStock,
	}, nil
}

func (s *Service) acquireProbe(ctx context.Context) error {
	select {
	case s.probeSem <- struct{}{}:
		return nil
	case <-time.After(2 * time.Second):
		return errors.New("probe busy")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) releaseProbe() { <-s.probeSem }

func (s *Service) reject(ctx context.Context, rawURL, canonicalURL, platform, note, ip, msg string) (domain.SubmissionResult, error) {
	_ = s.store.RecordSubmission(ctx, domain.SubmissionRecord{
		SubmittedURL: rawURL,
		CanonicalURL: canonicalURL,
		Platform:     platform,
		Note:         note,
		Status:       "rejected",
		Message:      msg,
		SubmitterIP:  ip,
	})
	return domain.SubmissionResult{
		Status:       "rejected",
		Message:      msg,
		Platform:     platform,
		CanonicalURL: canonicalURL,
	}, nil
}

func (s *Service) pending(ctx context.Context, rawURL, canonicalURL, platform, shopName, note, ip, msg string) (domain.SubmissionResult, error) {
	_ = s.store.RecordSubmission(ctx, domain.SubmissionRecord{
		SubmittedURL: rawURL,
		CanonicalURL: canonicalURL,
		Platform:     platform,
		ShopName:     shopName,
		Note:         note,
		Status:       "pending_review",
		Message:      msg,
		SubmitterIP:  ip,
	})
	return domain.SubmissionResult{
		Status:       "pending_review",
		Message:      msg,
		Platform:     platform,
		ShopName:     shopName,
		CanonicalURL: canonicalURL,
	}, nil
}

func normalizeRequestedPlatform(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return "auto"
	case "liandong", "yunmao", "16688", "dujiao-next", "acg-faka", "woocommerce":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "auto"
	}
}

func sanitizeTokenPart(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = tokenSanitizer.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-.")
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func cleanText(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != ' ' {
			return -1
		}
		return r
	}, raw)
	return strings.TrimSpace(cleaned)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max]))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
