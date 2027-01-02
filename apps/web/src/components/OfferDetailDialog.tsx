import { useEffect, useRef, useState } from "react";
import {
  Check,
  Copy,
  ExternalLink,
  RefreshCw,
  ShieldCheck,
  X,
  Zap,
} from "lucide-react";
import {
  formatPrice,
  formatRelativeTime,
  fresherTimestamp,
  PLATFORM_LABELS,
  type Offer,
} from "../lib/api";
import { isJumpDisclaimerSkipped, parseOutboundTarget } from "../lib/jumpDisclaimer";
import { displayOfferBadges } from "../lib/offerFilters";
import {
  InlineHistoryPanel,
  type HistoryCacheState,
  type VerifyState,
} from "./PriceBoard";

interface OfferDetailDialogProps {
  offer: Offer | null;
  officialCnyRef: number;
  verifyState?: VerifyState;
  historyState?: HistoryCacheState;
  onVerify: (offer: Offer) => void;
  onJump: (offer: Offer) => void;
  onClose: () => void;
}

export function OfferDetailDialog({
  offer,
  officialCnyRef,
  verifyState,
  historyState,
  onVerify,
  onJump,
  onClose,
}: OfferDetailDialogProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const el = dialogRef.current;
    if (!el) return;
    if (offer) {
      setCopied(false);
      if (!el.open) el.showModal();
    } else if (el.open) {
      el.close();
    }
  }, [offer]);

  const target = offer ? parseOutboundTarget(offer.source_url) : { href: "", host: "" };
  const badges = offer ? displayOfferBadges(offer) : { warranty: null, risks: [] };
  const deltaPct =
    offer && offer.currency === "CNY" && officialCnyRef > 0
      ? Math.round(((offer.price - officialCnyRef) / officialCnyRef) * 100)
      : null;

  const handleCopy = async () => {
    if (!offer) return;
    try {
      const shareUrl = `${window.location.origin}/offer/?id=${offer.id}`;
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {}
  };

  return (
    <dialog
      ref={dialogRef}
      className="pt-dialog pt-offer-dialog"
      aria-labelledby="pt-offer-detail-title"
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {offer && (
        <div className="pt-dialog-inner">
          <div className="pt-dialog-head">
            <div className="pt-offer-dialog-head-left">
              <div className="pt-offer-dialog-kicker">
                <span>{offer.shop_name}</span>
                <span>·</span>
                <span>{PLATFORM_LABELS[offer.platform] || offer.platform}</span>
                <span>·</span>
                <span className="tabular" suppressHydrationWarning>
                  {formatRelativeTime(fresherTimestamp(offer))}
                </span>
                {target.host && (
                  <>
                    <span>·</span>
                    <span className="mono">{target.host}</span>
                  </>
                )}
              </div>
              <h2 id="pt-offer-detail-title" className="pt-offer-dialog-title">
                {offer.title}
                {offer.variant_name && (
                  <span className="pt-variant-sep"> · {offer.variant_name}</span>
                )}
              </h2>
            </div>
            <button
              type="button"
              className="pt-dialog-close"
              onClick={onClose}
              aria-label="关闭详情"
            >
              <X size={16} strokeWidth={1.8} aria-hidden="true" />
            </button>
          </div>

          <div className="pt-offer-dialog-body">
            <div className="pt-offer-dialog-summary">
            <div className="pt-offer-dialog-price-row">
              <span className="pt-offer-dialog-price mono">
                {formatPrice(offer.price, offer.currency)}
              </span>
              {deltaPct != null && (
                <span className={`pt-delta-badge mono ${deltaPct <= 0 ? "save" : "over"}`}>
                  {deltaPct <= 0 ? `比官网省 ${Math.abs(deltaPct)}%` : `高于官网 ${deltaPct}%`}
                </span>
              )}
              {offer.in_stock ? (
                <span className="pt-tag teal">
                  {offer.stock_count != null ? `余 ${offer.stock_count}` : "有货"}
                </span>
              ) : (
                <span className="pt-tag danger">售罄</span>
              )}
              {offer.last_verified_at && (
                <span className="pt-verified-seal">
                  <ShieldCheck size={12} strokeWidth={2} />
                  已查 <span suppressHydrationWarning>{formatRelativeTime(offer.last_verified_at)}</span>
                </span>
              )}
              {offer.is_all_time_low ? (
                <span className="pt-tag teal">历史最低</span>
              ) : offer.is_30d_low ? (
                <span className="pt-tag teal">30天新低</span>
              ) : offer.pct_above_low != null && offer.pct_above_low > 0 ? (
                <span className="pt-tag">距史低 +{offer.pct_above_low.toFixed(1)}%</span>
              ) : null}
              {offer.monthly_price_cny != null && offer.billing_months != null && offer.billing_months !== 1 && (
                <span className="pt-tag mono">
                  {offer.billing_period_label ? `${offer.billing_period_label} · ` : ""}折合 ¥{offer.monthly_price_cny.toFixed(1)}/月
                </span>
              )}
            </div>

            <div className="pt-tags" style={{ marginTop: 8 }}>
              <span className={`pt-tag ${offer.delivery_type === "direct_recharge" ? "teal" : ""}`}>
                {offer.delivery_label}
              </span>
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
              <div className="pt-anomaly-note" style={{ marginTop: 6 }}>
                异常提示：{offer.anomaly_reason}
              </div>
            )}
          </div>

          <div className="pt-offer-dialog-section">
            <div className="pt-offer-dialog-sec-label">商品说明</div>
            {offer.description?.trim() ? (
              <div className="pt-offer-dialog-desc">{offer.description}</div>
            ) : (
              <div className="pt-offer-dialog-desc empty">原店暂未提供详细说明，下单前请以原店页面为准。</div>
            )}
          </div>

          {offer.shop_stats && (
            <div className="pt-offer-dialog-section">
              <div className="pt-offer-dialog-sec-label">店铺观测稳定性（客观采集数据）</div>
              <div className="pt-tags" style={{ marginTop: 4 }}>
                <span className="pt-tag mono">已追踪 {offer.shop_stats.tracked_days} 天</span>
                {offer.shop_stats.collect_success_rate_7d != null && (
                  <span className="pt-tag mono">
                    7日采集成功率 {offer.shop_stats.collect_success_rate_7d.toFixed(1)}%（{offer.shop_stats.collect_runs_7d}次）
                  </span>
                )}
                {offer.shop_stats.in_stock_rate != null && (
                  <span className="pt-tag mono">在售率 {offer.shop_stats.in_stock_rate.toFixed(1)}%</span>
                )}
                {offer.shop_stats.anomaly_rate != null && (
                  <span className="pt-tag mono">异常标价率 {offer.shop_stats.anomaly_rate.toFixed(1)}%</span>
                )}
              </div>
              <div style={{ fontSize: 11.5, color: "var(--ink-muted)", marginTop: 6 }}>
                以上指标仅反映 PriceTape 历史采集观测到的店铺稳定性与标价规范度，不构成商家信用背书或交易担保。
              </div>
            </div>
          )}

          <div className="pt-offer-dialog-section">
            <div className="pt-offer-dialog-sec-label">近 30 天价格走势</div>
            <InlineHistoryPanel offer={offer} state={historyState} onClose={onClose} compact />
          </div>

            <div aria-live="polite">
              {verifyState?.message && (
                <div
                  role="status"
                  className={`pt-verify-msg ${verifyState.ok ? "ok" : "warn"}`}
                  style={{ marginLeft: 0, textAlign: "left", maxWidth: "none" }}
                >
                  {verifyState.message}
                </div>
              )}
            </div>
          </div>

          <div className="pt-dialog-foot">
            <div className="pt-offer-dialog-foot-left">
              <button type="button" className="pt-btn" onClick={handleCopy}>
                {copied ? <Check size={12} aria-hidden="true" /> : <Copy size={12} aria-hidden="true" />}
                {copied ? "已复制" : "复制链接"}
              </button>
              <span className="pt-sr-only" role="status" aria-live="polite">
                {copied ? "已复制商品详情链接" : ""}
              </span>
              <a className="pt-btn" href={`/offer/?id=${offer.id}`}>
                独立页
                <ExternalLink size={12} aria-hidden="true" />
              </a>
            </div>

            <div className="pt-dialog-actions">
              {offer.shop_verifiable && (
                <button
                  type="button"
                  className="pt-btn"
                  disabled={verifyState?.loading}
                  onClick={() => onVerify(offer)}
                  data-umami-event="verify_stock"
                  data-umami-event-product={offer.product_slug}
                  data-umami-event-platform={offer.platform}
                >
                  <RefreshCw size={12} className={verifyState?.loading ? "spin" : ""} aria-hidden="true" />
                  {verifyState?.loading ? "查询中…" : "查库存"}
                </button>
              )}

              {target.href ? (
                <a
                  className="pt-btn primary pt-dialog-go"
                  href={target.href}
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
                    onJump(offer);
                  }}
                >
                  <span>去店铺下单</span>
                  <ExternalLink size={13} strokeWidth={2} />
                </a>
              ) : (
                <button type="button" className="pt-btn primary" disabled>
                  链接无效
                </button>
              )}
            </div>
          </div>
        </div>
      )}
    </dialog>
  );
}
