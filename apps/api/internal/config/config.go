package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ProductSeed struct {
	Slug             string  `yaml:"slug"`
	Brand            string  `yaml:"brand"`
	DisplayName      string  `yaml:"display_name"`
	Subtitle         string  `yaml:"subtitle"`
	OfficialPriceUSD float64 `yaml:"official_price_usd"`
	OfficialPeriod   string  `yaml:"official_period"`
	OfficialURL      string  `yaml:"official_url"`
	SortOrder        int     `yaml:"sort_order"`
}

type SourceSeed struct {
	Token        string   `yaml:"token"`
	Name         string   `yaml:"name"`
	Platform     string   `yaml:"platform"`
	BaseURL      string   `yaml:"base_url"`
	ProductPaths []string `yaml:"product_paths,omitempty"`
	Relay        string   `yaml:"relay,omitempty"`
	Tier         string   `yaml:"tier"`
	Verifiable   bool     `yaml:"verifiable"`
	Enabled      bool     `yaml:"enabled"`
}

type CatalogFile struct {
	Products []ProductSeed `yaml:"products"`
	Sources  []SourceSeed  `yaml:"sources"`
}

type Config struct {
	DatabaseURL          string
	HTTPAddr             string
	PublicSiteURL        string
	SourcesConfigPath    string
	SchedulerEnabled     bool
	SchedulerTick        time.Duration
	HotInterval          time.Duration
	WarmInterval         time.Duration
	ColdInterval         time.Duration
	VerifyCooldown       time.Duration
	VerifyTimeout         time.Duration
	VerifyRateLimitPerMin int
	CFRelayURL            string
	CFRelaySecret         string
	Catalog               CatalogFile
}

func Load() (*Config, error) {
	cfg := &Config{
		DatabaseURL:           envStr("DATABASE_URL", "postgres://pricetape:pricetape_dev@127.0.0.1:55434/pricetape?sslmode=disable"),
		HTTPAddr:              envStr("HTTP_ADDR", "127.0.0.1:8091"),
		PublicSiteURL:         strings.TrimRight(envStr("PUBLIC_SITE_URL", "https://price.ljhboard.cn"), "/"),
		SourcesConfigPath:     envStr("SOURCES_CONFIG", "./config/sources.yaml"),
		SchedulerEnabled:      envBool("SCHEDULER_ENABLED", true),
		SchedulerTick:         time.Duration(envInt("SCHEDULER_TICK_SECONDS", 30)) * time.Second,
		HotInterval:           time.Duration(envInt("HOT_INTERVAL_MINUTES", 5)) * time.Minute,
		WarmInterval:          time.Duration(envInt("WARM_INTERVAL_MINUTES", 15)) * time.Minute,
		ColdInterval:          time.Duration(envInt("COLD_INTERVAL_MINUTES", 120)) * time.Minute,
		VerifyCooldown:        time.Duration(envInt("VERIFY_COOLDOWN_SECONDS", 60)) * time.Second,
		VerifyTimeout:         time.Duration(envInt("VERIFY_TIMEOUT_MS", 2500)) * time.Millisecond,
		VerifyRateLimitPerMin: envInt("VERIFY_RATE_LIMIT_PER_MIN", 20),
		CFRelayURL:            strings.TrimSpace(os.Getenv("CF_RELAY_URL")),
		CFRelaySecret:         strings.TrimSpace(os.Getenv("CF_RELAY_SECRET")),
	}

	raw, err := os.ReadFile(cfg.SourcesConfigPath)
	if err != nil {
		return nil, fmt.Errorf("read sources config %s: %w", cfg.SourcesConfigPath, err)
	}
	if err := yaml.Unmarshal(raw, &cfg.Catalog); err != nil {
		return nil, fmt.Errorf("parse sources config %s: %w", cfg.SourcesConfigPath, err)
	}
	if len(cfg.Catalog.Products) == 0 {
		return nil, fmt.Errorf("sources config %s defines no products", cfg.SourcesConfigPath)
	}
	return cfg, nil
}

func envStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
