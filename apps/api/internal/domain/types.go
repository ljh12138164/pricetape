package domain

import "time"

const (
	DeliveryDirectRecharge      = "direct_recharge"
	DeliveryFinishedAccount     = "finished_account"
	DeliverySemiFinishedAccount = "semi_finished_account"
	DeliveryTeamSeat            = "team_seat"
	DeliveryCardCode            = "card_code"
	DeliverySharedPool          = "shared_pool"
	DeliveryOther               = "other"
)

const (
	TierHot  = "hot"
	TierWarm = "warm"
	TierCold = "cold"
)

var DeliveryLabels = map[string]string{
	DeliveryDirectRecharge:      "官方直充 / 代充",
	DeliveryFinishedAccount:     "独享成品号",
	DeliverySemiFinishedAccount: "半成品号 / Token",
	DeliveryTeamSeat:            "Team / 家庭车位",
	DeliveryCardCode:            "卡密 / 兑换码",
	DeliverySharedPool:          "共享 / 拼车",
	DeliveryOther:               "其他形态",
}

func DeliveryLabel(code string) string {
	if lbl, ok := DeliveryLabels[code]; ok {
		return lbl
	}
	return DeliveryLabels[DeliveryOther]
}

type ProductSummary struct {
	Slug              string     `json:"slug"`
	Brand             string     `json:"brand"`
	DisplayName       string     `json:"display_name"`
	Subtitle          string     `json:"subtitle"`
	OfficialPriceUSD  float64    `json:"official_price_usd"`
	OfficialPeriod    string     `json:"official_period"`
	OfficialURL       string     `json:"official_url"`
	SortOrder         int        `json:"sort_order"`
	LowestPriceCNY    *float64   `json:"lowest_price_cny"`
	MedianPriceCNY    *float64   `json:"median_price_cny"`
	OfferCount        int        `json:"offer_count"`
	InStockCount      int        `json:"in_stock_count"`
	AnomalyCount      int        `json:"anomaly_count"`
	ShopCount         int        `json:"shop_count"`
	LatestObservedAt  *time.Time `json:"latest_observed_at"`
}

type Shop struct {
	Token            string     `json:"token"`
	Name             string     `json:"name"`
	Platform         string     `json:"platform"`
	BaseURL          string     `json:"base_url"`
	Tier             string     `json:"tier"`
	Verifiable       bool       `json:"verifiable"`
	Enabled          bool       `json:"enabled"`
	ConsecutiveFails int        `json:"consecutive_fails"`
	NextCollectAt    time.Time  `json:"next_collect_at"`
	LastCollectedAt  *time.Time `json:"last_collected_at"`
	LastChangedAt    *time.Time `json:"last_changed_at"`
	LastError        string     `json:"last_error"`
}

type ShopStabilityStats struct {
	TrackedDays          int      `json:"tracked_days"`
	CollectSuccessRate7d *float64 `json:"collect_success_rate_7d,omitempty"`
	CollectRuns7d        int      `json:"collect_runs_7d"`
	InStockRate          *float64 `json:"in_stock_rate,omitempty"`
	AnomalyRate          *float64 `json:"anomaly_rate,omitempty"`
}

type Offer struct {
	ID                 int64               `json:"id"`
	ShopToken          string              `json:"shop_token"`
	ShopName           string              `json:"shop_name"`
	Platform           string              `json:"platform"`
	ShopTier           string              `json:"shop_tier"`
	ShopVerifiable     bool                `json:"shop_verifiable"`
	SourceKey          string              `json:"source_key"`
	ProductSlug        string              `json:"product_slug"`
	DeliveryType       string              `json:"delivery_type"`
	DeliveryLabel      string              `json:"delivery_label"`
	Title              string              `json:"title"`
	VariantName        string              `json:"variant_name"`
	CategoryName       string              `json:"category_name"`
	Description        string              `json:"description,omitempty"`
	Price              float64             `json:"price"`
	Currency           string              `json:"currency"`
	StockCount         *int                `json:"stock_count"`
	InStock            bool                `json:"in_stock"`
	AutoDelivery       bool                `json:"auto_delivery"`
	WarrantyLabel      string              `json:"warranty_label"`
	RiskFlags          []string            `json:"risk_flags"`
	IsAnomaly          bool                `json:"is_anomaly"`
	AnomalyReason      string              `json:"anomaly_reason"`
	SourceURL          string              `json:"source_url"`
	VerifyRef          string              `json:"verify_ref,omitempty"`
	ShopBaseURL        string              `json:"-"`
	FirstSeenAt        time.Time           `json:"first_seen_at"`
	LastObservedAt     time.Time           `json:"last_observed_at"`
	LastVerifiedAt     *time.Time          `json:"last_verified_at"`
	LastChangedAt      time.Time           `json:"last_changed_at"`
	AllTimeLow         *float64            `json:"all_time_low,omitempty"`
	Low30d             *float64            `json:"low_30d,omitempty"`
	HistorySamples     int                 `json:"history_samples,omitempty"`
	IsAllTimeLow       bool                `json:"is_all_time_low,omitempty"`
	Is30dLow           bool                `json:"is_30d_low,omitempty"`
	PctAboveLow        *float64            `json:"pct_above_low,omitempty"`
	BillingMonths      *float64            `json:"billing_months,omitempty"`
	BillingPeriodLabel string              `json:"billing_period_label,omitempty"`
	MonthlyPriceCNY    *float64            `json:"monthly_price_cny,omitempty"`
	ShopStats          *ShopStabilityStats `json:"shop_stats,omitempty"`
}

type HistoryPoint struct {
	Price      float64   `json:"price"`
	Currency   string    `json:"currency"`
	StockCount *int      `json:"stock_count"`
	InStock    bool      `json:"in_stock"`
	EventType  string    `json:"event_type"`
	RecordedAt time.Time `json:"recorded_at"`
}

type FeedEvent struct {
	HistoryID    int64     `json:"history_id"`
	OfferID      int64     `json:"offer_id"`
	ProductSlug  string    `json:"product_slug"`
	ProductName  string    `json:"product_name"`
	ShopName     string    `json:"shop_name"`
	Title        string    `json:"title"`
	Price        float64   `json:"price"`
	Currency     string    `json:"currency"`
	InStock      bool      `json:"in_stock"`
	StockCount   *int      `json:"stock_count"`
	EventType    string    `json:"event_type"`
	SourceURL    string    `json:"source_url"`
	RecordedAt   time.Time `json:"recorded_at"`
}

type VerifyResult struct {
	Verified   bool   `json:"verified"`
	Cached     bool   `json:"cached"`
	Changed    bool   `json:"changed"`
	LatencyMs  int64  `json:"latency_ms"`
	Message    string `json:"message"`
	Offer      Offer  `json:"offer"`
}

const DefaultUSDCNYRate = 7.25

type FXInfo struct {
	USDCNY    float64    `json:"usd_cny"`
	Source    string     `json:"source"`
	UpdatedAt *time.Time `json:"updated_at"`
}

type SubmissionRequest struct {
	URL      string `json:"url"`
	Platform string `json:"platform"`
	Name     string `json:"name"`
	Note     string `json:"note"`
}

type SubmissionRecord struct {
	SubmittedURL  string
	CanonicalURL  string
	Platform      string
	ShopToken     string
	ShopName      string
	Note          string
	Status        string
	MatchedOffers int
	Message       string
	SubmitterIP   string
}

type SubmissionResult struct {
	Status        string `json:"status"`
	Message       string `json:"message"`
	Platform      string `json:"platform,omitempty"`
	ShopToken     string `json:"shop_token,omitempty"`
	ShopName      string `json:"shop_name,omitempty"`
	CanonicalURL  string `json:"canonical_url,omitempty"`
	MatchedOffers int    `json:"matched_offers,omitempty"`
	InStockOffers int    `json:"in_stock_offers,omitempty"`
}
