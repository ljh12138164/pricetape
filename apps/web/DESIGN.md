---
name: PriceTape
description: Calm, low-chromatic-noise Mineral Teal Studio workbench for real-time AI subscription price comparison and live stock verification.
colors:
  carbon-ink: "#18181b"
  carbon-ink-hover: "#27272a"
  mineral-teal: "#0e7490"
  mineral-teal-deep: "#0b5e75"
  mineral-teal-soft: "#ecfeff"
  mineral-teal-border: "#bae6f2"
  mist-canvas: "#f6f7f9"
  rail-mist: "#f1f3f6"
  rail-well: "#e7ebf0"
  paper-white: "#ffffff"
  surface-subtle: "#fbfcfd"
  surface-muted: "#f4f5f7"
  surface-hover: "#f8fafc"
  surface-active: "#f0f9fb"
  hairline: "#e2e5ea"
  hairline-subtle: "#eef0f4"
  hairline-strong: "#cbd2dc"
  ink-secondary: "#52525b"
  ink-muted: "#5b616e"
  flag-amber: "#9a5200"
  flag-amber-soft: "#fffbeb"
  flag-amber-border: "#f3d189"
  soldout-crimson: "#b42318"
  soldout-crimson-soft: "#fef2f2"
  soldout-crimson-border: "#fecaca"
typography:
  kpi-hero:
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "23px"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.025em"
    fontFeature: '"tnum" 1'
  product-headline:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "22px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.025em"
  kpi-value:
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "19px"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.025em"
    fontFeature: '"tnum" 1'
  top-deal-price:
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "17.5px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
    fontFeature: '"tnum" 1'
  row-price:
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "16px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
    fontFeature: '"tnum" 1'
  brand-wordmark:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "15px"
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: "-0.02em"
  body:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.45
  table-title:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "13px"
    fontWeight: 600
    lineHeight: 1.35
  control-label:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "12px"
    fontWeight: 600
    lineHeight: 1.25
  micro-meta:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "11px"
    fontWeight: 600
    lineHeight: 1.25
rounded:
  scrollbar: "3px"
  tag: "4px"
  control: "5px"
  input: "6px"
  card: "8px"
  dot: "50%"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
components:
  button-buy-top:
    backgroundColor: "{colors.carbon-ink}"
    textColor: "{colors.paper-white}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 10px"
    height: "28px"
  button-buy-top-hover:
    backgroundColor: "{colors.carbon-ink-hover}"
    textColor: "{colors.paper-white}"
  button-buy-outline:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.carbon-ink}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 10px"
    height: "28px"
  button-buy-outline-hover:
    backgroundColor: "{colors.carbon-ink}"
    textColor: "{colors.paper-white}"
  button-action:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.ink-secondary}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 9px"
    height: "28px"
  button-action-active:
    backgroundColor: "{colors.mineral-teal-soft}"
    textColor: "{colors.mineral-teal-deep}"
  rail-brand-active:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.carbon-ink}"
    rounded: "{rounded.control}"
    padding: "8px 10px"
  input-search:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.carbon-ink}"
    rounded: "{rounded.input}"
    padding: "0 28px 0 32px"
    height: "34px"
  select-trigger:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.carbon-ink}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 8px 0 10px"
    height: "29px"
  tag-teal:
    backgroundColor: "{colors.mineral-teal-soft}"
    textColor: "{colors.mineral-teal-deep}"
    typography: "{typography.micro-meta}"
    rounded: "{rounded.tag}"
    padding: "1.5px 6px"
  tag-warn:
    backgroundColor: "{colors.flag-amber-soft}"
    textColor: "{colors.flag-amber}"
    typography: "{typography.micro-meta}"
    rounded: "{rounded.tag}"
    padding: "1.5px 6px"
  rank-medallion-1:
    backgroundColor: "{colors.mineral-teal-soft}"
    textColor: "{colors.mineral-teal-deep}"
    rounded: "{rounded.tag}"
    size: "21px"
---

# Design System: PriceTape

## Overview

**Creative North Star: "Mineral Teal Studio"**

PriceTape is a serene, zero-noise developer workbench and open-data price ledger designed for focused 1–3 minute pre-purchase comparisons. Rather than aggressive promotional red walls or heavily boxed grids, the interface separates navigation and live pricing into calm neutral layers: a sticky cool-mist left rail (`#F1F3F6`) with zero saturated header blocks, an unboxed benchmark header sitting directly on the `#F6F7F9` canvas, and a single unified pure-white ledger card (`#FFFFFF`, `8px` radius) ruled only by horizontal hairlines.

Chromatic restraint drives scanability. Monochrome Carbon Ink (`#18181B`) handles primary outbound buy actions and active toggles so buttons never scream across 25 rows. Mineral Teal (`#0E7490` light / `#22D3EE` dark) is reserved strictly for factual pricing intelligence—lowest comparable spot prices, active delivery-matrix underlines, official-price savings badges, live verified-stock seals, and 30-day SVG trend trajectories—while muted Ledger Amber (`#9A5200`) marks factual risk or anomaly disclosures.

**Key Characteristics:**
- Full-height sticky cool-mist brand rail paired with a clean horizontal-only ruled quotation ledger.
- Monochrome Carbon Ink primary buttons (solid for top-3 deals, crisp outline for ranks 4+) eliminating promotional visual fatigue.
- Mineral Teal strictly rationed to live market figures, active delivery matrix tabs, savings badges, and verified-stock seals.
- Integrated delivery-form matrix tabs inside the ledger card header so buyers slice by delivery form in one click without sidebar clutter.
- Complete WCAG-AA light and dark themes (`light` / `system` / `dark`) verified across all 29 text/surface token pairs.

## Colors

A calm technical neutral foundation anchored by Carbon Ink chrome and a single analytical Mineral Teal accent, supplemented by muted Amber for risk tags and Crimson solely for sold-out states.

### Primary
- **Carbon Ink** (`#18181b`, hover `#27272a`): Primary wordmark, brand square mark, top-3 solid `前往店铺` buttons, active `仅看有货` filter toggles, and primary copy.
- **Mineral Teal** (`#0e7490`) & **Mineral Teal Deep** (`#0b5e75`): Lowest comparable spot prices, top-3 table prices, active delivery-matrix underlines (`2px`), live freshness dots, 30-day SVG trend strokes, focus rings, and text on teal washes (`#ecfeff` soft fill, `#bae6f2` hairline border). Passes WCAG AA across both white (`5.36:1`) and mist rail (`4.82:1`).

### Secondary
- **Flag Amber** (`#9a5200`) with soft wash (`#fffbeb`) and border (`#f3d189`): Factual risk tags (`共享`, `需自备号`), folded anomaly row tinting, and active anomaly toggle state.
- **Sold-Out Crimson** (`#b42318`) with soft wash (`#fef2f2`) and border (`#fecaca`): Out-of-stock (`售罄`) tags only.

### Neutral
- **Mist Canvas** (`#f6f7f9`), **Rail Mist** (`#f1f3f6`), **Rail Well** (`#e7ebf0`): Three quiet cool-gray structural planes separating the main canvas, sticky left brand directory, and rail neutrality inset / segmented tier track.
- **Paper White** (`#ffffff`), **Surface Subtle** (`#fbfcfd`), **Surface Muted** (`#f4f5f7`), **Surface Hover** (`#f8fafc`), **Surface Active** (`#f0f9fb`): Ledger card, sticky command bar, table headers, search input rest state, and expanded-row highlight.
- **Hairline / Subtle / Strong** (`#e2e5ea` / `#eef0f4` / `#cbd2dc`): Structural seams, horizontal row dividers, and interactive control borders.
- **Ink Secondary** (`#52525b`) & **Ink Muted** (`#5b616e`): Secondary prose and metadata calibrated above `5.8:1` on both white and mist rail surfaces.

### Dark Mode Counterpart
Under `[data-theme="dark"]`, surfaces step down smoothly to Obsidian Canvas (`#0c0e12`), Dark Mist Rail (`#11141a`), Elevated Well (`#171b23`), Slate Ledger (`#161a22`), and Hairlines (`#262c36` / `#1f2530` / `#3b4454`). Carbon Ink inverts cleanly to `#f4f4f5` (with `#11141a` button text for top-3 CTAs), Mineral Teal lifts to bright Cyan-Teal (`#22d3ee` / `#67e8f9` on `rgba(34, 211, 238, 0.12)` washes), Amber shifts to `#fbbf24`, and Crimson to `#f87171`. Segmented `Plus`/`Pro` active pills elevate to `#1f2633` with an inset `#3b4454` border so active selection stays unmistakably distinct from `#171b23`.

### Named Rules
- **The Monochrome Action Rule.** Keep outbound buy buttons and filter toggles strictly monochrome (`#18181b` solid for rank 1–3, outlined for rank 4+; `#f4f4f5` inverted in dark mode) so Mineral Teal exclusively signals live pricing, savings, and verified inventory.
- **The Full-Border Active Tile Rule.** Highlight active rounded rail rows via pure-white surface elevation, a full `#bae6f2` hairline border, and a leading `6px` Mineral Teal dot—never a one-sided accent bar down a rounded edge.

## Typography

**UI Sans:** Self-hosted `Inter` (`400`, `500`, `600`, `700` — zero unused `800` weight) paired with native cross-OS CJK fallbacks (`-apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif`). Balanced weights keep dense Chinese product titles scannable without harsh heaviness.

**Numeric Mono:** Self-hosted `JetBrains Mono` (`400`, `600`, `700`) with `font-variant-numeric: tabular-nums` dedicated exclusively to standalone prices, currency benchmarks, discount badges, rank numbers, stock quantities, and timestamps. Inline counts inside Chinese prose use `.tabular` on Inter.

### Hierarchy
- **KPI Hero** (`700`, `23px`, `1.1` line-height, `-0.025em` tracking, JetBrains Mono): Lowest comparable CNY spot price in the open benchmark strip.
- **Product Headline** (`700`, `22px`, `1.15` line-height, `-0.025em` tracking): Active product `<h1>`.
- **KPI Value** (`700`, `19px`, `1.1` line-height, JetBrains Mono): Direct-recharge lowest and spot median metrics.
- **Top-Deal Price** (`700`, `17.5px`, `1.15` line-height, JetBrains Mono, Mineral Teal): Rank 1–3 spot prices in the quote table.
- **Row Price** (`700`, `16px`, `1.15` line-height, JetBrains Mono, Carbon Ink): Rank 4+ spot prices.
- **Brand Wordmark** (`700`, `15px`, `1.15` line-height, `-0.02em` tracking): `PriceTape` sidebar/mobile header title.
- **Body / Table Title** (`400`–`600`, `13px`, `1.35`–`1.45` line-height): Vendor listing titles, shop names, and neutral disclosure copy.
- **Control Label** (`500`–`600`, `12px`, `1.25` line-height): Delivery matrix tabs, Radix selects, toggles, and buttons.
- **Micro Meta** (`600`, `11px`, `1.25` line-height): Strict minimum legibility floor for column headers, utility tags, shop subtitles, and timestamps.

### Named Rules
- **The Loaded-Weights-Only Rule.** Restrict every `.mono` and UI font rule strictly to weights imported by `@fontsource` (`Inter 400/500/600/700`, `JetBrains Mono 400/600/700`), preventing browser faux-bold synthesis.
- **The Inline-Span Flex Rule.** Whenever a flex button or link mixes Chinese prose with `.tabular` or `.mono` spans alongside an icon, wrap the full text sentence in one `<span>` so flex `gap` separates only text from icon, never digits from parentheses.

## Layout

- **Desktop Workbench Grid (`> 900px`):** Full-bleed 2-column grid `236px minmax(0, 1fr)` (`214px` rail between `901px` and `1080px`). The `#F1F3F6` left rail pins at `position: sticky; top: 0; height: 100vh; overflow-y: auto;` with the neutrality disclosure pushed to the rail floor (`margin-top: auto`).
- **Top Command Bar:** Sticky `54px` white bar (`padding: 0 24px`) holding a `440px`-max search input, factual cadence summary (`免反爬直连 · 5m–15m 分级刷新 · 点前秒级核验`, hidden `≤ 1240px`), live spot counter, Atom/API links, and 3-mode theme switcher.
- **Open Product Header + Unified Ledger Card:** Unboxed `flex` benchmark row (`<h1>` + segmented `Plus`/`Pro` + official USD reference on the left; 3 right-aligned KPIs on the right) above a single `8px`-radius white card uniting the Mineral-Teal-underlined delivery matrix tabs, filter toolbar, and horizontal-only ruled table (`9.5px 14px` cells, 9–10 rows inside `1440×900`, 25 initial rows with expand footer).
- **Mobile Workbench (`≤ 900px`):** Single-column flow; desktop rail hides, command bar unpins (`position: static`), slim 6-brand horizontal bar pins at `top: 0`, subtitle compacts onto 1 line (`11px`, `gap: 5px`), KPIs stack in a 3-column framed strip, delivery tabs scroll edge-to-edge (`padding: 0 10px` on inner list), and quote rows collapse into `8px 12px` stacked cards keeping 3 full offers and primary CTAs cleanly above `390×844`.

## Elevation & Depth

Depth relies primarily on tonal surface layering (`#f1f3f6` rail, `#f6f7f9` canvas, `#ffffff` ledger) and `1px` hairlines (`#e2e5ea`), assisted by two whisper-light offset shadows.

### Shadow Vocabulary
- **Card Anchor** (`0 1px 2px rgba(15, 23, 42, 0.04)` light; `0 1px 2px rgba(0, 0, 0, 0.28)` dark): Grounds the unified white ledger card, active white rail brand tile, and active segmented sub-tier pill without floating card heaviness.
- **Popover Float** (`0 8px 24px rgba(15, 23, 42, 0.12)` light; `0 12px 28px rgba(0, 0, 0, 0.55)` dark): Separates floating Radix Select dropdown portals (`.pt-select-content`) cleanly above the table.

## Shapes

- **Ledger Card (`8px` radius):** Soft architectural frame for the primary comparison sheet and 404 panel.
- **Inputs, Wells & Sub-Panels (`6px` radius):** Global search input, segmented sub-tier track, rail neutrality inset, Radix select menu, and expanded 30-day chart/event containers.
- **Controls & Active Rail Tiles (`5px` radius):** Buttons, Radix select triggers, filter toggles, theme switcher, brand mark square, and left-rail brand rows.
- **Tags & Rank Badges (`4px` radius):** Rectangular semantic pills (`官方直充`, `自动发货`, `余 363`, `省 66%`), top-3 rank squares (`21×21px`), and active sub-tier pills.
- **Status Dots (`50%`):** Strictly limited to the `6px` Mineral Teal live-counter dot and active brand-row dot.

## Components

### Buttons & Actions
- **Top-Deal Buy CTA (`.pt-btn.primary`):** `28px` height, `5px` radius, solid `#18181b` fill (`#f4f4f5` dark) with `#ffffff` (`#11141a` dark) text; hovers to `#27272a`. Reserved for rank 1–3 offers and recovery actions.
- **Standard Buy CTA (`.pt-btn.primary-outline`):** `28px` height, `#ffffff` fill, `1px solid #52525b` border, `#18181b` text; fills solid `#18181b` on hover. Used for rank 4+ offers.
- **Utility Action (`.pt-btn`):** `28px` height, `1px solid #cbd2dc` border, `#52525b` text; darkens on hover, tints `#ecfeff` / `#0b5e75` with `#bae6f2` border when `.active` (expanded history), and dims to `0.55` opacity while verifying.
- **Filter Toggle (`.pt-toggle`):** `29px` height; active flips to solid `#18181b` / `#ffffff`, while `.warn.active` uses `#fffbeb` / `#9a5200` with `#f3d189` border.

### Navigation & Delivery Matrix
- **Sticky Left Brand Rail (`.pt-rail` / `.pt-brand-row`):** Full-height `#f1f3f6` rail holding the 6-brand lowest-price index; active row lifts to `#ffffff` with `#bae6f2` border, `--shadow-card`, and a leading `6px` Mineral Teal dot.
- **Integrated Delivery Matrix Tabs (`.pt-matrix-bar` / `.pt-matrix-tab`):** Top band of the white ledger card displaying each populated delivery form with `(count)` and Mineral Teal lowest price; active tab wears a `2px solid #0e7490` bottom rule.
- **Segmented Sub-Tier Switcher (`.pt-subtier-group`):** `6px`-radius `#e7ebf0` track beside `<h1>` with an elevated `#ffffff` active pill (`#1f2633` + `#3b4454` inset ring in dark mode).

### Inputs, Radix Select & Tags
- **Global Search (`.pt-search-input`):** `34px` height, `6px` radius, `#f4f5f7` rest surface switching to `#ffffff`, `#0e7490` border, and `0 0 0 2px #ecfeff` focus halo (keeping `:focus-visible` `2px solid #0e7490` outline for keyboard navigation).
- **Radix UI Select (`.pt-select-trigger` / `.pt-select-content`):** Unified `@radix-ui/react-select` dropdown (`29px` height, `5px` radius) with `#ecfeff` / `#0b5e75` highlighted items.
- **Utility Tags & Rank Badges (`.pt-tag` / `.pt-rank-badge`):** `4px`-radius soft tinted tags (`.teal`, `.warn`, `.danger`, neutral) paired with `21×21px` rank squares (`r1` soft teal framed, `r2`/`r3` soft neutral framed, `4+` muted tabular).

### Inline 30-Day History Panel
Clicking `走势` expands a full-colspan `.pt-history-row` (`180ms cubic-bezier(0.16, 1, 0.3, 1)` translate/fade reveal, collapsible via button or `Escape`) holding a `6px`-radius SVG polyline chart stroked in Mineral Teal (`#0e7490` / `#22d3ee`) beside a 12-item scrollable change log.

## Do's and Don'ts

### Do:
- **Do** keep primary actions monochrome (`#18181b` light / `#f4f4f5` dark) and reserve Mineral Teal (`#0e7490` / `#22d3ee`) exclusively for lowest prices, active tabs, savings pills, verified seals, and trend charts.
- **Do** rule quote tables horizontally only (`1px solid #eef0f4`) inside a single `8px`-radius ledger card rather than adding vertical cell cages or per-row floating cards.
- **Do** wrap mixed text + tabular count spans inside a single `<span>` inside flex buttons/links so flex gaps never split digits from punctuation.
- **Do** use unified `@radix-ui/react-select` controls and inline progressive history expansion with `Escape` collapse.
- **Do** verify every new light and dark foreground/background pair clears `4.5:1` WCAG AA contrast and never drop text below `11px`.

### Don't:
- **Don't** introduce aggressive promotional red headers, full-row red CTA walls, or saturated banner chrome.
- **Don't** draw one-sided accent bars on rounded rail tiles or cards; use a full hairline border plus a leading status dot or surface tint.
- **Don't** assign unloaded font weights (such as Inter `800` or JetBrains Mono `500`) or hide keyboard `:focus-visible` rings on search inputs.
- **Don't** render raw browser `<select>` elements, modal history dialogs, or fake kickers/eyebrows above headings.
