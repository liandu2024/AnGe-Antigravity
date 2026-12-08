# AnGe-Gravity — Unified Design System (PC Workbench + Mobile PWA + Admin)

> **Baseline:** Inherited from Global Master Design System (*Swiss Editorial Studio — Warm Precision*) and calibrated with *Gemini Frontend Design* strict 3-size body typography discipline. One singular visual language across Desktop Workbench, Mobile PWA, and Gateway Admin.

## 1. Visual Theme & Atmosphere
- **Aesthetic Identity:** Swiss Editorial Studio — Warm Precision. Calm, razor-sharp instrument clarity built on warm alabaster canvas, pure paper surfaces, `1px` hairline borders, generous whitespace, and purposeful typographic hierarchy — zero decorative UI chrome, zero bubble-like oversized radii, zero nested card cages.
- **Polarity:** Light-first default (`#FAFAFA` / `#FFFFFF`), paired with a calibrated Dark Obsidian counterpart (`#0B0C0E` / `#141519`).
- **Density:** Balanced (5/10) — spacious reading flow in chat, crisp scannable structure in sidebar and sheets, generous `>= 48px` row touch targets on mobile PWA.

## 2. Color Palette & Roles
### Light Surfaces & Neutrals (Default)
- **Canvas (`--agy-shell`):** `#FAFAFA` — outer app frame, sidebar background
- **Paper Surface (`--agy-surface`):** `#FFFFFF` — desktop inset workspace sheet, cards, modals, primary inputs
- **Subtle Fog (`--agy-surface-muted`):** `#F4F4F5` — hover fills, recessed wells, subtle inline code background, table headers
- **Hairline Border (`--agy-border`):** `#E4E4E7` — structural `1px` dividers, card outlines, input strokes
- **Strong Border (`--agy-card-edge`):** `#D4D4D8` — hover/active outlines, secondary button borders

### Light Ink (Zero Pure `#000000`)
- **Charcoal Ink (`--agy-fg`):** `#18181B` — primary headings, body text, solid monochrome primary action buttons
- **Slate Ash (`--agy-fg-secondary`):** `#52525B` — secondary navigation labels, tool subtitles, icons
- **Muted Pewter (`--agy-fg-muted`):** `#71717A` — timestamps, metadata, placeholders, disabled states

### Dark Counterpart
- **Canvas:** `#0B0C0E` | **Paper Surface:** `#141519` | **Subtle Fog:** `#1D1F25`
- **Hairline Border:** `rgba(255, 255, 255, 0.09)` | **Strong Border:** `rgba(255, 255, 255, 0.16)`
- **Ink:** `#F4F4F5` (Primary) / `#A1A1AA` (Secondary) / `#71717A` (Muted)

### Single Calibrated Accent & Semantic Status
- **Architectural Deep Teal (`--agy-primary`):** `#0F766E` (Light) / `#2DD4BF` (Dark)
- **Soft Teal Tint (`--agy-chip-bg`):** `rgba(15, 118, 110, 0.09)` (Light) / `rgba(45, 212, 191, 0.14)` (Dark)
- **Accent Discipline:** Single accent family across the entire product; at most 2 prominent accent moments per viewport. Used strictly for active indicators, focus rings, clickable file links, and running status.
- **Semantic Status:** Success `#15803D` (`#4ADE80` Dark) | Warning `#B45309` (`#FBBF24` Dark) | Error `#B91C1C` (`#F87171` Dark).

## 3. Typography Rules (Strict 3-Size Body Discipline)
- **At Most 2 Font Families (Unified Across Desktop Proxy, Web/PWA, Admin & Embeds):**
  - **UI & Display Sans (`--agy-font-sans`):** `"Google Sans Flex", "Google Sans", -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans SC", "Hiragino Sans GB", "Helvetica Neue", Arial, sans-serif`
  - **Code & Technical Mono (`--agy-font-mono`):** `"Google Sans Code", "SF Mono", "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` (strictly for code, file paths, terminal logs, diffs)
  - **Tabular Numerals:** Apply `font-variant-numeric: tabular-nums` on UI Sans for all quota percentages, timestamps, counters, and step metrics — never switch UI metrics to monospace.
- **Responsive 3-Size Body Scale (Zero `< 13px` Text Anywhere Above the Fold):**
  - **Desktop Workbench (`>= 840px`):**
    - `--text-heading`: `16px` / `24px` (sheet titles, section headers, Markdown H2/H3)
    - `--text-body`: `14px` / `22px` (chat prose, list items, buttons, forms, navigation)
    - `--text-sm`: `13px` / `18px` (timestamps, secondary labels, inline code, metadata)
  - **Mobile PWA (`< 840px` — High Legibility Upgrade):**
    - `--text-heading`: `18px` / `26px` (page/sheet headers, Markdown headings)
    - `--text-body`: `16px` / `26px` (chat prose, conversation rows, buttons, inputs — naturally prevents iOS focus zoom)
    - `--text-sm`: `14px` / `20px` (timestamps, group titles, composer context controls, inline code, secondary metadata)
  - **Brand Wordmark Exemption:** `AnGe-Gravity` wordmark `18px` Desktop / `20px` Mobile, `600` weight, `-0.025em` tracking.
  - **Differentiate Hierarchy via Weight & Ink:** Use weights `400` / `500` / `600` and Ink contrast rather than inventing intermediate font sizes. Keep chat prose `<= 68ch` (`740px` max column width on Desktop).

## 4. Component Stylings & Unified Radii
- **Dynamic Global Corner Radius Adherence (Synced Across All Clients, `0px`–`32px`, Default `18px`):**
  - `--agy-radius-micro`: derived micro radius (inline code, compact badges, file chips)
  - `--agy-radius-field`: base global radius (buttons, inputs, active list rows, segmented tabs, status pills, dropdown triggers)
  - `--agy-radius-card`: `base + 1px` (cards, user message bubbles, popovers, tool/artifact cards, callouts, modal cards)
  - `--agy-radius-panel`: `base + 3px` (desktop inset workspace sheet, composer dock, bottom drawers & dialogs)
  - Never hardcode or clamp component radii against the user's global corner radius setting; circular dots/send buttons remain `999px`/`50%`.
- **Buttons (No Button Walls):**
  - Primary CTA: Solid Charcoal Ink `#18181B` (`#F4F4F5` Dark) with white text (`#18181B` Dark), `8px` radius, `38px` Desktop / `44px` Mobile height.
  - Secondary: Paper `#FFFFFF` + `1px` `#E4E4E7` border. Tertiary/Nav: transparent ghost with `#F4F4F5` hover.
  - Mobile Home eliminates the 3-equal-card button wall: one prominent primary `+ 新建对话` action paired with clean flat utility navigation links (`自动化`, `扩展与技能`).
- **Cards & Lists (Zero Nested Card Cages):**
  - Paper `#FFFFFF` + `1px` `#E4E4E7` border + `0 1px 2px rgba(24, 24, 27, 0.04)`.
  - Inside lists, settings, and quota sheets, separate items with `1px` hairline dividers and whitespace rather than boxing cards inside cards.
- **Chat Stream & Inline Code:**
  - Frameless editorial assistant replies on pure paper surface; restrained user bubble (`#F4F4F5` subtle fill, `1px` `#E4E4E7` border, `12px` radius).
  - Clean inline code (`#F4F4F5` background, `#18181B` ink, `6px` radius, subtle vertical rhythm, graceful line wrapping without tearing line height).
  - Single-layer crisp Composer Dock (`16px` radius, `#FFFFFF` surface, `1px` `#D4D4D8` border, `#F4F4F5` subtle integrated top context strip separated by a `1px` divider, solid circular Charcoal Ink send button).
- **Icons & Motion:**
  - Crisp `1.6px` stroke monochrome outline SVGs (`currentColor`). Zero emojis as UI icons.
  - Transitions name explicit properties (`background-color`, `border-color`, `transform`, `opacity`), `150ms`–`220ms` `cubic-bezier(0.16, 1, 0.3, 1)`, honoring `prefers-reduced-motion: reduce`.

## 5. Layout & Explicit Anti-Patterns
- **Grid:** Strict `4px`/`8px` spacing scale. Desktop (`>= 840px`) features a `260px` alabaster sidebar + pure-white inset workspace sheet (`8px` gutter). Mobile PWA (`< 840px`) uses full-bleed single-column layouts with calibrated top/bottom safe-area breathing room and `>= 44px–48px` tap targets.
- **Strictly Banned:** No Tailwind Indigo/Violet (`#6366f1`, `#5856d6`, `#5e5ce6`), no pure `#000000`, no `< 13px` visible text, no Emoji functional icons, no multi-color gradients, no thick left accent strips on cards, no `transition: all`, no nested card-in-card borders.
