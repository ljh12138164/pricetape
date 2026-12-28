package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/connectors"
)

func TestConfiguredSources(t *testing.T) {
	t.Setenv("SOURCES_CONFIG", "../../config/sources.yaml")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	reg := connectors.NewRegistry(connectors.NewDirectClient(time.Second))
	tokens, urls := map[string]bool{}, map[string]bool{}
	for _, src := range cfg.Catalog.Sources {
		if src.Token == "" || tokens[src.Token] || urls[src.BaseURL] {
			t.Errorf("empty token or duplicate source: %q", src.Token)
		}
		tokens[src.Token], urls[src.BaseURL] = true, true
		base, err := connectors.ValidatePublicURL(src.BaseURL)
		if err != nil {
			t.Errorf("%s: %v", src.Token, err)
			continue
		}
		for _, path := range src.ProductPaths {
			page := base.Scheme + "://" + base.Host + path
			if src.Platform != "schema-org" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") ||
				strings.ContainsAny(path, "?#\\") || strings.Contains(path, "..") || urls[page] {
				t.Errorf("%s: invalid or duplicate product path %q", src.Token, path)
			}
			urls[page] = true
		}
		if _, ok := reg.Get(src.Platform); src.Enabled && !ok {
			t.Errorf("%s: unsupported platform %q", src.Token, src.Platform)
		}
	}
}

func TestCheckSourcesFiltersAndBacksOff(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/challenge":
			w.WriteHeader(http.StatusForbidden)
		case "/other":
			io.WriteString(w, "<h1>Unrelated</h1>")
		case "/product":
			io.WriteString(w, `<script type="application/ld+json">{"@type":"Product","name":"Claude Pro","offers":{"price":120,"priceCurrency":"CNY","availability":"https://schema.org/InStock"}}</script>`)
		}
	}))
	defer srv.Close()
	reg := connectors.NewRegistry(connectors.NewTestClient(srv.Client()))
	drafts := []config.SourceSeed{
		{Token: "a", Name: "a.example", Platform: "schema-org", BaseURL: srv.URL + "/challenge"},
		{Token: "b", Name: "b.example", Platform: "schema-org", BaseURL: srv.URL + "/other"},
		{Token: "c", Name: "c.example", Platform: "schema-org", BaseURL: srv.URL + "/product"},
	}
	state := make(retryState)
	var log strings.Builder
	now := time.Now()
	got := checkSources(context.Background(), reg, drafts, state, &log)
	if len(got) != 1 || got[0].Token != "c" || got[0].Enabled || calls != 3 {
		t.Fatalf("got %+v after %d requests", got, calls)
	}
	if !strings.Contains(log.String(), "reason=challenge_or_rate_limit") || state["a.example"].Next.Before(now.Add(30*time.Minute)) {
		t.Fatalf("missing challenge diagnostics or backoff: %s", log.String())
	}
	if !strings.Contains(log.String(), "c.example raw=1 matched=1 in_stock=1 match_pct=100.00") {
		t.Fatalf("missing collection metrics: %s", log.String())
	}
	checkSources(context.Background(), reg, drafts[:1], state, io.Discard)
	if calls != 3 {
		t.Error("blocked origin was retried during backoff")
	}
}

func TestDiscoverStopsOnChallenge(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	_, err := discoverSources(context.Background(), connectors.NewTestClient(srv.Client()), srv.URL+"/shops.md", nil)
	if !errors.Is(err, connectors.ErrWAFOrRateLimited) || calls != 1 {
		t.Fatalf("got err=%v after %d requests", err, calls)
	}
}

func TestDiscoverMarkdownOnlyUsesPublicProductLinks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		io.WriteString(w, `| Claude Pro | [同款规格](<https://compare.example/products/abc>) · [商品原页](<https://alpha.example/item/46>) |
| Gemini Pro | [商品原页](<https://alpha.example/item/50>) |
| ChatGPT Plus | [商品原页](<https://beta.example/products/plus-1?aff=abc>) |
| ChatGPT Pro | [商品原页](<https://known.example/item/1>) |
| ChatGPT Plus | [商品原页](<https://internal.example:8080/item/1>) |
| ChatGPT Plus | [商品原页](<https://other.example/item/abc>) |
| Netflix | [商品原页](<https://video.example/item/10>) |`)
	}))
	defer srv.Close()
	known := []config.SourceSeed{{BaseURL: "https://known.example/products/plus"}}
	got, err := discoverSources(context.Background(), connectors.NewTestClient(srv.Client()), srv.URL+"/shops.md", known)
	if err != nil || len(got) != 2 || got[0].Platform != "acg-faka" || got[0].Name != "alpha.example" ||
		got[1].Platform != "dujiao-next" || got[1].BaseURL != "https://beta.example" {
		t.Fatalf("unexpected Markdown candidates: %+v, %v", got, err)
	}
}

func TestDiscoverSharedMultiShopHosts(t *testing.T) {
	known := []config.SourceSeed{
		{BaseURL: "https://wzyp.cn/shop/KNOWN1"},
		{BaseURL: "https://catfk.com/shop/lufei"},
	}
	seeds := strings.Join([]string{
		"# comment",
		"https://wzyp.cn/shop/KNOWN1",
		"https://wzyp.cn/shop/K1PKHQ1F",
		"https://wzyp.cn/shop/k1pkhq1f",
		"https://wzyp.cn/shop/WPXSCE1B",
		"https://catfk.com/shop/lufei",
		"https://catfk.com/shop/newshop",
	}, "\n")
	got := discoverFromSeedLines(context.Background(), nil, seeds, known)
	if len(got) != 3 {
		t.Fatalf("expected 3 unique shared-host shops, got %+v", got)
	}
	if got[0].Platform != "liandong" || got[0].Token != "liandong-k1pkhq1f" || got[0].BaseURL != "https://wzyp.cn/shop/K1PKHQ1F" {
		t.Fatalf("unexpected first shop: %+v", got[0])
	}
	if got[1].Platform != "liandong" || got[1].Token != "liandong-wpxsce1b" {
		t.Fatalf("unexpected second shop: %+v", got[1])
	}
	if got[2].Platform != "yunmao" || got[2].Token != "yunmao-newshop" || got[2].BaseURL != "https://catfk.com/shop/newshop" {
		t.Fatalf("unexpected third shop: %+v", got[2])
	}
}
