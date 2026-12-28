import { useEffect, useRef, useState } from "react";
import { CheckCircle2, Clock, Info, Loader2, PlusCircle, ShieldAlert, X } from "lucide-react";
import { submitShop, type SubmissionResult } from "../lib/api";

interface SubmitShopDialogProps {
  open: boolean;
  onClose: () => void;
  onAdmitted?: () => void;
}

const PLATFORM_CHOICES: { value: string; label: string; placeholder: string; hint: string }[] = [
  {
    value: "auto",
    label: "自动识别",
    placeholder: "https://wzyp.cn/shop/xxxxx 或 https://wzyp.cn/item/xxxxx",
    hint: "支持链动小铺（wzyp.cn / pay.ldxp.cn）、云猫寄售（catfk.com）、独角数卡、ACG-Faka、16688 公开链接。",
  },
  {
    value: "liandong",
    label: "链动小铺",
    placeholder: "https://wzyp.cn/shop/xxxxx 或 https://pay.ldxp.cn/item/xxxxx",
    hint: "粘贴店铺页（/shop/）或任意单品页（/item/），系统自动归属店铺并同步全部 AI 商品。",
  },
  {
    value: "yunmao",
    label: "云猫寄售",
    placeholder: "https://catfk.com/shop/xxxxx 或 https://catfk.com/item/xxxxx",
    hint: "粘贴云猫寄售公开店铺页或单品页，自动抓取公开目录与实时库存。",
  },
  {
    value: "dujiao-next",
    label: "独角数卡",
    placeholder: "https://shop.example.com",
    hint: "填写独立站首页 HTTPS 域名，系统自动读取公开商品列表。",
  },
  {
    value: "acg-faka",
    label: "ACG-Faka",
    placeholder: "https://faka.example.com",
    hint: "填写公开 HTTPS 域名，自动探测分类与在售商品。",
  },
  {
    value: "16688",
    label: "16688",
    placeholder: "https://www.16688.com.cn/shop/xxxxx",
    hint: "填写 16688 公开店铺链接。",
  },
];

export function SubmitShopDialog({ open, onClose, onAdmitted }: SubmitShopDialogProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [platform, setPlatform] = useState("auto");
  const [url, setUrl] = useState("");
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const [confirmed, setConfirmed] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<SubmissionResult | null>(null);
  const [errorMsg, setErrorMsg] = useState("");

  useEffect(() => {
    const el = dialogRef.current;
    if (!el) return;
    if (open) {
      setResult(null);
      setErrorMsg("");
      if (!el.open) el.showModal();
    } else if (el.open) {
      el.close();
    }
  }, [open]);

  const activeChoice = PLATFORM_CHOICES.find((c) => c.value === platform) || PLATFORM_CHOICES[0];

  const handleSubmit = async (e: { preventDefault(): void }) => {
    e.preventDefault();
    if (submitting || !confirmed) return;
    const trimmed = url.trim();
    if (!trimmed) {
      setErrorMsg("请先粘贴公开店铺或商品链接");
      return;
    }
    setSubmitting(true);
    setResult(null);
    setErrorMsg("");
    try {
      const res = await submitShop({
        url: trimmed,
        platform,
        name: name.trim() || undefined,
        note: note.trim() || undefined,
      });
      setResult(res);
      if (res.status === "admitted") {
        setUrl("");
        setName("");
        setNote("");
        onAdmitted?.();
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : "提交失败，请稍后重试");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <dialog
      ref={dialogRef}
      className="pt-dialog pt-submit-dialog"
      aria-labelledby="pt-submit-title"
      aria-describedby="pt-submit-desc"
      onCancel={(e) => {
        e.preventDefault();
        if (!submitting) onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget && !submitting) onClose();
      }}
    >
      {open && (
        <form className="pt-dialog-inner" onSubmit={handleSubmit}>
          <div className="pt-dialog-head">
            <div className="pt-dialog-title-group">
              <span className="pt-dialog-icon pt-submit-icon" aria-hidden="true">
                <PlusCircle size={18} strokeWidth={2} />
              </span>
              <div>
                <h2 id="pt-submit-title" className="pt-dialog-title">
                  提交店铺 / 补录商品
                </h2>
                <p id="pt-submit-desc" className="pt-dialog-sub">
                  粘贴公开链接实时验活，匹配到 AI 订阅商品即刻自动收录
                </p>
              </div>
            </div>
            <button
              type="button"
              className="pt-dialog-close"
              onClick={onClose}
              disabled={submitting}
              aria-label="关闭窗口"
            >
              <X size={16} strokeWidth={1.8} />
            </button>
          </div>

          <div className="pt-submit-field">
            <span className="pt-submit-label">来源类型</span>
            <div className="pt-submit-pills" role="radiogroup" aria-label="来源类型">
              {PLATFORM_CHOICES.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  role="radio"
                  aria-checked={platform === opt.value}
                  className={`pt-submit-pill ${platform === opt.value ? "active" : ""}`}
                  onClick={() => setPlatform(opt.value)}
                  disabled={submitting}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <label className="pt-submit-field">
            <span className="pt-submit-label">
              公开店铺或商品链接 <span className="pt-submit-req">*</span>
            </span>
            <input
              type="url"
              className="pt-submit-input mono"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder={activeChoice.placeholder}
              required
              disabled={submitting}
              autoFocus
            />
            <span className="pt-submit-hint">{activeChoice.hint}</span>
          </label>

          <div className="pt-submit-row">
            <label className="pt-submit-field">
              <span className="pt-submit-label">店铺名称（选填）</span>
              <input
                type="text"
                className="pt-submit-input"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="自动读取店铺名，留空即可"
                maxLength={60}
                disabled={submitting}
              />
            </label>
            <label className="pt-submit-field">
              <span className="pt-submit-label">补充说明（选填）</span>
              <input
                type="text"
                className="pt-submit-input"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="例如主营 GPT / Claude / Gemini"
                maxLength={240}
                disabled={submitting}
              />
            </label>
          </div>

          {result && (
            <div className={`pt-submit-feedback ${result.status}`} role="status">
              <span className="pt-submit-feedback-icon" aria-hidden="true">
                {result.status === "admitted" && <CheckCircle2 size={16} />}
                {result.status === "duplicate" && <Info size={16} />}
                {result.status === "pending_review" && <Clock size={16} />}
                {result.status === "rejected" && <ShieldAlert size={16} />}
              </span>
              <div className="pt-submit-feedback-body">
                <div>{result.message}</div>
                {result.canonical_url && (
                  <div className="pt-submit-feedback-meta mono">{result.canonical_url}</div>
                )}
              </div>
            </div>
          )}

          {errorMsg && (
            <div className="pt-submit-feedback rejected" role="alert">
              <span className="pt-submit-feedback-icon" aria-hidden="true">
                <ShieldAlert size={16} />
              </span>
              <div className="pt-submit-feedback-body">{errorMsg}</div>
            </div>
          )}

          <div className="pt-dialog-foot">
            <label className="pt-dialog-skip">
              <input
                type="checkbox"
                checked={confirmed}
                onChange={(e) => setConfirmed(e.target.checked)}
                disabled={submitting}
              />
              <span>确认为公开无验证页面</span>
            </label>

            <div className="pt-dialog-actions">
              <button type="button" className="pt-btn" onClick={onClose} disabled={submitting}>
                关闭
              </button>
              <button
                type="submit"
                className="pt-btn pt-btn-primary"
                disabled={submitting || !confirmed || !url.trim()}
                data-umami-event="submit_shop"
              >
                {submitting ? (
                  <>
                    <Loader2 size={13} className="pt-spin" />
                    <span>实时验活中...</span>
                  </>
                ) : (
                  <span>验证并收录</span>
                )}
              </button>
            </div>
          </div>
        </form>
      )}
    </dialog>
  );
}
