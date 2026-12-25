package db

import (
	"os"
	"strings"
	"testing"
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
