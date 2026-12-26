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
