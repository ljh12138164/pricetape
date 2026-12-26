export interface ProductSeoEntry {
  slug: string;
  brand: string;
  displayName: string;
  officialUsd: number;
  officialPeriod: string;
  officialUrl: string;
  title: string;
  description: string;
  guide: string;
}

export const PRODUCT_SEO_LIST: ProductSeoEntry[] = [
  {
    slug: "chatgpt-plus",
    brand: "OpenAI",
    displayName: "ChatGPT Plus",
    officialUsd: 20,
    officialPeriod: "month",
    officialUrl: "https://openai.com/chatgpt/pricing/",
    title: "ChatGPT Plus 便宜代充与成品号实时比价 — PriceTape",
    description:
      "对比全网第三方店铺 ChatGPT Plus（官网 $20/月）直充、独享成品号、Team 席位和拼车价格，标注自动发货与质保，下单前可实查库存。",
    guide:
      "对比 ChatGPT Plus 官网 $20/月，支持按直充、独享成品号、Team 车位、卡密与拼车筛选，每 5–15 分钟更新。",
  },
  {
    slug: "chatgpt-pro",
    brand: "OpenAI",
    displayName: "ChatGPT Pro",
    officialUsd: 200,
    officialPeriod: "month",
    officialUrl: "https://openai.com/chatgpt/pricing/",
    title: "ChatGPT Pro 代充与独享账号实时比价 — PriceTape",
    description:
      "对比第三方店铺 ChatGPT Pro（官网 $200/月）月付直充、独享成品号与共享席位价格，自动过滤引流低价，支持按质保与现货筛选。",
    guide:
      "针对 ChatGPT Pro（官网 $200/月）汇总第三方直充、成品号与共享车位报价，自动过滤引流异常低价。",
  },
  {
    slug: "claude-pro",
    brand: "Anthropic",
    displayName: "Claude Pro",
    officialUsd: 20,
    officialPeriod: "month",
    officialUrl: "https://claude.com/pricing",
    title: "Claude Pro 便宜代充、成品号与拼车比价 — PriceTape",
    description:
      "对比多家发卡站 Claude Pro（官网 $20/月）官方直充、独享成品号、卡密与拼车价格，监测补货降价，支持下单前实时查库存。",
    guide:
      "汇总 Claude Pro（官网 $20/月）第三方直充、独享号与拼车现货，下单前可即时查库存并看 30 天走势。",
  },
  {
    slug: "claude-max",
    brand: "Anthropic",
    displayName: "Claude Max",
    officialUsd: 100,
    officialPeriod: "month",
    officialUrl: "https://claude.com/pricing",
    title: "Claude Max 5x / 20x 代充与成品号实时比价 — PriceTape",
    description:
      "实时对比 Claude Max 5x / 20x（官网 $100–$200/月）iOS 代充、卡密与独享成品号价格，按倍率与质保筛选，自动剔除失效旧价。",
    guide:
      "覆盖 Claude Max 5x 与 20x 高频编码订阅，支持按倍率、发货方式与质保筛选实时现货。",
  },
  {
    slug: "cursor-pro",
    brand: "Cursor",
    displayName: "Cursor Pro",
    officialUsd: 20,
    officialPeriod: "month",
    officialUrl: "https://cursor.com/pricing",
    title: "Cursor Pro / Ultra 代充与成品号实时比价 — PriceTape",
    description:
      "对比 Cursor Pro（官网 $20/月）及 Ultra 订阅的第三方代充、独享成品号与兑换码价格，标注自动发货、质保时长与实时余量。",
    guide:
      "实时追踪 Cursor Pro / Ultra AI 编程会员的第三方代充与独享账号现货，下单前可即时复核库存。",
  },
  {
    slug: "gemini-pro",
    brand: "Google",
    displayName: "Google AI Pro (Gemini)",
    officialUsd: 19.99,
    officialPeriod: "month",
    officialUrl: "https://one.google.com/about/google-ai-plans/",
    title: "Google AI Pro / Gemini 订阅与家庭组比价 — PriceTape",
    description:
      "比价 Google One AI Pro（Gemini，官网 $19.99/月）与 AI Ultra 的代充、成品号、家庭组拼车和年付方案，按有货与质保实时排序。",
    guide:
      "对比 Google AI Pro / Gemini Advanced 与 Ultra 的代充、成品号及家庭组车位报价，标明质保与余量。",
  },
  {
    slug: "grok-premium",
    brand: "xAI",
    displayName: "SuperGrok / X Premium",
    officialUsd: 30,
    officialPeriod: "month",
    officialUrl: "https://x.ai/grok",
    title: "SuperGrok / X Premium+ 代充与成品号比价 — PriceTape",
    description:
      "实时对比 xAI SuperGrok 与 X Premium+（官网 $30/月）第三方代充、成品号和卡密价格，标清自动发货、质保与 30 天价格走势。",
    guide:
      "汇总 SuperGrok 与 X Premium+ 的第三方代充、成品号及卡密现货，一键对比官网 $30/月 差价。",
  },
  {
    slug: "perplexity-pro",
    brand: "Perplexity",
    displayName: "Perplexity Pro",
    officialUsd: 20,
    officialPeriod: "month",
    officialUrl: "https://www.perplexity.ai/pro",
    title: "Perplexity Pro 年付兑换码与成品号比价 — PriceTape",
    description:
      "对比 Perplexity Pro（官网 $20/月）年付兑换码、卡密、官方代充与成品号价格，支持按发货方式、质保与实时库存筛查。",
    guide:
      "对比 Perplexity Pro 年付兑换码与月付成品号的实时报价与库存余量，下单前可实时核验。",
  },
];

export const PRODUCT_SEO_BY_SLUG: Record<string, ProductSeoEntry> = Object.fromEntries(
  PRODUCT_SEO_LIST.map((item) => [item.slug, item]),
);
