import { fresherTimestamp, type Offer } from "./api.ts";

export const DEFAULT_FILTERS = {
  platform: "all",
  shop: "all",
  region: "all",
  multiplier: "all",
  minStock: "",
  inStockOnly: true,
  includeAnomaly: false,
  autoDelivery: false,
  query: "",
  period: "all",
  warranty: "all",
  minutes: "all",
  min: "",
  max: "",
  exclude: "",
};

export type OfferFilters = typeof DEFAULT_FILTERS;

export function matchesDelivery(type: string, selected: string) {
  if (selected === "account") return type === "finished_account" || type === "semi_finished_account";
  return selected === "all" || selected === type;
}

export function minimumCny(rows: Offer[]) {
  let lowest: number | null = null;
  for (const o of rows) {
    if (o.in_stock && !o.is_anomaly && o.currency === "CNY" && (lowest == null || o.price < lowest)) lowest = o.price;
  }
  return lowest;
}

export function priceRangeError({ min, max }: OfferFilters) {
  if (Number(min) < 0 || Number(max) < 0) return "价格不能为负数";
  if (min && max && Number(min) > Number(max)) return "最低价不能高于最高价";
  return "";
}

export function invalidMinStock(value: string) {
  return value !== "" && (!Number.isSafeInteger(Number(value)) || Number(value) < 1);
}

const regions = [
  ["美区", /美区|美国区/], ["菲区", /菲区|菲律宾/], ["土区", /土区|土耳其区/],
  ["日区", /日区|日本区/], ["智利", /智利/], ["埃及", /埃及/],
] as const;

// Prefer the selected SKU. A listing title can advertise several incompatible options.
export function offerSpec(offer: Offer, kind: "region" | "multiplier") {
  for (const raw of [offer.variant_name, offer.title]) {
    const text = raw.normalize("NFKC").toLowerCase();
    const marks = new Set<string>();
    if (kind === "region") {
      if (/随机地区|地区随机|不限区|全球通用/.test(text)) return "unknown";
      for (const [name, pattern] of regions) {
        if (pattern.test(text)) marks.add(name);
      }
      if (marks.size && /(?:非|不支持|不适用|排除)\s*(?:美|菲|土|日|智利|埃及)|区除外/.test(text)) return "unknown";
    } else {
      if (/(?:非|不是|不支持)\s*\d+\s*[x×倍]/.test(text)) return "unknown";
      const pattern = /(?<![\d.])([1-9]\d{0,2})\s*[x×倍]|(?<![a-z\d])[x×]\s*([1-9]\d{0,2})(?!\d|\s*[件张个份天月年])/g;
      for (const match of text.replace(/原\s*\d+\s*[x×倍]/g, "").matchAll(pattern)) {
        marks.add((match[1] || match[2]) + "×");
      }
    }
    if (marks.size) return marks.size === 1 ? [...marks][0] : "unknown";
  }
  return "unknown";
}

const periods = [
  ["short", /日卡|天卡|周卡|周付|一周|(?<!\d)(?:1|3|7|14)\s*天/],
  ["month", /(?<![个\d两二三六半])月[卡付费]|包月|单月|一个月|(?<![\d年])(?:1个?月|30天|1month\b)/],
  ["quarter", /季卡|季付|三个月|(?<![\d年])(?:3个?月|90天|3months?\b)/],
  ["half", /半年|六个月|(?<![\d年])(?:6个?月|180天|6months?\b)/],
  ["year", /(?<![\d半两二三])年[卡付]|一年|(?<![\d年])(?:1年|12个?月|365天|12months?\b|1year\b)/],
  ["twoYears", /[两二]年|(?<![\d年])(?:2年|24个?月|24months?\b|2years?\b)/],
] as const;

export function offerPeriod(title: string, variant: string) {
  for (const value of [variant, title]) {
    const text = value.normalize("NFKC").toLowerCase()
      .replace(/\d{2,4}\s*年\s*\d{1,2}\s*月/g, "")
      .replace(/([\d一二两三六半个])\s+(?=个|月|年|周|天|日|month|year)/g, "$1")
      .replace(/(?:质保|保修|售后|保订阅|包赔)(?:订阅|期)?\s*[:为]?\s*[\d一二两三六半]+(?:天|日|周|个?月|年)/g, "")
      .replace(/[\d一二两三六半]+(?:天|日|周|个?月|年)\s*(?:全程)?(?:质保|保修|售后|包赔)/g, "");
    if (/\d+\s*[-~至–—]\s*\d+(?:天|日|周|个?月|年(?!账号|邮箱|注册))/.test(text)) return "unknown";
    const found = periods.filter(([, pattern]) => pattern.test(text));
    if (found.length) return found.length === 1 ? found[0][0] : "unknown";
    if (/\d+(?:天|个月|months?\b|years?\b)/.test(text)) return "unknown";
  }
  return "unknown";
}

function warrantyStatus(offer: Offer) {
  const label = offer.warranty_label;
  if (label === "无质保" || offer.risk_flags?.includes("无质保")) return "none";
  if (label === "仅首登" || offer.risk_flags?.includes("仅首登")) return "login";
  return label ? "covered" : "unknown";
}

const WARN_WARRANTIES = new Set(["仅首登", "无质保"]);

export function displayOfferBadges(
  offer: Pick<Offer, "delivery_type" | "warranty_label" | "risk_flags">,
): { warranty: string | null; risks: string[] } {
  const seen = new Set<string>();
  const risks: string[] = [];
  let warranty: string | null = null;

  const w = offer.warranty_label?.trim() || "";
  if (w) {
    seen.add(w);
    if (WARN_WARRANTIES.has(w)) {
      risks.push(w);
    } else {
      warranty = w;
    }
  }

  for (const raw of offer.risk_flags ?? []) {
    const flag = raw.trim();
    if (!flag || seen.has(flag)) continue;
    if (flag === "共享" && offer.delivery_type === "shared_pool") continue;
    seen.add(flag);
    risks.push(flag);
  }

  return { warranty, risks };
}

export function filterOffers(rows: Offer[], f: OfferFilters, now = Date.now()) {
  if (priceRangeError(f) || invalidMinStock(f.minStock)) return [];
  const minStock = Number(f.minStock);
  const query = f.query.trim().toLowerCase();
  const exclude = f.exclude.toLowerCase().split(/[，,、\s]+/).filter(Boolean);
  const min = f.min ? Number(f.min) : 0;
  const max = f.max ? Number(f.max) : Infinity;
  const since = now - Number(f.minutes) * 60_000;

  return rows.filter((o) => {
    if (f.inStockOnly && !o.in_stock) return false;
    if (!f.includeAnomaly && o.is_anomaly) return false;
    if (f.platform !== "all" && f.platform !== o.platform) return false;
    if (f.shop !== "all" && f.shop !== o.shop_token) return false;
    if (minStock && (!o.in_stock || o.stock_count == null || o.stock_count < minStock)) return false;
    if (f.region !== "all" && offerSpec(o, "region") !== f.region) return false;
    if (f.multiplier !== "all" && offerSpec(o, "multiplier") !== f.multiplier) return false;
    if (f.autoDelivery && !o.auto_delivery) return false;
    if (f.warranty !== "all" && warrantyStatus(o) !== f.warranty) return false;
    if (f.period !== "all" && offerPeriod(o.title, o.variant_name) !== f.period) return false;
    if (f.minutes !== "all" && !(Date.parse(fresherTimestamp(o)) >= since)) return false;
    if ((f.min || f.max) && (o.currency !== "CNY" || o.price < min || o.price > max)) return false;
    const title = `${o.title} ${o.variant_name}`.toLowerCase();
    if (exclude.some((word) => title.includes(word))) return false;
    return !query || `${title} ${o.shop_name} ${o.warranty_label} ${o.delivery_label}`.toLowerCase().includes(query);
  });
}
