package domain

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var excludedKeywords = []string{
	"接码", "短信验证", "手机验证", "手机号验证", "过验", "辅助验证", "实名", "kyc", "过人脸", "身份认证",
	"点数", "积分", "点购买", "credits", "提链", "upi",
	"netflix", "奈飞", "disney", "迪士尼", "spotify", "youtube", "hbo", "apple id", "美区id",
	"虚拟卡", "wildcards", "wildcard", "代付卡", "邮箱号", "谷歌邮箱", "微软邮箱", "outlook", "gmail独享",
	"api中转", "api额度", "中转key", "api key", "中转站", "逆向api",
	"白号", "空号", "普通号", "免费号", "普通账号", "3.5账号",
	"普号", "普號", "自助验证", "学生认证", "学生优惠验证", "sheerid验证", "sheerid 验证", "门户认证", "扫码验证", "领取优惠链接", "仅用于gemini绑卡", "全家桶",
	"codex-api", "codex api", "claude api", "openai api", "api $", "api充值", "api 额度", "仅json", "僅json",
	"gift card", "资格号", "套餐升级额度", "额度充值", "额度点", "sms verification",
	"额度兑换码", "额度包", "刀额度", "邀请额度", "补差升级卡", "优惠码", "镜像",
	"门户验证", "全自动验证", "试用账号权益", "联系管理", "私信管理",
	"额度直充", "纯净ip", "仅反代", "教育版账号", "免费资格", "gpt 试用",
	"注册教程", "二次验证教程", "获取差价", "plus教程", "提示词", "新手必读", "怎么办", "不是会员", "免费版", "gpt free", "可注册 gpt", "cyber 代过", "代注册",
}

var placeholderAnomalyKeywords = []string{
	"补差价", "差价", "定金", "咨询拍", "拍前联系", "联系客服改价", "测试商品", "勿拍", "运费",
}

var planPattern = regexp.MustCompile(`plus|pro(?:[^a-z]|$)|max|ultra|premium|(?:^|[^a-z])go(?:[^a-z]|$)|(?:5|10|20|25|50)[x×]|(?:100|200|500) *(?:美刀|刀|美元|美金|\$)`)

var xPremium = regexp.MustCompile(`(?:^|[^a-z0-9])x premium`)

var cursorFreePlan = regexp.MustCompile(`(?:^|cursor[\s_-]*)free\b`)

var bundledFlowCredits = regexp.MustCompile(`[|｜(（+＋]\s*\d[\d,]*\s*flow\s*积分\s*([|｜)）]|$)`)

var (
	warrantyDurationBeforeRe = regexp.MustCompile(`(?:质保|保修|售后|保订阅|包赔)(?:订阅|期)?\s*[:：为]?\s*[\d一二两三六半]+\s*(?:天|日|周|个?月|年)`)
	warrantyDurationAfterRe  = regexp.MustCompile(`[\d一二两三六半]+\s*(?:天|日|周|个?月|年)\s*(?:全程)?(?:质保|保修|售后|包赔)`)
	calendarDateRe           = regexp.MustCompile(`\d{2,4}\s*年\s*\d{1,2}\s*月`)
	durationRangeRe          = regexp.MustCompile(`\d+\s*[-~至–—]\s*\d+\s*(?:天|日|周|个?月|年)`)
	durationSpecs            = []struct {
		months float64
		label  string
		re     *regexp.Regexp
	}{
		{0.25, "周付", regexp.MustCompile(`(?:周卡|周付|一周|1周|(?:^|[^0-9])7\s*天)`)},
		{1.0, "月付", regexp.MustCompile(`(?:月卡|月付|包月|单月|一个月|(?:^|[^0-9])(?:1\s*个?月|30\s*天|1\s*month\b))`)},
		{2.0, "双月", regexp.MustCompile(`(?:双月|两月|两个月|(?:^|[^0-9])2\s*个?月)`)},
		{3.0, "季付", regexp.MustCompile(`(?:季卡|季付|季度|三个月|(?:^|[^0-9])(?:3\s*个?月|90\s*天|3\s*months?\b))`)},
		{6.0, "半年付", regexp.MustCompile(`(?:半年|六个月|(?:^|[^0-9])(?:6\s*个?月|180\s*天|6\s*months?\b))`)},
		{12.0, "年付", regexp.MustCompile(`(?:年卡|年付|一年|(?:^|[^0-9])(?:1\s*年|12\s*个?月|365\s*天|12\s*months?\b|1\s*year\b))`)},
		{24.0, "两年付", regexp.MustCompile(`(?:两年|二年|(?:^|[^0-9])(?:2\s*年|24\s*个?月|24\s*months?\b|2\s*years?\b))`)},
	}
)

// InferBillingMonths extracts an unambiguous subscription duration in months from listing text.
// Warranty durations (e.g. "质保30天") and calendar dates (e.g. "2026年1月") are stripped first.
func InferBillingMonths(title, variant string) (float64, string, bool) {
	for _, raw := range []string{variant, title} {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		s = calendarDateRe.ReplaceAllString(s, " ")
		s = warrantyDurationBeforeRe.ReplaceAllString(s, " ")
		s = warrantyDurationAfterRe.ReplaceAllString(s, " ")
		if durationRangeRe.MatchString(s) {
			return 0, "", false
		}
		matchedIdx := -1
		matches := 0
		for i, spec := range durationSpecs {
			if spec.re.MatchString(s) {
				matchedIdx = i
				matches++
			}
		}
		if matches == 1 {
			return durationSpecs[matchedIdx].months, durationSpecs[matchedIdx].label, true
		}
		if matches > 1 {
			return 0, "", false
		}
	}
	return 0, "", false
}

// EnrichOfferBilling computes normalized monthly-equivalent CNY pricing when duration is unambiguous.
func EnrichOfferBilling(of *Offer) {
	if of == nil {
		return
	}
	months, label, ok := InferBillingMonths(of.Title, of.VariantName)
	if !ok || months <= 0 {
		return
	}
	m := months
	of.BillingMonths = &m
	of.BillingPeriodLabel = label
	if of.Currency == "CNY" && of.Price > 0 && !of.IsAnomaly {
		monthly := math.Round((of.Price/months)*100) / 100
		of.MonthlyPriceCNY = &monthly
	}
}

// ApplyHistoryStats attaches all-time / 30d low badges only when enough samples exist
// and the offer is currently in stock and non-anomalous.
func ApplyHistoryStats(of *Offer, allTimeLow, low30d *float64, samples int) {
	if of == nil || samples <= 0 {
		return
	}
	of.HistorySamples = samples
	if allTimeLow != nil && *allTimeLow > 0 {
		v := math.Round(*allTimeLow*100) / 100
		of.AllTimeLow = &v
		if samples >= 2 {
			if of.InStock && !of.IsAnomaly && of.Price <= v+0.005 {
				of.IsAllTimeLow = true
			}
			pct := math.Round(((of.Price-v)/v)*1000) / 10
			if pct < 0 {
				pct = 0
			}
			of.PctAboveLow = &pct
		}
	}
	if low30d != nil && *low30d > 0 {
		v := math.Round(*low30d*100) / 100
		of.Low30d = &v
		if samples >= 2 && of.InStock && !of.IsAnomaly && of.Price <= v+0.005 {
			of.Is30dLow = true
		}
	}
}

// ClassifyProduct prefers an explicit SKU over the listing's other advertised plans.
// A category may supply a missing brand, but never the plan or exclusions.
func ClassifyProduct(title, variant, category string) string {
	title, variant = strings.ToLower(title), strings.ToLower(variant)
	// Ignore a separate allowance field only on an explicit Ultra subscription.
	if containsAny(title, "gemini ultra", "google ai ultra") && containsAny(title, "独享", "订阅") {
		title = bundledFlowCredits.ReplaceAllString(title, " ")
	}
	text := title + " " + variant
	// "已接码/已接马" denotes an already phone-verified account, not an SMS verification service.
	excludeCheck := strings.NewReplacer("已接码", "", "已接马", "", "已接碼", "").Replace(text)
	if containsAny(excludeCheck, excludedKeywords...) {
		return ""
	}
	variantPlan := planPattern.FindString(variant)
	plan := variantPlan
	if plan == "" {
		if variant != "" && strings.Contains(title, "plus") && strings.Contains(title, "pro") {
			return "" // Multi-plan listing with an unrelated or unspecified SKU
		}
		plan = planPattern.FindString(title)
	}

	family := productFamily(variant)
	if family == "" || containsAny(title, "三合一", "联合订阅", "组合套餐") {
		family = productFamily(strings.ReplaceAll(title, "用不了cursor", ""))
	}
	if family == "" && plan != "" && !containsAny(text, "反重力", "antigravity") {
		family = productFamily(strings.ToLower(category))
	}

	switch family {
	case "chatgpt":
		if strings.Contains(plan, "go") || (plan == "" && !containsAny(text, "gpt", "openai")) {
			return ""
		}
		if containsAny(text, "team", "business") {
			return "chatgpt-plus"
		}
		if strings.HasPrefix(plan, "pro") || (plan != "" && plan[0] >= '0' && plan[0] <= '9') {
			return "chatgpt-pro"
		}
		return "chatgpt-plus"
	case "claude":
		if plan == "ultra" || (plan == "" && strings.Contains(text, "速刷")) || (strings.Contains(text, "桌面版") && !containsAny(text, "pro", "max")) {
			return ""
		}
		if plan == "max" || plan == "5x" || plan == "20x" || plan == "5×" || plan == "20×" {
			return "claude-max"
		}
		return "claude-pro"
	case "gemini":
		if plan == "plus" {
			return ""
		}
		return "gemini-pro"
	case "cursor":
		if containsAny(text, "x 订阅", "x订阅", "换号器", "激活器") ||
			cursorFreePlan.MatchString(variant) || (variantPlan == "" && cursorFreePlan.MatchString(title)) {
			return ""
		}
		return "cursor-pro"
	case "grok":
		return "grok-premium"
	case "perplexity":
		if plan == "max" {
			return ""
		}
		return "perplexity-pro"
	}
	return ""
}

func productFamily(text string) string {
	family := ""
	for _, brand := range []struct {
		name    string
		aliases []string
	}{
		{"chatgpt", []string{"gpt", "openai", "codex"}},
		{"claude", []string{"claude", "anthropic", "克劳德"}},
		{"gemini", []string{"gemini", "google ai", "google one ai"}},
		{"cursor", []string{"cursor"}},
		{"grok", []string{"grok"}},
		{"perplexity", []string{"perplexity", "pplx"}},
	} {
		if containsAny(text, brand.aliases...) || (brand.name == "grok" && xPremium.MatchString(text)) {
			if family != "" {
				return "mixed"
			}
			family = brand.name
		}
	}
	return family
}

// ClassifyDelivery extracts a normalized delivery form from listing text.
func ClassifyDelivery(title, variant, category string) string {
	text := strings.ToLower(strings.TrimSpace(title + " " + variant + " " + category))
	switch {
	case containsAny(text, "team", "business", "母号", "席位", "拉人", "车位", "家庭组", "family", "邀请"):
		return DeliveryTeamSeat
	case containsAny(text, "共享", "拼车", "合租", "号池", "三人车", "五人车", "多人", "shared"):
		return DeliverySharedPool
	case containsAny(text, "直充", "代充", "充自己", "自有号", "升级", "续费", "官充", "代开", "recharge", "topup", "top-up"):
		return DeliveryDirectRecharge
	case containsAny(text, "半成品", "带rt", "session", "token", "自备邮箱"):
		return DeliverySemiFinishedAccount
	case containsAny(text, "卡密", "兑换码", "激活码", "礼品卡", "redeem", "voucher", "cdk"):
		return DeliveryCardCode
	case containsAny(text, "成品号", "独享号", "独享", "成品", "现号", "已开通", "成品账", "账号"):
		return DeliveryFinishedAccount
	default:
		return DeliveryOther
	}
}

// ExtractRiskFlags extracts purely factual risk tags present in public listing text.
func ExtractRiskFlags(title, variant, desc string) []string {
	text := strings.ToLower(title + " " + variant + " " + desc)
	flags := make([]string, 0, 4)
	add := func(label string, kws ...string) {
		if containsAny(text, kws...) {
			flags = append(flags, label)
		}
	}
	add("无售后", "无售后", "不售后")
	add("无质保", "无质保", "不质保", "不包售后")
	add("仅首登", "质保首登", "仅首登", "保首登", "首登质保")
	add("售出不退", "售出不退", "概不退换", "不退不换")
	add("日抛", "日抛", "体验号", "试用号")
	add("共享", "共享", "拼车", "合租", "三人车", "五人车")
	return flags
}

// ExtractWarranty pulls an explicit short warranty phrase if stated in the listing.
func ExtractWarranty(title, variant, desc string) string {
	text := strings.ToLower(title + " " + variant + " " + desc)
	switch {
	case containsAny(text, "全程质保", "全期质保", "翻车包赔", "掉线包赔", "按天退"):
		return "全程质保"
	case containsAny(text, "30天质保", "质保30天", "一个月质保", "质保一个月", "月质保"):
		return "30天质保"
	case containsAny(text, "7天质保", "质保7天", "一周质保"):
		return "7天质保"
	case containsAny(text, "质保首登", "仅首登", "保首登", "首登质保"):
		return "仅首登"
	case containsAny(text, "无质保", "无售后"):
		return "无质保"
	default:
		return ""
	}
}

type AnomalyCandidate struct {
	ID           int64
	ProductSlug  string
	DeliveryType string
	Title        string
	VariantName  string
	Price        float64
	Currency     string
	InStock      bool
}

type AnomalyMark struct {
	IsAnomaly bool
	Reason    string
}

// QuickAnomalyCheck flags offers that are unambiguously anomalous even before peer medians
// are computed (price < 1.00 or placeholder/deposit keywords), avoiding any mid-sync leak window.
func QuickAnomalyCheck(price float64, title, variant string) AnomalyMark {
	if price < 1.0 {
		return AnomalyMark{IsAnomaly: true, Reason: "标价低于 ¥1.00，疑似占位或拍差价"}
	}
	if hasPlaceholderKeyword(title, variant) {
		return AnomalyMark{IsAnomaly: true, Reason: "标题含差价/定金/测试占位词"}
	}
	return AnomalyMark{IsAnomaly: false}
}

// EvaluateAnomalies computes per-(product, delivery_type, currency) in-stock medians and flags
// placeholder or extreme low-price offers (< 1.00 or < 40% of comparable median when n >= 3).
func EvaluateAnomalies(items []AnomalyCandidate) map[int64]AnomalyMark {
	type groupKey struct {
		product  string
		delivery string
		currency string
	}
	groups := make(map[groupKey][]float64)
	for _, it := range items {
		if !it.InStock || it.Price < 1.0 {
			continue
		}
		if hasPlaceholderKeyword(it.Title, it.VariantName) {
			continue
		}
		k := groupKey{product: it.ProductSlug, delivery: it.DeliveryType, currency: it.Currency}
		groups[k] = append(groups[k], it.Price)
	}

	medians := make(map[groupKey]float64, len(groups))
	for k, vals := range groups {
		if len(vals) < 3 {
			continue
		}
		sort.Float64s(vals)
		mid := len(vals) / 2
		if len(vals)%2 == 0 {
			medians[k] = (vals[mid-1] + vals[mid]) / 2
		} else {
			medians[k] = vals[mid]
		}
	}

	out := make(map[int64]AnomalyMark, len(items))
	for _, it := range items {
		if q := QuickAnomalyCheck(it.Price, it.Title, it.VariantName); q.IsAnomaly {
			out[it.ID] = q
			continue
		}
		k := groupKey{product: it.ProductSlug, delivery: it.DeliveryType, currency: it.Currency}
		if med, ok := medians[k]; ok && med > 0 && it.Price < med*0.40 {
			pct := int(math.Round((1 - it.Price/med) * 100))
			sym := "¥"
			if it.Currency == "USD" {
				sym = "$"
			}
			out[it.ID] = AnomalyMark{
				IsAnomaly: true,
				Reason:    fmt.Sprintf("低于同形态中位价（%s%.2f）约 %d%%，请重点核对", sym, med, pct),
			}
			continue
		}
		out[it.ID] = AnomalyMark{IsAnomaly: false}
	}
	return out
}

func hasPlaceholderKeyword(title, variant string) bool {
	return containsAny(strings.ToLower(title+" "+variant), placeholderAnomalyKeywords...)
}

func containsAny(text string, kws ...string) bool {
	for _, kw := range kws {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

var (
	descScriptStyleRe = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	descBreakTagRe    = regexp.MustCompile(`(?i)(?:<br\s*/?>|</(?:p|div|li|tr|h[1-6]|blockquote)\s*>)`)
	descAnyTagRe      = regexp.MustCompile(`<[^>]+>`)
	descMultiSpaceRe  = regexp.MustCompile(`[ \t\f\v]+`)
)

// SanitizeDescription converts upstream HTML/markdown product descriptions into
// clean, XSS-safe plain text capped at 4000 runes with compact line breaks.
func SanitizeDescription(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = descScriptStyleRe.ReplaceAllString(s, " ")
	s = descBreakTagRe.ReplaceAllString(s, "\n")
	s = descAnyTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)

	rawLines := strings.Split(s, "\n")
	lines := make([]string, 0, len(rawLines))
	blankPrev := false
	for _, line := range rawLines {
		cleaned := strings.TrimSpace(descMultiSpaceRe.ReplaceAllString(line, " "))
		if cleaned == "" {
			if len(lines) > 0 && !blankPrev {
				lines = append(lines, "")
				blankPrev = true
			}
			continue
		}
		lines = append(lines, cleaned)
		blankPrev = false
	}
	out := strings.TrimSpace(strings.Join(lines, "\n"))
	runes := []rune(out)
	if len(runes) > 4000 {
		out = strings.TrimSpace(string(runes[:3999])) + "…"
	}
	return out
}
