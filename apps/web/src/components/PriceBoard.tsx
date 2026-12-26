import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  ExternalLink,
  LineChart,
  RefreshCw,
  Rss,
  Search,
  ShieldCheck,
  X,
  Zap,
} from "lucide-react";
import {
  fetchAllOffers,
  fetchOfferHistory,
  fetchProducts,
  formatPrice,
  formatRelativeTime,
  fresherTimestamp,
  PLATFORM_LABELS,
  TIER_LABELS,
  verifyOfferLive,
  type HistoryPoint,
  type Offer,
  type ProductSummary,
} from "../lib/api";
import { Select } from "./ui/Select";
import { ThemeToggle } from "./ThemeToggle";

const USD_CNY_EST = 7.25;

const DEFAULT_PRODUCTS: ProductSummary[] = [
  { slug: "chatgpt-plus", brand: "OpenAI", display_name: "ChatGPT Plus", subtitle: "官方 $20/月 · 代充、独享成品号、Team 席位与卡密", official_price_usd: 20, official_period: "month", official_url: "https://openai.com/chatgpt/pricing/", sort_order: 10, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "chatgpt-pro", brand: "OpenAI", display_name: "ChatGPT Pro", subtitle: "官方 $200/月 · 高阶 Pro 档位与直充", official_price_usd: 200, official_period: "month", official_url: "https://openai.com/chatgpt/pricing/", sort_order: 15, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "claude-pro", brand: "Anthropic", display_name: "Claude Pro", subtitle: "官方 $20/月 · Claude Pro 订阅、独享成品号与合租", official_price_usd: 20, official_period: "month", official_url: "https://claude.com/pricing", sort_order: 20, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "claude-max", brand: "Anthropic", display_name: "Claude Max", subtitle: "官方 $100/月起 · Claude Max 5x / 20x 订阅与号源", official_price_usd: 100, official_period: "month", official_url: "https://claude.com/pricing", sort_order: 25, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "cursor-pro", brand: "Cursor", display_name: "Cursor Pro", subtitle: "官方 $20/月 · Cursor Pro / Ultra 订阅与账号", official_price_usd: 20, official_period: "month", official_url: "https://cursor.com/pricing", sort_order: 30, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "gemini-pro", brand: "Google", display_name: "Google AI Pro (Gemini)", subtitle: "官方 $19.99/月 · Gemini AI Pro / Ultra 与家庭组", official_price_usd: 19.99, official_period: "month", official_url: "https://one.google.com/about/google-ai-plans/", sort_order: 40, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "grok-premium", brand: "xAI", display_name: "SuperGrok / X Premium", subtitle: "官方 $30/月 · SuperGrok 与 X Premium+ 订阅", official_price_usd: 30, official_period: "month", official_url: "https://x.ai/grok", sort_order: 50, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
  { slug: "perplexity-pro", brand: "Perplexity", display_name: "Perplexity Pro", subtitle: "官方 $20/月 · Perplexity Pro 月付 / 年付兑换码与成品号", official_price_usd: 20, official_period: "month", official_url: "https://www.perplexity.ai/pro", sort_order: 60, lowest_price_cny: null, median_price_cny: null, offer_count: 0, in_stock_count: 0, anomaly_count: 0, shop_count: 0, latest_observed_at: null },
];

const BRAND_TRACKS = [
  { key: "OpenAI", label: "ChatGPT", slugs: ["chatgpt-plus", "chatgpt-pro"] },
  { key: "Anthropic", label: "Claude", slugs: ["claude-pro", "claude-max"] },
  { key: "Cursor", label: "Cursor", slugs: ["cursor-pro"] },
  { key: "Google", label: "Gemini", slugs: ["gemini-pro"] },
  { key: "xAI", label: "Grok", slugs: ["grok-premium"] },
  { key: "Perplexity", label: "Perplexity", slugs: ["perplexity-pro"] },
];

const DELIVERY_BUCKETS = [
  { value: "all", label: "全部交付形态", short: "全部" },
  { value: "direct_recharge", label: "官方直充 / 代充", short: "官方直充" },
  { value: "finished_account", label: "独享成品号", short: "独享成品" },
  { value: "semi_finished_account", label: "半成品号 / Token", short: "半成品" },
  { value: "team_seat", label: "Team / 家庭车位", short: "Team 车位" },
  { value: "card_code", label: "卡密 / 兑换码", short: "卡密" },
  { value: "shared_pool", label: "共享 / 拼车", short: "拼车" },
  { value: "other", label: "其他形态", short: "其他" },
];

const PLATFORM_OPTIONS = [
  { value: "all", label: "全部公开渠道" },
  { value: "dujiao-next", label: "Dujiao-Next" },
  { value: "acg-faka", label: "ACG-Faka" },
  { value: "schema-org", label: "Schema.org" },
  { value: "woocommerce", label: "WooCommerce" },
  { value: "16688", label: "16688" },
  { value: "merchant-json", label: "商家 Feed" },
];

const SORT_OPTIONS = [
  { value: "price_asc", label: "报价从低到高" },
  { value: "freshest", label: "最近刷新优先" },
  { value: "price_desc", label: "报价从高到低" },
];

const EVENT_LABELS: Record<string, string> = {
  initial: "首次收录",
  price_drop: "降价",
  price_up: "涨价",
  restock: "补货",
  out_of_stock: "售罄",
  observed: "观测更新",
};

interface VerifyState {
  loading: boolean;
  ok?: boolean;
  message?: string;
}

interface HistoryCacheState {
  loading: boolean;
  error?: string;
  points: HistoryPoint[];
}

export function PriceBoard() {
  const [products, setProducts] = useState<ProductSummary[]>(DEFAULT_PRODUCTS);
  const [activeSlug, setActiveSlug] = useState<string>("chatgpt-plus");
  const [rawOffers, setRawOffers] = useState<Offer[]>([]);
  const [loadingOffers, setLoadingOffers] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string>("");

  const [deliveryType, setDeliveryType] = useState<string>("all");
  const [platform, setPlatform] = useState<string>("all");
  const [sort, setSort] = useState<string>("price_asc");
  const [inStockOnly, setInStockOnly] = useState<boolean>(true);
  const [includeAnomaly, setIncludeAnomaly] = useState<boolean>(false);
  const [query, setQuery] = useState<string>("");

  const [verifyMap, setVerifyMap] = useState<Record<number, VerifyState>>({});
  const [expandedOfferId, setExpandedOfferId] = useState<number | null>(null);
  const [historyMap, setHistoryMap] = useState<Record<number, HistoryCacheState>>({});
  const [showAllRows, setShowAllRows] = useState<boolean>(false);
  const historyReqRef = useRef<Record<number, number>>({});

  const activeProduct = useMemo(
    () => products.find((p) => p.slug === activeSlug) || products[0],
    [products, activeSlug],
  );

  const activeTrack = useMemo(
    () => BRAND_TRACKS.find((t) => t.slugs.includes(activeSlug)) || BRAND_TRACKS[0],
    [activeSlug],
  );

  const totalSpotCount = useMemo(
    () => products.reduce((sum, p) => sum + p.in_stock_count, 0),
    [products],
  );

  const trackSummaries = useMemo(() => {
    const bySlug = new Map(products.map((p) => [p.slug, p]));
    return BRAND_TRACKS.map((track) => {
      const items = track.slugs.map((s) => bySlug.get(s)).filter((x): x is ProductSummary => Boolean(x));
      const primary = items[0];
      const lowest = primary?.lowest_price_cny ?? null;
      const inStock = items.reduce((acc, i) => acc + i.in_stock_count, 0);
      const shops = Math.max(0, ...items.map((i) => i.shop_count));
      return { track, lowest, inStock, shops };
    });
  }, [products]);

  const loadProducts = useCallback(async () => {
    try {
      const data = await fetchProducts();
      if (data.products.length > 0) setProducts(data.products);
    } catch {
      // Preserve SSR default tabs while API is unreachable.
    }
  }, []);

  useEffect(() => {
    loadProducts();
  }, [loadProducts]);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoadingOffers(true);
    setErrorMsg("");
    setExpandedOfferId(null);
    setShowAllRows(false);

    fetchAllOffers(activeSlug, ctrl.signal)
      .then(setRawOffers)
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setErrorMsg(err instanceof Error ? err.message : "加载实时报价失败");
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoadingOffers(false);
      });

    return () => ctrl.abort();
  }, [activeSlug]);

  useEffect(() => {
    if (expandedOfferId == null) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setExpandedOfferId(null);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [expandedOfferId]);

  const deliveryLadder = useMemo(() => {
    const map = new Map<string, { count: number; lowest: number | null }>();
    for (const b of DELIVERY_BUCKETS) {
      map.set(b.value, { count: 0, lowest: null });
    }
    for (const of of rawOffers) {
      if (!of.in_stock || of.is_anomaly) continue;
      const allBucket = map.get("all")!;
      allBucket.count++;
      if (of.currency === "CNY" && (allBucket.lowest == null || of.price < allBucket.lowest)) {
        allBucket.lowest = of.price;
      }
      const bucket = map.get(of.delivery_type) || map.get("other")!;
      bucket.count++;
      if (of.currency === "CNY" && (bucket.lowest == null || of.price < bucket.lowest)) {
        bucket.lowest = of.price;
      }
    }
    return DELIVERY_BUCKETS.map((b) => ({
      ...b,
      count: map.get(b.value)?.count ?? 0,
      lowest: map.get(b.value)?.lowest ?? null,
    }));
  }, [rawOffers]);

  const directLowestCNY = useMemo(
    () => deliveryLadder.find((d) => d.value === "direct_recharge")?.lowest ?? null,
    [deliveryLadder],
  );

  const visibleOffers = useMemo(() => {
    const kw = query.trim().toLowerCase();
    const filtered = rawOffers.filter((of) => {
      if (inStockOnly && !of.in_stock) return false;
      if (!includeAnomaly && of.is_anomaly) return false;
      if (deliveryType !== "all" && of.delivery_type !== deliveryType) return false;
      if (platform !== "all" && of.platform !== platform) return false;
      if (kw) {
        const hay = `${of.title} ${of.variant_name} ${of.shop_name} ${of.warranty_label}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });

    const sorted = [...filtered];
    sorted.sort((a, b) => {
      if (sort === "freshest") {
        const dt = Date.parse(fresherTimestamp(b)) - Date.parse(fresherTimestamp(a));
        if (dt !== 0) return dt;
      } else {
        if (a.in_stock !== b.in_stock) return a.in_stock ? -1 : 1;
        if (a.is_anomaly !== b.is_anomaly) return a.is_anomaly ? 1 : -1;
      }
      const aCNY = a.currency === "CNY";
      const bCNY = b.currency === "CNY";
      if (aCNY !== bCNY) return aCNY ? -1 : 1;
      if (a.price !== b.price) return sort === "price_desc" ? b.price - a.price : a.price - b.price;
      return Date.parse(b.last_observed_at) - Date.parse(a.last_observed_at);
    });
    return sorted;
  }, [rawOffers, inStockOnly, includeAnomaly, deliveryType, platform, query, sort]);

  const displayedOffers = useMemo(() => {
    if (showAllRows || query.trim() !== "") return visibleOffers;
    return visibleOffers.slice(0, 25);
  }, [visibleOffers, showAllRows, query]);

  const hiddenRowCount = Math.max(0, visibleOffers.length - displayedOffers.length);

  const hasActiveFilters =
    deliveryType !== "all" || platform !== "all" || !inStockOnly || includeAnomaly || query.trim() !== "";

  const resetFilters = () => {
    setDeliveryType("all");
    setPlatform("all");
    setInStockOnly(true);
    setIncludeAnomaly(false);
    setQuery("");
    setSort("price_asc");
  };

  const handleVerify = async (offer: Offer) => {
    setVerifyMap((prev) => ({ ...prev, [offer.id]: { loading: true } }));
    try {
      const res = await verifyOfferLive(offer.id);
      setRawOffers((prev) => prev.map((it) => (it.id === offer.id ? res.offer : it)));
      const suffix = res.cached ? "" : ` (${res.latency_ms}ms)`;
      setVerifyMap((prev) => ({
        ...prev,
        [offer.id]: { loading: false, ok: res.verified, message: `${res.message}${suffix}` },
      }));
      if (res.changed) loadProducts();
    } catch (err) {
      setVerifyMap((prev) => ({
        ...prev,
        [offer.id]: {
          loading: false,
          ok: false,
          message: err instanceof Error ? err.message : "核验失败，请以原站为准",
        },
      }));
    }
  };

  const toggleHistory = async (offer: Offer) => {
    if (expandedOfferId === offer.id) {
      setExpandedOfferId(null);
      return;
    }
    setExpandedOfferId(offer.id);
    const reqId = (historyReqRef.current[offer.id] || 0) + 1;
    historyReqRef.current[offer.id] = reqId;
    setHistoryMap((prev) => ({
      ...prev,
      [offer.id]: { loading: true, points: prev[offer.id]?.points ?? [] },
    }));
    try {
      const res = await fetchOfferHistory(offer.id, 30);
      if (historyReqRef.current[offer.id] === reqId) {
        setHistoryMap((prev) => ({
          ...prev,
          [offer.id]: { loading: false, points: res.history },
        }));
      }
    } catch (err) {
      if (historyReqRef.current[offer.id] === reqId) {
        setHistoryMap((prev) => ({
          ...prev,
          [offer.id]: {
            loading: false,
            error: err instanceof Error ? err.message : "加载历史走势失败",
            points: [],
          },
        }));
      }
    }
  };

  const officialCNYRef = (activeProduct?.official_price_usd ?? 0) * USD_CNY_EST;

  const selectBrand = (slug: string) => {
    if (slug !== activeSlug) {
      setActiveSlug(slug);
      setDeliveryType("all");
    }
  };

  return (
    <>
      <header className="pt-header">
        <div className="pt-header-inner">
          <a href="/" className="pt-brand">
            <span className="pt-brand-mark mono" aria-hidden="true">PT</span>
            <span className="pt-brand-text">
              <span className="pt-brand-name">PriceTape</span>
              <span className="pt-brand-sub">AI 订阅实时比价</span>
            </span>
          </a>

          <div className="pt-global-search">
            <Search size={13} strokeWidth={1.8} className="pt-search-icon" />
            <input
              type="search"
              className="pt-search-input"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索商品标题、规格、质保或店铺名称..."
              aria-label="搜索报价"
            />
            {query && (
              <button
                type="button"
                className="pt-search-clear"
                onClick={() => setQuery("")}
                aria-label="清除搜索"
              >
                <X size={13} />
              </button>
            )}
          </div>

          <div className="pt-header-facts" aria-label="采集机制摘要">
            <span>免反爬直连</span>
            <span className="pt-fact-sep">/</span>
            <span>5m–15m 分级刷新</span>
            <span className="pt-fact-sep">/</span>
            <span>点前秒级核验</span>
          </div>

          <div className="pt-header-right">
            <span className="pt-live-counter" title="全站免反爬公开渠道当前可比现货总数">
              <span className="pt-live-dot" aria-hidden="true" />
              全站现货 <span className="mono">{totalSpotCount}</span>
            </span>
            <a className="pt-header-link" href="/atom.xml" target="_blank" rel="noopener">
              <Rss size={12} strokeWidth={1.8} />
              Atom
            </a>
            <a className="pt-header-link" href="/llms.txt" target="_blank" rel="noopener">
              API
            </a>
            <ThemeToggle />
          </div>
        </div>
      </header>

      <nav className="pt-mobile-brandbar" aria-label="6 大 AI 品牌切换">
        <div className="pt-mobile-brand-list">
          {trackSummaries.map(({ track, lowest }) => {
            const active = track.key === activeTrack.key;
            return (
              <button
                key={track.key}
                type="button"
                className={`pt-mobile-brand-tab ${active ? "active" : ""}`}
                onClick={() => {
                  if (!active) selectBrand(track.slugs[0]);
                }}
              >
                <span>{track.label}</span>
                <span className="low mono">{lowest != null ? formatPrice(lowest, "CNY") : "—"}</span>
              </button>
            );
          })}
        </div>
      </nav>

      <div className="pt-workspace">
        <aside className="pt-rail" aria-label="品牌与交付形态导览">
          <section className="pt-module">
            <div className="pt-module-head red">
              <span>6 大 AI 订阅品牌</span>
              <span className="pt-module-head-meta">最低现货</span>
            </div>
            <ul className="pt-brand-list">
              {trackSummaries.map(({ track, lowest, inStock, shops }) => {
                const active = track.key === activeTrack.key;
                return (
                  <li key={track.key}>
                    <button
                      type="button"
                      className={`pt-brand-row ${active ? "active" : ""}`}
                      onClick={() => {
                        if (!active) selectBrand(track.slugs[0]);
                      }}
                    >
                      <span className="pt-brand-row-left">
                        <span className="pt-brand-row-title">
                          {active && <span className="pt-active-square" aria-hidden="true" />}
                          {track.label}
                        </span>
                        <span className="pt-brand-row-meta">
                          {track.key} · <span className="tabular">{shops}</span> 店
                        </span>
                      </span>
                      <span className="pt-brand-row-right">
                        <span className={`pt-brand-row-price mono ${lowest == null ? "empty" : ""}`}>
                          {lowest != null ? formatPrice(lowest, "CNY") : "暂无"}
                        </span>
                        <span className="pt-brand-row-stock">
                          <span className="tabular">{inStock}</span> 现货
                        </span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>

          <section className="pt-module">
            <div className="pt-module-head">
              <span>按交付形态比价</span>
              <span className="pt-module-head-meta">现货底价</span>
            </div>
            <ul className="pt-ladder-list">
              {deliveryLadder.map((bucket) => {
                const isSelected = deliveryType === bucket.value;
                const empty = bucket.value !== "all" && bucket.count === 0;
                return (
                  <li key={bucket.value}>
                    <button
                      type="button"
                      className={`pt-ladder-btn ${isSelected ? "active" : ""}`}
                      disabled={empty}
                      onClick={() => setDeliveryType(bucket.value)}
                    >
                      <span className="pt-ladder-label">
                        <span>{bucket.label}</span>
                        <span className="pt-ladder-cnt tabular">({bucket.count})</span>
                      </span>
                      <span className="pt-ladder-price mono">
                        {bucket.lowest != null ? formatPrice(bucket.lowest, "CNY") : "—"}
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>

          <section className="pt-module">
            <div className="pt-module-head">
              <span>中立声明与价格口径</span>
            </div>
            <div className="pt-notice-body">
              <p>仅索引公开免反爬店铺接口，不参与交易、不代收款、不存任何卡密或凭据。</p>
              <p>
                低于 ¥1、含占位词或低于同形态中位价 40% 的异常报价默认折叠；相对官网折幅按{" "}
                <span className="mono">1 USD ≈ ¥{USD_CNY_EST}</span> 估算。
              </p>
            </div>
          </section>
        </aside>

        <main className="pt-main">
          {activeProduct && (
            <section className="pt-summary" aria-label="当前产品行情基准">
              <div className="pt-sum-cell">
                <div className="pt-sum-head">
                  <h1 className="pt-sum-title">{activeProduct.display_name}</h1>
                  {activeTrack.slugs.length > 1 && (
                    <div className="pt-subtier-group" role="tablist" aria-label="订阅档位切换">
                      {activeTrack.slugs.map((slug) => {
                        const p = products.find((x) => x.slug === slug);
                        if (!p) return null;
                        return (
                          <button
                            key={slug}
                            type="button"
                            role="tab"
                            aria-selected={slug === activeSlug}
                            className={`pt-subtier-btn ${slug === activeSlug ? "active" : ""}`}
                            onClick={() => selectBrand(slug)}
                          >
                            {p.display_name.replace(/^(ChatGPT|Claude)\s+/i, "")}
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>
                <div className="pt-sum-sub">
                  <a
                    className="pt-official-link"
                    href={activeProduct.official_url}
                    target="_blank"
                    rel="noopener noreferrer nofollow"
                  >
                    官网 <span className="mono">{formatPrice(activeProduct.official_price_usd, "USD")}</span>/
                    {activeProduct.official_period === "month" ? "月" : activeProduct.official_period}
                    <ExternalLink size={11} />
                  </a>
                  <span className="mono">≈ ¥{officialCNYRef.toFixed(0)}</span>
                  <span>
                    覆盖 <strong className="tabular">{activeProduct.shop_count}</strong> 家公开店铺
                  </span>
                </div>
              </div>

              <div className="pt-sum-cell">
                <span className="pt-sum-lbl">可比现货最低</span>
                <span className="pt-sum-val hero-low">{formatPrice(activeProduct.lowest_price_cny, "CNY")}</span>
                <span className="pt-sum-note">
                  <span className="tabular">{activeProduct.in_stock_count}</span> 条正常现货
                </span>
              </div>

              <div className="pt-sum-cell">
                <span className="pt-sum-lbl">官方直充最低</span>
                <span className="pt-sum-val red">{formatPrice(directLowestCNY, "CNY")}</span>
                <span className="pt-sum-note">充自己账号 / 官充</span>
              </div>

              <div className="pt-sum-cell">
                <span className="pt-sum-lbl">现货中位价</span>
                <span className="pt-sum-val">{formatPrice(activeProduct.median_price_cny, "CNY")}</span>
                <span className="pt-sum-note">防极低价失真</span>
              </div>

              <div className="pt-sum-cell">
                <span className="pt-sum-lbl">最近实时刷新</span>
                <span className="pt-sum-val ok">{formatRelativeTime(activeProduct.latest_observed_at)}</span>
                <span className="pt-sum-note">5m–15m 分级直连</span>
              </div>
            </section>
          )}

          <div className="pt-mobile-ladder" aria-label="交付形态快速筛选">
            {deliveryLadder.map((b) => {
              if (b.value !== "all" && b.count === 0) return null;
              return (
                <button
                  key={b.value}
                  type="button"
                  className={`pt-toggle ${deliveryType === b.value ? "active" : ""}`}
                  style={{ whiteSpace: "nowrap" }}
                  onClick={() => setDeliveryType(b.value)}
                >
                  {b.short}
                  <span className="mono">{b.lowest != null ? formatPrice(b.lowest, "CNY") : ""}</span>
                </button>
              );
            })}
          </div>

          <section className="pt-controls-box" aria-label="交付切页与筛选">
            <div className="pt-slice-tabs">
              <div className="pt-slice-list" role="tablist" aria-label="交付形态快捷切换">
                {deliveryLadder.map((b) => {
                  if (b.value !== "all" && b.count === 0) return null;
                  const active = deliveryType === b.value;
                  return (
                    <button
                      key={b.value}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      className={`pt-slice-tab ${active ? "active" : ""}`}
                      onClick={() => setDeliveryType(b.value)}
                    >
                      <span>{b.short}</span>
                      {b.lowest != null && <span className="slice-low mono">{formatPrice(b.lowest, "CNY")}</span>}
                    </button>
                  );
                })}
              </div>
              <div className="pt-result-meta">
                <span>
                  共 <strong className="tabular">{visibleOffers.length}</strong> 条
                </span>
                {hasActiveFilters && (
                  <button type="button" className="pt-reset-link" onClick={resetFilters}>
                    重置筛选
                  </button>
                )}
              </div>
            </div>

            <div className="pt-filterbar">
              <div className="pt-filter-group">
                <Select value={platform} onValueChange={setPlatform} options={PLATFORM_OPTIONS} ariaLabel="来源渠道" />
                <Select value={sort} onValueChange={setSort} options={SORT_OPTIONS} ariaLabel="排序方式" />

                <button
                  type="button"
                  className={`pt-toggle ${inStockOnly ? "active" : ""}`}
                  onClick={() => setInStockOnly((v) => !v)}
                >
                  <CheckCircle2 size={13} strokeWidth={2} />
                  仅看有货
                </button>

                <button
                  type="button"
                  className={`pt-toggle warn ${includeAnomaly ? "active" : ""}`}
                  onClick={() => setIncludeAnomaly((v) => !v)}
                >
                  <AlertTriangle size={13} strokeWidth={2} />
                  异常低价 (<span className="tabular">{activeProduct?.anomaly_count ?? 0}</span>)
                </button>
              </div>
            </div>
          </section>

          <section className="pt-table-wrap" aria-label="公开渠道实时报价表">
            {loadingOffers ? (
              <table className="pt-table">
                <thead>
                  <tr>
                    <th className="center">#</th>
                    <th className="num">报价</th>
                    <th className="num">省幅</th>
                    <th>商品与交付形态</th>
                    <th>店铺与时效</th>
                    <th>现货</th>
                    <th>核验与购买</th>
                  </tr>
                </thead>
                <tbody>
                  {[1, 2, 3, 4, 5, 6, 7, 8].map((n) => (
                    <tr key={n} className="pt-row">
                      <td className="pt-rank-cell"><span className="pt-skel-bar" style={{ width: 18 }} /></td>
                      <td className="pt-price-cell"><span className="pt-skel-bar" style={{ width: 64 }} /></td>
                      <td className="pt-delta-cell"><span className="pt-skel-bar" style={{ width: 42 }} /></td>
                      <td>
                        <span className="pt-skel-bar" style={{ width: "68%", marginBottom: 4 }} />
                        <br />
                        <span className="pt-skel-bar" style={{ width: "36%", height: 10 }} />
                      </td>
                      <td className="pt-shop-cell"><span className="pt-skel-bar" style={{ width: 120 }} /></td>
                      <td className="pt-stock-cell"><span className="pt-skel-bar" style={{ width: 52 }} /></td>
                      <td className="pt-actions-cell"><span className="pt-skel-bar" style={{ width: 188 }} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            ) : errorMsg ? (
              <div className="pt-state-box">
                <div className="pt-state-title">实时报价拉取失败：{errorMsg}</div>
                <div>请检查本地或线上 API 服务是否正常响应，然后重试。</div>
                <div className="pt-state-actions">
                  <button
                    type="button"
                    className="pt-btn primary"
                    onClick={() => {
                      setLoadingOffers(true);
                      setErrorMsg("");
                      fetchAllOffers(activeSlug)
                        .then(setRawOffers)
                        .catch((e) => setErrorMsg(e instanceof Error ? e.message : "加载失败"))
                        .finally(() => setLoadingOffers(false));
                    }}
                  >
                    重新加载
                  </button>
                </div>
              </div>
            ) : visibleOffers.length === 0 ? (
              <div className="pt-state-box">
                <div className="pt-state-title">当前筛选条件下暂无匹配报价</div>
                <div>
                  可以切换其他交付形态、取消“仅看有货”，或展开已折叠的异常低价检查更多历史记录。
                </div>
                {hasActiveFilters && (
                  <div className="pt-state-actions">
                    <button type="button" className="pt-btn primary" onClick={resetFilters}>
                      恢复默认现货视图
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <table className="pt-table">
                <thead>
                  <tr>
                    <th className="center">#</th>
                    <th className="num">报价</th>
                    <th className="num">省幅</th>
                    <th>商品与交付形态</th>
                    <th>店铺与时效</th>
                    <th>现货</th>
                    <th>核验与购买</th>
                  </tr>
                </thead>
                <tbody>
                  {displayedOffers.map((offer, idx) => {
                    const rank = idx + 1;
                    const isTopDeal = sort === "price_asc" && offer.in_stock && !offer.is_anomaly && rank <= 3;
                    const vs = verifyMap[offer.id];
                    const isExpanded = expandedOfferId === offer.id;
                    const hist = historyMap[offer.id];
                    const freshIso = fresherTimestamp(offer);
                    const deltaPct =
                      offer.currency === "CNY" && officialCNYRef > 0
                        ? Math.round(((offer.price - officialCNYRef) / officialCNYRef) * 100)
                        : null;
                    const isDirect = offer.delivery_type === "direct_recharge";

                    return (
                      <Fragment key={offer.id}>
                        <tr
                          className={`pt-row ${offer.is_anomaly ? "anomaly" : ""} ${isExpanded ? "expanded" : ""}`}
                        >
                          <td className="pt-rank-cell">
                            {isTopDeal ? (
                              <span className={`pt-rank-badge mono r${rank}`}>{rank}</span>
                            ) : (
                              <span className="pt-rank-num mono">{rank}</span>
                            )}
                          </td>

                          <td className={`pt-price-cell ${offer.in_stock ? "" : "out"}`}>
                            <div className={`pt-price-val mono ${isTopDeal ? "top-deal" : ""}`}>
                              {formatPrice(offer.price, offer.currency)}
                            </div>
                            {offer.last_verified_at && (
                              <div className="pt-verified-seal">
                                <ShieldCheck size={11} strokeWidth={2} />
                                实核 {formatRelativeTime(offer.last_verified_at)}
                              </div>
                            )}
                            {offer.is_anomaly && <span className="pt-tag warn">异常</span>}
                          </td>

                          <td className="pt-delta-cell">
                            {deltaPct != null ? (
                              <span className={`pt-delta-badge mono ${deltaPct <= 0 ? "save" : "over"}`}>
                                {deltaPct <= 0 ? `省${Math.abs(deltaPct)}%` : `+${deltaPct}%`}
                              </span>
                            ) : (
                              <span className="mono" style={{ color: "var(--ink-muted)" }}>—</span>
                            )}
                          </td>

                          <td>
                            <div className="pt-title-main">
                              {offer.title}
                              {offer.variant_name && (
                                <span className="pt-variant-sep"> · {offer.variant_name}</span>
                              )}
                            </div>
                            <div className="pt-tags">
                              <span className={`pt-tag ${isDirect ? "delivery-hot" : ""}`}>
                                {offer.delivery_label}
                              </span>
                              {offer.auto_delivery && (
                                <span className="pt-tag ok">
                                  <Zap size={10} strokeWidth={2.2} />
                                  自动发货
                                </span>
                              )}
                              {offer.warranty_label && <span className="pt-tag">{offer.warranty_label}</span>}
                              {(offer.risk_flags ?? []).map((flag) => (
                                <span key={flag} className="pt-tag warn">
                                  {flag}
                                </span>
                              ))}
                            </div>
                            {offer.is_anomaly && offer.anomaly_reason && (
                              <div className="pt-anomaly-note">{offer.anomaly_reason}</div>
                            )}
                          </td>

                          <td className="pt-shop-cell">
                            <div className="pt-shop-name" title={offer.shop_name}>{offer.shop_name}</div>
                            <div className="pt-shop-inline-meta">
                              <span>{PLATFORM_LABELS[offer.platform] || offer.platform}</span>
                              <span>/</span>
                              <span>{TIER_LABELS[offer.shop_tier] || offer.shop_tier}</span>
                              <span>·</span>
                              <span className="tabular">{formatRelativeTime(freshIso)}</span>
                            </div>
                          </td>

                          <td className="pt-stock-cell">
                            {offer.in_stock ? (
                              <span className="pt-tag ok">
                                {offer.stock_count != null ? (
                                  <>余 <span className="mono">{offer.stock_count}</span></>
                                ) : (
                                  "现货"
                                )}
                              </span>
                            ) : (
                              <span className="pt-tag danger">售罄</span>
                            )}
                          </td>

                          <td className="pt-actions-cell">
                            <div className="pt-btn-row">
                              <a
                                className={`pt-btn ${isTopDeal ? "primary" : "primary-outline"}`}
                                href={offer.source_url}
                                target="_blank"
                                rel="noopener noreferrer nofollow"
                              >
                                前往店铺
                                <ChevronRight size={13} strokeWidth={2.2} />
                              </a>

                              {offer.shop_verifiable && (
                                <button
                                  type="button"
                                  className="pt-btn"
                                  disabled={vs?.loading}
                                  onClick={() => handleVerify(offer)}
                                  title="直连上游公开接口实时复核最新价格与库存（60 秒冷却）"
                                >
                                  <RefreshCw size={11} className={vs?.loading ? "spin" : ""} />
                                  {vs?.loading ? "核验中" : "核验库存"}
                                </button>
                              )}

                              <button
                                type="button"
                                className={`pt-btn ${isExpanded ? "active" : ""}`}
                                onClick={() => toggleHistory(offer)}
                                aria-expanded={isExpanded}
                                title="在下方展开近 30 天价格与库存变动"
                              >
                                <LineChart size={11} />
                                走势
                                {isExpanded ? <ChevronUp size={11} /> : <ChevronDown size={11} />}
                              </button>
                            </div>

                            {vs?.message && (
                              <div className={`pt-verify-msg ${vs.ok ? "ok" : "warn"}`}>{vs.message}</div>
                            )}
                          </td>
                        </tr>

                        {isExpanded && (
                          <tr className="pt-history-row">
                            <td colSpan={7}>
                              <InlineHistoryPanel offer={offer} state={hist} onClose={() => setExpandedOfferId(null)} />
                            </td>
                          </tr>
                        )}
                      </Fragment>
                    );
                  })}
                </tbody>
              </table>
            )}
            {!loadingOffers && !errorMsg && hiddenRowCount > 0 && (
              <button type="button" className="pt-more-bar" onClick={() => setShowAllRows(true)}>
                展开全部 <span className="tabular">{visibleOffers.length}</span> 条报价（还有{" "}
                <span className="tabular">{hiddenRowCount}</span> 条）
                <ChevronDown size={14} />
              </button>
            )}
          </section>
        </main>
      </div>

      <footer className="pt-footer">
        <div>
          中立声明：PriceTape（price.ljhboard.cn）仅整理免反爬公开渠道的第三方报价与库存观测，不参与交易、不代收款、不担保售后；下单前请以原站最新价格与质保条款为准。
        </div>
        <div className="mono">price.ljhboard.cn</div>
      </footer>
    </>
  );
}

function InlineHistoryPanel({
  offer,
  state,
  onClose,
}: {
  offer: Offer;
  state?: HistoryCacheState;
  onClose: () => void;
}) {
  if (!state || state.loading) {
    return (
      <div className="pt-history-panel">
        <div className="pt-history-chart">
          <span className="pt-skel-bar" style={{ width: "60%", marginBottom: 8 }} />
          <br />
          <span className="pt-skel-bar" style={{ width: "100%", height: 52 }} />
        </div>
        <div className="pt-history-events" style={{ padding: 10 }}>
          <span className="pt-skel-bar" style={{ width: "80%" }} />
        </div>
      </div>
    );
  }

  if (state.error) {
    return (
      <div className="pt-history-panel">
        <div style={{ fontSize: 12, color: "var(--warn)" }}>加载近 30 天记录失败：{state.error}</div>
        <div style={{ textAlign: "right" }}>
          <button type="button" className="pt-btn" onClick={onClose}>收起</button>
        </div>
      </div>
    );
  }

  const points = state.points;
  if (points.length === 0) {
    return (
      <div className="pt-history-panel">
        <div style={{ fontSize: 12, color: "var(--ink-muted)" }}>近 30 天暂无更多变动记录。</div>
        <div style={{ textAlign: "right" }}>
          <button type="button" className="pt-btn" onClick={onClose}>收起</button>
        </div>
      </div>
    );
  }

  const prices = points.map((p) => p.price);
  const min = Math.min(...prices);
  const max = Math.max(...prices);
  const span = max - min || 1;
  const w = 440;
  const h = 72;
  const pad = 10;
  const coords = points.map((p, i) => {
    const x = points.length === 1 ? w / 2 : pad + (i / (points.length - 1)) * (w - pad * 2);
    const y = h - pad - ((p.price - min) / span) * (h - pad * 2);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  return (
    <div className="pt-history-panel">
      <div className="pt-history-chart">
        <div className="pt-history-head">
          <strong>近 30 天价格轨迹 · {offer.shop_name}</strong>
          <span className="mono">
            低 {formatPrice(min, points[0].currency)} / 高 {formatPrice(max, points[0].currency)}
          </span>
        </div>
        <svg viewBox={`0 0 ${w} ${h}`} width="100%" height={h} role="img" aria-label="近 30 天价格变化折线图">
          <line x1={pad} y1={pad} x2={w - pad} y2={pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <line x1={pad} y1={h - pad} x2={w - pad} y2={h - pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <polyline
            fill="none"
            stroke="var(--red-ink)"
            strokeWidth="2"
            strokeLinejoin="miter"
            points={coords.join(" ")}
          />
          {coords.map((pt, i) => {
            const [cx, cy] = pt.split(",");
            return <circle key={i} cx={cx} cy={cy} r="3.2" fill="var(--red-ink)" />;
          })}
        </svg>
      </div>

      <div className="pt-history-events">
        {[...points].reverse().slice(0, 12).map((pt, idx) => (
          <div key={`${pt.recorded_at}-${idx}`} className="pt-history-event">
            <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <span className={`pt-tag ${pt.event_type === "price_drop" || pt.event_type === "restock" ? "ok" : ""}`}>
                {EVENT_LABELS[pt.event_type] || pt.event_type}
              </span>
              <strong className="mono">{formatPrice(pt.price, pt.currency)}</strong>
              <span style={{ color: "var(--ink-muted)" }}>
                {pt.in_stock ? (pt.stock_count != null ? `余 ${pt.stock_count}` : "有货") : "售罄"}
              </span>
            </div>
            <span className="mono" style={{ color: "var(--ink-muted)" }}>
              {new Date(pt.recorded_at).toLocaleString("zh-CN", {
                month: "2-digit",
                day: "2-digit",
                hour: "2-digit",
                minute: "2-digit",
              })}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
