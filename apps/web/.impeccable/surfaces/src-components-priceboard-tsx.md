---
version: 1
slug: "src-components-priceboard-tsx"
primary_target: "src/components/PriceBoard.tsx"
related_targets: ["src/styles/global.css","src/pages/index.astro"]
---

# PriceTape Main Comparison Board (`apps/web/src/components/PriceBoard.tsx`)

- **Mode**: Operate
- **Audience**: Chinese AI power users & developers comparing AI subscription channels right before buying.
- **Job**: Compare live spot prices across 6 AI brands by delivery form, verify stock/price on demand in ~200–600ms, inspect 30-day history inline, and click through to the store without friction.
- **Constraints**: Astro 5 static + React 19 + Radix UI (`@radix-ui/react-select`, never raw `<select>`), self-hosted `Inter` + `JetBrains Mono` + CJK fallback, 3-mode theme (`light` / `system` / `dark`), strict neutrality disclaimer, zero aggressive promotional red walls.

## Direction contract

- **THESIS:** PriceTape is a calm, zero-noise developer workbench and live market ledger ("Mineral Teal Studio") where monochrome carbon-ink controls let tabular spot prices, delivery-form segments, and verified-stock seals carry the only color on screen—refusing both bloated SaaS admin tables and aggressive red retail flyers.
- **OWN-WORLD:** Whisper-quiet cool mist canvas (`#F6F7F9`), a committed tinted left brand rail (`#F1F3F6` with `1px` `#E2E5EA` seam and elevated pure-white active rows marked by a subtle hairline border and leading Mineral Teal dot—zero saturated header blocks), crisp pure-white carded ledger (`#FFFFFF`, `8px` card radius, `5px` control radius, hairline `#E2E5EA` borders), monochrome Carbon Ink (`#18181B`) primary CTAs and active toggles, restrained Mineral Teal (`#0E7490` / `#ECFEFF` soft tint) dedicated strictly to lowest spot prices, active delivery-matrix underlines, savings pills, and live verified-stock seals, and muted Ledger Amber (`#B45309` / `#FEF3C7`) for factual risk/anomaly flags; complete WCAG-AA dark counterpart (`#0C0E12` canvas / `#11141A` rail / `#161A22` ledger / `#262C36` hairlines / `#22D3EE` teal ink / `#F4F4F5` inverted primary ink CTA).
- **STORY:** Buyers land on a serene full-height workbench, pick any of the 6 AI brands from the quiet left rail (with live lowest CNY price and spot count right on each row), switch sub-tiers (`Plus`/`Pro`) beside the title, slice offers instantly via the Segmented Delivery Matrix integrated into the top of the quote card, verify single-SKU stock inline, expand 30-day price history smoothly beneath any row, and jump directly to the store.
- **FIRST VIEWPORT:** Full-bleed desktop workbench grid (`236px` `#F1F3F6` left rail holding `PT PriceTape` identity, 6-brand lowest-price index, and bottom neutrality disclosure; fluid right column with a `54px` white top command bar carrying search + collection facts + live spot counter + Atom/API + 3-mode theme switcher, an open unboxed product title/benchmark header row with segmented tier pills and right-aligned 3-KPI strip, and the primary rounded-8px white ledger card uniting the Mineral-Teal-underlined delivery matrix tabs, compact filter toolbar, and 9+ scannable quote rows with Carbon Ink top-3 CTAs and outlined rank-4+ CTAs).
- **FORM:** User-selected safer-register grounded direction `slate-studio` (Mineral Teal Studio; chosen HTML sketch `.impeccable/mocks/decision/slate-studio.html`), `seed:f9ee62234617f03c`.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
