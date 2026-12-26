# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users
Chinese developers, indie builders, and everyday AI power users who subscribe to ChatGPT, Claude, Cursor, Gemini, Grok, and Perplexity, comparing public third-party channels right before purchasing to avoid overpaying, fake placeholder listings, or out-of-stock links.

## Product Purpose
PriceTape (`price.ljhboard.cn` — AI 订阅实时比价) aggregates public, non-WAF third-party AI subscription offers across 34+ verified stores alongside official USD subscription benchmarks. Success means a buyer can scan a product by delivery form (direct recharge, finished account, semi-finished/token, team seat, card code, shared pool), immediately distinguish trustworthy normal-price spot offers from folded anomalies and risk flags, live-verify single-SKU stock/price in ~200–600ms, and click straight through to the store without friction.

## Positioning
Pure Plan-A compliant direct public-API collection (`dujiao-next`, `acg-faka`, `schema-org`, `woocommerce`, `16688`, `merchant-json`) with 5–15 minute tiered incremental refresh and non-blocking on-demand single-SKU live verification (`singleflight` + 60s cooldown + 2.5s timeout)—faster and cleaner than bloated hourly-snapshot aggregators, without ever bypassing WAF/CAPTCHA or handling payments/credentials.

## Operating Context
Desktop and mobile web browsers used right before making a subscription purchase decision (typically quick 1–3 minute focused comparison sessions, often comparing 2–3 delivery forms and checking price history before clicking an external store link).

## Capabilities and Constraints
- **6 Core Brands / 8 Tiers**: ChatGPT (`Plus` / `Pro`), Claude (`Pro` / `Max`), Cursor (`Pro`), Gemini (`Google AI Pro`), Grok (`SuperGrok / X Premium`), Perplexity (`Pro`), each anchored by official USD pricing.
- **Live Data & Interactions**: Filter by delivery form, platform, search query, sort order (`price_asc`, `freshest`, `price_desc`), in-stock-only toggle, anomaly fold toggle; non-blocking outbound `前往店铺` links (`target="_blank" rel="noopener noreferrer nofollow"`); inline `核验库存` (`POST /api/v1/offers/{id}/verify`); 30-day price/stock history; `/atom.xml` & `/llms.txt` links; 3-mode theme switcher (`light` / `system` / `dark`) via `data-theme` and `color-scheme`.
- **Technical & UI Standards**: Astro 5 static output + React 19 interactive islands + unified Radix UI (`@radix-ui/react-select`) — never raw browser `<select>` elements; self-hosted typography; zero backend transaction/payment/account flows; strict neutrality disclaimer.

## Brand Commitments
- Name: **PriceTape** (Chinese subtitle: **AI 订阅实时比价**), hosted at `price.ljhboard.cn`.
- Neutral public index only: never claim endorsement, never handle funds/credentials, never show subjective fraud scores—only factual listing tags and observable freshness.
- Calm, low-chromatic-noise visual tone: prefer restrained neutral surfaces, monochrome primary actions, and cool analytical data accents over aggressive promotional red walls.

## Evidence on Hand
- Live Go API (`apps/api`) currently aggregating 34 verified zero-WAF public stores (~285+ live in-stock offers across all 6 brands, with real prices, stock counts, delivery labels, risk flags, freshness timestamps, live verification latency ~160–350ms, and 30-day change history).
- Prior incumbent UI (`apps/web/src/components/PriceBoard.tsx` + `global.css`) kept strictly as anti-reference (felt too much like a generic SaaS admin table without price-comparison identity).

## Product Principles
- **Delivery Form Before Raw Price**: Never trick buyers with uncomparable cheap shared pools or placeholder fees mixed next to official direct recharges.
- **Trust Through Verifiable Freshness**: Show exact freshness, tier cadence, and live on-demand verification status inline—never hide stale data.
- **Zero-Friction Click-Through**: Outbound purchase links and stock checks never block each other; progressive inline details beat unnecessary modal interruptions.
- **Honest Neutrality**: Fold abnormal prices (`< ¥1`, placeholder keywords, `< 40%` peer median) by default while keeping them inspectable on demand, paired with factual risk tags only.

## Accessibility & Inclusion
- Keyboard-accessible controls, visible focus rings, WCAG AA text contrast in both light and dark modes, tabular numerals for all prices/counts, and clean responsive behavior down to mobile widths.
