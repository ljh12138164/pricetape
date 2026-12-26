package domain

import "testing"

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
		{"Google AI Pro Gemini 会员家庭组", "", "", "gemini-pro"},
		{"SuperGrok 月付订阅直充", "", "", "grok-premium"},
		{"Perplexity Pro 年付兑换码", "", "", "perplexity-pro"},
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
