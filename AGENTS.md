# PriceTape Monorepo Guide & Coding Standards

## Architecture
- `apps/api` (`@pricetape/api`): Single Go 1.27 binary serving the read-only JSON API, on-demand single-SKU live stock verifier (`POST /api/v1/offers/{id}/verify`), Atom 1.0 feed (`/atom.xml`), `/llms.txt`, `/health`, and tiered incremental collector against PostgreSQL 18.
- `apps/web` (`@pricetape/web`): Astro 5 static site (`output: "static"`) + React 19 interactive islands using unified Radix UI (`@radix-ui/react-select`) + Lucide icons + self-hosted `@fontsource/inter` and `@fontsource/jetbrains-mono`. Served directly by host Nginx at `https://price.ljhboard.cn`.
- `deploy/`: Production ECS deployment bundle (`deploy/compose.yaml`, `deploy/server/price.ljhboard.cn.conf`, `deploy/server/deploy-pricetape`, `pricetape-deploy-gate`, `pricetape-deploy.sudoers`, `test-release-packaging.py`) synced by `.github/workflows/ci.yml` against the shared host PostgreSQL 18 instance (`rss-site-postgres-1` on `rss-site_database`) and Baota Nginx under `/run/lock/ljhboard-nginx.lock`.

## Commands (run from repo root)
- `pnpm db:up`: Start local dev PostgreSQL 18 container (`127.0.0.1:55434`).
- `pnpm dev`: Launch Go API (`:8091`) and Astro (`:4322`) together via Turborepo.
- `pnpm collect`: Run a single incremental collection pass across configured sources.
- `pnpm check`: Run `go vet ./...` and `astro check` via Turborepo.
- `pnpm test`: Run Go (`go test ./...`) and Web unit tests via Turborepo.
- `pnpm build`: Build Go binary (`apps/api/bin/`) and static Astro site (`apps/web/dist/`).

## Non-Negotiable Engineering Standards
1. **Strict Compliance & Anti-Bot Discipline**:
   - Collect ONLY public unauthenticated JSON/HTTP endpoints or explicitly authorized APIs (`dujiao-next`, `acg-faka`, `schema-org`, `woocommerce`, `16688`, `merchant-json`).
   - NEVER bypass CAPTCHAs, WAF challenges, JS verification gates, or rate limits. On HTTP 403/429 or unexpected HTML/challenge body, abort the shop immediately, record failure state, and apply exponential backoff.
   - Enforce SSRF protection on all outbound HTTP connectors: allow public HTTPS (port 443) only, reject private/loopback/link-local IP addresses, disable arbitrary cross-origin redirects, and bound response size and timeouts.
2. **Low-Memory ECS Footprint & Tiered Incremental Updates**:
   - Keep PG connection pool bounded (`MaxConns <= 4`) and avoid headless browsers or heavy sidecars so the Go container stays under 64 MiB RSS.
   - Persist updates per shop in independent transactions (never block all shops behind a single global snapshot rebuild). Preserve the last good offers when a single shop fails.
   - Schedule sources by tier: `hot` (5m), `warm` (15m), `cold` (2h), with automatic demotion for shops unchanged/out-of-stock for 72h.
3. **Safe On-Demand Stock Verification**:
   - `POST /api/v1/offers/{id}/verify` must use `singleflight` deduplication per offer, enforce a 60s per-offer cooldown, cap upstream calls at a hard 2.5s timeout, enforce per-IP rate limiting, and reject sources marked non-verifiable.
   - On timeout or upstream error, return HTTP 200 with `verified: false` and the cached offer payload rather than failing the UI.
4. **Pricing Hygiene & Neutrality**:
   - Store native currency (`CNY`, `USD`) and never mix unverified/abnormal offers into main minimum-price calculations.
   - Flag offers `< ¥1` or `< 40%` of the comparable in-stock median (for the same product & delivery type) as `is_anomaly = true` and fold them by default in the UI.
   - Never store or expose credentials, card codes, order IDs, or subjective defamation scores. Only display factual labels extracted from public listings.
5. **Frontend UI Standards**:
   - Use unified Radix UI components in `apps/web/src/components/ui/` — never raw browser `<select>` elements in application views.
   - Support all 3 theme modes (`light`, `system`, `dark`) via `data-theme` and `color-scheme` with anti-FOUC inline initialization.
   - Use self-hosted `Inter` + `JetBrains Mono` + CJK system fallback; keep outbound third-party purchase links safe (`http(s)` only, `target="_blank" rel="noopener noreferrer nofollow"`) with a dismissible daily risk disclaimer dialog (`今日不再提醒`) while preserving modifier/middle-click direct opening.
6. **Repository Hygiene**:
   - Never commit `.env`, secrets, API keys, or compiled binaries (`apps/api/bin/`, `*.exe`).
   - Keep `apps/api/go.mod` and `apps/api/Dockerfile` aligned on Go 1.27.
