import { useMemo, useState } from "react";
import { AlertTriangle, CalendarDays, CheckCircle2, ChevronDown, ShieldCheck, SlidersHorizontal, Zap } from "lucide-react";
import type { Offer } from "../lib/api";
import { DEFAULT_FILTERS, invalidMinStock, offerSpec, priceRangeError } from "../lib/offerFilters";
import { Select } from "./ui/Select";

export const INITIAL_FILTERS = { ...DEFAULT_FILTERS, deliveryType: "all", sort: "price_asc" };

export const DELIVERY_OPTIONS = [
  { value: "all", label: "全部", short: "全部" },
  { value: "direct_recharge", label: "直充代充", short: "直充代充" },
  { value: "account", label: "全部账号", short: "账号" },
  { value: "finished_account", label: "独享成品号", short: "成品号" },
  { value: "semi_finished_account", label: "半成品 / Token", short: "半成品" },
  { value: "card_code", label: "卡密兑换", short: "卡密" },
  { value: "team_seat", label: "Team 席位", short: "Team 席位" },
  { value: "shared_pool", label: "拼车共享", short: "拼车" },
  { value: "other", label: "其他", short: "其他" },
];

const PLATFORM_OPTIONS = [
  { value: "all", label: "全部来源" },
  { value: "dujiao-next", label: "Dujiao-Next" },
  { value: "acg-faka", label: "ACG-Faka" },
  { value: "schema-org", label: "Schema.org" },
  { value: "woocommerce", label: "WooCommerce" },
  { value: "yunmao", label: "云猫寄售" },
  { value: "liandong", label: "链动小铺" },
  { value: "16688", label: "16688" },
  { value: "merchant-json", label: "商家 Feed" },
];

const SORT_OPTIONS = [
  { value: "price_asc", label: "价格从低到高" },
  { value: "monthly_asc", label: "折合月价优先" },
  { value: "freshest", label: "刚更新优先" },
  { value: "price_desc", label: "价格从高到低" },
];

const PERIOD_OPTIONS = [
  { value: "all", label: "全部期限" },
  { value: "short", label: "日卡 / 周卡" },
  { value: "month", label: "一个月" },
  { value: "quarter", label: "三个月" },
  { value: "half", label: "半年" },
  { value: "year", label: "一年" },
  { value: "twoYears", label: "两年" },
  { value: "unknown", label: "期限未确认" },
];

const WARRANTY_OPTIONS = [
  { value: "all", label: "全部质保情况" },
  { value: "covered", label: "有质保" },
  { value: "login", label: "仅首登" },
  { value: "none", label: "无质保" },
  { value: "unknown", label: "未注明" },
];

const TIME_OPTIONS = [
  { value: "all", label: "不限时间" },
  { value: "15", label: "近 15 分钟" },
  { value: "60", label: "近 1 小时" },
  { value: "1440", label: "近 24 小时" },
];

function specOptions(offers: Offer[], kind: "region" | "multiplier") {
  const marks = new Set(offers.map((o) => offerSpec(o, kind)));
  const unknown = marks.delete("unknown");
  if (!marks.size) return [];
  const options = [...marks]
    .sort((a, b) => a.localeCompare(b, "zh-CN", { numeric: true }))
    .map((value) => ({ value, label: value }));
  options.unshift({ value: "all", label: kind === "region" ? "全部地区" : "全部倍率" });
  if (unknown) options.push({ value: "unknown", label: "未确认" });
  return options;
}

interface Props {
  offers: Offer[];
  filters: typeof INITIAL_FILTERS;
  onChange: (patch: Partial<typeof INITIAL_FILTERS>) => void;
  anomalyCount: number;
}

export function QuoteFilters({ offers, filters: f, onChange, anomalyCount }: Props) {
  const [open, setOpen] = useState(false);
  const priceError = priceRangeError(f);
  const stockError = invalidMinStock(f.minStock);
  const shops = useMemo(() => {
    const names = new Map<string, string>();
    for (const o of offers) {
      if (f.platform === "all" || o.platform === f.platform) {
        const cleaned = o.shop_name.replace(/[\u2800\p{Cf}\p{Cc}]/gu, "").trim();
        const fallback = o.shop_token.replace(/^(dujiao-next|acg-faka|schema-org|woocommerce|yunmao|liandong|16688|merchant-json)-/, "");
        names.set(o.shop_token, /[\p{L}\p{N}]/u.test(cleaned) ? cleaned : fallback);
      }
    }
    const options = [...names].map(([value, label]) => ({ value, label }));
    options.sort((a, b) => a.label.localeCompare(b.label, "zh-CN"));
    return [{ value: "all", label: "全部店铺" }, ...options];
  }, [offers, f.platform]);
  const regions = useMemo(() => specOptions(offers, "region"), [offers]);
  const multipliers = useMemo(() => specOptions(offers, "multiplier"), [offers]);
  const extraCount = [f.period !== "all", f.warranty !== "all", f.minutes !== "all",
    f.shop !== "all", f.region !== "all", f.multiplier !== "all", f.minStock,
    f.min || f.max, f.exclude.trim()].filter(Boolean).length;

  return (
    <>
      <div className="pt-filterbar">
        <div className="pt-filter-group pt-shortcuts">
          <button type="button" className="pt-toggle" aria-pressed={f.inStockOnly}
            onClick={() => onChange({ inStockOnly: !f.inStockOnly })}>
            <CheckCircle2 size={13} aria-hidden="true" />仅看有货
          </button>
          <button type="button" className="pt-toggle" aria-pressed={f.autoDelivery}
            onClick={() => onChange({ autoDelivery: !f.autoDelivery })}>
            <Zap size={13} aria-hidden="true" />自动发货
          </button>
          <button type="button" className="pt-toggle" aria-pressed={f.warranty === "covered"}
            onClick={() => onChange({ warranty: f.warranty === "covered" ? "all" : "covered" })}>
            <ShieldCheck size={13} aria-hidden="true" />有质保
          </button>
          <button type="button" className="pt-toggle" aria-pressed={f.period === "month"}
            onClick={() => onChange({ period: f.period === "month" ? "all" : "month" })}>
            <CalendarDays size={13} aria-hidden="true" />月卡
          </button>
          <button type="button" className="pt-toggle warn" aria-pressed={f.includeAnomaly}
            onClick={() => onChange({ includeAnomaly: !f.includeAnomaly })}
            title="显示异常报价，最低价仍只统计正常有货报价">
            <AlertTriangle size={13} aria-hidden="true" />
            <span>异常价 (<span className="tabular">{anomalyCount}</span>)</span>
          </button>
          <button type="button" className="pt-toggle pt-more-filters" aria-expanded={open}
            aria-controls="quote-filters" onClick={() => setOpen(!open)}>
            <SlidersHorizontal size={13} aria-hidden="true" />更多筛选{extraCount > 0 && <span className="tabular">{extraCount}</span>}
            <ChevronDown size={13} aria-hidden="true" />
          </button>
        </div>
        <div className="pt-filter-group">
          <Select value={f.platform} onValueChange={(platform) => onChange({ platform, shop: "all" })} options={PLATFORM_OPTIONS} ariaLabel="商品来源" />
          <Select value={f.sort} onValueChange={(sort) => onChange({ sort })} options={SORT_OPTIONS} ariaLabel="排序方式" />
        </div>
      </div>

      {open && (
        <div id="quote-filters" className="pt-filter-panel">
        <div>
          购买方式
          <Select value={f.deliveryType} onValueChange={(deliveryType) => onChange({ deliveryType })} options={DELIVERY_OPTIONS} ariaLabel="购买方式" />
        </div>
        <div>
          服务期限
          <Select value={f.period} onValueChange={(period) => onChange({ period })} options={PERIOD_OPTIONS} ariaLabel="服务期限" />
        </div>
        <div>
          质保
          <Select value={f.warranty} onValueChange={(warranty) => onChange({ warranty })} options={WARRANTY_OPTIONS} ariaLabel="质保" />
        </div>
        <div>
          更新时间
          <Select value={f.minutes} onValueChange={(minutes) => onChange({ minutes })} options={TIME_OPTIONS} ariaLabel="更新时间" />
        </div>
        <div className={!regions.length || !multipliers.length ? "pt-filter-wide" : undefined}>
          店铺
          <Select value={f.shop} onValueChange={(shop) => onChange({ shop })} options={shops} ariaLabel="店铺" />
        </div>
        <label className={!regions.length && !multipliers.length ? "pt-filter-wide" : undefined}>
          最低库存（件）
          <input name="minStock" autoComplete="off" type="number" inputMode="numeric" min="1" step="1" placeholder="不限" aria-label="最低库存"
            aria-invalid={stockError} value={f.minStock} onChange={(e) => onChange({ minStock: e.target.value })} />
          {stockError && <span className="pt-price-error" role="alert">请输入正整数</span>}
        </label>
        {regions.length > 0 && (
          <div>
            标注地区
            <Select value={f.region} onValueChange={(region) => onChange({ region })} options={regions} ariaLabel="标注地区" />
          </div>
        )}
        {multipliers.length > 0 && (
          <div>
            标注倍率
            <Select value={f.multiplier} onValueChange={(multiplier) => onChange({ multiplier })} options={multipliers} ariaLabel="标注倍率" />
          </div>
        )}
        <div className="pt-filter-wide">
          价格区间（仅人民币）
          <div className="pt-price-range">
            <input name="minPrice" autoComplete="off" type="number" inputMode="decimal" min="0" step="0.01" placeholder="最低价" aria-label="最低价"
              aria-invalid={!!priceError} value={f.min} onChange={(e) => onChange({ min: e.target.value })} />
            <span>至</span>
            <input name="maxPrice" autoComplete="off" type="number" inputMode="decimal" min="0" step="0.01" placeholder="最高价" aria-label="最高价"
              aria-invalid={!!priceError} value={f.max} onChange={(e) => onChange({ max: e.target.value })} />
          </div>
          {priceError && <span className="pt-price-error" role="alert">{priceError}</span>}
        </div>
        <label className="pt-filter-wide">
          排除标题或规格中的词
          <input name="exclude" autoComplete="off" type="text" value={f.exclude} placeholder="如 拼车，合租，试用" onChange={(e) => onChange({ exclude: e.target.value })} />
        </label>
        </div>
      )}
    </>
  );
}
