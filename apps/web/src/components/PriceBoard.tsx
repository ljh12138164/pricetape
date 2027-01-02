import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Skeleton, { SkeletonTheme } from "react-loading-skeleton";
import {
  ChevronDown,
  ChevronRight,
  ExternalLink,
  LineChart,
  PlusCircle,
  RefreshCw,
  Rss,
  Search,
  ShieldCheck,
  X,
  Zap,
} from "lucide-react";
import {
  DEFAULT_USD_CNY,
  fetchOfferHistory,
  fetchAllOffers,
  fetchProducts,
  formatPrice,
  formatRelativeTime,
  fresherTimestamp,
  PLATFORM_LABELS,
  verifyOfferLive,
  type FeedEvent,
  type FXInfo,
  type HistoryPoint,
  type Offer,
  type ProductSummary,
} from "../lib/api";
import { displayOfferBadges, filterOffers, matchesDelivery, minimumCny } from "../lib/offerFilters";
import { isJumpDisclaimerSkipped, parseOutboundTarget } from "../lib/jumpDisclaimer";
import { PRODUCT_SEO_BY_SLUG, PRODUCT_SEO_LIST } from "../lib/productSeo";
import { OutboundDisclaimerDialog } from "./OutboundDisclaimerDialog";
import { OfferDetailDialog } from "./OfferDetailDialog";
import { DELIVERY_OPTIONS, INITIAL_FILTERS, QuoteFilters } from "./QuoteFilters";
import { SubmitShopDialog } from "./SubmitShopDialog";
import { ThemeToggle } from "./ThemeToggle";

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

const EVENT_LABELS: Record<string, string> = {
  initial: "初次记录",
  price_drop: "降价",
  price_up: "涨价",
  restock: "补货",
  out_of_stock: "售罄",
  observed: "例行更新",
};

export interface VerifyState {
  loading: boolean;
  ok?: boolean;
  message?: string;
}

export interface HistoryCacheState {
  loading: boolean;
  error?: string;
  points: HistoryPoint[];
}

interface PriceBoardProps {
  initialSlug?: string;
  initialProducts?: ProductSummary[];
  initialOffers?: Offer[];
}

export function PriceBoard({ initialSlug = "chatgpt-plus", initialProducts, initialOffers }: PriceBoardProps = {}) {
  const [products, setProducts] = useState<ProductSummary[]>(
    initialProducts && initialProducts.length > 0 ? initialProducts : DEFAULT_PRODUCTS,
  );
  const [activeSlug, setActiveSlug] = useState<string>(initialSlug);
  const hasSeedOffers = Boolean(initialOffers && initialOffers.length > 0);
  const [rawOffers, setRawOffers] = useState<Offer[]>(hasSeedOffers ? initialOffers! : []);
  const [loadingOffers, setLoadingOffers] = useState<boolean>(!hasSeedOffers);
  const seededSlugRef = useRef<string | null>(hasSeedOffers ? initialSlug : null);
  const [errorMsg, setErrorMsg] = useState<string>("");

  const [filters, setFilters] = useState(INITIAL_FILTERS);
  const { deliveryType, sort, query } = filters;
  const updateFilters = (patch: Partial<typeof INITIAL_FILTERS>) => setFilters((prev) => ({ ...prev, ...patch }));
  const urlFiltersReadyRef = useRef(false);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.toString()) {
      const patch: Partial<typeof INITIAL_FILTERS> = {};
      const delivery = params.get("delivery");
      if (delivery && DELIVERY_OPTIONS.some((o) => o.value === delivery)) patch.deliveryType = delivery;
      const sortParam = params.get("sort");
      if (sortParam && ["price_asc", "monthly_asc", "freshest", "price_desc"].includes(sortParam)) patch.sort = sortParam;
      const q = params.get("q");
      if (q) patch.query = q;
      if (params.get("stock") === "all") patch.inStockOnly = false;
      if (params.get("auto") === "1") patch.autoDelivery = true;
      const warranty = params.get("warranty");
      if (warranty && ["covered", "login", "none", "unknown"].includes(warranty)) patch.warranty = warranty;
      const period = params.get("period");
      if (period && ["short", "month", "quarter", "half", "year", "twoYears", "unknown"].includes(period)) patch.period = period;
      const platform = params.get("platform");
      if (platform) patch.platform = platform;
      if (params.get("anomaly") === "1") patch.includeAnomaly = true;
      if (Object.keys(patch).length > 0) setFilters((prev) => ({ ...prev, ...patch }));
    }
    urlFiltersReadyRef.current = true;
  }, []);

  useEffect(() => {
    if (!urlFiltersReadyRef.current) return;
    const p = new URLSearchParams();
    if (filters.deliveryType !== INITIAL_FILTERS.deliveryType) p.set("delivery", filters.deliveryType);
    if (filters.sort !== INITIAL_FILTERS.sort) p.set("sort", filters.sort);
    if (filters.query.trim()) p.set("q", filters.query.trim());
    if (!filters.inStockOnly) p.set("stock", "all");
    if (filters.autoDelivery) p.set("auto", "1");
    if (filters.warranty !== INITIAL_FILTERS.warranty) p.set("warranty", filters.warranty);
    if (filters.period !== INITIAL_FILTERS.period) p.set("period", filters.period);
    if (filters.platform !== INITIAL_FILTERS.platform) p.set("platform", filters.platform);
    if (filters.includeAnomaly) p.set("anomaly", "1");
    const qs = p.toString();
    const nextUrl = qs ? `${window.location.pathname}?${qs}` : window.location.pathname;
    if (nextUrl !== window.location.pathname + window.location.search) {
      window.history.replaceState(null, "", nextUrl);
    }
  }, [filters]);
  const [timeTick, setTimeTick] = useState(0);

  const [verifyMap, setVerifyMap] = useState<Record<number, VerifyState>>({});
  const [detailOfferId, setDetailOfferId] = useState<number | null>(null);
  const [jumpOffer, setJumpOffer] = useState<Offer | null>(null);
  const [submitOpen, setSubmitOpen] = useState(false);
  const [fxInfo, setFxInfo] = useState<FXInfo | null>(null);
  const [totalShops, setTotalShops] = useState<number | null>(null);
  const [recentEvents, setRecentEvents] = useState<FeedEvent[]>([]);
  const [reloadTick, setReloadTick] = useState(0);
  const [historyMap, setHistoryMap] = useState<Record<number, HistoryCacheState>>({});
  const [showAllRows, setShowAllRows] = useState<boolean>(false);
  const historyReqRef = useRef<Record<number, number>>({});
  const tableScrollRef = useRef<HTMLDivElement | null>(null);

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
      if (data.fx && data.fx.usd_cny > 0) setFxInfo(data.fx);
      if (typeof data.total_shops === "number" && data.total_shops > 0) setTotalShops(data.total_shops);
      if (Array.isArray(data.recent_events)) setRecentEvents(data.recent_events.slice(0, 3));
    } catch {
      // Preserve SSR default tabs while API is unreachable.
    }
  }, []);

  useEffect(() => {
    loadProducts();
  }, [loadProducts]);

  useEffect(() => {
    const ctrl = new AbortController();
    const isUsingSeed = seededSlugRef.current === activeSlug;
    seededSlugRef.current = null;
    if (!isUsingSeed) {
      setLoadingOffers(true);
    }
    setErrorMsg("");
    setDetailOfferId(null);
    setShowAllRows(false);

    const runFetch = () => {
      fetchAllOffers(activeSlug, ctrl.signal)
        .then(setRawOffers)
        .catch((err) => {
          if (err instanceof DOMException && err.name === "AbortError") return;
          if (!isUsingSeed) {
            setErrorMsg(err instanceof Error ? err.message : "价格加载失败");
          }
        })
        .finally(() => {
          if (!ctrl.signal.aborted) setLoadingOffers(false);
        });
    };

    if (isUsingSeed && reloadTick === 0) {
      const w = window as Window & {
        requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number;
        cancelIdleCallback?: (id: number) => void;
      };
      if (typeof w.requestIdleCallback === "function") {
        const idleId = w.requestIdleCallback(runFetch, { timeout: 1200 });
        return () => {
          w.cancelIdleCallback?.(idleId);
          ctrl.abort();
        };
      }
      const tid = window.setTimeout(runFetch, 800);
      return () => {
        window.clearTimeout(tid);
        ctrl.abort();
      };
    }

    runFetch();
    return () => ctrl.abort();
  }, [activeSlug, reloadTick]);

  useEffect(() => {
    tableScrollRef.current?.scrollTo({ top: 0 });
  }, [activeSlug, filters]);

  useEffect(() => {
    if (filters.minutes === "all") return;
    const timer = window.setInterval(() => setTimeTick((n) => n + 1), 30_000);
    return () => window.clearInterval(timer);
  }, [filters.minutes]);

  const detailOffer = useMemo(
    () => (detailOfferId != null ? rawOffers.find((o) => o.id === detailOfferId) ?? null : null),
    [rawOffers, detailOfferId],
  );

  const directLowestCNY = useMemo(
    () => minimumCny(rawOffers.filter((o) => o.delivery_type === "direct_recharge")),
    [rawOffers],
  );

  const eligibleOffers = useMemo(() => filterOffers(rawOffers, filters), [rawOffers, filters, timeTick]);

  const anomalyCount = useMemo(() => {
    const anomalies = rawOffers.filter((o) => o.is_anomaly && matchesDelivery(o.delivery_type, deliveryType));
    return filterOffers(anomalies, { ...filters, includeAnomaly: true }).length;
  }, [rawOffers, filters, deliveryType, timeTick]);

  const deliveryLadder = useMemo(() => {
    const accountType = matchesDelivery(deliveryType, "account") ? deliveryType : "account";
    return DELIVERY_OPTIONS
      .filter((b) => b.value === accountType || (b.value !== "account" && !matchesDelivery(b.value, "account")))
      .map((b) => {
        const rows = eligibleOffers.filter((o) => matchesDelivery(o.delivery_type, b.value));
        return { ...b, count: rows.length, lowest: minimumCny(rows) };
      });
  }, [eligibleOffers, deliveryType]);

  const visibleOffers = useMemo(() => {
    const sorted = eligibleOffers.filter((o) => matchesDelivery(o.delivery_type, deliveryType));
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
      if (sort === "monthly_asc") {
        const aHas = a.monthly_price_cny != null;
        const bHas = b.monthly_price_cny != null;
        if (aHas !== bHas) return aHas ? -1 : 1;
        if (aHas && bHas && a.monthly_price_cny !== b.monthly_price_cny) {
          return a.monthly_price_cny! - b.monthly_price_cny!;
        }
      }
      if (a.price !== b.price) return sort === "price_desc" ? b.price - a.price : a.price - b.price;
      return Date.parse(b.last_observed_at) - Date.parse(a.last_observed_at) || a.id - b.id;
    });
    return sorted;
  }, [eligibleOffers, deliveryType, sort]);

  const displayedOffers = useMemo(() => {
    if (showAllRows || query.trim() !== "") return visibleOffers;
    return visibleOffers.slice(0, 25);
  }, [visibleOffers, showAllRows, query]);

  const hiddenRowCount = Math.max(0, visibleOffers.length - displayedOffers.length);

  const hasActiveFilters = (Object.keys(INITIAL_FILTERS) as (keyof typeof INITIAL_FILTERS)[])
    .some((key) => filters[key] !== INITIAL_FILTERS[key]);

  const resetFilters = () => setFilters(INITIAL_FILTERS);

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
          message: err instanceof Error ? err.message : "没查到最新库存，以原店为准",
        },
      }));
    }
  };

  const openOfferDetail = async (offer: Offer) => {
    setDetailOfferId(offer.id);
    if (historyMap[offer.id] && !historyMap[offer.id].error) return;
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

  const usdCnyRate = fxInfo?.usd_cny && fxInfo.usd_cny > 0 ? fxInfo.usd_cny : DEFAULT_USD_CNY;
  const officialCNYRef = (activeProduct?.official_price_usd ?? 0) * usdCnyRate;

  const selectBrand = (slug: string) => {
    if (slug !== activeSlug) {
      setRawOffers([]);
      setActiveSlug(slug);
      updateFilters({ deliveryType: "all", shop: "all", region: "all", multiplier: "all" });
      if (typeof window !== "undefined" && window.location.pathname.startsWith("/products/")) {
        window.history.replaceState(null, "", `/products/${slug}/`);
        const seo = PRODUCT_SEO_BY_SLUG[slug];
        if (seo) document.title = seo.title;
      }
    }
  };

  return (
    <div className="pt-app">
      <aside className="pt-rail" aria-label="订阅品牌切换">
        <a href="/" className="pt-brand">
          <span className="pt-brand-mark mono" aria-hidden="true">PT</span>
          <span className="pt-brand-text">
            <span className="pt-brand-name">PriceTape</span>
            <span className="pt-brand-sub">AI 订阅比价</span>
          </span>
        </a>

        <div className="pt-rail-group">
          <div className="pt-rail-heading">
            <span>订阅品牌</span>
            <span>最低价</span>
          </div>
          <ul className="pt-brand-list">
            {trackSummaries.map(({ track, lowest, inStock, shops }) => {
              const active = track.key === activeTrack.key;
              const targetSlug = track.slugs[0];
              return (
                <li key={track.key}>
                  <a
                    href={`/products/${targetSlug}/`}
                    className={`pt-brand-row ${active ? "active" : ""}`}
                    aria-current={active ? "page" : undefined}
                    onClick={(e) => {
                      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                      e.preventDefault();
                      if (!active) selectBrand(targetSlug);
                    }}
                  >
                    <span className="pt-brand-row-left">
                      <span className="pt-brand-row-title">
                        {active && <span className="pt-brand-dot" aria-hidden="true" />}
                        {track.label}
                      </span>
                      <span className="pt-brand-row-meta">
                        {track.key} · <span className="tabular">{shops}</span> 家店
                      </span>
                    </span>
                    <span className="pt-brand-row-right">
                      <span className={`pt-brand-row-price mono ${lowest == null ? "empty" : ""}`}>
                        {lowest != null ? formatPrice(lowest, "CNY") : "暂无"}
                      </span>
                      <span className="pt-brand-row-stock">
                        <span className="tabular">{inStock}</span> 在售
                      </span>
                    </span>
                  </a>
                </li>
              );
            })}
          </ul>
        </div>

        <div className="pt-rail-bottom">
          <div className="pt-rail-feed" aria-label="最新价格动态">
            <div className="pt-rail-heading">
              <span>最新动态</span>
              <a className="pt-rail-more" href="/atom.xml" target="_blank" rel="noopener">
                订阅
              </a>
            </div>
            {recentEvents.length > 0 ? (
              <ul className="pt-rail-event-list">
                {recentEvents.map((ev) => (
                  <li key={ev.history_id}>
                    <a
                      href={`/offer/?id=${ev.offer_id}`}
                      className="pt-rail-event"
                      title={`${ev.title} · ${ev.shop_name}`}
                    >
                      <span className="pt-rail-event-top">
                        <span className={`pt-rail-event-badge ${ev.event_type === "price_drop" ? "drop" : "restock"}`}>
                          {ev.event_type === "price_drop" ? "降价" : "补货"}
                        </span>
                        <span className="pt-rail-event-prod">{ev.product_name.replace(/\s*\(Gemini\)/i, "")}</span>
                        <span className="pt-rail-event-price mono">{formatPrice(ev.price, ev.currency)}</span>
                      </span>
                      <span className="pt-rail-event-sub">
                        <span className="pt-rail-event-shop">{ev.shop_name}</span>
                        <span className="pt-rail-event-time">{formatRelativeTime(ev.recorded_at)}</span>
                      </span>
                    </a>
                  </li>
                ))}
              </ul>
            ) : (
              <div className="pt-rail-feed-empty">实时监测降价与补货中…</div>
            )}
          </div>

          <button
            type="button"
            className="pt-rail-submit-btn"
            onClick={() => setSubmitOpen(true)}
            data-umami-event="open_submit_dialog"
          >
            <PlusCircle size={14} strokeWidth={1.9} className="pt-rail-submit-icon" aria-hidden="true" />
            <span className="pt-rail-submit-title">提交店铺 / 补录</span>
          </button>

          <div
            className="pt-rail-stats"
            title={
              fxInfo?.updated_at
                ? `汇率来源 ${fxInfo.source} · 每日自动同步`
                : "美元参考汇率（启动后自动同步）"
            }
          >
            <span>
              收录 <strong className="mono">{totalShops ?? "—"}</strong> 店
            </span>
            <span className="pt-fact-sep">·</span>
            <span className="mono">1$ ≈ ¥{usdCnyRate.toFixed(2)}</span>
          </div>
        </div>
      </aside>

      <div className="pt-column">
        <header className="pt-header">
          <div className="pt-header-inner">
            <a href="/" className="pt-brand pt-mobile-logo">
              <span className="pt-brand-mark mono" aria-hidden="true">PT</span>
              <span className="pt-brand-text">
                <span className="pt-brand-name">PriceTape</span>
                <span className="pt-brand-sub">AI 订阅比价</span>
              </span>
            </a>

            <div className="pt-global-search">
              <Search size={14} strokeWidth={1.8} className="pt-search-icon" />
              <input
                type="search"
                className="pt-search-input"
                value={query}
                onChange={(e) => updateFilters({ query: e.target.value })}
                placeholder="搜商品、店铺或关键词..."
                aria-label="搜索商品"
              />
              {query && (
                <button
                  type="button"
                  className="pt-search-clear"
                  onClick={() => updateFilters({ query: "" })}
                  aria-label="清除搜索"
                >
                  <X size={13} />
                </button>
              )}
            </div>

            <div className="pt-header-right">
              <span className="pt-live-counter" title="当前有货商品总数">
                <span className="pt-live-dot" aria-hidden="true" />
                在售 <strong className="mono">{totalSpotCount}</strong>
              </span>
              <button
                type="button"
                className="pt-header-link pt-mobile-submit-btn"
                onClick={() => setSubmitOpen(true)}
                data-umami-event="open_submit_dialog"
              >
                <PlusCircle size={12} strokeWidth={1.9} />
                补录
              </button>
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

        <nav className="pt-mobile-brandbar" aria-label="订阅品牌切换">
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

        <main className="pt-content">
          {activeProduct && (
            <section className="pt-product-head" aria-label="当前订阅价格概览">
              <div className="pt-product-left">
                <div className="pt-title-row">
                  <h1 className="pt-product-title">
                    {activeProduct.display_name}
                    <span className="pt-sr-only"> 订阅实时比价</span>
                  </h1>
                  {activeTrack.slugs.length > 1 && (
                    <div className="pt-subtier-group" role="tablist" aria-label="订阅版本切换">
                      {activeTrack.slugs.map((slug) => {
                        const p = products.find((x) => x.slug === slug);
                        if (!p) return null;
                        return (
                          <a
                            key={slug}
                            href={`/products/${slug}/`}
                            role="tab"
                            aria-selected={slug === activeSlug}
                            className={`pt-subtier-btn ${slug === activeSlug ? "active" : ""}`}
                            onClick={(e) => {
                              if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                              e.preventDefault();
                              selectBrand(slug);
                            }}
                          >
                            {p.display_name.replace(/^(ChatGPT|Claude)\s+/i, "")}
                          </a>
                        );
                      })}
                    </div>
                  )}
                </div>

                <div className="pt-product-sub">
                  <a
                    className="pt-official-link"
                    href={activeProduct.official_url}
                    target="_blank"
                    rel="noopener noreferrer nofollow"
                    data-umami-event="outbound_official"
                    data-umami-event-product={activeProduct.slug}
                  >
                    <span>
                      官网 <span className="mono">{formatPrice(activeProduct.official_price_usd, "USD")}</span>/
                      {activeProduct.official_period === "month" ? "月" : activeProduct.official_period}
                    </span>
                    <ExternalLink size={11} />
                  </a>
                  <span className="mono">≈ ¥{officialCNYRef.toFixed(0)}</span>
                  <span aria-hidden="true">·</span>
                  <span>
                    <strong className="tabular" style={{ color: "var(--ink)" }}>{activeProduct.shop_count}</strong> 家店
                  </span>
                  <span aria-hidden="true">·</span>
                  <span>
                    <span className="pt-fresh-inline" suppressHydrationWarning>
                      {formatRelativeTime(activeProduct.latest_observed_at)}
                    </span>
                    <span className="pt-sub-long">更新</span>
                  </span>
                </div>
              </div>

              <div className="pt-kpi-row">
                <div className="pt-kpi">
                  <span className="pt-kpi-lbl">最低价</span>
                  <span className="pt-kpi-val teal mono">
                    {formatPrice(activeProduct.lowest_price_cny, "CNY")}
                  </span>
                </div>
                <div className="pt-kpi">
                  <span className="pt-kpi-lbl">直充最低</span>
                  <span className="pt-kpi-val mono">{formatPrice(directLowestCNY, "CNY")}</span>
                </div>
                <div className="pt-kpi">
                  <span className="pt-kpi-lbl">中位价</span>
                  <span className="pt-kpi-val mono">
                    {formatPrice(activeProduct.median_price_cny, "CNY")}
                  </span>
                </div>
              </div>
            </section>
          )}

          <section className="pt-ledger-card" aria-label="第三方店铺价格列表">
            <div className="pt-matrix-bar">
              <div className="pt-matrix-list" role="tablist" aria-label="按购买方式筛选">
                {deliveryLadder.map((b) => {
                  const active = deliveryType === b.value;
                  if (!active && b.value !== "all" && b.count === 0) return null;
                  return (
                    <button
                      key={b.value}
                      type="button"
                      role="tab"
                      aria-selected={active}
                      className={`pt-matrix-tab ${active ? "active" : ""}`}
                      onClick={() => updateFilters({ deliveryType: b.value })}
                    >
                      <span>{b.short}</span>
                      <span className="pt-matrix-cnt tabular">({b.count})</span>
                      {b.lowest != null && (
                        <span className="pt-matrix-low mono">{formatPrice(b.lowest, "CNY")}</span>
                      )}
                    </button>
                  );
                })}
              </div>
              {hasActiveFilters && (
                <div className="pt-result-meta">
                  <span aria-live="polite" aria-atomic="true">
                    共 <strong className="tabular">{visibleOffers.length}</strong> 条
                  </span>
                  <button type="button" className="pt-reset-link" onClick={resetFilters}>
                    重置筛选
                  </button>
                </div>
              )}
            </div>

            <QuoteFilters offers={rawOffers} filters={filters} onChange={updateFilters} anomalyCount={anomalyCount} />

            <div className="pt-table-scroll" ref={tableScrollRef}>
              {loadingOffers ? (
                <table className="pt-table">
                  <thead>
                    <tr>
                      <th className="center">#</th>
                      <th className="num">价格</th>
                      <th className="num">对比官网</th>
                      <th>商品</th>
                      <th>店铺</th>
                      <th>库存</th>
                      <th className="right">操作</th>
                    </tr>
                  </thead>
                  <SkeletonTheme baseColor="var(--skel-base)" highlightColor="var(--skel-highlight)" duration={1.4}>
                    <tbody>
                      {[1, 2, 3, 4, 5, 6, 7, 8].map((n) => (
                        <tr key={n} className="pt-row" aria-hidden="true">
                          <td className="pt-rank-cell"><Skeleton width={20} height={20} borderRadius={4} /></td>
                          <td className="pt-price-cell"><Skeleton width={64} height={18} /></td>
                          <td className="pt-delta-cell"><Skeleton width={46} height={20} borderRadius={4} /></td>
                          <td>
                            <Skeleton width={`${58 + (n % 3) * 10}%`} height={14} style={{ marginBottom: 5 }} />
                            <div className="pt-tags">
                              <Skeleton width={56} height={18} borderRadius={4} />
                              <Skeleton width={48} height={18} borderRadius={4} />
                            </div>
                          </td>
                          <td className="pt-shop-cell">
                            <Skeleton width={88} height={14} style={{ marginBottom: 3 }} />
                            <Skeleton width={76} height={11} />
                          </td>
                          <td className="pt-stock-cell"><Skeleton width={48} height={20} borderRadius={4} /></td>
                          <td className="pt-actions-cell">
                            <div className="pt-btn-row">
                              <Skeleton width={72} height={28} borderRadius={5} />
                              <Skeleton width={66} height={28} borderRadius={5} />
                              <Skeleton width={60} height={28} borderRadius={5} />
                            </div>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </SkeletonTheme>
                </table>
              ) : errorMsg ? (
                <div className="pt-state-box">
                  <div className="pt-state-title">价格加载失败：{errorMsg}</div>
                  <div>接口暂时没响应，点下面重试一下。</div>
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
                      重试
                    </button>
                  </div>
                </div>
              ) : visibleOffers.length === 0 ? (
                <div className="pt-state-box">
                  <div className="pt-state-title">没找到符合条件的商品</div>
                  <div>换个类型看看，或者关掉「仅看有货」再试试。</div>
                  {hasActiveFilters && (
                    <div className="pt-state-actions">
                      <button type="button" className="pt-btn primary" onClick={resetFilters}>
                        重置筛选
                      </button>
                    </div>
                  )}
                </div>
              ) : (
                <>
                  <table className="pt-table">
                    <thead>
                      <tr>
                        <th className="center">#</th>
                        <th className="num">价格</th>
                        <th className="num">对比官网</th>
                        <th>商品</th>
                        <th>店铺</th>
                        <th>库存</th>
                        <th className="right">操作</th>
                      </tr>
                    </thead>
                    <tbody>
                      {displayedOffers.map((offer, idx) => {
                        const rank = idx + 1;
                        const isTopDeal = sort === "price_asc" && offer.in_stock && !offer.is_anomaly && rank <= 3;
                        const vs = verifyMap[offer.id];
                        const freshIso = fresherTimestamp(offer);
                        const deltaPct =
                          offer.currency === "CNY" && officialCNYRef > 0
                            ? Math.round(((offer.price - officialCNYRef) / officialCNYRef) * 100)
                            : null;
                        const isDirect = offer.delivery_type === "direct_recharge";
                        const badges = displayOfferBadges(offer);
                        const outboundHref = parseOutboundTarget(offer.source_url).href;

                        return (
                          <tr
                            key={offer.id}
                            className={`pt-row ${offer.is_anomaly ? "anomaly" : ""}`}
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
                                {offer.monthly_price_cny != null && offer.billing_months != null && offer.billing_months !== 1 && (
                                  <div className="mono" style={{ fontSize: 11, color: "var(--ink-muted)", marginTop: 2 }}>
                                    折合 ¥{offer.monthly_price_cny.toFixed(1)}/月
                                  </div>
                                )}
                                {offer.is_all_time_low ? (
                                  <span className="pt-tag teal" style={{ marginTop: 2 }} title={`历史最低 ${formatPrice(offer.all_time_low, offer.currency)}（${offer.history_samples ?? 0} 次记录）`}>
                                    史低
                                  </span>
                                ) : offer.is_30d_low ? (
                                  <span className="pt-tag teal" style={{ marginTop: 2 }} title={`近 30 天最低 ${formatPrice(offer.low_30d, offer.currency)}`}>
                                    30天低
                                  </span>
                                ) : offer.pct_above_low != null && offer.pct_above_low > 0 ? (
                                  <div className="mono" style={{ fontSize: 10.5, color: "var(--ink-muted)", marginTop: 2 }} title={`历史最低 ${formatPrice(offer.all_time_low, offer.currency)}`}>
                                    距史低 +{offer.pct_above_low.toFixed(1)}%
                                  </div>
                                ) : null}
                                {offer.last_verified_at && (
                                  <div className="pt-verified-seal">
                                    <ShieldCheck size={11} strokeWidth={2} />
                                    已查 <span suppressHydrationWarning>{formatRelativeTime(offer.last_verified_at)}</span>
                                  </div>
                                )}
                                {offer.is_anomaly && <span className="pt-tag warn">异常</span>}
                              </td>

                              <td className="pt-delta-cell">
                                {deltaPct != null ? (
                                  <span className={`pt-delta-badge mono ${deltaPct <= 0 ? "save" : "over"}`}>
                                    {deltaPct <= 0 ? `省 ${Math.abs(deltaPct)}%` : `+${deltaPct}%`}
                                  </span>
                                ) : (
                                  <span className="mono" style={{ color: "var(--ink-muted)" }}>—</span>
                                )}
                              </td>

                              <td>
                                <div className="pt-title-main">
                                  <a
                                    className="pt-title-link"
                                    href={`/offer/?id=${offer.id}`}
                                    rel="nofollow"
                                    onClick={(e) => {
                                      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                                      e.preventDefault();
                                      openOfferDetail(offer);
                                    }}
                                  >
                                    {offer.title}
                                    {offer.variant_name && (
                                      <span className="pt-variant-sep"> · {offer.variant_name}</span>
                                    )}
                                  </a>
                                </div>
                                <div className="pt-tags">
                                  <span className={`pt-tag ${isDirect ? "teal" : ""}`}>
                                    {offer.delivery_label}
                                  </span>
                                  {offer.auto_delivery && (
                                    <span className="pt-tag teal">
                                      <Zap size={10} strokeWidth={2.2} />
                                      自动发货
                                    </span>
                                  )}
                                  {badges.warranty && <span className="pt-tag">{badges.warranty}</span>}
                                  {badges.risks.slice(0, 2).map((flag) => (
                                    <span key={flag} className="pt-tag warn">
                                      {flag}
                                    </span>
                                  ))}
                                  {badges.risks.length > 2 && (
                                    <span className="pt-tag warn" title={badges.risks.slice(2).join(" · ")}>
                                      +{badges.risks.length - 2}
                                    </span>
                                  )}
                                </div>
                                {offer.is_anomaly && offer.anomaly_reason && (
                                  <div className="pt-anomaly-note">{offer.anomaly_reason}</div>
                                )}
                              </td>

                              <td className="pt-shop-cell">
                                <div className="pt-shop-name" title={offer.shop_name}>{offer.shop_name}</div>
                                <div className="pt-shop-inline-meta">
                                  <span>{PLATFORM_LABELS[offer.platform] || offer.platform}</span>
                                  <span>·</span>
                                  <span className="tabular" suppressHydrationWarning>{formatRelativeTime(freshIso)}</span>
                                </div>
                              </td>

                              <td className="pt-stock-cell">
                                {offer.in_stock ? (
                                  <span className="pt-tag teal">
                                    {offer.stock_count != null ? (
                                      <>余 <span className="mono">{offer.stock_count}</span></>
                                    ) : (
                                      "有货"
                                    )}
                                  </span>
                                ) : (
                                  <span className="pt-tag danger">售罄</span>
                                )}
                              </td>

                              <td className="pt-actions-cell">
                                <div className="pt-btn-row">
                                  {outboundHref ? (
                                    <a
                                      className={`pt-btn ${isTopDeal ? "primary" : "primary-outline"}`}
                                      href={outboundHref}
                                      target="_blank"
                                      rel="noopener noreferrer nofollow"
                                      data-umami-event="go_shop"
                                      data-umami-event-product={offer.product_slug}
                                      data-umami-event-platform={offer.platform}
                                      data-umami-event-shop={offer.shop_token}
                                      onClick={(e) => {
                                        if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                                        if (isJumpDisclaimerSkipped()) return;
                                        e.preventDefault();
                                        setJumpOffer(offer);
                                      }}
                                    >
                                      去店铺
                                      <ChevronRight size={13} strokeWidth={2.2} />
                                    </a>
                                  ) : (
                                    <button type="button" className="pt-btn" disabled>
                                      链接无效
                                    </button>
                                  )}

                                  {offer.shop_verifiable && (
                                    <button
                                      type="button"
                                      className="pt-btn"
                                      disabled={vs?.loading}
                                      onClick={() => handleVerify(offer)}
                                      data-umami-event="verify_stock"
                                      data-umami-event-product={offer.product_slug}
                                      data-umami-event-platform={offer.platform}
                                      title="实时查询该商品最新价格和库存（60 秒冷却）"
                                    >
                                      <RefreshCw size={11} className={vs?.loading ? "spin" : ""} />
                                      {vs?.loading ? "查询中" : "查库存"}
                                    </button>
                                  )}

                                  <button
                                    type="button"
                                    className="pt-btn"
                                    onClick={() => openOfferDetail(offer)}
                                    data-umami-event="view_history"
                                    data-umami-event-product={offer.product_slug}
                                    title="查看商品说明与近 30 天价格走势"
                                  >
                                    <LineChart size={11} />
                                    详情
                                  </button>
                                </div>

                                {vs?.message && (
                                  <div className={`pt-verify-msg ${vs.ok ? "ok" : "warn"}`}>{vs.message}</div>
                                )}
                              </td>
                            </tr>
                        );
                      })}
                    </tbody>
                  </table>

                  {hiddenRowCount > 0 && (
                    <button type="button" className="pt-more-bar" onClick={() => setShowAllRows(true)}>
                      <span>
                        展开全部 <span className="tabular">{visibleOffers.length}</span> 条（还有{" "}
                        <span className="tabular">{hiddenRowCount}</span> 条）
                      </span>
                      <ChevronDown size={14} />
                    </button>
                  )}
                </>
              )}
            </div>
          </section>

          <details className="pt-guide-section">
            <summary className="pt-guide-summary">
              <span>{activeProduct.display_name} 价格口径与常见问题</span>
              <span className="pt-guide-summary-meta">
                {activeProduct.latest_observed_at && (
                  <time dateTime={activeProduct.latest_observed_at}>
                    {activeProduct.latest_observed_at.slice(0, 10)}
                  </time>
                )}
                <ChevronDown size={13} aria-hidden="true" className="pt-guide-chev" />
              </span>
            </summary>

            <div className="pt-guide-grid">
              <article className="pt-guide-card">
                <h2>{activeProduct.display_name} 当前第三方最低价是多少？</h2>
                <p>
                  {activeProduct.lowest_price_cny != null ? (
                    <>
                      {activeProduct.display_name} 目前覆盖 <strong>{activeProduct.shop_count}</strong> 家店铺、{" "}
                      <strong>{activeProduct.in_stock_count}</strong> 条正常在售报价，最低价{" "}
                      <strong>{formatPrice(activeProduct.lowest_price_cny, "CNY")}</strong>
                      {activeProduct.median_price_cny != null && (
                        <>
                          ，中位价 <strong>{formatPrice(activeProduct.median_price_cny, "CNY")}</strong>
                        </>
                      )}
                      。
                    </>
                  ) : (
                    <>
                      {activeProduct.display_name} 目前收录 <strong>{activeProduct.shop_count}</strong> 家第三方店铺公开报价，有货条目与价格随采集自动更新。
                    </>
                  )}
                  官方定价为{" "}
                  <a
                    href={activeProduct.official_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    data-umami-event="outbound_official"
                    data-umami-event-product={activeProduct.slug}
                  >
                    ${activeProduct.official_price_usd}/月（折合约 ¥{officialCNYRef.toFixed(0)}）
                  </a>
                  ，实际下单价以原店页面为准。
                </p>
              </article>

              <article className="pt-guide-card">
                <h2>代充、独享成品号、卡密与拼车有什么区别？</h2>
                <ul>
                  <li><strong>官方直充 / 代充</strong>：充值至本人账号，保留历史记录，但需核对店铺是否需要登录凭证。</li>
                  <li><strong>独享成品号</strong>：店铺交付新账号供单人使用，建议收货后及时确认密码与绑定邮箱。</li>
                  <li><strong>卡密 / 兑换码</strong>：凭兑换码自助激活，无需交出主账号权限。</li>
                  <li><strong>共享 / 拼车</strong>：多人共用席位或家庭组，单价最低，但存在限额与售后波动风险。</li>
                </ul>
              </article>

              <article className="pt-guide-card">
                <h2>数据多久更新，异常低价如何过滤？</h2>
                <p>
                  PriceTape 每 5–15 分钟增量抓取公开无验证商品页。低于 ¥1 或低于同类在售中位数 40% 的引流价自动标记为异常并默认折叠。点击「查库存」触发单条实时复核（60 秒冷却、2.5 秒超时保护），不存储订单号或账号凭证。
                </p>
              </article>

              <div className="pt-guide-meta">
                <span>
                  相关站点：
                  <a href="https://free.ljhboard.cn/" data-umami-event="crosslink_click" data-umami-event-target="free">FreeTape</a> ·{" "}
                  <a href="https://status.ljhboard.cn/" data-umami-event="crosslink_click" data-umami-event-target="status">StatusTape</a> ·{" "}
                  <a href="https://cloud.ljhboard.cn/" data-umami-event="crosslink_click" data-umami-event-target="cloud">CloudTape</a> ·{" "}
                  <a href="https://software.ljhboard.cn/" data-umami-event="crosslink_click" data-umami-event-target="software">SoftRack</a> ·{" "}
                  <a href="https://github.com/ljh12138164/pricetape" target="_blank" rel="noopener noreferrer">GitHub</a>
                </span>
              </div>
            </div>
          </details>

          <footer className="pt-footer">
            <div className="pt-footer-left">
              <span>第三方公开报价，不经手交易，实价以原店为准。</span>
              <nav className="pt-footer-products" aria-label="热门比价专区">
                {PRODUCT_SEO_LIST.map((p) => (
                  <a key={p.slug} href={`/products/${p.slug}/`}>
                    {p.displayName}
                  </a>
                ))}
              </nav>
            </div>
            <a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">浙ICP备2026067260号-1</a>
            <a href="https://beian.mps.gov.cn/#/query/webSearch?code=33010202006610" target="_blank" rel="noopener noreferrer">浙公网安备33010202006610号</a>
            <div className="mono">price.ljhboard.cn</div>
          </footer>
        </main>
      </div>

      <OfferDetailDialog
        offer={detailOffer}
        officialCnyRef={officialCNYRef}
        verifyState={detailOffer ? verifyMap[detailOffer.id] : undefined}
        historyState={detailOffer ? historyMap[detailOffer.id] : undefined}
        onVerify={handleVerify}
        onJump={(o) => {
          setDetailOfferId(null);
          setJumpOffer(o);
        }}
        onClose={() => setDetailOfferId(null)}
      />
      <OutboundDisclaimerDialog offer={jumpOffer} onClose={() => setJumpOffer(null)} />
      <SubmitShopDialog
        open={submitOpen}
        onClose={() => setSubmitOpen(false)}
        onAdmitted={() => {
          loadProducts();
          setReloadTick((n) => n + 1);
        }}
      />
    </div>
  );
}

export function InlineHistoryPanel({
  offer,
  state,
  onClose,
  compact = false,
}: {
  offer: Offer;
  state?: HistoryCacheState;
  onClose: () => void;
  compact?: boolean;
}) {
  if (!state || state.loading) {
    return (
      <SkeletonTheme baseColor="var(--skel-base)" highlightColor="var(--skel-highlight)" duration={1.4}>
        <div
          className={`pt-history-panel ${compact ? "compact" : ""}`}
          aria-busy="true"
          aria-label="正在加载近 30 天价格记录"
        >
          <div className="pt-history-chart">
            <div className="pt-history-head">
              <Skeleton width={120} height={13} />
              <Skeleton width={116} height={13} />
            </div>
            <Skeleton height={72} borderRadius={6} />
          </div>
          <div className="pt-history-events">
            {[1, 2, 3].map((n) => (
              <div key={n} className="pt-history-event">
                <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <Skeleton width={38} height={18} borderRadius={4} />
                  <Skeleton width={56} height={14} />
                  <Skeleton width={34} height={12} />
                </div>
                <Skeleton width={76} height={12} />
              </div>
            ))}
          </div>
        </div>
      </SkeletonTheme>
    );
  }

  if (state.error) {
    return (
      <div className={`pt-history-panel ${compact ? "compact" : ""}`}>
        <div style={{ fontSize: 12, color: "var(--warn)" }}>没加载出近 30 天记录：{state.error}</div>
        {!compact && (
          <div style={{ textAlign: "right" }}>
            <button type="button" className="pt-btn" onClick={onClose}>收起</button>
          </div>
        )}
      </div>
    );
  }

  const points = state.points;
  if (points.length === 0) {
    return (
      <div className={`pt-history-panel ${compact ? "compact" : ""}`}>
        <div style={{ fontSize: 12, color: "var(--ink-muted)" }}>近 30 天价格没变过。</div>
        {!compact && (
          <div style={{ textAlign: "right" }}>
            <button type="button" className="pt-btn" onClick={onClose}>收起</button>
          </div>
        )}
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
    <div className={`pt-history-panel ${compact ? "compact" : ""}`}>
      <div className="pt-history-chart">
        <div className="pt-history-head">
          <strong>近 30 天价格变化 · {offer.shop_name}</strong>
          <span className="mono">
            最低 {formatPrice(min, points[0].currency)} / 最高 {formatPrice(max, points[0].currency)}
          </span>
        </div>
        <svg viewBox={`0 0 ${w} ${h}`} width="100%" height={h} role="img" aria-label="近 30 天价格变化折线图">
          <line x1={pad} y1={pad} x2={w - pad} y2={pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <line x1={pad} y1={h - pad} x2={w - pad} y2={h - pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <polyline
            fill="none"
            stroke="var(--teal)"
            strokeWidth="2"
            strokeLinejoin="round"
            points={coords.join(" ")}
          />
          {coords.map((pt, i) => {
            const [cx, cy] = pt.split(",");
            return <circle key={i} cx={cx} cy={cy} r="3.2" fill="var(--teal)" />;
          })}
        </svg>
      </div>

      <div className="pt-history-events">
        {[...points].reverse().slice(0, 12).map((pt, idx) => (
          <div key={`${pt.recorded_at}-${idx}`} className="pt-history-event">
            <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <span className={`pt-tag ${pt.event_type === "price_drop" || pt.event_type === "restock" ? "teal" : ""}`}>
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
