# PriceTape MVP Spec (`price.ljhboard.cn`)

## 1. Goal & Positioning
Build a standalone, high-freshness AI subscription price-comparison site deployed at `https://price.ljhboard.cn` (independent repo, sibling to `cloudtape`), solving the update-lag pain point of `ai.pricememo.cn` while staying strictly compliant (Plan A: zero WAF/CAPTCHA bypass) and lightweight enough to run alongside existing services on a 2C 1.6Gi Beijing ECS sharing PostgreSQL 18.

## 2. Core Functional Requirements
1. **Six Target AI Subscription Categories + Official Benchmarks**:
   - Cover 6 primary product tracks: `ChatGPT` (`chatgpt-plus`, `chatgpt-pro`), `Claude` (`claude-pro`, `claude-max`), `Cursor` (`cursor-pro`), `Gemini` (`gemini-pro`), `Grok` (`grok-premium`), `Perplexity` (`perplexity-pro`).
   - Display official USD reference prices alongside third-party CNY offers as a clear price anchor.
2. **Plan A Direct Public HTTP/JSON Connectors**:
   - Implement pure Go HTTP connectors with SSRF guards and strict non-WAF compliance for:
     - `dujiao-next` (`/api/v1/public/config`, `/categories`, `/products`, single `/products/{slug}`)
     - `acg-faka` (`/user/api/index/data`, `/user/api/index/commodity`)
     - `schema-org` (standard `<script type="application/ld+json">` `Product` / `Service` / `Offer` blocks)
     - `woocommerce` (`/wp-json/wc/store/v1/products`)
     - `16688` (`POST /shopApi/shop/detail`, `/shopApi/goods/list`, `/shopApi/goods/detail`)
     - `merchant-json` (standard public JSON Feed format)
   - Seed `apps/api/config/sources.yaml` with live-verified, publicly accessible seed stores (no Cloudflare/WAF-blocked stores enabled by default).
3. **Product & Delivery Classification + Anomaly Filtering**:
   - Decouple canonical product slug from delivery type (`direct_recharge`, `finished_account`, `semi_finished_account`, `team_seat`, `card_code`, `shared_pool`, `other`).
   - Extract factual risk flags (`无售后`, `无质保`, `仅首登`, `售出不退`, `共享`, `日抛`) and explicit short warranty labels from listing titles/descriptions/tags.
   - Automatically mark offers with `price < 1.00`, placeholder/deposit title keywords (`补差价`, `定金`, `测试商品`, etc.), or `price < 40%` of same-product & same-delivery comparable in-stock median (when sample count >= 3) as `is_anomaly = true`, excluding them from primary lowest-price headlines and folding them by default in the UI.
4. **Tiered Incremental Refresh (5–15 min)**:
   - Implement a background Go scheduler supporting 3 tiers: `hot` (5m), `warm` (15m), `cold` (2h).
   - Persist each shop independently in its own transaction (upsert current offers, append `offer_history` only on price or stock changes, keep previous offers intact on failure).
   - Auto-demote shops with no in-stock or changed offers for 72h to `cold`, and apply exponential backoff circuit breaking when a shop fails repeatedly.
5. **Non-Blocking On-Demand Live Stock Verification**:
   - Expose `POST /api/v1/offers/{id}/verify`.
   - Use Go `singleflight` deduplication per offer ID, enforce a 60s per-offer cooldown (returning cached result immediately), enforce a 2.5s hard upstream timeout, enforce per-IP rate limiting, and write verified price/stock back to PostgreSQL.
   - If the upstream is slow/unreachable or the source does not support live verification, gracefully return the cached offer (`verified: false`) without errors blocking the user.
6. **Public API, Atom Feed & Discovery**:
   - `GET /health`
   - `GET /api/v1/products` (summary counts, lowest normal in-stock price, official benchmark, freshness timestamp)
   - `GET /api/v1/products/{slug}/offers` (filter by `delivery_type`, `in_stock`, `include_anomaly`, `platform`, `q`, `sort`)
   - `GET /api/v1/offers/{id}/history?days=30` (price & stock change history)
   - `POST /api/v1/offers/{id}/verify` (live stock/price verification)
   - `GET /atom.xml` (recent price drops & restocks Atom 1.0 feed)
   - `GET /llms.txt` (machine-readable API overview)
7. **Frontend UI (Astro 5 + React 19 + Radix UI)**:
   - Single-page fast comparison board for `price.ljhboard.cn` with 6 product category tabs, official benchmark bar, delivery-type & platform Radix Select filters, in-stock-only toggle, anomaly fold toggle, search input, relative freshness badges, non-blocking `前往店铺` outbound links, inline `核验库存` live-check button, and a 30-day price history modal.
   - Light / System / Dark theme toggle with zero FOUC.
8. **ECS Deployment Bundle**:
   - Provide `deploy/compose.yaml` (single Go container on shared PG18 network, `mem_limit: 96m`), `deploy/server/price.ljhboard.cn.conf` (host Nginx serving `/var/www/pricetape/current` + proxying `/api/`, `/atom.xml`, `/llms.txt`, `/health` to `127.0.0.1:18091`), and `deploy/server/deploy-pricetape`.

## 3. Out of Scope for MVP
- No WAF/CAPTCHA bypassing or `ldxp` proxy-pool scraping.
- No user accounts, payment checkout, card-code storage, or admin CMS.
- No API relay LLM probing / SVG benchmark (deferred to Phase 2).
- No multi-locale translation (Simplified Chinese UI only).
