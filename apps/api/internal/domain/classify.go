package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

var excludedKeywords = []string{
	"接码", "短信验证", "手机验证", "手机号验证", "过验", "辅助验证", "实名", "kyc", "过人脸", "身份认证",
	"点数充值", "点数包", "点数额度", "codex 点数", "codex点数", "积分充值", "提链", "upi",
	"netflix", "奈飞", "disney", "迪士尼", "spotify", "youtube", "hbo", "apple id", "美区id",
	"虚拟卡", "wildcards", "wildcard", "代付卡", "邮箱号", "谷歌邮箱", "微软邮箱", "outlook", "gmail独享",
	"api中转", "api额度", "中转key", "api key", "中转站", "逆向api",
	"白号", "空号", "普通号", "免费号", "普通账号", "3.5账号",
}

var placeholderAnomalyKeywords = []string{
	"补差价", "差价", "定金", "咨询拍", "拍前联系", "联系客服改价", "测试商品", "勿拍", "运费",
}

// ClassifyProduct maps a raw listing to one of our canonical AI subscription slugs,
// returning "" if the listing is unrelated or not an AI subscription offer.
func ClassifyProduct(title, variant, category string) string {
	text := strings.ToLower(strings.TrimSpace(title + " " + variant + " " + category))
	if text == "" {
		return ""
	}
	for _, ex := range excludedKeywords {
		if strings.Contains(text, ex) {
			return ""
		}
	}

	// Perplexity
	if strings.Contains(text, "perplexity") || strings.Contains(text, "pplx") {
		return "perplexity-pro"
	}
	// Cursor
	if strings.Contains(text, "cursor") {
		return "cursor-pro"
	}
	// Grok / SuperGrok
	if strings.Contains(text, "grok") || strings.Contains(text, "supergrok") {
		return "grok-premium"
	}
	// Gemini / Google AI Pro / Ultra
	if strings.Contains(text, "gemini") || strings.Contains(text, "google ai") || strings.Contains(text, "google one ai") {
		return "gemini-pro"
	}
	// Claude Pro / Max
	if strings.Contains(text, "claude") || strings.Contains(text, "anthropic") {
		if strings.Contains(text, "max") || strings.Contains(text, "5x") || strings.Contains(text, "20x") {
			return "claude-max"
		}
		return "claude-pro"
	}
	// ChatGPT Plus / Pro / Team / Business (exclude lower ChatGPT Go tier)
	if strings.Contains(text, "chatgpt") || strings.Contains(text, "openai") || strings.Contains(text, "gpt plus") ||
		strings.Contains(text, "gpt-plus") || strings.Contains(text, "gpt pro") || strings.Contains(text, "gpt-pro") ||
		strings.Contains(text, "gpt team") || strings.Contains(text, "gpt-team") || strings.Contains(text, "gpt4") ||
		strings.Contains(text, "gpt-4") || strings.Contains(text, "gpt5") || strings.Contains(text, "gpt-5") ||
		(strings.Contains(text, "gpt") && (strings.Contains(text, "plus") || strings.Contains(text, "pro") || strings.Contains(text, "team") || strings.Contains(text, "代充") || strings.Contains(text, "成品") || strings.Contains(text, "订阅") || strings.Contains(text, "会员"))) {
		if (strings.Contains(text, "chatgpt go") || strings.Contains(text, "gpt go") || strings.Contains(text, "gpt-go")) &&
			!strings.Contains(text, "plus") && !strings.Contains(text, "pro") {
			return ""
		}
		if strings.Contains(text, "pro") && !strings.Contains(text, "plus") {
			return "chatgpt-pro"
		}
		return "chatgpt-plus"
	}
	return ""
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
