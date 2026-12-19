# AnGe-Antigravity v1.7.0

## 主要更新（中文）

### Antigravity 2.42.0 纯 HTTP / WS 上游兼容
- **自动双协议发现与回退**：适配 Antigravity `2.42.0` 关闭本地 HTTPS 端口（`httpsPort: 0`、仅保留 `httpPort`）的变更。`inspector` 与 `cockpit` 在存在 `httpsPort` 时继续优先使用 HTTPS，遇到 `httpsPort: 0` 或进程兜底探测时自动回退至 `http://127.0.0.1:<httpPort>`。
- **全链路按协议路由**：反向代理、桌面静态页、RPC 调用、`/connect-websocket`、`/voice/ws`、语音中继健康探测与实时配额查询统一跟随当前实例协议（`https/wss` 或 `http/ws`），修复升级 Antigravity `2.42.0` 后工作台一直停在“正在连接”页面的问题。

### Antigravity 2.41+ 官方国际化词典与系统语言冷启动自愈
- **官方 `/i18n/<locale>.json` 直通与预热**：网关代理并预热上游语言词典（含免配对静态白名单、E2EE 中继放行与 Service Worker 缓存控制），前端直接启用 `chrome.i18n` 加载对应语种。
- **macOS 原生语言解析与防误翻**：新增 `.GlobalPreferences.plist` 二进制 plist 直接解析，并在 macOS LaunchAgent 冷启动未能读取系统语言时自动自愈；系统语言尚未确认前，后台标题自动翻译暂停执行，避免把中文会话标题错译成英文。

### 跨端漫游草稿对账与防误清
- **精准文本匹配**：支持剥离前置 Mention / Slash Command 标记，并提取 Lexical 富文本纯文本内容进行发送去重匹配。
- **权威时间戳对账**：草稿自动清理严格以 `lastUserInputTime` 与任务提交时间为准，忽略任务运行中的 `lastModifiedTime` 和 `completedTime`，避免正在执行任务时写好的下一轮草稿被误删。

### 桌面工作台图片预览灯箱与滚动性能优化
- **统一图片查看灯箱**：在图片文件查看器顶栏接入统一预览按钮，桥接 `MediaModal`（`window.__mgyOpenMediaModal`），与对话内媒体灯箱体验一致。
- **移动端滚动与 DOM 性能精修**：附件拖拽排序与滑动手势仅在交互期间按需绑定非被动 `touchmove`/`touchend` 监听，日常滚动保持浏览器合成器线程驱动；桌面工作台脚本收敛 `MutationObserver` 监听范围，采用读写分离批处理与滚动结束防抖，降低长会话页面卡顿。

---

## Highlights (English)

- **Antigravity 2.42.0 Plain HTTP/WS Upstream Compatibility**: Added automatic `https/wss` → `http/ws` discovery and routing across `inspector`, `cockpit`, `proxy`, WebSockets (`/connect-websocket`, `/voice/ws`), voice relay probing, and live quota queries so gateways connect immediately when Antigravity 2.42.0 sets `httpsPort: 0` and serves on `httpPort` only.
- **Antigravity 2.41+ Upstream i18n Catalogs & macOS Locale Self-Healing**: Proxied and pre-warmed upstream `/i18n/<locale>.json` catalogs (across direct, E2EE relay, and Service Worker paths) with immediate `chrome.i18n` activation; added native macOS binary `.GlobalPreferences.plist` parsing and cold-start fallback recovery so background title translation never overwrites non-English titles into English.
- **Safer Cross-Device Roaming Draft Reconciliation**: Added Mention/Slash prefix stripping and Lexical rich-text extraction for sent-draft matching, and switched draft cleanup to authoritative `lastUserInputTime` and submit timestamps instead of `lastModifiedTime`/`completedTime` so next-turn drafts written during active runs stay intact.
- **Unified Image Viewer Lightbox & Scroll/DOM Performance**: Added a top-bar preview button in the image viewer bridged to `MediaModal`, switched touch gesture and attachment-drag non-passive listeners to active-only binding for compositor-driven scrolling, and tightened `MutationObserver` scoping with batched DOM reads/writes and scroll-end debouncing.
