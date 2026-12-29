import test from "node:test";
import assert from "node:assert/strict";
import { DEFAULT_FILTERS, displayOfferBadges, filterOffers, matchesDelivery, minimumCny, offerPeriod, offerSpec } from "../src/lib/offerFilters.ts";

const now = Date.parse("2026-12-26T12:00:00Z");
const base = {
  title: "Plus 月卡", variant_name: "", shop_name: "小店", platform: "acg-faka",
  delivery_type: "finished_account", currency: "CNY", price: 120,
  in_stock: true, is_anomaly: false, auto_delivery: true,
  warranty_label: "30天质保", risk_flags: [], last_observed_at: "2026-12-26T10:00:00Z",
};
const ids = (rows, filters = {}) => filterOffers(
  rows.map((r, id) => ({ ...base, ...r, id })), { ...DEFAULT_FILTERS, ...filters }, now,
).map((r) => r.id);

test("default stock and anomaly folds stay independent", () => {
  const rows = [{}, { in_stock: false }, { is_anomaly: true }];
  assert.deepEqual(ids(rows), [0]);
  assert.deepEqual(ids(rows, { inStockOnly: false }), [0, 1]);
  assert.deepEqual(ids(rows, { includeAnomaly: true }), [0, 2]);
});

test("exact shops and minimum stock require a known, available quantity", () => {
  const rows = [
    { shop_token: "a", stock_count: 10 }, { shop_token: "b", stock_count: 100 },
    { shop_token: "a", stock_count: null }, { shop_token: "a", stock_count: 9 },
    { shop_token: "a", stock_count: 30, in_stock: false },
  ];
  assert.deepEqual(ids(rows, { shop: "a" }), [0, 2, 3]);
  assert.deepEqual(ids(rows, { minStock: "10" }), [0, 1]);
  assert.deepEqual(ids(rows, { shop: "a", minStock: "10", inStockOnly: false }), [0]);
  for (const minStock of ["0", "-1", "1.2", "NaN"]) assert.deepEqual(ids(rows, { minStock }), []);
});

test("region uses explicit SKU markings and avoids conflicting or excluded regions", () => {
  for (const [title, variant_name, want] of [
    ["菲区 / 美区充值", "菲律宾区", "菲区"],
    ["菲区 / 美区充值", "", "unknown"],
    ["美区代充", "土区", "土区"],
    ["美区代充", "随机地区", "unknown"],
    ["非美区", "", "unknown"],
    ["不支持美区", "", "unknown"],
    ["配套美国独享 IP", "", "unknown"],
    ["智利区卡充", "智利", "智利"],
    ["埃及区官充", "", "埃及"],
    ["随机地区", "", "unknown"],
  ]) assert.equal(offerSpec({ title, variant_name }, "region"), want, title);
});

test("multipliers come from explicit markings, never plan prices or the X in Max", () => {
  for (const [title, variant_name, want] of [
    ["Pro 5X、20X、50X", "正价Pro２０Ｘ", "20×"],
    ["Pro 5X、20X、50X", "月卡", "unknown"],
    ["Claude Max 100刀", "", "unknown"],
    ["Claude Max5x", "", "5×"],
    ["Claude Max 20×", "X5", "5×"],
    ["Pro 50x", "25倍", "25×"],
    ["Pro 5× / 5X", "", "5×"],
    ["Grok 15x 会员", "", "15×"],
    ["Pro 100【原5x】", "", "unknown"],
    ["Pro 10x（原5x）", "", "10×"],
    ["Pro 5x / 20x", "5x 20X", "unknown"],
    ["Pro 20x 充值", "非20x", "unknown"],
    ["Pro 月卡 × 5 件", "", "unknown"],
    ["Claude Max 5x", "× 5 张", "5×"],
    ["Pro 20x200刀", "", "20×"],
    ["Pro 100 / 200 美元", "", "unknown"],
  ]) assert.equal(offerSpec({ title, variant_name }, "multiplier"), want, title);
});

test("shop, region, multiplier, stock, price and defaults intersect", () => {
  const good = { title: "Claude Max 5x/20x 美区", variant_name: "20x 月卡", shop_token: "a", stock_count: 20 };
  const rows = [{}, { shop_token: "b" }, { stock_count: 0 }, { variant_name: "5x" },
    { variant_name: "20x 菲区" }, { is_anomaly: true }, { price: 180 }].map(o => ({ ...good, ...o }));
  assert.deepEqual(ids(rows, { shop: "a", region: "美区", multiplier: "20×", minStock: "20", max: "150" }), [0]);
  assert.deepEqual(ids([{}, good], { region: "unknown", multiplier: "unknown" }), [0]);
});

test("a service term comes from the SKU first, never from a warranty", () => {
  for (const [title, variant, want] of [
    ["Plus 月卡、年卡", "3个月", "quarter"],
    ["Grok 1个月（质保7天）", "", "month"],
    ["Claude Pro 30天质保", "", "unknown"],
    ["Pro 质保订阅30天", "", "unknown"],
    ["Claude 7天质保 / 6个月", "", "half"],
    ["Gemini Pro 12个月", "", "year"],
    ["半年卡", "", "half"],
    ["Gemini Pro 3个月卡", "", "quarter"],
    ["Pro 12个月卡", "", "year"],
    ["Pro 1个月 质保30天", "", "month"],
    ["Pro 质保 30 天", "SKU-1", "unknown"],
    ["Pro 2026年12月更新", "", "unknown"],
    ["Pro 月卡", "年卡", "year"],
    ["Perplexity PRO 12 Months", "", "year"],
    ["周卡", "质保30天", "short"],
    ["Plus 月卡 / 年卡", "", "unknown"],
    ["Pro 3个月", "月付", "month"],
    ["Pro 30天", "", "month"],
    ["Pro 1-3个月", "", "unknown"],
    ["单月自助卡密", "", "month"],
    ["Pro 月费 直充", "", "month"],
    ["Gemini Pro 两年卡（免费质保两个月）", "", "twoYears"],
    ["Perplexity 2年卡", "", "twoYears"],
    ["Perplexity 24个月", "", "twoYears"],
    ["Gemini Pro 3个月成品号（22-26年账号）", "", "quarter"],
    ["Gemini Pro 3-12个月", "", "unknown"],
    ["Gemini Pro 3 月付费", "", "quarter"],
    ["两个月卡", "", "unknown"],
    ["一年质保", "", "unknown"],
    ["Pro 质保两年", "", "unknown"],
    ["Pro 2026年3月更新", "", "unknown"],
    ["GPT-5 1 个月", "", "month"],
    ["Pro 12 months subscription", "", "year"],
    ["Pro 月付 7 天质保", "", "month"],
    ["Pro 3 - 12 个月", "", "unknown"],
    ["Pro 2026 年 3 月更新", "", "unknown"],
    ["Pro 1个月", "2个月", "unknown"],
    ["Pro", "24小时发货", "unknown"],
  ]) assert.equal(offerPeriod(title, variant), want, title);
});

test("explicit warranty excludes first login, negative labels and missing data", () => {
  const rows = [{}, { warranty_label: "仅首登" }, { warranty_label: "无质保" },
    { warranty_label: "" }, { risk_flags: ["无质保"] }, { risk_flags: ["仅首登"] }];
  assert.deepEqual(ids(rows, { warranty: "covered" }), [0]);
  assert.deepEqual(ids(rows, { warranty: "login" }), [1, 5]);
  assert.deepEqual(ids(rows, { warranty: "none" }), [2, 4]);
  assert.deepEqual(ids(rows, { warranty: "unknown" }), [3]);
});

test("price range is inclusive and CNY-only when set", () => {
  const rows = [{ price: 49 }, { price: 50 }, { price: 150 }, { price: 151 }, { currency: "USD" }];
  assert.deepEqual(ids(rows, { min: "50", max: "150" }), [1, 2]);
  assert.deepEqual(ids(rows, { min: "150" }), [2, 3]);
  assert.deepEqual(ids(rows, { max: "50" }), [0, 1]);
  assert.deepEqual(ids(rows, { min: "150", max: "50" }), []);
  assert.deepEqual(ids(rows, { min: "-1" }), []);
  assert.deepEqual(ids(rows), [0, 1, 2, 3, 4]);
});

test("a delivery minimum only includes normal, in-stock CNY offers in the filtered set", () => {
  const rows = [{}, { price: 40, is_anomaly: true }, { price: 10, in_stock: false },
    { price: 9, currency: "USD" }, { price: 55, auto_delivery: false }].map((o) => ({ ...base, ...o }));
  assert.equal(minimumCny(rows), 55);
  assert.equal(minimumCny(filterOffers(rows, { ...DEFAULT_FILTERS, autoDelivery: true })), 120);
  assert.equal(minimumCny(rows.slice(1, 4)), null);
});

test("source, search, excluded title or SKU words, delivery and term intersect", () => {
  const rows = [{}, { auto_delivery: false }, { variant_name: "合租" }, { title: "PLUS 月卡 UPI" },
    { platform: "schema-org" }, { title: "Plus 年卡" }, { shop_name: "其他" }, { variant_name: "共享" }];
  assert.deepEqual(ids(rows, { query: "小店", platform: "acg-faka", autoDelivery: true, period: "month", exclude: "合租，  共享, upi" }), [0]);
  assert.equal(matchesDelivery("finished_account", "account"), true);
  assert.equal(matchesDelivery("semi_finished_account", "account"), true);
  assert.equal(matchesDelivery("shared_pool", "account"), false);
  assert.equal(matchesDelivery("card_code", "direct_recharge"), false);
  assert.equal(matchesDelivery("card_code", "all"), true);
});

test("freshness uses the latest observation or live verification, including the boundary", () => {
  assert.deepEqual(ids([{}, { last_verified_at: "2026-12-26T11:45:00Z" },
    { last_observed_at: "2026-12-26T11:44:59Z" }, { last_observed_at: "2026-12-26T11:50:00Z" }],
    { minutes: "15" }), [1, 3]);
});

test("displayOfferBadges deduplicates negative warranties and redundant shared risk tags", () => {
  assert.deepEqual(
    displayOfferBadges({ delivery_type: "team_seat", warranty_label: "仅首登", risk_flags: ["无售后", "仅首登", "售出不退"] }),
    { warranty: null, risks: ["仅首登", "无售后", "售出不退"] },
  );
  assert.deepEqual(
    displayOfferBadges({ delivery_type: "finished_account", warranty_label: "无质保", risk_flags: ["无质保", "无售后"] }),
    { warranty: null, risks: ["无质保", "无售后"] },
  );
  assert.deepEqual(
    displayOfferBadges({ delivery_type: "shared_pool", warranty_label: "7天质保", risk_flags: ["共享", "售出不退"] }),
    { warranty: "7天质保", risks: ["售出不退"] },
  );
});
