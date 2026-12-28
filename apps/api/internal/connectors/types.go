package connectors

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"pricetape/internal/config"
)

const (
	MaxResponseBytes = 5 * 1024 * 1024 // 5 MiB per response
	DefaultUserAgent = "PriceTape-Collector/1.0 (+https://price.ljhboard.cn)"
)

var (
	ErrWAFOrRateLimited = errors.New("upstream returned WAF challenge or rate limit")
	ErrNonPublicURL     = errors.New("URL must be a public HTTPS endpoint on port 443")
	ErrTLSHandshake     = errors.New("upstream TLS handshake failed")
	ErrItemNotFound     = errors.New("item not found at upstream")
)

type RawItem struct {
	SourceKey    string
	VerifyRef    string
	Title        string
	VariantName  string
	CategoryName string
	Description  string
	Price        float64
	Currency     string
	StockCount   *int
	InStock      bool
	AutoDelivery bool
	SourceURL    string
}

type Connector interface {
	Platform() string
	FetchShop(ctx context.Context, baseURL string) (shopName string, items []RawItem, err error)
	VerifyItem(ctx context.Context, baseURL, verifyRef, sourceKey string) (*RawItem, error)
}

type Registry struct {
	byPlatform map[string]Connector
}

func NewRegistry(client *SafeClient, sources ...config.SourceSeed) *Registry {
	reg := &Registry{byPlatform: make(map[string]Connector)}
	schema := NewSchemaOrg(client)
	for _, src := range sources {
		if src.Platform == schema.Platform() && len(src.ProductPaths) > 0 {
			schema.paths[src.BaseURL] = src.ProductPaths
		}
	}
	for _, c := range []Connector{
		NewDujiaoNext(client),
		NewACGFaka(client),
		NewYunmao(client),
		NewLiandong(client),
		NewPlatform16688(client),
		NewMerchantJSON(client),
		schema,
		NewWooCommerce(client),
	} {
		reg.byPlatform[c.Platform()] = c
	}
	return reg
}

// cleanShopName strips invisible filler/control runes and rejects names without letters or digits.
func cleanShopName(raw string) string {
	cleaned := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\u2800' || unicode.Is(unicode.Cf, r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw))
	for _, r := range cleaned {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return cleaned
		}
	}
	return ""
}

func (r *Registry) Get(platform string) (Connector, bool) {
	c, ok := r.byPlatform[platform]
	return c, ok
}

// SafeClient performs outbound HTTPS requests with strict SSRF protection,
// response-size bounds, and WAF/HTML challenge detection (never bypasses WAF).
type SafeClient struct {
	httpClient   *http.Client
	allowAnyHost bool // test-only override for httptest loopback servers
	relayURL     string
	relaySecret  string
	relayHosts   map[string]bool
}

// ConfigureRelay enables an allowlisted overseas HTTP relay strictly for enabled sources
// that declare relay: cf_worker. Target URLs still undergo full SSRF validation and WAF checks.
func (c *SafeClient) ConfigureRelay(relayURL, relaySecret string, sources []config.SourceSeed) {
	relayURL = strings.TrimSpace(relayURL)
	if relayURL == "" {
		return
	}
	if _, err := c.ValidateURL(relayURL); err != nil {
		return
	}
	hosts := make(map[string]bool)
	for _, src := range sources {
		if !src.Enabled || !strings.EqualFold(strings.TrimSpace(src.Relay), "cf_worker") {
			continue
		}
		if u, err := url.Parse(strings.TrimSpace(src.BaseURL)); err == nil && u.Hostname() != "" {
			hosts[strings.ToLower(u.Hostname())] = true
		}
	}
	if len(hosts) == 0 {
		return
	}
	c.relayURL = relayURL
	c.relaySecret = strings.TrimSpace(relaySecret)
	c.relayHosts = hosts
}

func (c *SafeClient) prepareURL(rawURL string) (targetURL string, viaRelay bool, err error) {
	u, err := c.ValidateURL(rawURL)
	if err != nil {
		return "", false, err
	}
	if c.relayURL != "" && c.relayHosts[strings.ToLower(u.Hostname())] {
		sep := "?"
		if strings.Contains(c.relayURL, "?") {
			sep = "&"
		}
		return c.relayURL + sep + "target=" + url.QueryEscape(rawURL), true, nil
	}
	return rawURL, false, nil
}

func NewSafeClient(timeout time.Duration) *SafeClient {
	useEnvProxy := strings.EqualFold(strings.TrimSpace(os.Getenv("PRICETAPE_USE_ENV_PROXY")), "true") ||
		strings.TrimSpace(os.Getenv("PRICETAPE_USE_ENV_PROXY")) == "1"
	return newSafeClient(timeout, useEnvProxy)
}

// NewDirectClient always checks DNS at dial time, even if a development proxy is configured.
func NewDirectClient(timeout time.Duration) *SafeClient {
	return newSafeClient(timeout, false)
}

func newSafeClient(timeout time.Duration, useEnvProxy bool) *SafeClient {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   12 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// Only permit dialing an explicit operator-configured proxy when PRICETAPE_USE_ENV_PROXY is enabled.
			if useEnvProxy && isConfiguredProxyAddr(addr) {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			// Reject the entire host if any resolved address is non-public (prevents DNS rebinding/split-horizon SSRF).
			for _, ip := range ips {
				if !isPublicIP(ip) {
					return nil, fmt.Errorf("%w: resolved non-public IP %s for %s", ErrNonPublicURL, ip.String(), host)
				}
			}
			// Try all resolved public IPs (IPv4-only hosts can fall back when AAAA precedes A).
			var lastErr error
			for _, ip := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	if useEnvProxy {
		tr.Proxy = http.ProxyFromEnvironment
	}
	return &SafeClient{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: tr,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// NewTestClient creates a SafeClient backed by a caller-provided http.Client for httptest fixtures.
func NewTestClient(hc *http.Client) *SafeClient {
	return &SafeClient{httpClient: hc, allowAnyHost: true}
}

func (c *SafeClient) ValidateURL(raw string) (*url.URL, error) {
	return validateURL(raw, c.allowAnyHost)
}

// ValidatePublicURL applies the production URL policy to an untrusted catalog link.
func ValidatePublicURL(raw string) (*url.URL, error) {
	return validateURL(raw, false)
}

func validateURL(raw string, allowAnyHost bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\t#") {
		return nil, ErrNonPublicURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, ErrNonPublicURL
	}
	if allowAnyHost {
		if u.Scheme != "http" && u.Scheme != "https" {
			return nil, ErrNonPublicURL
		}
		return u, nil
	}
	if u.Scheme != "https" {
		return nil, ErrNonPublicURL
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, ErrNonPublicURL
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, ErrNonPublicURL
	}
	if ip, err := netip.ParseAddr(host); err == nil && !isPublicIP(ip) {
		return nil, ErrNonPublicURL
	}
	return u, nil
}

// An EOF during the TLS handshake is distinct from a truncated HTTP response.
func (c *SafeClient) do(req *http.Request) (*http.Response, error) {
	var handshakeFailed atomic.Bool
	trace := &httptrace.ClientTrace{
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) { handshakeFailed.Store(err != nil) },
	}
	resp, err := c.httpClient.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if err != nil && handshakeFailed.Load() {
		return nil, fmt.Errorf("%w: %w", ErrTLSHandshake, err)
	}
	return resp, err
}

// Optional metadata may be absent, but a failed connection affects the whole shop.
func abortAfterMetadataError(ctx context.Context, err error) bool {
	var transportErr *url.Error
	return ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrWAFOrRateLimited) ||
		errors.Is(err, ErrNonPublicURL) || errors.As(err, &transportErr)
}

func (c *SafeClient) GetJSON(ctx context.Context, rawURL string, dst any) error {
	targetURL, viaRelay, err := c.prepareURL(rawURL)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/json")
	if viaRelay && c.relaySecret != "" {
		req.Header.Set("X-Relay-Secret", c.relaySecret)
	}
	return c.doJSON(req, dst)
}

func (c *SafeClient) GetHTML(ctx context.Context, rawURL string) (string, error) {
	return c.getText(ctx, rawURL, "text/html,application/xhtml+xml")
}

func (c *SafeClient) GetMarkdown(ctx context.Context, rawURL string) (string, error) {
	return c.getText(ctx, rawURL, "text/markdown")
}

func (c *SafeClient) getText(ctx context.Context, rawURL, accept string) (string, error) {
	targetURL, viaRelay, err := c.prepareURL(rawURL)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", accept)
	if viaRelay && c.relaySecret != "" {
		req.Header.Set("X-Relay-Secret", c.relaySecret)
	}

	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return "", fmt.Errorf("%w: HTTP %d", ErrWAFOrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(body)) > MaxResponseBytes {
		return "", fmt.Errorf("response exceeds %d bytes", MaxResponseBytes)
	}
	text := string(body)
	if accept == "text/markdown" && (strings.HasPrefix(strings.TrimSpace(text), "<") ||
		strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html")) {
		return "", fmt.Errorf("%w: unexpected HTML response", ErrWAFOrRateLimited)
	}
	low := strings.ToLower(text)
	if strings.Contains(low, "just a moment...") || strings.Contains(low, "cf-browser-verification") ||
		strings.Contains(low, "challenge-platform") || strings.Contains(low, "acw_sc__v2") {
		return "", fmt.Errorf("%w: WAF challenge page", ErrWAFOrRateLimited)
	}
	return text, nil
}

func (c *SafeClient) PostJSON(ctx context.Context, rawURL string, payload any, dst any) error {
	return c.PostJSONWithHeaders(ctx, rawURL, payload, nil, dst)
}

func (c *SafeClient) PostJSONWithHeaders(ctx context.Context, rawURL string, payload any, headers map[string]string, dst any) error {
	if _, err := c.ValidateURL(rawURL); err != nil {
		return err
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	return c.doJSON(req, dst)
}

func (c *SafeClient) doJSON(req *http.Request, dst any) error {
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return fmt.Errorf("%w: HTTP %d", ErrWAFOrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode >= 500 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		return fmt.Errorf("%w: unexpected HTML response (HTTP %d)", ErrWAFOrRateLimited, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > MaxResponseBytes {
		return fmt.Errorf("response exceeds %d bytes", MaxResponseBytes)
	}
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "<") {
		return fmt.Errorf("%w: unexpected HTML response (HTTP %d)", ErrWAFOrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	if trimmed == "" {
		return fmt.Errorf("empty response body")
	}
	if err := json.Unmarshal([]byte(trimmed), dst); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

func isConfiguredProxyAddr(addr string) bool {
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			continue
		}
		hostPort := u.Host
		if u.Port() == "" {
			if u.Scheme == "https" {
				hostPort = net.JoinHostPort(u.Hostname(), "443")
			} else {
				hostPort = net.JoinHostPort(u.Hostname(), "80")
			}
		}
		if strings.EqualFold(hostPort, addr) {
			return true
		}
	}
	return false
}

func isPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	// Reject RFC 6598 CGNAT (100.64.0.0/10) and RFC 2544 benchmarking (198.18.0.0/15)
	if ip.Is4() {
		b := ip.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return false
		}
		if b[0] == 198 && (b[1] == 18 || b[1] == 19) {
			return false
		}
	}
	return true
}

func normalizeCurrency(raw string) string {
	c := strings.ToUpper(strings.TrimSpace(raw))
	switch c {
	case "", "RMB", "¥", "￥", "CNY":
		return "CNY"
	case "USD", "$":
		return "USD"
	default:
		if len(c) == 3 {
			return c
		}
		return "CNY"
	}
}
