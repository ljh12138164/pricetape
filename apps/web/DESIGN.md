---
name: PriceTape
description: Akihabara-density Japanese price-comparison board for real-time AI subscription quotes and live stock verification.
colors:
  utility-red: "#d80011"
  utility-red-hover: "#b8000e"
  utility-red-ink: "#c4000f"
  utility-red-soft: "#fff1f2"
  utility-red-border: "#f8b4ba"
  paper-white: "#ffffff"
  tray-neutral: "#f2f2f2"
  surface-muted: "#f7f7f8"
  surface-hover: "#fafafa"
  surface-selected: "#fff5f5"
  hairline: "#d6d6d6"
  hairline-subtle: "#e5e5e5"
  hairline-strong: "#9ca3af"
  ink-black: "#111111"
  ink-secondary: "#4a4d52"
  ink-muted: "#62666d"
  stock-green: "#0e7a46"
  stock-green-soft: "#ecfdf5"
  stock-green-border: "#9ae6c0"
  flag-amber: "#9a5200"
  flag-amber-soft: "#fffbeb"
  flag-amber-border: "#f6c963"
  soldout-crimson: "#b42318"
  soldout-crimson-soft: "#fef2f2"
  soldout-crimson-border: "#fecaca"
typography:
  benchmark-hero:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "25px"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.03em"
    fontFeature: '"tnum" 1'
  product-headline:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "22px"
    fontWeight: 800
    lineHeight: 1.15
    letterSpacing: "-0.025em"
  metric-value:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "20px"
    fontWeight: 800
    lineHeight: 1.1
    letterSpacing: "-0.03em"
    fontFeature: '"tnum" 1'
  top-deal-price:
    fontFamily: '"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, monospace'
    fontSize: "18px"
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
    fontWeight: 800
    lineHeight: 1.15
    letterSpacing: "-0.03em"
  body:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.4
  table-title:
    fontFamily: '"Inter", -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif'
    fontSize: "12.5px"
    fontWeight: 600
    lineHeight: 1.3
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
  sharp: "1px"
  control: "2px"
  pill-dot: "50%"
spacing:
  xs: "4px"
  sm: "6px"
  md: "10px"
  lg: "14px"
  xl: "16px"
components:
  button-buy-top:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.paper-white}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 9px"
    height: "27px"
  button-buy-top-hover:
    backgroundColor: "{colors.utility-red-hover}"
    textColor: "{colors.paper-white}"
  button-buy-outline:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.utility-red-ink}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 9px"
    height: "27px"
  button-buy-outline-hover:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.paper-white}"
  button-action:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.ink-black}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 8px"
    height: "27px"
  button-action-active:
    backgroundColor: "{colors.ink-black}"
    textColor: "{colors.paper-white}"
  module-header-red:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.paper-white}"
    typography: "{typography.control-label}"
    padding: "6px 10px"
  module-header-neutral:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.ink-black}"
    typography: "{typography.control-label}"
    padding: "6px 10px"
  input-search:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.ink-black}"
    rounded: "{rounded.control}"
    padding: "0 28px 0 30px"
    height: "32px"
  select-trigger:
    backgroundColor: "{colors.paper-white}"
    textColor: "{colors.ink-black}"
    typography: "{typography.control-label}"
    rounded: "{rounded.control}"
    padding: "0 8px 0 9px"
    height: "29px"
  tag-delivery-hot:
    backgroundColor: "{colors.utility-red-soft}"
    textColor: "{colors.utility-red-ink}"
    typography: "{typography.micro-meta}"
    rounded: "{rounded.control}"
    padding: "1px 5px"
  tag-stock-ok:
    backgroundColor: "{colors.stock-green-soft}"
    textColor: "{colors.stock-green}"
    typography: "{typography.micro-meta}"
    rounded: "{rounded.control}"
    padding: "1px 5px"
  tag-risk-warn:
    backgroundColor: "{colors.flag-amber-soft}"
    textColor: "{colors.flag-amber}"
    typography: "{typography.micro-meta}"
    rounded: "{rounded.control}"
    padding: "1px 5px"
  rank-medallion-1:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.paper-white}"
    rounded: "{rounded.sharp}"
    size: "20px"
  rank-medallion-2:
    backgroundColor: "{colors.ink-black}"
    textColor: "{colors.paper-white}"
    rounded: "{rounded.sharp}"
    size: "20px"
---

# Design System: PriceTape

## Overview

**Creative North Star: "The Akihabara Quote Sheet"**

PriceTape adopts the disciplined information architecture of Japanese high-density price-comparison boards (Kakaku.com, Yodobashi, Akihabara electronics spec sheets). Instead of floating cards, soft shadows, or marketing hero banners, the interface treats every pixel as a ruled quotation ledger: crisp pure-white modules tiled over a cool neutral tray, divided by 1px mechanical hairlines and tight 2px geometric corners. Buyers arriving for a 1–3 minute pre-purchase check immediately see the 6 AI subscription brands, a live delivery-form price ladder, official USD benchmarks, and 11+ complete vendor quotes inside a single desktop viewport.

Color is rationed like ink on a technical catalog. Utility Red owns only the highest-priority anchors—the primary brand directory header, active tab underlines, top-3 deal prices, and top-3 outbound buy buttons—while rows below rank 3 step back to red-outlined actions and black prices so the table never dissolves into a red wall. Live freshness, verified stock seals, and discount badges carry Deep Forest Green, and folded anomaly or risk notices carry Ledger Amber.

**Key Characteristics:**
- Ruled high-density ledger layout packing 11+ desktop quote rows and 3+ mobile cards above the fold.
- Strict 1px hairline structure over a cool neutral tray with zero decorative drop shadows on panels or rows.
- Tabular numeric discipline separating JetBrains Mono price figures from Inter + CJK UI prose.
- Progressive inline inspection (30-day SVG price chart and event stream expand beneath any row; zero modals).
- Full WCAG-AA light and dark themes driven by CSS custom properties and `data-theme` / `color-scheme`.

## Colors

A restrained high-contrast technical palette built on pure white paper and cool neutral gray, punctured by one calibrated Utility Red signal and three factual status hues (green for verified stock/savings, amber for risk/anomaly flags, crimson for sold-out states).

### Primary
- **Utility Red** (`#d80011`): Solid background for the primary 6-brand directory header, `#1` rank medallion, top-3 primary `前往店铺` buttons, active desktop tab underlines (`2px solid`), brand mark bottom rule, and keyboard focus rings (`5.15:1` AA contrast with `#ffffff`).
- **Utility Red Hover** (`#b8000e`): Hover background for top-3 solid primary buttons.
- **Utility Red Ink** (`#c4000f`): High-contrast text color for hero lowest prices, top-3 table prices, active sub-tier labels, reset links, and rank-4+ outlined buy buttons.
- **Utility Red Soft / Border** (`#fff1f2` / `#f8b4ba`): Tinted utility tag highlighting official direct-recharge (`官方直充 / 代充`) listings.

### Secondary
- **Stock Green** (`#0e7a46`) with soft wash (`#ecfdf5`) and hairline (`#9ae6c0`): Live freshness counters, verified-stock seals (`实核`), in-stock badges, auto-delivery tags, and positive official-price savings deltas (`省XX%`).
- **Flag Amber** (`#9a5200`) with soft wash (`#fffbeb`) and hairline (`#f6c963`): Factual risk tags, folded anomaly row tinting, and active anomaly-toggle highlights.
- **Sold-Out Crimson** (`#b42318`) with soft wash (`#fef2f2`) and hairline (`#fecaca`): Out-of-stock (`售罄`) badges.

### Neutral
- **Paper White** (`#ffffff`): Primary surface for the top utility bar, left rail modules, product summary strip, control panel, quote table, and dropdown menus.
- **Tray Neutral** (`#f2f2f2`): Page canvas separating white modules along crisp 10px gutters.
- **Surface Muted / Hover / Selected** (`#f7f7f8` / `#fafafa` / `#fff5f5`): Table headers, search field rest state, subtle row hover, and active brand/expanded-row tint.
- **Hairline / Subtle / Strong** (`#d6d6d6` / `#e5e5e5` / `#9ca3af`): Outer module borders (`1px`), internal cell rules (`1px`), and interactive hover/popover frames.
- **Ink Black / Secondary / Muted** (`#111111` / `#4a4d52` / `#62666d`): Three-tier text hierarchy maintaining WCAG AA legibility across all 11px–25px sizes.

### Dark Mode Counterpart
Under `[data-theme="dark"]`, surfaces invert to Charcoal Tray (`#0d0f13`), Slate Module (`#15181e`), Elevated Cell (`#1b2028`), and Hairline Slate (`#2c3340` / `#232934`). Ink lifts to `#f3f4f6` / `#cbd5e1` / `#9aa3b2`, Utility Red ink brightens to `#ff6b72` while keeping `#d80011` solid fills (`#f01424` on hover), Stock Green shifts to `#34d399`, Flag Amber to `#fbbf24`, and Sold-Out Crimson to `#f87171`.

### Named Rules
- **The Top-Three Red Rule.** Reserve solid Utility Red (`#d80011`) buy buttons and `18px` red prices exclusively for rank 1–3 normal in-stock deals when sorted by ascending price; rank 4+ rows step down to red-outlined actions and `#111111` `16px` prices so visual hierarchy guides the eye to the real leaders.
- **The Full-Opacity Header Rule.** Never apply opacity reductions to white text on solid `#d80011` headers; pair pure `#ffffff` with `#d80011` so every module heading passes WCAG AA cleanly.

## Typography

**Display & UI Sans:** Self-hosted `Inter` (`400`, `500`, `600`, `700`, `800`) paired with native cross-OS CJK fallbacks (`-apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif`). Clean, tight-tracked headings and legible 12.5px–13px Chinese product titles keep multi-line vendor strings crisp without bloating row height.

**Price & Tabular Mono:** Self-hosted `JetBrains Mono` (`400`, `600`, `700`) with `font-variant-numeric: tabular-nums` reserved strictly for prices, currency benchmarks, percentages, stock counts, and timestamps—never applied to Chinese headings or prose labels.

### Hierarchy
- **Benchmark Hero** (`800`, `25px`, `1.1` line-height, `-0.03em` tracking, tabular): Current product's lowest comparable CNY spot price in the summary strip.
- **Product Headline** (`800`, `22px`, `1.15` line-height, `-0.025em` tracking): Active product `<h1>` (`ChatGPT Plus`, `Claude Pro`, etc.).
- **Metric Value** (`800`, `20px–22px`, `1.1` line-height, `-0.03em` tracking, tabular): Direct-recharge lowest (`22px` red) and spot median (`20px` ink) in the summary strip.
- **Top-Deal Price** (`700`, `18px`, `1.15` line-height, JetBrains Mono): Rank 1–3 spot prices in the quote table.
- **Row Price** (`700`, `16px`, `1.15` line-height, JetBrains Mono): Rank 4+ spot prices in the quote table.
- **Brand Wordmark** (`800`, `15px`, `1.15` line-height, `-0.03em` tracking): Top utility bar `PriceTape` title.
- **Body / Table Title** (`400` `13px` base / `600` `12.5px`, `1.3` line-height): Vendor listing titles, shop names, and neutral disclosure copy.
- **Control Label** (`600`–`700`, `12px`, `1.25` line-height): Delivery tabs, Radix selects, toggles, module headers, and action buttons.
- **Micro Meta** (`600`, `11px`, `1.25` line-height): Minimum text floor across the entire app—table column headers, shop platform/freshness subtitles, utility tags, and summary captions.

### Named Rules
- **The Loaded-Weight Mono Rule.** Never assign `font-weight: 800` to `.mono` elements (which only load up to `700`), and never put `.mono` on Chinese headings or button labels; use `.tabular` for inline counts inside CJK prose.
- **The 11px Floor Rule.** Never drop any readable label, tag, or timestamp below `11px`.

## Layout

- **Max Container Width:** `1420px` centered with `16px` horizontal padding (`10px` on mobile `≤ 900px`).
- **Top Utility Bar:** `50px` min-height sticky bar on desktop (`position: static` on mobile `≤ 900px` so the slim brand tab strip pins at `top: 0` instead), containing brand mark, `560px`-max global search, factual collection summary (`免反爬直连 / 5m–15m 分级刷新 / 点前秒级核验`, hidden below `1240px`), live spot counter, Atom/API links, and 3-mode theme switcher.
- **Desktop 2-Column Workspace:** CSS Grid `244px minmax(0, 1fr)` with `10px` column gap (`220px` rail between `901px` and `1080px`; single-column stack at `≤ 900px` where the left rail hides and yields to the sticky horizontal brand tab bar and horizontal delivery-ladder strip). The desktop left rail flows statically (`position: static`) so shorter laptop viewports (`≤ 800px` tall) can always scroll to the bottom disclosure box.
- **Ruled 5-Cell Summary Strip:** `minmax(260px, 1.85fr) repeat(4, minmax(98px, 1fr))` separated by 1px vertical hairlines; collapses to a 2×2 grid under the title at `≤ 1080px` and a compact 4-column metric bar at `≤ 900px`.
- **Quote Table Rhythm:** `6px 9px` cell padding, 7 columns (`#` `38px`, `报价` `102px`, `省幅` `68px`, fluid `商品与交付形态`, compact 2-line `店铺与时效` `196px`, `现货` `82px`, `核验与购买` `228px`). Initial slice renders 25 rows with an inline full-width expand bar. On mobile `≤ 900px`, rows fold into border-separated stacked quotation cards keeping rank, price, discount, shop/channel/stock, and the 3-button action bar on tight horizontal tracks.

## Elevation & Depth

PriceTape is a **flat, hairline-ruled system**—cards, modules, tables, and controls carry **zero drop shadows** and establish depth strictly through surface contrast (`#f2f2f2` tray behind `#ffffff` modules) and `1px` structural borders (`#d6d6d6` outer / `#e5e5e5` inner).

### Shadow Vocabulary
- **Popover Float** (`0 6px 18px rgba(17, 17, 17, 0.12)` in light mode; `0 10px 26px rgba(0, 0, 0, 0.55)` in dark mode): Used exclusively on floating Radix UI Select dropdown portals (`.pt-select-content`) so menus separate cleanly from dense table rows beneath.

### Named Rules
- **The Hairline-Only Rule.** Never add `box-shadow` to static modules, summary cells, quote rows, or buttons; reserve elevation strictly for transient popovers.

## Shapes

- **Tight Geometric Corners (`2px` radius):** Applied uniformly across modules, inputs, Radix selects, toggles, buttons, and rectangular utility tags (`--radius: 2px`), echoing Japanese printed catalog grids rather than soft SaaS pills.
- **Sharp Micro-Edges (`1px` radius):** Used on rank medallions (`20×20px`), skeleton bars, select menu items, and scrollbar thumbs.
- **Square Structural Marks (`0px` radius):** The `28×28px` `PT` brand emblem carries a flush `3px solid #d80011` bottom bar with crisp 90-degree corners, and active brand rows carry a `6×6px` solid red square marker.
- **Circular Status Dot (`50%`):** Strictly limited to the `6×6px` live green indicator dot in the header counter.

## Components

### Buttons & Actions
Sharp `27px`-tall rectangular triggers (`2px` radius, `11.5px–12px` `600` weight) engineered for horizontal 3-action rows without wrapping.
- **Top-Deal Primary CTA (`.pt-btn.primary`):** Solid `#d80011` fill, `#ffffff` text, `0 9px` padding; darkens to `#b8000e` on hover. Used for rank 1–3 buy links and error/empty recovery actions.
- **Standard Buy CTA (`.pt-btn.primary-outline`):** `#ffffff` fill, `1px solid #c4000f` border, `#c4000f` text; fills solid `#d80011` with `#ffffff` text on hover. Used for rank 4+ buy links.
- **Secondary Utility Action (`.pt-btn`):** `#ffffff` fill, `1px solid #d6d6d6` border, `#111111` text; darkens border to `#111111` on hover, turns solid `#111111` with `#ffffff` text when `.active` (expanded history), and drops to `0.55` opacity when disabled during live verification.
- **Filter Toggle (`.pt-toggle`):** `29px` tall, `0 9px` padding; active state flips to solid `#111111` / `#ffffff`, while anomaly toggle `.warn.active` uses `#fffbeb` fill with `#f6c963` border and `#9a5200` text.

### Navigation & Tab Bars
Active states communicate via crisp `2px` Utility Red bottom underlines (`border-bottom: 2px solid #d80011`) rather than bulky pill chips:
- **Sub-Tier Switcher (`.pt-subtier-group`):** Inline tabs (`Plus` / `Pro`, `Pro` / `Max`) beside the `<h1>`.
- **Desktop Delivery Slice Tabs (`.pt-slice-tabs`):** Horizontal tab bar directly above the filter row showing each populated delivery form and its live lowest CNY price in red tabular mono.
- **Mobile Brand Strip (`.pt-mobile-brandbar`):** Sticky horizontal strip pinned at `top: 0` on `≤ 900px` with active red bottom rule.

### Left Rail Modules & Delivery Price Ladder
- **Directory Module (`.pt-module`):** `1px solid #d6d6d6` box with a `6px 10px` header (`#d80011` solid red for the 6-brand index; `#f7f7f8` neutral for the delivery ladder and neutrality disclosure).
- **Delivery Price Ladder (`.pt-ladder-btn`):** Full-width ruled rows displaying bucket name, `(count)` in `.tabular`, and live lowest CNY price in `.mono`. Selected bucket inverts to `#111111` fill with `#ffffff` label and `#ff999e` price; zero-count buckets disable at `0.48` opacity.

### Inputs & Radix Select
- **Global Search (`.pt-search-input`):** `32px` height, `#f7f7f8` rest fill, `1px solid #d6d6d6`, leading 13px Lucide search icon and trailing clear button; focus switches fill to `#ffffff` and border to `#d80011`.
- **Radix UI Select (`.pt-select-trigger` / `.pt-select-content`):** Unified `@radix-ui/react-select` dropdown (`29px` height, `120px` min-width, `2px` radius); highlighted items tint `#fff5f5` with `#c4000f` text and trailing checkmark. Raw browser `<select>` elements are forbidden.

### Utility Tags & Rank Medallions
- **Rank Medallions (`.pt-rank-badge`):** `20×20px` (`1px` radius) stamped badges for top 3 deals (`r1` `#d80011`, `r2` `#111111`, `r3` `#525866`); ranks 4+ display quiet `11.5px` muted tabular numerals.
- **Rectangular Utility Tags (`.pt-tag`):** `1px 5px` padding, `2px` radius, `11px` `600` weight in neutral, `.delivery-hot` (red wash), `.ok` (green wash), `.warn` (amber wash), and `.danger` (crimson wash).

### Inline 30-Day History Panel
Clicking `走势` expands a full-colspan `.pt-history-row` immediately beneath the offer row (`180ms cubic-bezier(0.16, 1, 0.3, 1)` translate/fade reveal, collapsible via button or `Escape`), split into a hairline-framed SVG polyline price chart (miter joints, red stroke and `3.2px` dots, dashed min/max guides) and a scrollable 12-item chronological event log.

## Do's and Don'ts

### Do:
- **Do** preserve the `1px` hairline-ruled grid (`#d6d6d6` / `#e5e5e5`) and `2px` tight corners across every new module, table, and control.
- **Do** keep all numeric prices, discounts, stock counts, and timestamps in `tabular-nums` (`JetBrains Mono` for standalone figures; `.tabular` inside CJK prose) and never drop any text below `11px`.
- **Do** reserve solid `#d80011` CTAs and `18px` red prices for top-3 deals while stepping rank 4+ down to `#c4000f` outlined CTAs and `#111111` prices.
- **Do** use unified `@radix-ui/react-select` components (`apps/web/src/components/ui/Select.tsx`) for every dropdown and keep progressive detail inspection inline beneath table rows.
- **Do** support all three theme modes (`light`, `system`, `dark`) via CSS variables, `data-theme`, and `color-scheme` with WCAG AA contrast on every foreground/background pair.

### Don't:
- **Don't** introduce floating rounded SaaS cards (`border-radius >= 8px`), ambient card shadows, or marketing hero banners above the live comparison ledger.
- **Don't** apply `font-weight: 800` or `.mono` to Chinese headings/labels, or wrap `position: sticky` onto tall multi-module sidebars that clip on shorter viewports.
- **Don't** render raw browser `<select>` elements, modal popups for row history, or fake editorial kickers/eyebrows above section titles.
- **Don't** lower text opacity on solid `#d80011` surfaces or paint every table row with solid red CTA buttons.
