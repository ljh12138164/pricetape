package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"pricetape/internal/config"
	"pricetape/internal/connectors"
	"pricetape/internal/domain"
	"pricetape/internal/scheduler"

	"gopkg.in/yaml.v3"
)

var directories = []string{"https://try.moe/shops.md"}

type retryState map[string]struct {
	Failures int
	Next     time.Time
}

func (state retryState) record(key string, err error) {
	if err == nil {
		delete(state, key)
		return
	}
	entry := state[key]
	entry.Failures++
	entry.Next = scheduler.NextFailureCollectAt(time.Now(), entry.Failures, errors.Is(err, connectors.ErrWAFOrRateLimited))
	state[key] = entry
}

func runDiscovery(ctx context.Context, known []config.SourceSeed, args []string, out, log io.Writer) error {
	var check bool
	var seedFile string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--check":
			check = true
		case "--seed-file":
			if i+1 >= len(args) {
				return errors.New("usage: pricetape discover [--check] [--seed-file <path>]")
			}
			i++
			seedFile = args[i]
		default:
			return errors.New("usage: pricetape discover [--check] [--seed-file <path>]")
		}
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "pricetape", "discovery-retry.json")
	state := make(retryState)
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &state); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	client := connectors.NewSafeClient(15 * time.Second)
	var drafts []config.SourceSeed
	var loaded bool
	if seedFile != "" {
		raw, err := os.ReadFile(seedFile)
		if err != nil {
			return err
		}
		found := discoverFromSeedLines(ctx, client, string(raw), known)
		loaded = true
		known = append(known, found...)
		drafts = append(drafts, found...)
	}
	for _, endpoint := range directories {
		if next := state[endpoint].Next; time.Now().Before(next) {
			fmt.Fprintf(log, "%s cooldown_until=%s\n", endpoint, next.Format(time.RFC3339))
			continue
		}
		found, err := discoverSources(ctx, client, endpoint, known)
		if ctx.Err() != nil {
			break
		}
		state.record(endpoint, err)
		if err != nil {
			fmt.Fprintf(log, "%s failed: %v, next=%s\n", endpoint, err, state[endpoint].Next.Format(time.RFC3339))
			continue
		}
		loaded = true
		known = append(known, found...)
		drafts = append(drafts, found...)
	}
	if check {
		reg := connectors.NewRegistry(connectors.NewDirectClient(15 * time.Second))
		drafts = checkSources(ctx, reg, drafts, state, log)
	}
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !loaded {
		return errors.New("no public directory available")
	}
	enc := yaml.NewEncoder(out)
	enc.SetIndent(2)
	return enc.Encode(map[string][]config.SourceSeed{"sources": drafts})
}

func checkSources(ctx context.Context, reg *connectors.Registry, drafts []config.SourceSeed, state retryState, log io.Writer) []config.SourceSeed {
	var checked []config.SourceSeed
	for _, src := range drafts {
		if ctx.Err() != nil {
			break
		}
		if next := state[src.Name].Next; time.Now().Before(next) {
			fmt.Fprintf(log, "%s cooldown_until=%s\n", src.Name, next.Format(time.RFC3339))
			continue
		}
		conn, ok := reg.Get(src.Platform)
		if !ok {
			continue
		}
		shopCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		shopName, items, err := conn.FetchShop(shopCtx, src.BaseURL)
		cancel()
		if ctx.Err() != nil {
			break
		}
		state.record(src.Name, err)
		if err != nil {
			reason := "fetch_error"
			switch {
			case errors.Is(err, connectors.ErrWAFOrRateLimited):
				reason = "challenge_or_rate_limit"
			case errors.Is(err, connectors.ErrNonPublicURL):
				reason = "non_public_url_or_dns"
			case errors.Is(err, connectors.ErrTLSHandshake):
				reason = "tls_handshake"
			case errors.Is(err, context.DeadlineExceeded):
				reason = "timeout"
			}
			fmt.Fprintf(log, "%s failed reason=%s next=%s\n", src.Name, reason, state[src.Name].Next.Format(time.RFC3339))
			continue
		}
		if shopName != "" {
			src.Name = shopName
		}
		offers, stats := scheduler.MatchOffers(items)
		fmt.Fprintf(log, "%s raw=%d matched=%d in_stock=%d match_pct=%.2f\n", src.Name, len(items), len(offers), stats.InStock, stats.MatchPct)
		if len(offers) > 0 {
			checked = append(checked, src)
		}
	}
	return checked
}

var (
	itemPath       = regexp.MustCompile(`^/item/[0-9]+$`)
	productPath    = regexp.MustCompile(`^/products/[^/]+$`)
	sharedShopPath = regexp.MustCompile(`^/shop/([a-zA-Z0-9_-]{1,60})$`)
	sharedItemPath = regexp.MustCompile(`^/item/([a-zA-Z0-9_-]{1,64})$`)
)

func sharedPlatformForHost(host string) (string, bool) {
	switch host {
	case "wzyp.cn":
		return "liandong", true
	case "catfk.com":
		return "yunmao", true
	default:
		return "", false
	}
}

type discoveryCollector struct {
	ctx       context.Context
	client    *connectors.SafeClient
	seenHost  map[string]bool
	seenShop  map[string]bool
	seenItems map[string]bool
	drafts    []config.SourceSeed
}

func newDiscoveryCollector(ctx context.Context, client *connectors.SafeClient, known []config.SourceSeed) *discoveryCollector {
	c := &discoveryCollector{
		ctx:       ctx,
		client:    client,
		seenHost:  make(map[string]bool),
		seenShop:  make(map[string]bool),
		seenItems: make(map[string]bool),
	}
	for _, src := range known {
		u, err := url.Parse(strings.TrimSpace(src.BaseURL))
		if err != nil {
			continue
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if _, shared := sharedPlatformForHost(host); shared {
			if m := sharedShopPath.FindStringSubmatch(strings.TrimSuffix(u.Path, "/")); m != nil {
				c.seenShop[host+"/"+strings.ToLower(m[1])] = true
			}
		} else {
			c.seenHost[host] = true
		}
	}
	return c
}

func (c *discoveryCollector) addSharedShop(host, platform, slug, name string) {
	key := host + "/" + strings.ToLower(slug)
	if c.seenShop[key] {
		return
	}
	c.seenShop[key] = true
	if name == "" {
		name = slug
	}
	c.drafts = append(c.drafts, config.SourceSeed{
		Token:    platform + "-" + strings.ToLower(slug),
		Name:     name,
		Platform: platform,
		BaseURL:  "https://" + host + "/shop/" + slug,
		Tier:     "warm",
	})
}

func (c *discoveryCollector) addLink(link string) {
	u, err := connectors.ValidatePublicURL(link)
	if err != nil {
		return
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") {
		return
	}
	cleanPath := strings.TrimSuffix(u.Path, "/")
	if platform, shared := sharedPlatformForHost(host); shared {
		if m := sharedShopPath.FindStringSubmatch(cleanPath); m != nil {
			c.addSharedShop(host, platform, m[1], "")
			return
		}
		if m := sharedItemPath.FindStringSubmatch(cleanPath); m != nil {
			itemKey := host + "/" + m[1]
			if c.seenItems[itemKey] || c.client == nil {
				return
			}
			c.seenItems[itemKey] = true
			resolveCtx, cancel := context.WithTimeout(c.ctx, 8*time.Second)
			shopURL, shopName, err := connectors.ResolveShopByItem(resolveCtx, c.client, host, m[1])
			cancel()
			if err != nil {
				return
			}
			if su, err := url.Parse(shopURL); err == nil {
				if sm := sharedShopPath.FindStringSubmatch(strings.TrimSuffix(su.Path, "/")); sm != nil {
					c.addSharedShop(host, platform, sm[1], shopName)
				}
			}
		}
		return
	}
	if c.seenHost[host] {
		return
	}
	var platform string
	switch {
	case itemPath.MatchString(cleanPath):
		platform = "acg-faka"
	case productPath.MatchString(cleanPath):
		platform = "dujiao-next"
	default:
		return
	}
	c.seenHost[host] = true
	c.drafts = append(c.drafts, config.SourceSeed{
		Token: platform + "-" + host, Name: host, Platform: platform,
		BaseURL: "https://" + host, Tier: "warm",
	})
}

func discoverFromSeedLines(ctx context.Context, client *connectors.SafeClient, body string, known []config.SourceSeed) []config.SourceSeed {
	col := newDiscoveryCollector(ctx, client, known)
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		col.addLink(line)
	}
	return col.drafts
}

// The public Markdown directory is used only for links. Prices and stock come from the original store.
func discoverSources(ctx context.Context, client *connectors.SafeClient, endpoint string, known []config.SourceSeed) ([]config.SourceSeed, error) {
	col := newDiscoveryCollector(ctx, client, known)
	body, err := client.GetMarkdown(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(body, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		title, cols, _ := strings.Cut(line[2:], "|")
		_, tail, ok := strings.Cut(cols, "[商品原页](<")
		if ok && domain.ClassifyProduct(title, "", "") != "" {
			if link, _, ok := strings.Cut(tail, ">)"); ok {
				col.addLink(link)
			}
		}
	}
	return col.drafts, nil
}
