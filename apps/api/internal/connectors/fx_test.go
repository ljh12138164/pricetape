package connectors

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestFetchUSDCNYPrimaryAndFallback(t *testing.T) {
	t.Run("primary frankfurter succeeds", func(t *testing.T) {
		client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Host, "frankfurter") {
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"base":"USD","rates":{"CNY":7.1842}}`)),
					Header:     http.Header{"Content-Type": {"application/json"}},
				}, nil
			}
			t.Fatalf("fallback should not be called when primary succeeds: %s", r.URL)
			return nil, nil
		})})
		rate, src, err := fetchUSDCNYFrom(context.Background(), client, defaultFXEndpoints)
		if err != nil || src != "frankfurter.dev" || rate != 7.1842 {
			t.Fatalf("got rate=%v src=%q err=%v", rate, src, err)
		}
	})

	t.Run("falls back to open.er-api on primary failure", func(t *testing.T) {
		client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
			if strings.Contains(r.URL.Host, "frankfurter") {
				return &http.Response{StatusCode: 502, Body: io.NopCloser(strings.NewReader("bad gateway")), Header: http.Header{"Content-Type": {"text/plain"}}}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"result":"success","rates":{"CNY":7.2135}}`)),
				Header:     http.Header{"Content-Type": {"application/json"}},
			}, nil
		})})
		rate, src, err := fetchUSDCNYFrom(context.Background(), client, defaultFXEndpoints)
		if err != nil || src != "open.er-api.com" || rate != 7.2135 {
			t.Fatalf("got rate=%v src=%q err=%v", rate, src, err)
		}
	})

	t.Run("rejects out-of-range rates", func(t *testing.T) {
		client := NewTestClient(&http.Client{Transport: yunmaoMock(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"rates":{"CNY":99.9}}`)),
				Header:     http.Header{"Content-Type": {"application/json"}},
			}, nil
		})})
		if _, _, err := fetchUSDCNYFrom(context.Background(), client, defaultFXEndpoints); err == nil {
			t.Fatal("expected error for out-of-range rate")
		}
	})
}
