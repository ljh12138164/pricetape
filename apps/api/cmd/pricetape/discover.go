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
	if len(args) > 1 || (len(args) == 1 && args[0] != "--check") {
		return errors.New("usage: pricetape discover [--check]")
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
	if len(args) == 1 {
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
		_, items, err := conn.FetchShop(shopCtx, src.BaseURL)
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
		offers, stats := scheduler.MatchOffers(items)
		fmt.Fprintf(log, "%s raw=%d matched=%d in_stock=%d match_pct=%.2f\n", src.Name, len(items), len(offers), stats.InStock, stats.MatchPct)
		if len(offers) > 0 {
			checked = append(checked, src)
		}
	}
	return checked
}

var itemPath = regexp.MustCompile(`^/item/[0-9]+$`)
var productPath = regexp.MustCompile(`^/products/[^/]+$`)

// The public Markdown directory is used only for links. Prices and stock come from the original store.
func discoverSources(ctx context.Context, client *connectors.SafeClient, endpoint string, known []config.SourceSeed) ([]config.SourceSeed, error) {
	seen := make(map[string]bool)
	for _, src := range known {
		if u, err := url.Parse(src.BaseURL); err == nil {
			seen[strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))] = true
		}
	}

	var drafts []config.SourceSeed
	add := func(link string) {
		u, err := connectors.ValidatePublicURL(link)
		if err != nil {
			return
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if seen[host] || !strings.Contains(host, ".") {
			return
		}
		var platform string
		switch {
		case itemPath.MatchString(u.Path):
			platform = "acg-faka"
		case productPath.MatchString(u.Path):
			platform = "dujiao-next"
		default:
			return
		}
		seen[host] = true
		drafts = append(drafts, config.SourceSeed{
			Token: platform + "-" + host, Name: host, Platform: platform,
			BaseURL: "https://" + host, Tier: "warm",
		})
	}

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
				add(link)
			}
		}
	}
	return drafts, nil
}
