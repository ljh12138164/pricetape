package db

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Run with PRICETAPE_TEST_DATABASE_URL set to a test PostgreSQL instance.
// All tables are session-local, including when a check constraint forces a rollback.
func temporaryStore(t *testing.T) (*Store, func(string)) {
	t.Helper()
	dsn := os.Getenv("PRICETAPE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PRICETAPE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["search_path"] = "pg_temp"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := &Store{pool: pool}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	ddl, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(strings.ReplaceAll(string(ddl), "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE"))
	return repo, exec
}

func TestPostgresExpiryRetriesAfterAnomalyFailure(t *testing.T) {
	ctx := t.Context()
	repo, exec := temporaryStore(t)
	pool := repo.pool
	exec(`INSERT INTO products (slug,brand,display_name) VALUES ('p','brand','product');
		  INSERT INTO shops (token,name,platform,base_url,consecutive_fails) VALUES
		    ('down','down','merchant-json','https://down.example',2),
		    ('up','up','merchant-json','https://up.example',0);
		  INSERT INTO offers (shop_token,source_key,product_slug,delivery_type,title,price,in_stock,source_url,last_observed_at)
		  SELECT shop,sku,'p','direct','item',price,true,'https://shop.example',NOW()-INTERVAL '3 hours'
		  FROM (VALUES ('down','a',30),('up','b',30),('up','c',100),('up','d',100)) v(shop,sku,price);
		  ALTER TABLE offers ADD CONSTRAINT reject_mark CHECK (NOT is_anomaly)`)
	retry := time.Now().Add(time.Hour).Truncate(time.Second)
	if _, err := repo.RecordShopFailure(ctx, "down", "timeout", retry, 1); err == nil {
		t.Fatal("expected anomaly write to fail")
	}
	check := func(count int, minimum float64) {
		t.Helper()
		var fails int
		var next time.Time
		if err := pool.QueryRow(ctx, `SELECT consecutive_fails,next_collect_at FROM shops WHERE token='down'`).Scan(&fails, &next); err != nil {
			t.Fatal(err)
		}
		if fails != 3 || !next.Equal(retry) {
			t.Fatalf("lost cooldown: failures=%d next=%v", fails, next)
		}
		p, err := repo.ListProducts(ctx)
		if err != nil || len(p) != 1 || p[0].OfferCount != count || p[0].LowestPriceCNY == nil || *p[0].LowestPriceCNY != minimum {
			t.Fatalf("expected %d offers and minimum %v, got %+v err=%v", count, minimum, p, err)
		}
	}
	check(4, 30)
	exec("ALTER TABLE offers DROP CONSTRAINT reject_mark")
	if err := repo.ExpireStaleOffers(ctx); err != nil {
		t.Fatal(err)
	}
	check(3, 100)
}

func TestPostgresPriceOrderBreaksTiesBeforeLimit(t *testing.T) {
	repo, exec := temporaryStore(t)
	exec(`INSERT INTO products (slug,brand,display_name) VALUES ('p','brand','product');
		  INSERT INTO shops (token,name,platform,base_url) VALUES ('s','shop','merchant-json','https://shop.example');
		  INSERT INTO offers (id,shop_token,source_key,product_slug,delivery_type,title,price,in_stock,source_url,last_observed_at)
		  SELECT id,'s',id::text,'p','direct','item',price,true,'https://shop.example',NOW()-age
		  FROM (VALUES (1518,38.88,INTERVAL '1 hour'),(1,48,INTERVAL '1 hour')) v(id,price,age)
		  UNION ALL
		  SELECT id,'s',id::text,'p','direct','item',48,true,'https://shop.example',NOW()
		  FROM generate_series(770,739,-1) AS id`)
	rows, err := repo.ListProductOffers(t.Context(), OfferFilter{ProductSlug: "p", InStockOnly: true, Limit: 30})
	if err != nil || len(rows) != 30 || rows[0].ID != 1518 {
		t.Fatalf("expected 30 offers with cheapest first, got %d, err=%v", len(rows), err)
	}
	for i, row := range rows[1:] {
		if row.ID != int64(739+i) {
			t.Fatalf("row %d has ID %d, want %d", i+2, row.ID, 739+i)
		}
	}
}
