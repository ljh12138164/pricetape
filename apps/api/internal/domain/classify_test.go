package domain

import (
	"strings"
	"testing"
)

func TestClassifyProduct(t *testing.T) {
	cases := []struct {
		title, variant, cat string
		want                string
	}{
		{"ChatGPT Plus 月卡官方代充", "", "OpenAI", "chatgpt-plus"},
		{"OpenAI GPT-5 Pro 200刀独享直充", "", "", "chatgpt-pro"},
		{"Claude Pro 独享成品号 30天质保", "", "Claude", "claude-pro"},
		{"Claude Max 20x 官方代充", "", "", "claude-max"},
		{"Cursor Pro 一月成品号", "", "IDE", "cursor-pro"},
		{"Cursor Free｜换号器", "7天-21个号", "Cursor", ""},
		{"Cursor Pro 激活器", "标准版-月卡（100额度/天）", "Cursor", ""},
		{"Cursor 会员", "换号器周卡", "", ""},
		{"Cursor 会员", "Pro 激活器", "", ""},
		{"Cursor FREE", "7天", "Cursor", ""},
		{"Cursor Free / Pro", "Free", "", ""},
		{"Cursor Free / Pro", "Pro 月付", "", "cursor-pro"},
		{"Cursor Pro 激活码", "一个月", "换号器", "cursor-pro"},
		{"Gemini Pro 3个月订阅", "Antigravity二次验证教程", "", ""},
		{"Gemini Pro 3个月订阅", "3个月Gemini Pro订阅", "", "gemini-pro"},
		{"Claude速刷", "", "Claude", ""},
		{"Plus升级Pro 5x 专拍 联系客服获取差价", "", "ChatGPT菲区", ""},
		{"ChatGPT Plus 一年（老客户专拍）", "", "", "chatgpt-plus"},
		{"Google AI Pro Gemini 会员家庭组", "", "", "gemini-pro"},
		{"SuperGrok 月付订阅直充", "", "", "grok-premium"},
		{"Perplexity Pro 年付兑换码", "", "", "perplexity-pro"},
		// Explicit SKUs and titles take precedence over broader categories.
		{"ChatGPT PLUS、PRO 5X、PRO 20X 直充", "正价PRO20X", "ChatGPT", "chatgpt-pro"},
		{"ChatGPT PLUS、PRO 5X、PRO 20X 直充", "正价PLUS", "ChatGPT", "chatgpt-plus"},
		{"Claude Pro、Max 5X、Max 20X", "正价Pro", "Claude Max", "claude-pro"},
		{"Grok 一个月 plus 成品账号", "", "GROK-推特X-cursor", "grok-premium"},
		{"Claude Pro 月卡", "", "ChatGPT / Claude / Gmail独享", "claude-pro"},
		{"ChatGPT Pro100（plus升级别买这个）", "", "GPT", "chatgpt-pro"},
		{"Pro 200刀 菲律宾自助充值", "", "GPT", "chatgpt-pro"},
		{"Plus月卡", "", "Chat GPT", "chatgpt-plus"},
		{"Pro 一个月", "", "Claude", "claude-pro"},
		{"克劳德 Max 5x 正规代充", "", "", "claude-max"},
		{"X Premium+ 月卡", "", "", "grok-premium"},
		{"推特X Premium 订阅", "", "社交", "grok-premium"},
		{"edX Premium 12个月独享成品号", "edX Premium 12M", "在线网课", ""},
		{"在线网课", "edX Premium 12M", "", ""},
		{"Premium 一个月", "", "edX Premium", ""},
		{"Super Grok 三月卡 仅Grok用不了Cursor", "", "Grok / Cursor", "grok-premium"},
		{"GPT Team 5X 母号代充", "", "GPT", "chatgpt-plus"},
		{"ChatGPT 200 美刀官方充值", "", "GPT", "chatgpt-pro"},
		{"Codex Plus 正规订阅", "", "", "chatgpt-plus"},
		{"Claude Pro、Max", "20×", "Claude", "claude-max"},
		{"ChatGPT Plus 升级", "Pro 200", "GPT", "chatgpt-pro"},
		// Exclusions
		{"Disney+ 三人拼车", "", "迪士尼", ""},
		{"Netflix 4K 独享车位", "", "", ""},
		{"Claude 手机号接码短信验证", "", "", ""},
		{"OpenAI API中转 100刀额度", "", "", ""},
		{"全新未用 Gmail独享邮箱号", "", "", ""},
		{"ChatGPT Go 1 个月会员｜官网直充 埃及", "", "", ""},
		{"ChatGPT 普通白号 空号", "", "", ""},
		{"Codex 750 点数充值｜菲律宾", "", "OpenAI", ""},
		{"GPT UPI提链 · UPI提链卡密200次CDK", "", "ChatGPT", ""},
		{"Claude KYC 身份认证服务", "", "Claude", ""},
		{"Gmail邮箱美区，带2FA", "", "Gemini  | Gmail", ""},
		{"反重力自助验证 cdkey（1次）", "", "Gemini", ""},
		{"推特老号（2006-2026年注册）", "", "推特 / Grok", ""},
		{"ChatGPT 普号", "", "ChatGPT", ""},
		{"Go月卡卡密", "", "ChatGPT", ""},
		{"GPT GO 官方直充月卡", "", "GPT（pro额度全体翻倍）", ""},
		{"Claude API $100 额度（30天）", "", "Claude", ""},
		{"codex-api 1刀 PRO号池", "", "ChatGPT", ""},
		{"Gemini 学生认证", "", "Gemini", ""},
		{"Gemini AI Plus 月付", "", "Gemini", ""},
		{"Gemini 会员订阅", "Plus", "Gemini", ""},
		{"Pro 一个月", "", "Claude 和 ChatGPT", ""},
		{"普通商品", "", "Gemini Pro", ""},
		{"麦门Codex API 不限时 Plus和Pro号池", "", "ChatGPT", ""},
		{"ChatGPT Gift Card 美国区礼品卡", "", "ChatGPT", ""},
		{"ChatGPT Plus 半价资格号", "", "GPT", ""},
		{"Claude Ultra 月卡", "", "Claude", ""},
		{"Grok + Cursor Premium 联合订阅", "", "Grok", ""},
		{"X & Grok & Cursor 三合一聚合会员", "Grok Premium", "Grok", ""},
		{"Cursor 充值服务（X 订阅）", "X 订阅 Plus（含 Cursor）", "", ""},
		{"GPT 试用、YTB 预置、CAPCUT", "", "", ""},
		{"ChatGPT K12 教育版账号", "", "ChatGPT", ""},
		{"ChatGPT 学生版 4个月免费资格", "", "ChatGPT", ""},
		{"仅反代无账密 Codex Plus", "", "GPT", ""},
		{"ChatGPT Codex 官方额度直充 CDK", "250", "ChatGPT", ""},
		{"claude专用高端静态纯净ip", "一年ip", "Claude", ""},
		{"Gemini Ultra 2.5w积分", "", "Gemini", ""},
		{"GPT 注册教程", "", "GPT", ""},
		{"GPT Go1个月", "", "GPT Pro", ""},
		{"GPT订阅", "Go", "OpenAI", ""},
		{"ChatGPT Plus / Pro", "新账号（配套购买）", "ChatGPT", ""},
		{"Codex 额度充值", "250", "ChatGPT", ""},
		{"Telegram 千粉", "Codex / ChatGPT SMS Verification", "", ""},
		{"Grok 普通成品号（不是会员）", "", "Grok", ""},
		{"Grok 怎么买才靠谱？新手必读", "", "Grok", ""},
		{"Perplexity MAX 代充", "", "Perplexity", ""},
		{"ChatGPT Free 账号", "", "GPT", ""},
		{"ChatGPT 账号", "免费版", "", ""},
		{"ChatGPT Plus 注册教程", "", "GPT", ""},
		{"ChatGPT Codex 额度点 CDK", "500 额度点", "GPT", ""},
		{"GPT 0元资格号", "", "GPT", ""},
		{"Gemini 反重力全自动验证 Pro Ultra", "", "Google AI", ""},
		{"Claude门户验证", "", "Claude", ""},
		{"Claude Desktop 官方桌面版 额度兑换码", "100刀", "Claude", ""},
		{"Claude 桌面版10刀", "", "Claude", ""},
		{"Claude 桌面版100刀", "", "Claude", ""},
		{"ChatGPT Credits", "250额度", "GPT", ""},
		{"ChatGPT Codex 积分代冲", "500积分", "GPT", ""},
		{"Codex 邀请服务｜增加邀请额度｜plus pro", "", "GPT", ""},
		{"GPT/Codex 500点购买", "", "GPT", ""},
		{"Claude Pro 镜像站 月卡", "", "Claude", ""},
		{"ChatGPT Plus 尝鲜额度包 CDK", "", "GPT", ""},
		{"手搓试用plus教程", "", "GPT成品号", ""},
		{"ChatGPT Plus 一键秒充 带使用教程", "", "GPT", "chatgpt-plus"},
		{"ChatGPT Pro 10x（原5x翻倍额度）月卡", "", "GPT", "chatgpt-pro"},
		{"GPT Pro 补差升级卡（1000刀余额）", "", "GPT", ""},
		{"ChatGPT Plus 1个月 优惠码", "", "ChatGPT", ""},
		{"质保，已接马成品可用6.3｜OpenAI Team 单人独享号（账密+2FA）", "", "G Team成品账号", "chatgpt-plus"},
		{"【1228新号】已接码 精品 ChatGPT Plus", "", "GPT", "chatgpt-plus"},
		{"ChatGPT Plus 手机接码服务", "", "接码", ""},
		{"GPT PRO 官方卡充1个月", "需要plus升级pro的联系管理", "GPT", ""},
		{"Grok 全档位", "试用账号权益", "Grok", ""},
		{"Gemini Pro日区学生优惠验证自助卡密", "", "Gemini", ""},
		{"ChatGPT Plus", "半价资格号", "GPT", ""},
		{"GPT GO 自助充值", "GO-1", "GPT", ""},
		{"ChatGPT Plus 代充", "新用户", "GPT Pro / Claude", "chatgpt-plus"},
		{"Gemini Ultra 100 | Visa卡付 | 官方代充", "", "Gemini", "gemini-pro"},
		{"Google AI Ultra 旗舰订阅独享｜25000 Flow 积分｜Gemini 4", "", "", "gemini-pro"},
		{"Gemini Ultra 5x 独享｜Google AI Ultra 5x｜10,000 Flow 积分", "", "", "gemini-pro"},
		{"Gemini Ultra 5x 独享｜Google AI Ultra 5x 官方 $99.99/月｜Gemini 4 Carbon + 10,000 Flow 积分", "", "", "gemini-pro"},
		{"Gemini Ultra 5x 独享 + 10,000 Flow 积分单卖", "", "", ""},
		{"Gemini Ultra 10000 Flow 积分充值", "", "", ""},
		{"Gemini Ultra 独享 10,000 Flow 积分代充", "", "", ""},
		{"Google AI Ultra 独享", "仅 Flow 积分", "", ""},
		{"手搓Gemini SheerID验证 日区 看商品详情提认证链", "", "", ""},
		{"X 订阅 Super｜Cursor + Grok 15 倍额度", "", "", ""},
		{"Visa卡-仅用于Gemini绑卡", "", "Gemini", ""},
		{"Claude | 代注册", "", "Claude", ""},
		{"ChatGPT 代注册 | 用你邮箱注册", "", "GPT", ""},
	}
	for _, tc := range cases {
		got := ClassifyProduct(tc.title, tc.variant, tc.cat)
		if got != tc.want {
			t.Errorf("ClassifyProduct(%q, %q, %q) = %q, want %q", tc.title, tc.variant, tc.cat, got, tc.want)
		}
	}
}

func TestClassifyDelivery(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{"ChatGPT Plus 官方代充 充自己账号", DeliveryDirectRecharge},
		{"ChatGPT Team 车位 邀请进组", DeliveryTeamSeat},
		{"Claude Pro 三人车合租共享", DeliverySharedPool},
		{"ChatGPT Plus 成品号 独享", DeliveryFinishedAccount},
		{"OpenAI Plus 半成品号 带RT", DeliverySemiFinishedAccount},
		{"Perplexity Pro 年付卡密兑换码", DeliveryCardCode},
	}
	for _, tc := range cases {
		if got := ClassifyDelivery(tc.title, "", ""); got != tc.want {
			t.Errorf("ClassifyDelivery(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

func TestExtractRiskFlagsAndWarranty(t *testing.T) {
	flags := ExtractRiskFlags("ChatGPT Plus 成品号 仅首登 无售后 售出不退", "", "")
	want := map[string]bool{"无售后": true, "仅首登": true, "售出不退": true}
	if len(flags) != len(want) {
		t.Fatalf("got flags %v, want keys %v", flags, want)
	}
	for _, f := range flags {
		if !want[f] {
			t.Errorf("unexpected flag %q", f)
		}
	}
	if w := ExtractWarranty("ChatGPT Plus 代充 30天质保", "", ""); w != "30天质保" {
		t.Errorf("ExtractWarranty = %q, want 30天质保", w)
	}
}

func TestEvaluateAnomalies(t *testing.T) {
	items := []AnomalyCandidate{
		{ID: 1, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 代充", Price: 120, Currency: "CNY", InStock: true},
		{ID: 2, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 官充", Price: 130, Currency: "CNY", InStock: true},
		{ID: 3, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 直充", Price: 140, Currency: "CNY", InStock: true},
		{ID: 4, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 超级特价直充", Price: 25, Currency: "CNY", InStock: true},
		{ID: 5, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 拍差价", Price: 100, Currency: "CNY", InStock: true},
		{ID: 6, ProductSlug: "chatgpt-plus", DeliveryType: DeliveryDirectRecharge, Title: "ChatGPT Plus 占位", Price: 0.50, Currency: "CNY", InStock: true},
	}
	marks := EvaluateAnomalies(items)
	if marks[1].IsAnomaly || marks[2].IsAnomaly || marks[3].IsAnomaly {
		t.Errorf("normal offers wrongly flagged: %+v", marks)
	}
	if !marks[4].IsAnomaly {
		t.Errorf("offer #4 (¥25 vs median ¥125) should be flagged anomaly")
	}
	if !marks[5].IsAnomaly {
		t.Errorf("offer #5 (placeholder keyword) should be flagged anomaly")
	}
	if !marks[6].IsAnomaly {
		t.Errorf("offer #6 (< ¥1) should be flagged anomaly")
	}
}

func TestSanitizeDescription(t *testing.T) {
	raw := `<h2 style="color:red"><strong>商品说明：ChatGPT Plus</strong></h2><script>alert(1)</script><style>.x{}</style><p>含账密&nbsp;+&amp;&nbsp;2FA<br/>质保 30 天</p><p>第二段说明</p>`
	got := SanitizeDescription(raw)
	want := "商品说明：ChatGPT Plus\n含账密 +& 2FA\n质保 30 天\n第二段说明"
	if got != want {
		t.Fatalf("SanitizeDescription got %q, want %q", got, want)
	}
	if strings.Contains(got, "alert") || strings.Contains(got, "<") {
		t.Fatalf("unsafe HTML leaked: %q", got)
	}
	long := strings.Repeat("质保", 2500)
	trunc := SanitizeDescription(long)
	if len([]rune(trunc)) != 4000 || !strings.HasSuffix(trunc, "…") {
		t.Fatalf("expected 4000 runes with ellipsis, got %d runes", len([]rune(trunc)))
	}
}
