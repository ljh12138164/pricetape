import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  ExternalLink,
  LineChart,
  RefreshCw,
  Rss,
  Search,
  ShieldCheck,
  TrendingUp,
  X,
  Zap,
} from "lucide-react";
import {
  fetchOfferHistory,
  fetchOffers,
  fetchProducts,
  formatPrice,
  formatRelativeTime,
  PLATFORM_LABELS,
  TIER_LABELS,
  verifyOfferLive,
  type HistoryPoint,
  type Offer,
  type ProductSummary,
} from "../lib/api";
import { Select } from "./ui/Select";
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

const DELIVERY_OPTIONS = [
  { value: "all", label: "全部交付形态" },
  { value: "direct_recharge", label: "官方直充 / 代充" },
  { value: "finished_account", label: "独享成品号" },
  { value: "semi_finished_account", label: "半成品号 / Token" },
  { value: "team_seat", label: "Team / 家庭车位" },
  { value: "card_code", label: "卡密 / 兑换码" },
  { value: "shared_pool", label: "共享 / 拼车" },
  { value: "other", label: "其他形态" },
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
  { value: "price_asc", label: "价格从低到高" },
  { value: "freshest", label: "最新刷新优先" },
  { value: "price_desc", label: "价格从高到低" },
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

export function PriceBoard() {
  const [products, setProducts] = useState<ProductSummary[]>(DEFAULT_PRODUCTS);
  const [activeSlug, setActiveSlug] = useState<string>("chatgpt-plus");
  const [offers, setOffers] = useState<Offer[]>([]);
  const [loadingOffers, setLoadingOffers] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string>("");

  const [deliveryType, setDeliveryType] = useState<string>("all");
  const [platform, setPlatform] = useState<string>("all");
  const [sort, setSort] = useState<string>("price_asc");
  const [inStockOnly, setInStockOnly] = useState<boolean>(true);
  const [includeAnomaly, setIncludeAnomaly] = useState<boolean>(false);
  const [query, setQuery] = useState<string>("");

  const [verifyMap, setVerifyMap] = useState<Record<number, VerifyState>>({});
  const [historyOffer, setHistoryOffer] = useState<Offer | null>(null);
  const [historyPoints, setHistoryPoints] = useState<HistoryPoint[]>([]);
  const [historyLoading, setHistoryLoading] = useState<boolean>(false);
  const [historyError, setHistoryError] = useState<string>("");
  const historyReqRef = useRef<number>(0);

  const activeProduct = useMemo(
    () => products.find((p) => p.slug === activeSlug) || products[0],
    [products, activeSlug],
  );

  const activeTrack = useMemo(
    () => BRAND_TRACKS.find((t) => t.slugs.includes(activeSlug)) || BRAND_TRACKS[0],
    [activeSlug],
  );

  const trackSummaries = useMemo(() => {
    const bySlug = new Map(products.map((p) => [p.slug, p]));
    return BRAND_TRACKS.map((track) => {
      const items = track.slugs.map((s) => bySlug.get(s)).filter((x): x is ProductSummary => Boolean(x));
      const lows = items.map((i) => i.lowest_price_cny).filter((v): v is number => v != null);
      const lowest = lows.length > 0 ? Math.min(...lows) : null;
      const inStock = items.reduce((acc, i) => acc + i.in_stock_count, 0);
      return { track, items, lowest, inStock };
    });
  }, [products]);

  const loadProducts = useCallback(async () => {
    try {
      const data = await fetchProducts();
      if (data.products.length > 0) setProducts(data.products);
    } catch {
      // Keep default product tabs visible if API is still warming up.
    }
  }, []);

  useEffect(() => {
    loadProducts();
  }, [loadProducts]);

  useEffect(() => {
    if (!historyOffer) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setHistoryOffer(null);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [historyOffer]);

  useEffect(() => {
    const ctrl = new AbortController();
    const timer = window.setTimeout(async () => {
      setLoadingOffers(true);
      setErrorMsg("");
      try {
        const data = await fetchOffers(
          activeSlug,
          {
            delivery_type: deliveryType,
            platform,
            in_stock: inStockOnly,
            include_anomaly: includeAnomaly,
            q: query,
            sort,
          },
          ctrl.signal,
        );
        setOffers(data.offers);
      } catch (err) {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setErrorMsg(err instanceof Error ? err.message : "加载报价失败");
      } finally {
        if (!ctrl.signal.aborted) setLoadingOffers(false);
      }
    }, query ? 220 : 0);
    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, [activeSlug, deliveryType, platform, inStockOnly, includeAnomaly, query, sort]);

  const handleVerify = async (offer: Offer) => {
    setVerifyMap((prev) => ({ ...prev, [offer.id]: { loading: true } }));
    try {
      const res = await verifyOfferLive(offer.id);
      setOffers((prev) => prev.map((it) => (it.id === offer.id ? res.offer : it)));
      const suffix = res.cached ? "" : ` (${res.latency_ms}ms)`;
      setVerifyMap((prev) => ({
        ...prev,
        [offer.id]: {
          loading: false,
          ok: res.verified,
          message: `${res.message}${suffix}`,
        },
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

  const openHistory = async (offer: Offer) => {
    const reqId = ++historyReqRef.current;
    setHistoryOffer(offer);
    setHistoryPoints([]);
    setHistoryError("");
    setHistoryLoading(true);
    try {
      const res = await fetchOfferHistory(offer.id, 30);
      if (historyReqRef.current === reqId) {
        setHistoryPoints(res.history);
      }
    } catch (err) {
      if (historyReqRef.current === reqId) {
        setHistoryError(err instanceof Error ? err.message : "加载历史记录失败");
      }
    } finally {
      if (historyReqRef.current === reqId) {
        setHistoryLoading(false);
      }
    }
  };

  return (
    <div className="page-shell">
      <header className="topbar">
        <div className="brand">
          <div className="brand-mark" aria-hidden="true">
            <TrendingUp size={18} />
          </div>
          <div>
            <div className="brand-title">
              PriceTape
              <span className="brand-badge">5m 分级直连 · 点前核验</span>
            </div>
            <div className="brand-sub">AI 订阅公开渠道实时比价 · 官方基准锚点 · 零反爬对抗</div>
          </div>
        </div>

        <div className="topbar-actions">
          <a className="header-link" href="/atom.xml" target="_blank" rel="noopener">
            <Rss size={13} />
            降价/补货 Atom
          </a>
          <a className="header-link" href="/llms.txt" target="_blank" rel="noopener">
            API / llms.txt
          </a>
          <ThemeToggle />
        </div>
      </header>

      <section className="product-grid" aria-label="6 大 AI 订阅分类">
        {trackSummaries.map(({ track, lowest, inStock }) => {
          const isCurrent = track.key === activeTrack.key;
          return (
            <button
              key={track.key}
              type="button"
              className={`product-tab ${isCurrent ? "active" : ""}`}
              onClick={() => {
                if (!isCurrent) setActiveSlug(track.slugs[0]);
              }}
            >
              <div className="product-tab-head">
                <span className="product-tab-name">{track.label}</span>
                <span className="product-tab-brand">{track.key}</span>
              </div>
              <div className="product-tab-price">
                <span className="product-tab-low mono">
                  {lowest != null ? formatPrice(lowest, "CNY") : "暂无现货"}
                </span>
                <span className="product-tab-count mono">{inStock} 现货</span>
              </div>
            </button>
          );
        })}
      </section>

      {activeProduct && (
        <section className="benchmark-bar" aria-label="行情基准">
          <div className="benchmark-main">
            <div className="benchmark-title">
              {activeProduct.display_name}
              {activeTrack.slugs.length > 1 && (
                <span className="subtier-group" role="group" aria-label="订阅档位">
                  {activeTrack.slugs.map((slug) => {
                    const p = products.find((x) => x.slug === slug);
                    if (!p) return null;
                    return (
                      <button
                        key={slug}
                        type="button"
                        className={`subtier-pill ${slug === activeSlug ? "active" : ""}`}
                        onClick={() => setActiveSlug(slug)}
                      >
                        {p.display_name.replace(/^(ChatGPT|Claude)\s+/i, "")}
                      </button>
                    );
                  })}
                </span>
              )}
              <a
                className="chip accent"
                href={activeProduct.official_url}
                target="_blank"
                rel="noopener noreferrer nofollow"
              >
                官方基准 {formatPrice(activeProduct.official_price_usd, "USD")}/{activeProduct.official_period === "month" ? "月" : activeProduct.official_period}
                <ExternalLink size={11} />
              </a>
            </div>
            <div className="benchmark-sub">{activeProduct.subtitle}</div>
          </div>
          <div className="benchmark-stats">
            <div className="stat-item">
              <span className="stat-label">可比现货最低</span>
              <span className="stat-value accent mono">{formatPrice(activeProduct.lowest_price_cny, "CNY")}</span>
            </div>
            <div className="stat-item">
              <span className="stat-label">现货中位价</span>
              <span className="stat-value mono">{formatPrice(activeProduct.median_price_cny, "CNY")}</span>
            </div>
            <div className="stat-item">
              <span className="stat-label">覆盖店铺</span>
              <span className="stat-value mono">{activeProduct.shop_count}</span>
            </div>
            <div className="stat-item">
              <span className="stat-label">最近刷新</span>
              <span className="stat-value">{formatRelativeTime(activeProduct.latest_observed_at)}</span>
            </div>
          </div>
        </section>
      )}

      <section className="toolbar" aria-label="筛选条件">
        <div className="search-wrap">
          <Search size={14} className="search-icon" />
          <input
            type="search"
            className="search-input"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索标题、规格、店铺名称..."
            aria-label="搜索报价"
          />
        </div>

        <Select value={deliveryType} onValueChange={setDeliveryType} options={DELIVERY_OPTIONS} ariaLabel="交付形态" />
        <Select value={platform} onValueChange={setPlatform} options={PLATFORM_OPTIONS} ariaLabel="来源平台" />
        <Select value={sort} onValueChange={setSort} options={SORT_OPTIONS} ariaLabel="排序方式" />

        <button
          type="button"
          className={`toggle-pill ${inStockOnly ? "active" : ""}`}
          onClick={() => setInStockOnly((v) => !v)}
        >
          <CheckCircle2 size={14} />
          仅看有货
        </button>

        <button
          type="button"
          className={`toggle-pill warn ${includeAnomaly ? "active" : ""}`}
          onClick={() => setIncludeAnomaly((v) => !v)}
        >
          <AlertTriangle size={14} />
          异常低价 ({activeProduct?.anomaly_count ?? 0})
        </button>
      </section>

      <main className="table-card">
        {loadingOffers ? (
          <div className="empty-state">正在加载实时公开报价...</div>
        ) : errorMsg ? (
          <div className="empty-state">加载失败：{errorMsg}</div>
        ) : offers.length === 0 ? (
          <div className="empty-state">当前筛选条件下暂无匹配报价，试试切换交付形态或取消“仅看有货”。</div>
        ) : (
          <table className="offer-table">
            <thead>
              <tr>
                <th>价格</th>
                <th>商品与交付形态</th>
                <th>来源店铺与新鲜度</th>
                <th>库存与实时核验</th>
              </tr>
            </thead>
            <tbody>
              {offers.map((offer) => {
                const vs = verifyMap[offer.id];
                const freshIso =
                  offer.last_verified_at && Date.parse(offer.last_verified_at) > Date.parse(offer.last_observed_at)
                    ? offer.last_verified_at
                    : offer.last_observed_at;
                return (
                  <tr key={offer.id} className={`offer-row ${offer.is_anomaly ? "anomaly" : ""}`}>
                    <td className="price-cell">
                      <div className="price-main mono">{formatPrice(offer.price, offer.currency)}</div>
                      {offer.last_verified_at && (
                        <div className="price-verified">
                          <ShieldCheck size={12} />
                          实核 {formatRelativeTime(offer.last_verified_at)}
                        </div>
                      )}
                      {offer.is_anomaly && <span className="chip warn">异常低价</span>}
                    </td>

                    <td>
                      <div className="offer-title">
                        {offer.title}
                        {offer.variant_name ? ` · ${offer.variant_name}` : ""}
                      </div>
                      <div className="tag-row">
                        <span className="chip accent">{offer.delivery_label}</span>
                        {offer.auto_delivery && (
                          <span className="chip ok">
                            <Zap size={11} />
                            自动发货
                          </span>
                        )}
                        {offer.warranty_label && <span className="chip">{offer.warranty_label}</span>}
                        {(offer.risk_flags ?? []).map((flag) => (
                          <span key={flag} className="chip warn">
                            {flag}
                          </span>
                        ))}
                      </div>
                      {offer.is_anomaly && offer.anomaly_reason && (
                        <div className="anomaly-note">{offer.anomaly_reason}</div>
                      )}
                    </td>

                    <td className="shop-cell">
                      <div className="shop-name">{offer.shop_name}</div>
                      <div className="freshness-line">
                        <span className="chip">{PLATFORM_LABELS[offer.platform] || offer.platform}</span>
                        <span className="chip">{TIER_LABELS[offer.shop_tier] || offer.shop_tier}</span>
                        <span style={{ display: "inline-flex", alignItems: "center", gap: 3 }}>
                          <Clock size={11} />
                          {formatRelativeTime(freshIso)}
                        </span>
                      </div>
                    </td>

                    <td className="actions-cell">
                      <div className="stock-row">
                        {offer.in_stock ? (
                          <span className="chip ok mono">
                            {offer.stock_count != null ? `现货余 ${offer.stock_count}` : "现货供应"}
                          </span>
                        ) : (
                          <span className="chip danger">已售罄</span>
                        )}
                      </div>

                      <div className="action-btns">
                        <a
                          className="btn primary"
                          href={offer.source_url}
                          target="_blank"
                          rel="noopener noreferrer nofollow"
                        >
                          前往店铺
                          <ExternalLink size={12} />
                        </a>

                        {offer.shop_verifiable && (
                          <button
                            type="button"
                            className="btn"
                            disabled={vs?.loading}
                            onClick={() => handleVerify(offer)}
                            title="单商品直连上游公开 API 实时核验最新价格与库存（60 秒冷却）"
                          >
                            <RefreshCw size={12} className={vs?.loading ? "spin" : ""} />
                            {vs?.loading ? "核验中" : "核验库存"}
                          </button>
                        )}

                        <button type="button" className="btn" onClick={() => openHistory(offer)} title="查看近 30 天变动记录">
                          <LineChart size={12} />
                          走势
                        </button>
                      </div>

                      {vs?.message && (
                        <div className={`verify-feedback ${vs.ok ? "ok" : "warn"}`}>{vs.message}</div>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </main>

      <footer className="footer">
        <div>
          中立声明：PriceTape 仅整理公开可访问的第三方店铺报价与变动观测，不参与交易、不代收款、不存储卡密或账号凭据；下单前请务必在原站核对最新价格与售后条款。
        </div>
        <div className="mono">price.ljhboard.cn</div>
      </footer>

      {historyOffer && (
        <div className="modal-backdrop" role="dialog" aria-modal="true" onClick={() => setHistoryOffer(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <div>
                <div className="modal-title">{historyOffer.title}</div>
                <div className="brand-sub">
                  {historyOffer.shop_name} · 近 30 天价格与库存变动记录
                </div>
              </div>
              <button type="button" className="btn" onClick={() => setHistoryOffer(null)} aria-label="关闭">
                <X size={14} />
              </button>
            </div>

            {historyLoading ? (
              <div className="empty-state">加载历史记录中...</div>
            ) : historyError ? (
              <div className="empty-state">加载失败：{historyError}</div>
            ) : historyPoints.length === 0 ? (
              <div className="empty-state">暂无近 30 天历史记录。</div>
            ) : (
              <>
                <HistorySparkline points={historyPoints} />
                <div className="history-list">
                  {[...historyPoints].reverse().slice(0, 20).map((pt, idx) => (
                    <div key={`${pt.recorded_at}-${idx}`} className="history-item">
                      <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                        <span className={`chip ${pt.event_type === "price_drop" || pt.event_type === "restock" ? "ok" : ""}`}>
                          {EVENT_LABELS[pt.event_type] || pt.event_type}
                        </span>
                        <span className="mono" style={{ fontWeight: 600 }}>
                          {formatPrice(pt.price, pt.currency)}
                        </span>
                        <span className="brand-sub">
                          {pt.in_stock ? (pt.stock_count != null ? `余 ${pt.stock_count}` : "有货") : "售罄"}
                        </span>
                      </div>
                      <span className="brand-sub mono">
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
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

function HistorySparkline({ points }: { points: HistoryPoint[] }) {
  const prices = points.map((p) => p.price);
  const min = Math.min(...prices);
  const max = Math.max(...prices);
  const span = max - min || 1;
  const w = 480;
  const h = 92;
  const pad = 10;
  const coords = points.map((p, i) => {
    const x = points.length === 1 ? w / 2 : pad + (i / (points.length - 1)) * (w - pad * 2);
    const y = h - pad - ((p.price - min) / span) * (h - pad * 2);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  return (
    <div className="sparkline-box">
      <div style={{ display: "flex", justifyContent: "space-between", fontSize: 11.5, color: "var(--text-faint)", marginBottom: 6 }}>
        <span className="mono">最低 {formatPrice(min, points[0].currency)}</span>
        <span className="mono">最高 {formatPrice(max, points[0].currency)}</span>
      </div>
      <svg viewBox={`0 0 ${w} ${h}`} width="100%" height={h} role="img" aria-label="价格历史折线图">
        <polyline
          fill="none"
          stroke="var(--accent)"
          strokeWidth="2.2"
          strokeLinejoin="round"
          strokeLinecap="round"
          points={coords.join(" ")}
        />
        {coords.map((pt, i) => {
          const [cx, cy] = pt.split(",");
          return <circle key={i} cx={cx} cy={cy} r="3" fill="var(--accent)" />;
        })}
      </svg>
    </div>
  );
}
