package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMarkdownEndpointsAndNegotiation(t *testing.T) {
	be := &stubBackend{}
	h := NewServer(be, "https://price.ljhboard.cn", 5).Handler()

	// 1. Content negotiation on / with Accept: text/markdown
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept", "text/markdown, text/html;q=0.8")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / Accept:text/markdown status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/markdown") {
		t.Fatalf("expected text/markdown Content-Type, got %q", ct)
	}
	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept") {
		t.Fatalf("expected Vary: Accept, got %q", vary)
	}
	if loc := rec.Header().Get("Content-Location"); loc != "https://price.ljhboard.cn/index.md" {
		t.Fatalf("unexpected Content-Location: %q", loc)
	}
	if !strings.Contains(rec.Body.String(), "ChatGPT Plus") || !strings.Contains(rec.Body.String(), "/products/chatgpt-plus.md") {
		t.Fatalf("markdown home missing expected product content: %s", rec.Body.String())
	}

	// 2. Explicit /index.md
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("GET /index.md status=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 3. Explicit /products/{slug}.md (default in_stock=true, include_anomaly=false)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products/chatgpt-plus.md", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Fatalf("GET /products/chatgpt-plus.md status=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if link := rec.Header().Get("Link"); link != `<https://price.ljhboard.cn/products/chatgpt-plus/>; rel="canonical"` {
		t.Fatalf("unexpected product markdown canonical Link header: %q", link)
	}
	if !be.lastQuery.InStockOnly || be.lastQuery.IncludeAnomaly {
		t.Fatalf("expected default in_stock=true include_anomaly=false, got %+v", be.lastQuery)
	}
	if !strings.Contains(rec.Body.String(), "# ChatGPT Plus") || !strings.Contains(rec.Body.String(), "¥99.00") {
		t.Fatalf("product markdown missing expected offer: %s", rec.Body.String())
	}

	// 4. Unknown product slug returns 404 (both explicit .md and negotiated)
	for _, path := range []string{"/products/unknown-plan.md", "/products/unknown-plan"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", "text/markdown")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status=%d, want 404", path, rec.Code)
		}
	}

	// 5. /api/v1/products still returns JSON even when Accept includes text/markdown
	req = httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
	req.Header.Set("Accept", "text/markdown, application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("/api/v1/products with text/markdown should remain JSON: status=%d ct=%s", rec.Code, rec.Header().Get("Content-Type"))
	}

	// 6. /llms.txt documents Markdown endpoints and uses spec-compliant Markdown links
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if !strings.Contains(rec.Body.String(), "Accept: text/markdown") ||
		!strings.Contains(rec.Body.String(), "](https://price.ljhboard.cn/index.md)") ||
		!strings.Contains(rec.Body.String(), "](https://price.ljhboard.cn/products/chatgpt-plus/)") {
		t.Fatalf("/llms.txt missing markdown documentation or links: %s", rec.Body.String())
	}
}
