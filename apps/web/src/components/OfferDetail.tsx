import { useEffect, useMemo, useState } from "react";
import Skeleton, { SkeletonTheme } from "react-loading-skeleton";
import {
  ArrowLeft,
  Check,
  ChevronRight,
  Copy,
  ExternalLink,
  RefreshCw,
  ShieldCheck,
  Zap,
} from "lucide-react";
import {
  DEFAULT_USD_CNY,
  fetchOfferDetail,
  fetchOffers,
  formatPrice,
  formatRelativeTime,
  fresherTimestamp,
  PLATFORM_LABELS,
  verifyOfferLive,
  type FXInfo,
  type HistoryPoint,
  type Offer,
} from "../lib/api";
import { isJumpDisclaimerSkipped, parseOutboundTarget } from "../lib/jumpDisclaimer";
import { displayOfferBadges } from "../lib/offerFilters";
import { PRODUCT_SEO_BY_SLUG } from "../lib/productSeo";
import { OutboundDisclaimerDialog } from "./OutboundDisclaimerDialog";
import { ThemeToggle } from "./ThemeToggle";

const EVENT_LABELS: Record<string, string> = {
  initial: "初次记录",
  price_drop: "降价",
  price_up: "涨价",
  restock: "补货",
  out_of_stock: "售罄",
  observed: "例行更新",
};

export function OfferDetail() {
  const [status, setStatus] = useState<"loading" | "ready" | "missing" | "not_found">("loading");
  const [offer, setOffer] = useState<Offer | null>(null);
  const [history, setHistory] = useState<HistoryPoint[]>([]);
  const [fxInfo, setFxInfo] = useState<FXInfo | null>(null);
  const [peers, setPeers] = useState<Offer[]>([]);
  const [verifyState, setVerifyState] = useState<{ loading: boolean; ok?: boolean; message?: string }>({
    loading: false,
  });
  const [jumpOffer, setJumpOffer] = useState<Offer | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const rawId = new URLSearchParams(window.location.search).get("id")?.trim() || "";
    const id = Number(rawId);
    if (!rawId || !Number.isInteger(id) || id <= 0) {
      setStatus("missing");
      return;
    }
    const ctrl = new AbortController();
    setStatus("loading");
    fetchOfferDetail(id, ctrl.signal)
      .then((res) => {
        if (ctrl.signal.aborted) return;
        if (!res?.offer) {
          setStatus("not_found");
          return;
        }
        setOffer(res.offer);
        setHistory(res.history ?? []);
        if (res.fx && res.fx.usd_cny > 0) setFxInfo(res.fx);
        setStatus("ready");
        const prodName = PRODUCT_SEO_BY_SLUG[res.offer.product_slug]?.displayName || res.offer.product_slug;
        document.title = `${res.offer.title} (${formatPrice(res.offer.price, res.offer.currency)}) — ${prodName} · PriceTape`;

        fetchOffers(
          res.offer.product_slug,
          { in_stock: true, include_anomaly: false, sort: "price_asc", limit: 6 },
          ctrl.signal,
        )
          .then((list) => {
            if (!ctrl.signal.aborted) {
              setPeers(list.offers.filter((x) => x.id !== res.offer.id).slice(0, 5));
            }
          })
          .catch(() => {});
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setStatus("not_found");
      });
    return () => ctrl.abort();
  }, []);

  const prodSeo = offer ? PRODUCT_SEO_BY_SLUG[offer.product_slug] : undefined;
  const usdCnyRate = fxInfo?.usd_cny && fxInfo.usd_cny > 0 ? fxInfo.usd_cny : DEFAULT_USD_CNY;
  const officialCnyRef = (prodSeo?.officialUsd ?? 0) * usdCnyRate;
  const deltaPct = useMemo(() => {
    if (!offer || offer.currency !== "CNY" || officialCnyRef <= 0) return null;
    return Math.round(((offer.price - officialCnyRef) / officialCnyRef) * 100);
  }, [offer, officialCnyRef]);

  const handleVerify = async () => {
    if (!offer || verifyState.loading) return;
    setVerifyState({ loading: true });
    try {
      const res = await verifyOfferLive(offer.id);
      setOffer(res.offer);
      setVerifyState({
        loading: false,
        ok: res.verified,
        message: `${res.message}${res.latency_ms ? ` · ${res.latency_ms}ms` : ""}`,
      });
    } catch (err) {
      setVerifyState({
        loading: false,
        ok: false,
        message: err instanceof Error ? err.message : "实时查库存失败",
      });
    }
  };

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {}
  };

  const outboundHref = offer ? parseOutboundTarget(offer.source_url).href : "";
  const outboundHost = offer ? parseOutboundTarget(offer.source_url).host : "";
  const badges = offer ? displayOfferBadges(offer) : { warranty: null, risks: [] };

  return (
    <div className="pt-detail-page">
      <header className="pt-header">
        <div className="pt-header-inner pt-detail-header-inner">
          <a href="/" className="pt-brand">
            <span className="pt-brand-mark mono" aria-hidden="true">PT</span>
            <span className="pt-brand-text">
              <span className="pt-brand-name">PriceTape</span>
              <span className="pt-brand-sub">AI 订阅比价</span>
            </span>
          </a>

          <nav className="pt-detail-crumbs" aria-label="面包屑导航">
            <a href="/">首页</a>
            <span aria-hidden="true">/</span>
            {prodSeo ? (
              <>
                <a href={`/products/${prodSeo.slug}/`}>{prodSeo.displayName}</a>
                <span aria-hidden="true">/</span>
              </>
            ) : null}
            <span>报价详情</span>
          </nav>

          <div className="pt-header-right">
            <a className="pt-header-link" href={prodSeo ? `/products/${prodSeo.slug}/` : "/"}>
              <ArrowLeft size={12} />
              返回列表
            </a>
            <ThemeToggle />
          </div>
        </div>
      </header>

      <main className="pt-detail-main">
        {status === "loading" && (
          <SkeletonTheme baseColor="var(--skel-base)" highlightColor="var(--skel-highlight)" duration={1.4}>
            <div aria-busy="true" aria-label="正在加载报价详情" style={{ display: "flex", flexDirection: "column", gap: 14 }}>
              <section className="pt-detail-card">
                <div className="pt-detail-hero">
                  <div className="pt-detail-hero-left">
                    <div className="pt-detail-kicker">
                      <Skeleton width={76} height={13} />
                      <Skeleton width={92} height={13} />
                      <Skeleton width={108} height={13} />
                    </div>
                    <div className="pt-detail-title">
                      <Skeleton width="88%" height={22} />
                      <Skeleton width="52%" height={22} style={{ marginTop: 6 }} />
                    </div>
                    <div className="pt-tags" style={{ marginTop: 10 }}>
                      <Skeleton width={64} height={20} borderRadius={4} />
                      <Skeleton width={52} height={20} borderRadius={4} />
                      <Skeleton width={68} height={20} borderRadius={4} />
                    </div>
                  </div>
                  <div className="pt-detail-price-box">
                    <Skeleton width={116} height={30} />
                    <div className="pt-detail-price-sub">
                      <Skeleton width={74} height={18} borderRadius={4} />
                      <Skeleton width={98} height={14} />
                    </div>
                  </div>
                </div>

                <div className="pt-detail-meta-grid">
                  {[112, 72, 86, 120].map((w, idx) => (
                    <div key={idx}>
                      <Skeleton width={52} height={11} style={{ marginBottom: 4 }} />
                      <Skeleton width={w} height={15} />
                    </div>
                  ))}
                </div>

                <div className="pt-detail-actions">
                  <Skeleton width={110} height={34} borderRadius={5} />
                  <Skeleton width={98} height={34} borderRadius={5} />
                  <Skeleton width={114} height={34} borderRadius={5} />
                  <Skeleton width={148} height={34} borderRadius={5} />
                </div>
              </section>

              <section className="pt-detail-card">
                <div style={{ marginBottom: 12 }}>
                  <Skeleton width={148} height={16} />
                </div>
                <div className="pt-history-panel" style={{ border: "none", padding: 0, background: "transparent" }}>
                  <div className="pt-history-chart">
                    <div className="pt-history-head">
                      <Skeleton width={88} height={13} />
                      <Skeleton width={136} height={13} />
                    </div>
                    <Skeleton height={110} borderRadius={6} />
                  </div>
                  <div className="pt-history-events">
                    {[1, 2, 3, 4].map((n) => (
                      <div key={n} className="pt-history-event">
                        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                          <Skeleton width={38} height={18} borderRadius={4} />
                          <Skeleton width={58} height={14} />
                          <Skeleton width={34} height={13} />
                        </div>
                        <Skeleton width={76} height={13} />
                      </div>
                    ))}
                  </div>
                </div>
              </section>

              <section className="pt-detail-card">
                <div className="pt-detail-sec-head">
                  <Skeleton width={180} height={16} />
                  <Skeleton width={56} height={13} />
                </div>
                <div className="pt-detail-peer-list">
                  {[1, 2, 3, 4].map((n) => (
                    <div key={n} className="pt-detail-peer-row">
                      <Skeleton width={64} height={15} />
                      <Skeleton width={`${70 + (n % 3) * 8}%`} height={14} />
                      <Skeleton width={58} height={18} borderRadius={4} />
                      <Skeleton width={74} height={13} />
                    </div>
                  ))}
                </div>
              </section>
            </div>
          </SkeletonTheme>
        )}

        {(status === "missing" || status === "not_found") && (
          <section className="pt-detail-card pt-state-box">
            <h1 className="pt-state-title">
              {status === "missing" ? "缺少报价编号" : "该报价已下架或不存在"}
            </h1>
            <p>店铺可能已下架该商品，或该店铺已暂停收录。可以返回比价列表查看当前最新现货。</p>
            <div className="pt-state-actions">
              <a className="pt-btn primary" href="/">
                返回实时比价首页
              </a>
            </div>
          </section>
        )}

        {status === "ready" && offer && (
          <>
            <section className="pt-detail-card">
              <div className="pt-detail-hero">
                <div className="pt-detail-hero-left">
                  <div className="pt-detail-kicker">
                    <span>{prodSeo?.displayName || offer.product_slug}</span>
                    <span>·</span>
                    <span>{offer.shop_name}</span>
                    {outboundHost && (
                      <>
                        <span>·</span>
                        <span className="mono">{outboundHost}</span>
                      </>
                    )}
                  </div>
                  <h1 className="pt-detail-title">
                    {offer.title}
                    {offer.variant_name && <span className="pt-variant-sep"> · {offer.variant_name}</span>}
                  </h1>
                  <div className="pt-tags" style={{ marginTop: 10 }}>
                    <span className={`pt-tag ${offer.delivery_type === "direct_recharge" ? "teal" : ""}`}>
                      {offer.delivery_label}
                    </span>
                    {offer.in_stock ? (
                      <span className="pt-tag teal">
                        {offer.stock_count != null ? `余 ${offer.stock_count}` : "有货"}
                      </span>
                    ) : (
                      <span className="pt-tag danger">售罄</span>
                    )}
                    {offer.auto_delivery && (
                      <span className="pt-tag teal">
                        <Zap size={10} strokeWidth={2.2} />
                        自动发货
                      </span>
                    )}
                    {badges.warranty && <span className="pt-tag">{badges.warranty}</span>}
                    {offer.is_anomaly && <span className="pt-tag warn">异常价</span>}
                    {badges.risks.map((flag) => (
                      <span key={flag} className="pt-tag warn">
                        {flag}
                      </span>
                    ))}
                  </div>
                  {offer.is_anomaly && offer.anomaly_reason && (
                    <div className="pt-anomaly-note" style={{ marginTop: 8 }}>
                      异常提示：{offer.anomaly_reason}
                    </div>
                  )}
                </div>

                <div className="pt-detail-price-box">
                  <div className="pt-detail-price mono">{formatPrice(offer.price, offer.currency)}</div>
                  <div className="pt-detail-price-sub">
                    {deltaPct != null && (
                      <span className={`pt-delta-badge mono ${deltaPct <= 0 ? "save" : "over"}`}>
                        {deltaPct <= 0 ? `比官网省 ${Math.abs(deltaPct)}%` : `高于官网 ${deltaPct}%`}
                      </span>
                    )}
                    {prodSeo && (
                      <span className="mono">
                        官网 ${prodSeo.officialUsd}/{prodSeo.officialPeriod === "month" ? "月" : prodSeo.officialPeriod} ≈ ¥
                        {officialCnyRef.toFixed(0)}
                      </span>
                    )}
                  </div>
                  {offer.last_verified_at && (
                    <div className="pt-verified-seal" style={{ marginTop: 6 }}>
                      <ShieldCheck size={12} strokeWidth={2} />
                      已实时核验 · {formatRelativeTime(offer.last_verified_at)}
                    </div>
                  )}
                </div>
              </div>

              <div className="pt-detail-meta-grid">
                <div>
                  <span className="pt-detail-meta-lbl">店铺与来源</span>
                  <span className="pt-detail-meta-val">
                    {offer.shop_name}（{PLATFORM_LABELS[offer.platform] || offer.platform}）
                  </span>
                </div>
                <div>
                  <span className="pt-detail-meta-lbl">最近更新</span>
                  <span className="pt-detail-meta-val tabular">
                    {formatRelativeTime(fresherTimestamp(offer))}
                  </span>
                </div>
                <div>
                  <span className="pt-detail-meta-lbl">首次收录</span>
                  <span className="pt-detail-meta-val mono">
                    {new Date(offer.first_seen_at).toLocaleDateString("zh-CN")}
                  </span>
                </div>
                <div>
                  <span className="pt-detail-meta-lbl">原店域名</span>
                  <span className="pt-detail-meta-val mono">{outboundHost || "—"}</span>
                </div>
              </div>

              <div className="pt-detail-actions">
                {outboundHref ? (
                  <a
                    className="pt-btn primary pt-detail-primary-btn"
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
                    去店铺下单
                    <ExternalLink size={13} strokeWidth={2} />
                  </a>
                ) : (
                  <button type="button" className="pt-btn primary pt-detail-primary-btn" disabled>
                    链接无效
                  </button>
                )}

                {offer.shop_verifiable && (
                  <button
                    type="button"
                    className="pt-btn pt-detail-action-btn"
                    disabled={verifyState.loading}
                    onClick={handleVerify}
                    data-umami-event="verify_stock"
                    data-umami-event-product={offer.product_slug}
                    data-umami-event-platform={offer.platform}
                  >
                    <RefreshCw size={13} className={verifyState.loading ? "spin" : ""} />
                    {verifyState.loading ? "实时查询中..." : "点前查库存"}
                  </button>
                )}

                <button type="button" className="pt-btn pt-detail-action-btn" onClick={handleCopy}>
                  {copied ? <Check size={13} /> : <Copy size={13} />}
                  {copied ? "已复制分享链接" : "复制分享链接"}
                </button>

                {prodSeo && (
                  <a className="pt-btn pt-detail-action-btn" href={`/products/${prodSeo.slug}/`}>
                    查看 {prodSeo.displayName} 全部报价
                    <ChevronRight size={13} />
                  </a>
                )}
              </div>

              {verifyState.message && (
                <div className={`pt-verify-msg ${verifyState.ok ? "ok" : "warn"}`} style={{ textAlign: "left", marginLeft: 0, marginTop: 10, maxWidth: "none" }}>
                  {verifyState.message}
                </div>
              )}
            </section>

            {offer.description?.trim() && (
              <section className="pt-detail-card" aria-label="商品说明">
                <h2 className="pt-detail-sec-title">商品说明</h2>
                <p className="pt-detail-desc-body">{offer.description}</p>
              </section>
            )}

            <section className="pt-detail-card" aria-label="近 30 天价格与库存走势">
              <h2 className="pt-detail-sec-title">近 30 天价格与库存走势</h2>
              <DetailHistoryBlock points={history} />
            </section>

            {peers.length > 0 && (
              <section className="pt-detail-card" aria-label="同产品实时低价参考">
                <div className="pt-detail-sec-head">
                  <h2 className="pt-detail-sec-title">同品实时低价参考（{prodSeo?.displayName || offer.product_slug}）</h2>
                  {prodSeo && (
                    <a className="pt-reset-link" href={`/products/${prodSeo.slug}/`}>
                      查看全部 →
                    </a>
                  )}
                </div>
                <div className="pt-detail-peer-list">
                  {peers.map((p) => (
                    <a key={p.id} className="pt-detail-peer-row" href={`/offer/?id=${p.id}`}>
                      <span className="pt-detail-peer-price mono">{formatPrice(p.price, p.currency)}</span>
                      <span className="pt-detail-peer-title">
                        {p.title}
                        {p.variant_name ? ` · ${p.variant_name}` : ""}
                      </span>
                      <span className="pt-tag">{p.delivery_label}</span>
                      <span className="pt-detail-peer-shop">{p.shop_name}</span>
                    </a>
                  ))}
                </div>
              </section>
            )}
          </>
        )}

        <footer className="pt-footer" style={{ marginTop: 8 }}>
          <div>
            第三方公开报价，不经手交易，实价以原店为准 · 参考汇率 1 USD ≈ ¥{usdCnyRate.toFixed(2)}
          </div>
          <a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">浙ICP备2026067260号-1</a>
          <a href="https://beian.mps.gov.cn/#/query/webSearch?code=33010202006610" target="_blank" rel="noopener noreferrer">浙公网安备33010202006610号</a>
          <div className="mono">price.ljhboard.cn</div>
        </footer>
      </main>

      <OutboundDisclaimerDialog offer={jumpOffer} onClose={() => setJumpOffer(null)} />
    </div>
  );
}

function DetailHistoryBlock({ points }: { points: HistoryPoint[] }) {
  if (points.length === 0) {
    return <p className="pt-detail-empty">近 30 天暂无价格或库存变动记录。</p>;
  }
  const prices = points.map((p) => p.price);
  const min = Math.min(...prices);
  const max = Math.max(...prices);
  const span = max - min || 1;
  const w = 640;
  const h = 110;
  const pad = 14;
  const coords = points.map((p, i) => {
    const x = points.length === 1 ? w / 2 : pad + (i / (points.length - 1)) * (w - pad * 2);
    const y = h - pad - ((p.price - min) / span) * (h - pad * 2);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  return (
    <div className="pt-history-panel" style={{ border: "none", padding: 0, background: "transparent" }}>
      <div className="pt-history-chart">
        <div className="pt-history-head">
          <span>记录点数：{points.length} 次</span>
          <span className="mono">
            最低 {formatPrice(min, points[0].currency)} / 最高 {formatPrice(max, points[0].currency)}
          </span>
        </div>
        <svg viewBox={`0 0 ${w} ${h}`} width="100%" height={h} role="img" aria-label="近 30 天价格变化折线图">
          <line x1={pad} y1={pad} x2={w - pad} y2={pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <line x1={pad} y1={h - pad} x2={w - pad} y2={h - pad} stroke="var(--border-subtle)" strokeDasharray="3 3" />
          <polyline fill="none" stroke="var(--teal)" strokeWidth="2.2" strokeLinejoin="round" points={coords.join(" ")} />
          {coords.map((pt, i) => {
            const [cx, cy] = pt.split(",");
            return <circle key={i} cx={cx} cy={cy} r="3.4" fill="var(--teal)" />;
          })}
        </svg>
      </div>
      <div className="pt-history-events">
        {[...points].reverse().slice(0, 15).map((pt, idx) => (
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
