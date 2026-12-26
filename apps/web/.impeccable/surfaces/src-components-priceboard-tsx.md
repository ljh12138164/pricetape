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
- **Constraints**: Astro 5 static + React 19 + Radix UI (`@radix-ui/react-select`, never raw `<select>`), self-hosted `Inter` + `JetBrains Mono` + CJK fallback, 3-mode theme (`light` / `system` / `dark`), strict neutrality disclaimer, zero backend changes required.

## Direction contract

- **THESIS:** PriceTape is an Akihabara/Kakaku-grade Japanese high-density price-comparison board that packs 6 AI brands, a live delivery-form price ladder, official USD spread badges, and 8–10+ scannable spot offers into the first viewport—refusing bloated SaaS admin tables with wasted whitespace.
- **OWN-WORLD:** Bright pure white modules (`#FFFFFF`) tiled over a cool neutral tray (`#F2F2F2`) with crisp 1px hairline borders (`#D6D6D6` / `#E0E0E0`) and tight 2px geometric corners; dense ink-black typography (`#111111`), utility-red (`#E60012`) solid module header, active tab underlines, tabular lowest prices, and primary buy actions; deep forest-green spot stock & live-verified seals (`#0E7A46`), amber factual risk flags (`#B45309`); full WCAG-AA dark counterpart (`#0E1013` tray / `#15181E` modules / `#2A303C` hairlines / `#FF4D57` utility red).
- **STORY:** Buyers immediately see which of the 6 AI brands and delivery forms (官方直充 / 独享成品号 / 半成品号 / Team / 卡密 / 拼车) holds the lowest trustworthy CNY spot price relative to the official USD benchmark, slice by delivery form in one click on the left spec rail, verify live stock inline with millisecond latency feedback, expand 30-day price history directly beneath any row, and click straight to the vendor.
- **FIRST VIEWPORT:** 52px crisp white top command bar (`PriceTape` wordmark, global search input, live total spot count, Atom/API links, 3-mode theme switcher); 2-column high-density Operate shell (`248px` left hairline-boxed rail headed by a solid `#E60012` category bar containing the 6-brand lowest-price index + live delivery-form price ladder + neutrality box; fluid right work area with ruled 5-cell product benchmark strip + compact filter bar + edge-to-edge ruled vendor table with inline expandable 30-day history).
- **FORM:** Winning catalog challenger `japanese-high-density-web` (beating grounded list position 3), `seed:f9ee62234617f03c`.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
