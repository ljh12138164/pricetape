import { useEffect, useRef, useState } from "react";
import { ExternalLink, ShieldAlert, X } from "lucide-react";
import { formatPrice, type Offer } from "../lib/api";
import { parseOutboundTarget, skipJumpDisclaimerToday } from "../lib/jumpDisclaimer";
import { displayOfferBadges } from "../lib/offerFilters";

interface OutboundDisclaimerDialogProps {
  offer: Offer | null;
  onClose: () => void;
}

export function OutboundDisclaimerDialog({ offer, onClose }: OutboundDisclaimerDialogProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [skipToday, setSkipToday] = useState(false);

  useEffect(() => {
    const el = dialogRef.current;
    if (!el) return;
    if (offer) {
      setSkipToday(false);
      if (!el.open) el.showModal();
    } else if (el.open) {
      el.close();
    }
  }, [offer]);

  const target = offer ? parseOutboundTarget(offer.source_url) : { href: "", host: "" };
  const badges = offer ? displayOfferBadges(offer) : { warranty: null, risks: [] };

  const handleConfirm = () => {
    if (offer) {
      try {
        const u = (window as unknown as { umami?: { track?: (e: string, d?: Record<string, string>) => void } }).umami;
        u?.track?.("go_shop_confirm", {
          product: offer.product_slug,
          platform: offer.platform,
          shop: offer.shop_token,
          ...(target.host ? { host: target.host } : {}),
        });
      } catch {}
    }
    if (skipToday) skipJumpDisclaimerToday();
    onClose();
  };

  return (
    <dialog
      ref={dialogRef}
      className="pt-dialog"
      aria-labelledby="pt-jump-risk-title"
      aria-describedby="pt-jump-risk-desc"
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
            <div className="pt-dialog-title-group">
              <span className="pt-dialog-icon" aria-hidden="true">
                <ShieldAlert size={18} strokeWidth={2} />
              </span>
              <div>
                <h2 id="pt-jump-risk-title" className="pt-dialog-title">
                  第三方店铺购买风险提示
                </h2>
                <p id="pt-jump-risk-desc" className="pt-dialog-sub">
                  非本站售卖 · 即将前往外部店铺
                </p>
              </div>
            </div>
            <button
              type="button"
              className="pt-dialog-close"
              onClick={onClose}
              aria-label="关闭提示"
            >
              <X size={16} strokeWidth={1.8} />
            </button>
          </div>

          <div className="pt-dialog-card">
            <div className="pt-dialog-card-top">
              <span className="pt-dialog-shop">{offer.shop_name}</span>
              {target.host && <span className="pt-dialog-host mono">{target.host}</span>}
            </div>
            <div className="pt-dialog-item-title">
              {offer.title}
              {offer.variant_name && (
                <span className="pt-variant-sep"> · {offer.variant_name}</span>
              )}
            </div>
            <div className="pt-dialog-meta">
              <span className="pt-dialog-price mono">{formatPrice(offer.price, offer.currency)}</span>
              <span className="pt-tag">{offer.delivery_label}</span>
              {badges.warranty && <span className="pt-tag">{badges.warranty}</span>}
              {offer.is_anomaly && <span className="pt-tag warn">异常价</span>}
              {badges.risks.map((flag) => (
                <span key={flag} className="pt-tag warn">
                  {flag}
                </span>
              ))}
            </div>
          </div>

          <ul className="pt-dialog-list">
            <li>
              该商品由<strong>第三方店铺独立售卖与发货</strong>，并非 PriceTape（本站）自营或担保。
            </li>
            <li>下单前请核对店铺信誉、交付方式、质保与退款规则，留意明显偏低的异常价格。</li>
            <li>支付、交付和售后均由原店铺负责，请保留好订单号与交易凭证。</li>
          </ul>

          <div className="pt-dialog-foot">
            <label className="pt-dialog-skip">
              <input
                type="checkbox"
                checked={skipToday}
                onChange={(e) => setSkipToday(e.target.checked)}
              />
              <span>今日不再提醒</span>
            </label>

            <div className="pt-dialog-actions">
              <button type="button" className="pt-btn" onClick={onClose}>
                取消
              </button>
              {target.href ? (
                <a
                  className="pt-btn primary pt-dialog-go"
                  href={target.href}
                  target="_blank"
                  rel="noopener noreferrer nofollow"
                  onClick={handleConfirm}
                >
                  <span>知晓风险，前往原店铺</span>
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
