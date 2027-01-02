export interface ProductSummary {
  slug: string;
  brand: string;
  display_name: string;
  subtitle: string;
  official_price_usd: number;
  official_period: string;
  official_url: string;
  sort_order: number;
  lowest_price_cny: number | null;
  median_price_cny: number | null;
  offer_count: number;
  in_stock_count: number;
  anomaly_count: number;
  shop_count: number;
  latest_observed_at: string | null;
}

export interface ShopStabilityStats {
  tracked_days: number;
  collect_success_rate_7d?: number;
  collect_runs_7d: number;
  in_stock_rate?: number;
  anomaly_rate?: number;
}

export interface Offer {
  id: number;
  shop_token: string;
  shop_name: string;
  platform: string;
  shop_tier: string;
  shop_verifiable: boolean;
  source_key: string;
  product_slug: string;
  delivery_type: string;
  delivery_label: string;
  title: string;
  variant_name: string;
  category_name: string;
  description?: string;
  price: number;
  currency: string;
  stock_count: number | null;
  in_stock: boolean;
  auto_delivery: boolean;
  warranty_label: string;
  risk_flags: string[];
  is_anomaly: boolean;
  anomaly_reason: string;
  source_url: string;
  first_seen_at: string;
  last_observed_at: string;
  last_verified_at: string | null;
  last_changed_at: string;
  all_time_low?: number;
  low_30d?: number;
  history_samples?: number;
  is_all_time_low?: boolean;
  is_30d_low?: boolean;
  pct_above_low?: number;
  billing_months?: number;
  billing_period_label?: string;
  monthly_price_cny?: number;
  shop_stats?: ShopStabilityStats;
}

export interface HistoryPoint {
  price: number;
  currency: string;
  stock_count: number | null;
  in_stock: boolean;
  event_type: string;
  recorded_at: string;
}

export interface VerifyResult {
  verified: boolean;
  cached: boolean;
  changed: boolean;
  latency_ms: number;
  message: string;
  offer: Offer;
}

export const DEFAULT_USD_CNY = 7.25;

export interface FXInfo {
  usd_cny: number;
  source: string;
  updated_at: string | null;
}

export interface FeedEvent {
  history_id: number;
  offer_id: number;
  product_slug: string;
  product_name: string;
  shop_name: string;
  title: string;
  price: number;
  currency: string;
  in_stock: boolean;
  stock_count: number | null;
  event_type: string;
  source_url: string;
  recorded_at: string;
}

export interface SubmissionRequest {
  url: string;
  platform?: string;
  name?: string;
  note?: string;
}

export interface SubmissionResult {
  status: "admitted" | "duplicate" | "pending_review" | "rejected";
  message: string;
  platform?: string;
  shop_token?: string;
  shop_name?: string;
  canonical_url?: string;
  matched_offers?: number;
  in_stock_offers?: number;
}

export async function fetchProducts(): Promise<{
  generated_at: string;
  products: ProductSummary[];
  fx?: FXInfo;
  total_shops?: number;
  recent_events?: FeedEvent[];
}> {
  const res = await fetch("/api/v1/products", { headers: { Accept: "application/json" } });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function fetchOffers(
  slug: string,
  params: {
    delivery_type?: string;
    platform?: string;
    in_stock?: boolean;
    include_anomaly?: boolean;
    q?: string;
    sort?: string;
    limit?: number;
    after_id?: number;
    compact?: boolean;
  },
  signal?: AbortSignal,
): Promise<{ product_slug: string; count: number; offers: Offer[]; next_after_id?: number }> {
  const sp = new URLSearchParams();
  if (params.delivery_type && params.delivery_type !== "all") sp.set("delivery_type", params.delivery_type);
  if (params.platform && params.platform !== "all") sp.set("platform", params.platform);
  if (params.in_stock) sp.set("in_stock", "true");
  if (params.include_anomaly) sp.set("include_anomaly", "true");
  if (params.q?.trim()) sp.set("q", params.q.trim());
  if (params.sort) sp.set("sort", params.sort);
  if (params.limit && params.limit > 0) sp.set("limit", String(params.limit));
  if (params.after_id != null) sp.set("after_id", String(params.after_id));
  if (params.compact) sp.set("compact", "1");
  const qs = sp.toString();
  const res = await fetch(`/api/v1/products/${encodeURIComponent(slug)}/offers${qs ? "?" + qs : ""}`, {
    headers: { Accept: "application/json" },
    signal,
  });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function fetchAllOffers(slug: string, signal?: AbortSignal): Promise<Offer[]> {
  const offers: Offer[] = [];
  let after = 0;
  while (true) {
    const page = await fetchOffers(slug, { include_anomaly: true, limit: 2000, after_id: after, compact: true }, signal);
    offers.push(...page.offers);
    if (page.next_after_id == null || page.next_after_id <= after) return offers;
    after = page.next_after_id;
  }
}

export async function fetchOfferDetail(
  id: number,
  signal?: AbortSignal,
): Promise<{ offer: Offer; history: HistoryPoint[]; fx?: FXInfo } | null> {
  const res = await fetch(`/api/v1/offers/${id}`, {
    headers: { Accept: "application/json" },
    signal,
  });
  if (res.status === 404 || res.status === 400) return null;
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function fetchOfferHistory(id: number, days = 30): Promise<{ offer_id: number; history: HistoryPoint[] }> {
  const res = await fetch(`/api/v1/offers/${id}/history?days=${days}`, {
    headers: { Accept: "application/json" },
  });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function verifyOfferLive(id: number): Promise<VerifyResult> {
  const res = await fetch(`/api/v1/offers/${id}/verify`, {
    method: "POST",
    headers: { Accept: "application/json" },
  });
  if (res.status === 429) {
    throw new Error("查得太快了，等几秒再试");
  }
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function submitShop(req: SubmissionRequest): Promise<SubmissionResult> {
  const res = await fetch("/api/v1/submissions", {
    method: "POST",
    headers: {
      Accept: "application/json",
      "Content-Type": "application/json",
    },
    body: JSON.stringify(req),
  });
  const payload = await res.json().catch(() => null);
  if (res.status === 429) {
    throw new Error(payload?.error || "提交过于频繁，请稍后再试");
  }
  if (!res.ok) {
    throw new Error(payload?.error || `提交失败（HTTP ${res.status}）`);
  }
  return payload as SubmissionResult;
}

export function formatPrice(price: number | null | undefined, currency = "CNY"): string {
  if (price == null || Number.isNaN(price)) return "—";
  const sym = currency === "USD" ? "$" : "¥";
  return `${sym}${price.toFixed(2)}`;
}

export function formatRelativeTime(iso: string | null | undefined): string {
  if (!iso) return "待同步";
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return "待同步";
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return "刚刚";
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin} 分钟前`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr} 小时前`;
  return `${Math.floor(diffHr / 24)} 天前`;
}

export function fresherTimestamp(offer: Offer): string {
  if (offer.last_verified_at && Date.parse(offer.last_verified_at) > Date.parse(offer.last_observed_at)) {
    return offer.last_verified_at;
  }
  return offer.last_observed_at;
}

export const PLATFORM_LABELS: Record<string, string> = {
  "dujiao-next": "Dujiao-Next",
  "acg-faka": "ACG-Faka",
  "schema-org": "Schema.org",
  woocommerce: "WooCommerce",
  yunmao: "云猫寄售",
  liandong: "链动小铺",
  "16688": "16688",
  "merchant-json": "商家 Feed",
};
