package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/connectors"
	"pricetape/internal/db"
	"pricetape/internal/domain"
)

func TestCollectReportsDistinctMatchedOffers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `[
			{"id":"1","name":"Claude Pro","price":120,"stock":2,"url":"https://shop.example/1"},
			{"id":"1","name":"Claude Pro","price":120,"stock":2,"url":"https://shop.example/1"},
			{"id":"2","name":"Claude Max","price":620,"stock":0,"url":"https://shop.example/2"},
			{"id":"3","name":"Claude Pro","price":0,"url":"https://shop.example/3"},
			{"id":"4","name":"邮件服务","price":10,"url":"https://shop.example/4"}
		]`)
	}))
	defer srv.Close()
	store := db.NewMemStore()
	ctx := context.Background()
	if err := store.SyncCatalog(ctx, config.CatalogFile{
		Sources: []config.SourceSeed{{Token: "test", Enabled: true, Platform: "merchant-json", BaseURL: srv.URL}},
	}); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	s := New(store, reg, Options{}, slog.New(slog.NewJSONHandler(&logs, nil)))
	if ok, failed := s.RunAllOnce(ctx); ok != 1 || failed != 0 {
		t.Fatalf("collect ok=%d failed=%d: %s", ok, failed, &logs)
	}
	var result map[string]any
	if err := json.NewDecoder(&logs).Decode(&result); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]float64{
		"raw": 5, "matched": 2, "in_stock": 1, "invalid_price": 1,
		"unmatched": 1, "duplicate": 1, "match_pct": 40,
	} {
		if result[field] != want {
			t.Errorf("%s = %v, want %v", field, result[field], want)
		}
	}
}

func TestEmptyCatalogBacksOffAndKeepsFreshOffer(t *testing.T) {
	body := `[{"id":"1","name":"Claude Max","price":720,"stock":3,"url":"https://shop.example/1"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))
	defer srv.Close()

	ctx := context.Background()
	store := db.NewMemStore()
	if err := store.SyncCatalog(ctx, config.CatalogFile{
		Sources: []config.SourceSeed{{Token: "test", Enabled: true, Platform: "merchant-json", BaseURL: srv.URL}},
	}); err != nil {
		t.Fatal(err)
	}
	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	s := New(store, reg, Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if ok, failed := s.RunAllOnce(ctx); ok != 1 || failed != 0 {
		t.Fatalf("seed pass ok=%d failed=%d", ok, failed)
	}

	body = "[]"
	if ok, failed := s.RunAllOnce(ctx); ok != 0 || failed != 1 {
		t.Fatalf("empty pass ok=%d failed=%d", ok, failed)
	}
	if ok, failed := s.RunAllOnce(ctx); ok != 0 || failed != 0 {
		t.Fatalf("empty catalog was retried during cooldown: ok=%d failed=%d", ok, failed)
	}
	offers, err := store.ListProductOffers(ctx, db.OfferFilter{ProductSlug: "claude-max", InStockOnly: true})
	if err != nil || len(offers) != 1 {
		t.Fatalf("fresh offers=%d err=%v", len(offers), err)
	}
}

func TestManualCollectionRespectsFailureBackoff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	ctx := context.Background()
	store := db.NewMemStore()
	if err := store.SyncCatalog(ctx, config.CatalogFile{Sources: []config.SourceSeed{
		{Token: "a", Enabled: true, Platform: "merchant-json", BaseURL: srv.URL},
		{Token: "b", Enabled: true, Platform: "unknown", BaseURL: srv.URL},
	}}); err != nil {
		t.Fatal(err)
	}
	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	s := New(store, reg, Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if ok, failed := s.RunAllOnce(ctx); ok != 0 || failed != 2 {
		t.Errorf("first pass ok=%d failed=%d, want 0, 2", ok, failed)
	}
	if ok, failed := s.RunAllOnce(ctx); ok != 0 || failed != 0 {
		t.Errorf("retried during cooldown: ok=%d failed=%d", ok, failed)
	}
}

func TestSchedulerFailurePreservesOfferWithinGrace(t *testing.T) {
	failNow := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failNow {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `[{"id":"1","name":"Claude Max 5X","price":720,"stock":3,"url":"https://shop.example/1"}]`)
	}))
	defer srv.Close()

	ctx := context.Background()
	store := db.NewMemStore()
	if err := store.SyncCatalog(ctx, config.CatalogFile{
		Products: []config.ProductSeed{{Slug: "claude-max", Brand: "Anthropic", DisplayName: "Claude Max", OfficialPriceUSD: 100, OfficialPeriod: "month"}},
		Sources:  []config.SourceSeed{{Token: "s1", Enabled: true, Platform: "merchant-json", BaseURL: srv.URL}},
	}); err != nil {
		t.Fatal(err)
	}
	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	s := New(store, reg, Options{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if ok, failed := s.RunAllOnce(ctx); ok != 1 || failed != 0 {
		t.Fatalf("seed pass ok=%d failed=%d", ok, failed)
	}

	// Fail a third time before the grace window ends.
	failNow = true
	for i := 0; i < db.StaleFailureThreshold-1; i++ {
		if _, err := store.RecordShopFailure(ctx, "s1", "http 403", time.Now().Add(-time.Minute), 10); err != nil {
			t.Fatal(err)
		}
	}
	if ok, failed := s.RunAllOnce(ctx); ok != 0 || failed != 1 {
		t.Fatalf("failure pass ok=%d failed=%d, want 0, 1", ok, failed)
	}
	// Fresh offer within grace window remains visible; stale deactivation itself is verified in db_test.
	offers, err := store.ListProductOffers(ctx, db.OfferFilter{ProductSlug: "claude-max", InStockOnly: true})
	if err != nil || len(offers) != 1 {
		t.Fatalf("expected fresh offer to remain active within grace window, got %d err=%v", len(offers), err)
	}
}

func TestNextTier(t *testing.T) {
	now := time.Now()
	stale := now.Add(-73 * time.Hour)
	fresh := now.Add(-10 * time.Hour)

	if got := NextTier(domain.TierHot, true, false, &stale, now); got != domain.TierHot {
		t.Errorf("in-stock hot shop should stay hot, got %q", got)
	}
	if got := NextTier(domain.TierHot, false, true, &stale, now); got != domain.TierHot {
		t.Errorf("hot shop that just sold out (anyChanged=true) must not immediately demote, got %q", got)
	}
	if got := NextTier(domain.TierHot, false, false, &stale, now); got != domain.TierCold {
		t.Errorf("73h inactive out-of-stock shop should demote to cold, got %q", got)
	}
	if got := NextTier(domain.TierWarm, false, false, &fresh, now); got != domain.TierWarm {
		t.Errorf("recent out-of-stock shop should stay warm, got %q", got)
	}
	if got := NextTier(domain.TierCold, true, true, &stale, now); got != domain.TierWarm {
		t.Errorf("restocked cold shop should promote to warm, got %q", got)
	}
}

func TestNextFailureCollectAt(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	d1 := NextFailureCollectAt(now, 1, false).Sub(now)
	d2 := NextFailureCollectAt(now, 2, false).Sub(now)
	waf1 := NextFailureCollectAt(now, 1, true).Sub(now)
	capD := NextFailureCollectAt(now, 20, true).Sub(now)

	if d1 != 5*time.Minute || d2 != 10*time.Minute {
		t.Errorf("unexpected normal backoff: d1=%v d2=%v", d1, d2)
	}
	if waf1 != 30*time.Minute {
		t.Errorf("expected WAF base backoff 30m, got %v", waf1)
	}
	if capD != maxBackoff {
		t.Errorf("expected backoff cap %v, got %v", maxBackoff, capD)
	}
}

type flakyShop struct {
	connectors.Connector
	err       error
	connected bool
	calls     int
}

func (s *flakyShop) FetchShop(ctx context.Context, _ string) (string, []connectors.RawItem, error) {
	s.calls++
	if s.connected {
		httptrace.ContextClientTrace(ctx).GotConn(httptrace.GotConnInfo{})
	}
	if s.calls == 1 {
		return "", nil, s.err
	}
	return "test", []connectors.RawItem{{SourceKey: "plus"}}, nil
}

func TestRetryOnlyBeforeFirstHTTPConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		now := time.Now()
		dns := &net.DNSError{IsNotFound: true, Err: "no such host"}
		dial := &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
		tlsTimeout := fmt.Errorf("%w: %w", connectors.ErrTLSHandshake, &net.DNSError{IsTimeout: true, Err: "TLS handshake timeout"})
		for _, tc := range []struct {
			err       error
			connected bool
			want      int
		}{
			{&url.Error{Op: "Get", Err: dns}, false, 2},
			{dial, false, 2},
			{&net.OpError{Op: "dial", Err: syscall.ENETUNREACH}, false, 2},
			{tlsTimeout, false, 2},
			{tlsTimeout, true, 1},
			{dns, true, 1}, {dial, true, 1},
			{connectors.ErrWAFOrRateLimited, true, 1}, {connectors.ErrTLSHandshake, false, 1},
			{connectors.ErrNonPublicURL, false, 1}, {context.DeadlineExceeded, true, 1},
		} {
			s := &flakyShop{err: tc.err, connected: tc.connected}
			sh := domain.Shop{LastCollectedAt: &now}
			_, items, err := fetchShop(context.Background(), s, sh)
			if s.calls != tc.want || (tc.want == 2 && (err != nil || len(items) != 1)) || (tc.want == 1 && err != tc.err) {
				t.Errorf("%v connected=%t calls=%d err=%v", tc.err, tc.connected, s.calls, err)
			}
		}
		s := &flakyShop{err: dns}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _, err := fetchShop(ctx, s, domain.Shop{LastCollectedAt: &now})
		if s.calls != 1 || err == nil {
			t.Fatalf("retried past deadline: calls=%d err=%v", s.calls, err)
		}
	})
}
