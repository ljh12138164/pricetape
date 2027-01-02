package domain

import "testing"

func TestInferBillingMonthsAndEnrich(t *testing.T) {
	cases := []struct {
		title   string
		variant string
		wantOk  bool
		wantMo  float64
		wantLbl string
	}{
		{"ChatGPT Plus 独享成品号 月卡", "", true, 1.0, "月付"},
		{"ChatGPT Plus 独享成品号 质保30天", "", false, 0, ""},
		{"Claude Pro 季卡 3个月 质保30天", "", true, 3.0, "季付"},
		{"Perplexity Pro 年付 兑换码", "", true, 12.0, "年付"},
		{"Cursor Pro 周卡 7天体验", "", true, 0.25, "周付"},
		{"GPT Plus 月卡/年卡 自选", "", false, 0, ""},
		{"GPT Plus 1-3个月", "", false, 0, ""},
		{"Gemini AI Pro 2026年1月现货 半年", "", true, 6.0, "半年付"},
	}
	for _, tc := range cases {
		mo, lbl, ok := InferBillingMonths(tc.title, tc.variant)
		if ok != tc.wantOk || mo != tc.wantMo || lbl != tc.wantLbl {
			t.Errorf("InferBillingMonths(%q, %q) = (%v, %q, %v); want (%v, %q, %v)",
				tc.title, tc.variant, mo, lbl, ok, tc.wantMo, tc.wantLbl, tc.wantOk)
		}
	}

	of := Offer{Title: "Perplexity Pro 年卡", Price: 240, Currency: "CNY", InStock: true}
	EnrichOfferBilling(&of)
	if of.MonthlyPriceCNY == nil || *of.MonthlyPriceCNY != 20.0 {
		t.Fatalf("expected MonthlyPriceCNY=20.0, got %v", of.MonthlyPriceCNY)
	}

	// Single sample should NOT flag all-time low
	low := 240.0
	ApplyHistoryStats(&of, &low, &low, 1)
	if of.IsAllTimeLow || of.Is30dLow {
		t.Fatalf("expected no low badge on 1 sample")
	}

	// Two samples at historic low SHOULD flag both
	ApplyHistoryStats(&of, &low, &low, 2)
	if !of.IsAllTimeLow || !of.Is30dLow || of.PctAboveLow == nil || *of.PctAboveLow != 0 {
		t.Fatalf("expected all-time low & 30d low badges on 2 samples, got %+v", of)
	}

	// Price above low computes premium %
	of2 := Offer{Title: "ChatGPT Plus 月卡", Price: 110, Currency: "CNY", InStock: true}
	low2 := 100.0
	ApplyHistoryStats(&of2, &low2, &low2, 5)
	if of2.IsAllTimeLow || of2.PctAboveLow == nil || *of2.PctAboveLow != 10.0 {
		t.Fatalf("expected PctAboveLow=10.0, got %+v", of2)
	}
}
