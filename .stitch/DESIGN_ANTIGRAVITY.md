# AnGe-Gravity — Antigravity Parity Design System

> Unified brand identity **`AnGe-Gravity`** across all clients (Desktop Proxy, Web/PWA, iOS SwiftUI, Android Jetpack Compose), achieving 1:1 visual and behavioral parity with Google Antigravity (`antigravity.google.com` & Antigravity 2.37.0 Desktop Workbench).

## 1. Visual Theme & Atmosphere
- **Aesthetic Identity:** Google Antigravity Onyx Inset Workbench — ultra-clean, quiet, monochrome engineering clarity. Zero decorative color wash, zero purple/indigo glow, zero thick card shadows.
- **Signature Architecture (Inset Sheet):** Outer shell & left sidebar share a soft alabaster canvas (`#FAFAFA`), while the main conversation workspace floats inside as a crisp pure-white `#FFFFFF` inset sheet (`12px` radius, hairline `0.5px`–`1px` border) with an `8px` breathing gutter.
- **Polarity:** Light-first default (`#FAFAFA` / `#FFFFFF`), paired with a calibrated Dark Onyx counterpart (`#0F1117` / `#141720` / `#181C26`).
- **Density:** Crisp developer balanced-dense (6/10) — airy in the central reading stream, compact and effortless to scan in the sidebar and menus.

## 2. Color Palette & Roles
### Light Surfaces & Neutrals (Official Antigravity Baseline)
- **Shell & Sidebar Canvas (`--shell` / `--sidebar`):** `#FAFAFA`
- **Frame Well (`--onyx-frame`):** `#F9F9F9` (outer composer context bar & subtle recessed controls)
- **Workspace Sheet & Cards (`--background` / `--card`):** `#FFFFFF`
- **Hover / Muted Fill (`--muted`):** `rgba(10, 10, 12, 0.04)`
- **Selected Row / Secondary Fill (`--secondary`):** `rgba(10, 10, 12, 0.065)`
- **Hairline Border (`--border`):** `rgba(10, 10, 12, 0.07)`
- **Card Edge Outline (`--card-edge`):** `rgba(10, 10, 12, 0.11)`

### Light Ink & Primary Monochrome Action
- **Primary Ink & Solid Action Circle (`--foreground`):** `#0A0A0C` (headings, body text, and the signature solid black circular Voice / Send button with `#FFFFFF` icon)
- **Secondary Ink (`--secondary-foreground`):** `#3F3F46` (sidebar navigation items, tool labels)
- **Muted Metadata Ink (`--muted-foreground`):** `#71717A` (timestamps, effort labels, step counters, section labels)
- **Placeholder Ink (`--placeholder`):** `#8E8E95`

### Dark Onyx Counterpart
- **Shell / Sidebar:** `#0F1117` | **Workspace Sheet:** `#141720` | **Elevated Card / Popover:** `#181C26`
- **Border:** `rgba(255, 255, 255, 0.09)` | **Selected Row:** `rgba(255, 255, 255, 0.08)`
- **Primary Ink:** `#F4F4F5` | **Secondary Ink:** `#A1A1AA` | **Muted Ink:** `#71717A`

### Single Calibrated Accent & Semantic Colors
- **Antigravity Functional Blue (`--primary` / `--link`):** `#2F75C3` (Light) / `#60A5FA` (Dark), link ink `#1D588E`. Used sparingly only for clickable file links, active focus rings, and subtle indicators — never for loud gradients or colored header bars.
- **Semantic Status:** Success `#58983F` | Warning `#AC830B` | Error `#F05151`.

## 3. Typography Rules (Google Antigravity 2.37.0 Integer Scale)
- **Strict Two-Family System (Zero Rounded / Zero UI Serif):**
  - **UI & Display Sans (`--agy-font-sans`):** `"Google Sans Flex", "Google Sans", -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", "Noto Sans SC", "Hiragino Sans GB", "Helvetica Neue", Arial, sans-serif` (iOS: system `.default`; Android: `FontFamily.Default`).
  - **Code & Technical Mono (`--agy-font-mono`):** `"Google Sans Code", "SF Mono", "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` (iOS: `.monospaced`; Android: `FontFamily.Monospace`). Reserved strictly for code blocks, inline code, file paths, terminal commands/output, Git diffs, and technical IDs/handles.
  - **Sole Math Exception:** Professional math typesetting (`.math-display-block`, `.math-inline`, KaTeX, native `MathBlockView`) may retain serif/math fonts (`STIX Two Math` / `Cambria Math` / native `.serif`).
- **Tabular Numerals vs. Monospace (Strict Separation):**
  - Never switch UI counters, percentages, timestamps, or status badges to a monospace font just to align digits.
  - Apply `.tabular-nums` (`font-variant-numeric: tabular-nums` on Web, `.monospacedDigit()` on iOS, `fontFeatureSettings = "tnum"` on Android) while keeping UI sans-serif.
- **Exclusive 8-Level Integer Type Scale (Zero Fractional `.5` Sizes):**
  | Token | Size (`px`/`pt`/`sp`) | Line Height | Semantic Roles |
  | :--- | :---: | :---: | :--- |
  | `--agy-text-xs` | `11` | `16` | Status pills, micro badges, compact tags, chart/topology annotations |
  | `--agy-text-sm` | `12` | `16` | Timestamps, counters, section headers, secondary metadata, fenced code blocks |
  | `--agy-text-compact` | `13` | `18` | Session/list item titles, tabs, context selectors, menu/popover items, inline code, tool step summaries |
  | `--agy-text-base` | `14` | `20` | UI body text, chat stream standard body, top bar title, primary buttons, settings rows |
  | `--agy-text-md` | `15` | `22` | Mobile long-form reading body, expanded input, Markdown `H4` |
  | `--agy-text-lg` | `16` | `24` | Sheet/modal titles, Markdown `H3`, mobile anti-zoom input baseline (`#chat-input` / form controls) |
  | `--agy-text-xl` | `18` | `26` | Mobile brand wordmark (`AnGe-Gravity`), Markdown `H2` |
  | `--agy-text-2xl` | `20` | `28` | Welcome stage headline, Markdown `H1` |
- **Exclusive 4-Level Standard Weights:**
  - `--agy-weight-regular: 400` (`Normal` / `.regular`) — body copy, unselected rows, metadata
  - `--agy-weight-medium: 500` (`Medium` / `.medium`) — tabs, buttons, selected rows, section headings, inline code
  - `--agy-weight-semibold: 600` (`SemiBold` / `.semibold`) — sheet/page titles, active tabs, strong emphasis, cards
  - `--agy-weight-bold: 700` (`Bold` / `.bold`) — brand wordmark, Markdown headings, high-contrast badges
  - **Banned:** Intermediate weights (`420 / 450 / 480 / 550 / 560 / 650 / 800`), fractional `.5` sizes, `.rounded` UI fonts, and ad-hoc hardcoded font stacks.
- **Web Form & Scaling Hygiene:**
  - Set `html { -webkit-text-size-adjust: 100%; text-size-adjust: 100%; }` and `button, input, textarea, select { font-family: inherit; }` so iOS Safari and Android Chrome controls inherit `--agy-font-sans` cleanly without text inflation.
  - Avoid blanket `!important` font-size overrides on `input, textarea, select`; instead set mobile primary text inputs (`#chat-input`, expanded composer, modal text inputs) cleanly to `var(--agy-text-lg)` (`16px`) on touch devices (or consistent integer tokens on desktop) to prevent iOS Safari focus zoom without CSS specificity wars.

## 4. Signature Antigravity Components
- **Sidebar (`256px` Desktop/Tablet) & Mobile Home:**
  - Header row (`40px`): Bold **`AnGe-Gravity`** geometric sans-serif wordmark (unified across Desktop Proxy, Web/PWA, iOS, and Android — never fall back to `Multigravity`) + collapse sidebar icon + search icon (Desktop) or search icon (Mobile).
  - Primary CTA button: Pure white card button `+ 新建会话` (`#FFFFFF`, `1px` border, `8px` radius).
  - Compact nav links: `自动化` (clock icon), `扩展与技能` (extension icon).
  - **Unified `任务 | 项目` Two-Tab Switcher (All Platforms):** Placed directly below `扩展与技能` and above the list content, with filter & new-project outline icons aligned on the right end of the same row.
    - **`任务` Tab (Strict Two-Section Task View):** Displays ONLY two sections:
      - **`进行中`:** Running tasks (subtle breathing functional blue dot `#2F75C3`) and awaiting-approval/action tasks (amber dot `#AC830B`), each showing task title, project tag, and relative timestamp.
      - **`已完成`:** Exclusively displays **completed tasks that have not yet been viewed (unread)**, marked with an unread blue dot (`#2F75C3`). Opening a task marks it read and immediately removes it from this section.
    - **`项目` Tab:** Collapsible folder groups (`MultiGravity`, `NewAPI-User`, `DownMan`, `Open-Box`, `每日Skills更新`) with hover/inline `⋮` and `+` actions, indented conversation rows with relative timestamps and soft gray rounded selected state, and `查看全部 (N)` expansion row.
  - **Mobile Symmetric Compact Safe-Area Rhythm:** Strictly tighten and equalize the top safe-area gap (status bar to `AnGe-Gravity` header) and bottom safe-area gap (pinned footer bar to Home indicator) to a balanced `8px` spacing scale; keep vertical gaps between header, CTA, quick nav, `任务 | 项目` tabs, folder headers, and conversation rows tightly calibrated on the `4px/8px` grid with zero excessive top whitespace or loose list spacing.
  - Pinned sidebar footer: `系统设置` (gear icon) / quota pill + compact language dropdown (`自动 ▾`).
- **Chat Stream & Mobile Collapsible Solid Header:**
  - **Desktop/Tablet Breadcrumb Top Bar:** `Project / Conversation Title` on left; outline `⋮` (more), overview/artifacts icon, and side-panel toggle icon on right.
  - **Mobile Solid-Background Collapsible Top Bar (Zero Blur):**
    - **100% Opaque Solid Surface:** Pure `#FFFFFF` (Dark `#141720`) solid background extending cleanly into the top safe area with a `1px` hairline bottom border — **strictly forbidding** backdrop blur, `.ultraThinMaterial` glassmorphism, translucent gradient scrims, or status-bar overlap.
    - **Minimal Primary Row (`44px`):** Left `<` back outline icon + wide single-line ellipsis-truncated `项目名称 / 对话标题` + a single `⌄` expand/collapse chevron on the far right (rotates `180°` on expand; subtle micro-dot indicator only when pending changes/tasks need attention).
    - **Smoothly Expandable Secondary Action Strip (`36px`):** Tapping `⌄` smoothly expands a single compact row directly beneath the primary bar (`#F9F9F9` solid surface, `1px` hairline dividers top & bottom), horizontally housing overflow controls in crisp monochrome `#3F3F46` outline SVG icons: context-usage ring pill (`18%` `tabular-nums`), session diff / Git status, tools & tasks, more actions (`⋯`), and swarm indicator (when active).
  - User message: Right-aligned subtle white/light rounded bubble (`16px` radius, hairline border, whisper shadow).
  - Tool activity: Frameless inline collapsible trigger `已工作 1m ›` paired with subtle circular step ring `○ 4/4 steps`; expands to indented single-line rows (`已浏览文档、运行命令 ›`).
  - Assistant reply: Frameless editorial document flow on pure white background, crisp clickable inline file chips (small document icon + filename), compact Artifact summary cards, and subtle bottom action bar (Copy, Thumbs Up, Thumbs Down, relative time).
- **Unified Composer Dock (`16px`–`20px` radius, Outer `#F9F9F9` Context Frame + Inner `#FFFFFF` Box):**
  - **Strict Bottom-Pinned Viewport Rule:** On both Desktop/Tablet Inset Workspace and Mobile Chat, the chat container fills `100vh`/`100dvh` (`flex-col min-h-0`), the message stream occupies `flex: 1; overflow-y: auto`, and the Composer Dock is **always pinned firmly to the bottom of the workspace/viewport** (`shrink-0`, compact bottom safe-area padding `12px–16px`) — never floating mid-screen with empty whitespace underneath.
  - **Always retained across Desktop, Tablet, and Mobile (both Welcome and Active Chat):** outer `#F9F9F9` (`--onyx-frame`) wrapper with a compact top context bar: `🖥 本机电脑 ⌄ | 📁 项目名 ⌄ | ⎇ main ⌄` (tap to switch paired gateway host, workspace/project, or Git branch; mobile uses compact single-line ellipsis truncation without wrapping).
  - Inner `#FFFFFF` rounded input box: upper multiline text area (`输入任意内容，@ 提及，/ 触发指令`); lower toolbar with `+` attach button and frameless clean **`模型名 思考强度 ⌄`** text trigger (no thick gray pill box; subtle hover tint only) on left, **`🛡 权限模式 ⌄`** (icon-only shield on narrow mobile), **`🎤`** dictation icon, and signature solid black `#0A0A0C` circular Voice/Send button (`28px–36px`) on right.
- **Anchored Floating Popover Menus (Model, Host, Project, Branch, Permission, `+` Attach):**
  - **Strict Native Anchor Rule:** Every selector menu opens as a high z-index floating overlay **directly anchored 6px above its exact trigger button** (left-aligned with the trigger), naturally overlapping the textarea, context bar, and chat stream behind it — **never** separated above the entire composer box with a gap, and never pushing document layout.
  - **Model Popover:** Clean white floating card (`12px` radius, hairline border, crisp soft drop shadow): top muted label `模型`, compact single-column rows where effort text immediately follows the model name with a tiny pale-gray badge (`New ⓘ` / `新建 ⓘ`) and right-aligned `✓` (selected) or `>` (submenu): `Gemini 4 Neon Extra High`, `Gemini 4 Carbon Medium`, `Gemini 4 Hydrogen Medium`, `Orchestrator`, `Claude Opus 5.5 Medium`, `Claude Sonnet 5.5 Medium`. Desktop/Tablet docks the cascading `Thinking effort ⓘ` (`低 / 中 / 高 / Extra High`) card to the right of the hovered/active row; Mobile expands a compact inline 4-option segmented row directly inside the selected item to avoid horizontal overflow. Hairline divider + bottom `查看额度使用 >` link.

## 5. Layout, Motion & Anti-Patterns
- **Grid & Responsive:** `4px/8px` spacing scale. Tablet/Desktop (`>= 840px` Web / `>= 768dp` Android / iPad Regular) renders the `256px` sidebar + floating white Inset workspace; Mobile (`< 768px`) collapses to single-column with `44px` touch targets and safe-area padding.
- **Motion:** `cubic-bezier(0.16, 1, 0.3, 1)`, `150ms–200ms` micro-interactions, `220ms–280ms` menus/sheets, GPU-composited `transform`/`opacity` only.
- **Strict Bans:** Zero emojis as functional icons; zero Tailwind Indigo/Violet gradients; zero teal/green heavy tinting; zero serif fonts; zero nested thick gray cards; zero fabricated metrics.
