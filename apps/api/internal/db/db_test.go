package db

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/domain"
)

func TestDetectChangeEvent(t *testing.T) {
	cases := []struct {
		name               string
		oldPrice, newPrice float64
		oldCur, newCur     string
		oldStock, newStock bool
		want               string
	}{
		{"unchanged", 99, 99, "CNY", "CNY", true, true, ""},
		{"tiny float noise", 99.00, 99.002, "CNY", "CNY", true, true, ""},
		{"price drop", 120, 99, "CNY", "CNY", true, true, "price_drop"},
		{"price up", 99, 120, "CNY", "CNY", true, true, "price_up"},
		{"restock beats price up", 99, 120, "CNY", "CNY", false, true, "restock"},
		{"out of stock", 99, 99, "CNY", "CNY", true, false, "out_of_stock"},
		{"currency switch never emits false price_drop", 120, 20, "CNY", "USD", true, true, "observed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectChangeEvent(tc.oldPrice, tc.newPrice, tc.oldCur, tc.newCur, tc.oldStock, tc.newStock)
			if got != tc.want {
				t.Errorf("detectChangeEvent() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInitialMigrationHasRequiredTables(t *testing.T) {
	raw, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatalf("read 001_init.sql: %v", err)
	}
	sqlText := string(raw)
	for _, table := range []string{"products", "shops", "offers", "offer_history", "collect_runs"} {
		if !strings.Contains(sqlText, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Errorf("001_init.sql missing table %q", table)
		}
	}
}

func TestMemStoreEndToEndFlow(t *testing.T) {
	ctx := context.Background()
	repo, err := Open(ctx, "memory")
	if err != nil {
		t.Fatalf("Open(memory) err: %v", err)
	}
	defer repo.Close()

	cat := config.CatalogFile{
		Products: []config.ProductSeed{{Slug: "chatgpt-plus", Brand: "OpenAI", DisplayName: "ChatGPT Plus", OfficialPriceUSD: 20, OfficialPeriod: "month", SortOrder: 10}},
		Sources:  []config.SourceSeed{{Token: "shop-a", Name: "测试铺", Platform: "dujiao-next", BaseURL: "https://example.com", Tier: domain.TierHot, Verifiable: true, Enabled: true}},
	}
	if err := repo.SyncCatalog(ctx, cat); err != nil {
		t.Fatalf("SyncCatalog err: %v", err)
	}
	due, err := repo.ListDueShops(ctx, false)
	if err != nil || len(due) != 1 {
		t.Fatalf("ListDueShops got %d err=%v", len(due), err)
	}
	stock := 5
	out, err := repo.UpsertShopOffers(ctx, due[0], "", 1, []UpsertOfferInput{{
		SourceKey: "k1", VerifyRef: "gpt-plus", ProductSlug: "chatgpt-plus",
		DeliveryType: domain.DeliveryDirectRecharge, Title: "ChatGPT Plus 代充",
		Price: 120, Currency: "CNY", StockCount: &stock, InStock: true, SourceURL: "https://example.com/products/gpt-plus",
	}}, func(anyInStock, anyChanged bool) (string, time.Time) {
		return domain.TierHot, time.Now().Add(5 * time.Minute)
	}, 10)
	if err != nil || out.OffersUpserted != 1 {
		t.Fatalf("UpsertShopOffers got %+v err=%v", out, err)
	}

	offers, err := repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "chatgpt-plus", InStockOnly: true})
	if err != nil || len(offers) != 1 || offers[0].Price != 120 {
		t.Fatalf("ListProductOffers got %+v err=%v", offers, err)
	}
	if rawJSON, err := json.Marshal(offers[0]); err != nil || strings.Contains(string(rawJSON), `"risk_flags":null`) {
		t.Fatalf("risk_flags must marshal as [], got: %s (err=%v)", string(rawJSON), err)
	}

	newStock := 3
	updated, changed, err := repo.ApplyVerifiedItem(ctx, offers[0].ID, 110, &newStock, true)
	if err != nil || !changed || updated.Price != 110 || *updated.StockCount != 3 {
		t.Fatalf("ApplyVerifiedItem got %+v changed=%v err=%v", updated, changed, err)
	}

	hist, err := repo.GetOfferHistory(ctx, offers[0].ID, 30)
	if err != nil || len(hist) != 2 || hist[1].EventType != "price_drop" {
		t.Fatalf("GetOfferHistory got %+v err=%v", hist, err)
	}
	events, err := repo.ListRecentFeedEvents(ctx, 10)
	if err != nil || len(events) != 1 || events[0].EventType != "price_drop" {
		t.Fatalf("ListRecentFeedEvents got %+v err=%v", events, err)
	}
}

func TestOfferCursorReadsBeyond200(t *testing.T) {
	repo := NewMemStore()
	ctx := context.Background()
	shop := domain.Shop{Token: "test"}
	inputs := make([]UpsertOfferInput, 203)
	for i := range inputs {
		inputs[i] = UpsertOfferInput{
			SourceKey: strconv.Itoa(i), ProductSlug: "chatgpt-pro",
			Currency: "CNY", Price: 600, InStock: i != 1,
		}
	}
	if _, err := repo.UpsertShopOffers(ctx, shop, "", len(inputs), inputs, func(bool, bool) (string, time.Time) {
		return domain.TierWarm, time.Now()
	}, 1); err != nil {
		t.Fatal(err)
	}
	var cursor int64
	filter := OfferFilter{ProductSlug: "chatgpt-pro", InStockOnly: true, Limit: 200, AfterID: &cursor}
	for _, count := range []int{200, 2, 0} {
		page, err := repo.ListProductOffers(ctx, filter)
		if err != nil || len(page) != count {
			t.Fatalf("after %d got %d offers, want %d: %v", cursor, len(page), count, err)
		}
		for _, offer := range page {
			if offer.ID <= cursor || !offer.InStock {
				t.Fatalf("unexpected offer %d after %d", offer.ID, cursor)
			}
			cursor = offer.ID
		}
	}
	zero := int64(0)
	if all, err := repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "chatgpt-pro", InStockOnly: true, Limit: 500, AfterID: &zero}); err != nil || len(all) != 202 {
		t.Fatalf("limit=500 got %d offers, want 202: %v", len(all), err)
	}
}

func TestReclassificationRefreshesBothPriceGroups(t *testing.T) {
	repo := NewMemStore()
	shop := domain.Shop{Token: "test"}
	input := UpsertOfferInput{SourceKey: "1", ProductSlug: "chatgpt-plus", Currency: "CNY", Price: 610, InStock: true}
	schedule := func(bool, bool) (string, time.Time) { return domain.TierWarm, time.Now() }
	save := func() ShopSyncOutcome {
		out, err := repo.UpsertShopOffers(context.Background(), shop, "", 1, []UpsertOfferInput{input}, schedule, 1)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	save()
	input.ProductSlug = "chatgpt-pro"
	if got := save().AffectedProducts; len(got) != 2 {
		t.Fatalf("need to recompute both Plus and Pro medians, got %v", got)
	}
}

func TestDisabledShopOffersExcludedAndDeactivated(t *testing.T) {
	ctx := context.Background()
	repo := NewMemStore()
	cat := config.CatalogFile{
		Products: []config.ProductSeed{{Slug: "claude-max", Brand: "Anthropic", DisplayName: "Claude Max", OfficialPriceUSD: 100, OfficialPeriod: "month", SortOrder: 40}},
		Sources: []config.SourceSeed{
			{Token: "dead-shop", Name: "Dead", Platform: "acg-faka", BaseURL: "https://dead.example", Tier: domain.TierWarm, Enabled: true},
			{Token: "live-shop", Name: "Live", Platform: "acg-faka", BaseURL: "https://live.example", Tier: domain.TierWarm, Enabled: true},
		},
	}
	if err := repo.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	schedule := func(bool, bool) (string, time.Time) { return domain.TierWarm, time.Now().Add(15 * time.Minute) }
	if _, err := repo.UpsertShopOffers(ctx, domain.Shop{Token: "dead-shop"}, "", 1, []UpsertOfferInput{{
		SourceKey: "d1", ProductSlug: "claude-max", DeliveryType: domain.DeliveryDirectRecharge,
		Title: "Claude Max 5X", Price: 720, Currency: "CNY", InStock: true, SourceURL: "https://dead.example/1",
	}}, schedule, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpsertShopOffers(ctx, domain.Shop{Token: "live-shop"}, "", 1, []UpsertOfferInput{{
		SourceKey: "l1", ProductSlug: "claude-max", DeliveryType: domain.DeliveryDirectRecharge,
		Title: "Claude Max 5X", Price: 730, Currency: "CNY", InStock: true, SourceURL: "https://live.example/1",
	}}, schedule, 10); err != nil {
		t.Fatal(err)
	}

	// Disabling dead-shop in catalog must deactivate its offers and update product lowest price immediately.
	cat.Sources[0].Enabled = false
	if err := repo.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	prods, err := repo.ListProducts(ctx)
	if err != nil || len(prods) != 1 || prods[0].LowestPriceCNY == nil || *prods[0].LowestPriceCNY != 730 {
		t.Fatalf("expected lowest price 730 after disabling dead-shop, got %+v err=%v", prods, err)
	}
	offers, err := repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "claude-max", InStockOnly: true})
	if err != nil || len(offers) != 1 || offers[0].ShopToken != "live-shop" {
		t.Fatalf("expected only live-shop offer, got %+v err=%v", offers, err)
	}
}

func TestRecordShopFailurePreservesLastCollectedAndDeactivatesStaleOffers(t *testing.T) {
	ctx := context.Background()
	repo := NewMemStore()
	cat := config.CatalogFile{
		Products: []config.ProductSeed{{Slug: "claude-max", Brand: "Anthropic", DisplayName: "Claude Max", OfficialPriceUSD: 100, OfficialPeriod: "month", SortOrder: 40}},
		Sources:  []config.SourceSeed{{Token: "flaky", Name: "Flaky", Platform: "acg-faka", BaseURL: "https://flaky.example", Tier: domain.TierWarm, Enabled: true}},
	}
	if err := repo.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	schedule := func(bool, bool) (string, time.Time) { return domain.TierWarm, time.Now().Add(15 * time.Minute) }
	if _, err := repo.UpsertShopOffers(ctx, domain.Shop{Token: "flaky"}, "", 1, []UpsertOfferInput{{
		SourceKey: "f1", ProductSlug: "claude-max", DeliveryType: domain.DeliveryDirectRecharge,
		Title: "Claude Max 5X", Price: 720, Currency: "CNY", InStock: true, SourceURL: "https://flaky.example/1",
	}}, schedule, 10); err != nil {
		t.Fatal(err)
	}
	okAt := *repo.shops["flaky"].LastCollectedAt

	// Make offer older than grace window and verify failures 1..2 keep it active, failure 3 deactivates it.
	staleTime := time.Now().Add(-(StaleOfferGrace + 5*time.Minute))
	for _, rec := range repo.offers {
		rec.offer.LastObservedAt = staleTime
	}
	for i := 1; i < StaleFailureThreshold; i++ {
		affected, err := repo.RecordShopFailure(ctx, "flaky", "timeout", time.Now().Add(5*time.Minute), 100)
		if err != nil || len(affected) != 0 {
			t.Fatalf("failure %d should not deactivate yet: affected=%v err=%v", i, affected, err)
		}
		if got := repo.shops["flaky"].LastCollectedAt; got == nil || !got.Equal(okAt) {
			t.Fatalf("RecordShopFailure overwrote LastCollectedAt: got %v want %v", got, okAt)
		}
	}
	affected, err := repo.RecordShopFailure(ctx, "flaky", "timeout", time.Now().Add(20*time.Minute), 100)
	if err != nil || len(affected) != 1 || affected[0] != "claude-max" {
		t.Fatalf("failure %d should deactivate stale claude-max offer: affected=%v err=%v", StaleFailureThreshold, affected, err)
	}
	offers, err := repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "claude-max", InStockOnly: true})
	if err != nil || len(offers) != 0 {
		t.Fatalf("expected 0 active offers after stale deactivation, got %d err=%v", len(offers), err)
	}

	// A fresh offer (within grace window) must survive repeated failures without premature deactivation.
	if _, err := repo.UpsertShopOffers(ctx, domain.Shop{Token: "flaky"}, "", 1, []UpsertOfferInput{{
		SourceKey: "f1", ProductSlug: "claude-max", DeliveryType: domain.DeliveryDirectRecharge,
		Title: "Claude Max 5X", Price: 725, Currency: "CNY", InStock: true, SourceURL: "https://flaky.example/1",
	}}, schedule, 10); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= StaleFailureThreshold; i++ {
		affected, err := repo.RecordShopFailure(ctx, "flaky", "timeout", time.Now().Add(5*time.Minute), 100)
		if err != nil || len(affected) != 0 {
			t.Fatalf("fresh offer must not be deactivated on failure %d: affected=%v err=%v", i, affected, err)
		}
	}
	offers, err = repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "claude-max", InStockOnly: true})
	if err != nil || len(offers) != 1 || offers[0].Price != 725 {
		t.Fatalf("expected reactivated fresh offer to stay active, got %+v err=%v", offers, err)
	}
}

func TestExpiryDuringBackoffRecomputesMedianAndKeepsVerifiedOffers(t *testing.T) {
	ctx := context.Background()
	repo := NewMemStore()
	if err := repo.SyncCatalog(ctx, config.CatalogFile{
		Products: []config.ProductSeed{{Slug: "claude-max"}},
		Sources:  []config.SourceSeed{{Token: "down", Enabled: true}, {Token: "up", Enabled: true}},
	}); err != nil {
		t.Fatal(err)
	}
	retry := time.Now().Add(4 * time.Hour)
	schedule := func(bool, bool) (string, time.Time) { return domain.TierWarm, retry }
	for token, prices := range map[string][]float64{"down": {30, 100}, "up": {30, 100}} {
		var inputs []UpsertOfferInput
		for i, price := range prices {
			inputs = append(inputs, UpsertOfferInput{
				SourceKey: strconv.Itoa(i), ProductSlug: "claude-max", DeliveryType: domain.DeliveryDirectRecharge,
				Price: price, Currency: "CNY", InStock: true,
			})
		}
		if _, err := repo.UpsertShopOffers(ctx, domain.Shop{Token: token}, "", len(inputs), inputs, schedule, 1); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < StaleFailureThreshold; i++ {
		if _, err := repo.RecordShopFailure(ctx, "down", "timeout", retry, 1); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	for _, rec := range repo.offers {
		rec.offer.LastObservedAt = now.Add(-StaleOfferGrace - time.Minute)
		if rec.offer.ShopToken == "down" && rec.offer.Price == 100 {
			rec.offer.LastVerifiedAt = &now
		}
	}
	if err := repo.ExpireStaleOffers(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ListProducts(ctx)
	if err != nil || len(got) != 1 || got[0].LowestPriceCNY == nil || *got[0].LowestPriceCNY != 100 || got[0].AnomalyCount != 1 {
		t.Fatalf("expected one low outlier after 30,30,100,100 became 30,100,100: %+v err=%v", got, err)
	}
	if shop := repo.shops["down"]; shop.ConsecutiveFails != StaleFailureThreshold || !shop.NextCollectAt.Equal(retry) {
		t.Fatalf("expiry changed upstream backoff: %+v", shop)
	}
	all, err := repo.ListProductOffers(ctx, OfferFilter{ProductSlug: "claude-max", IncludeAnomaly: true})
	if err != nil || len(all) != 3 {
		t.Fatalf("verification and healthy shops must survive: %+v err=%v", all, err)
	}
}

func TestPriceOrderBreaksTiesByID(t *testing.T) {
	a := domain.Offer{ID: 739, Price: 48, Currency: "CNY", LastObservedAt: time.Now()}
	b := a
	b.ID = 740
	if !compareOfferPrice(a, b, false) || compareOfferPrice(b, a, false) {
		t.Fatal("equal prices and observation times must use ascending ID")
	}
	b.LastObservedAt = a.LastObservedAt.Add(time.Minute)
	if !compareOfferPrice(b, a, false) {
		t.Fatal("a newer quote must still come first")
	}
}
