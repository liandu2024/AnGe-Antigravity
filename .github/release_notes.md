# AnGe-Antigravity v1.6.0

## 主要更新（中文）

### 全端锁屏任务完成与审批推送
- **iOS 直连 Apple APNs（零第三方中转）**：内置纯 Go HTTP/2 + ES256 JWT 直连引擎（`APNS_KEY_PATH` / `APNS_KEY_ID` / `APNS_TEAM_ID`），iOS 客户端启用 `aps-environment` 推送权限并自动上报设备令牌，锁屏或杀后台也能实时收到任务完成、等待审批与错误提醒，点击通知直达对应会话。
- **Web / PWA 标准锁屏推送（RFC 8030 + VAPID）**：网关启动自动生成并持久化本地 VAPID 密钥对，Service Worker 支持后台 `push` 与点击跳会话，兼容 iOS 主屏 PWA 与主流桌面/移动浏览器。
- **Android 零 GMS 前台保活推送**：新增 `GatewayNotificationService` 持久 WebSocket 前台通知通道，不依赖 Google Play 服务即可在锁屏与后台实时弹出高优先级通知并支持点击深链直达会话。

### 统一设置中心「关于」与 PC / Android 自动升级
- **全新「关于」页面**：侧栏「系统与提醒」新增「关于」入口，内置 GitHub 仓库、YouTube 频道、安格视界 TG 群、反馈入口以及安格生态推荐（安格超市置顶 + AnGe-Panel 官网、OPENDOOR、DownMan、TOPIP 紧凑两行布局，全套内置官方矢量 SVG 图标）。
- **PC 端一键热升级**：支持在线检测最新版本、SHA-256 校验、macOS 稳定证书重签与 `syscall.Exec` 无感原地重启，前端自动轮询升级进度并等待恢复。
- **Android 端应用内自动升级**：新增网关 APK 代理流接口（优先直连 GitHub / 国内镜像兜底 + `X-APK-SHA256` 校验），Android Direct 客户端支持应用内实时进度下载、包名与 SHA-256 完整性校验，并经 `FileProvider` 自动唤起系统安装器完成覆盖升级。

### 移动端原生手势、媒体看图与主题精修
- **真原生手势返回与浮层历史栈**：iOS 启用原生 `WKWebView.allowsBackForwardNavigationGestures` 并移除自定义假返回条；新增 History-Sentinel 浮层历史栈，右滑手势可逐层优雅退出全屏、右侧边栏、看图灯箱与抽屉，回到打开前的精确状态，不再误切上级栏目。
- **媒体灯箱安全区与触摸手势**：修复 iOS 状态栏与 Liquid Glass 顶栏导致的关闭按钮模糊与无法点击问题，补齐底部安全区留白；支持下滑关闭、左右切图、双击 `1x ↔ 2.5x` 缩放与双指缩放回弹。
- **视频全屏、系统明暗主题与图标比例校准**：修复移动端 HTML5 视频播放与全屏支持、修复 iOS/Android 跟随系统浅/深主题不同步问题、校准 iOS 与 PWA 图标安全内边距（70% 主体 + 15% 四周安全距），并恢复侧栏「自动化 / 插件中心」一行两列布局。

### macOS 权限防弹窗与发版规范
- **稳定 Apple 开发者签名**：本地 `make install-local`、安装脚本与自更新统一使用固定标识符 `com.ange.gravity.agy` 与稳定 Apple 开发者证书签名，彻底消除升级后 macOS 反复弹窗询问访问「文稿」权限的问题。
- **多端版本同步脚本**：新增 `scripts/bump-version.sh` 统一递增 Go / iOS / Android 版本号与构建号，iOS 原生桥接改为动态读取 `CFBundleShortVersionString`。

---

## Highlights (English)

- **Lock-Screen Task & Approval Push Across All Platforms**: Added zero-relay direct Apple APNs HTTP/2 + ES256 JWT delivery (with iOS APNs entitlement & automatic token sync), RFC 8030/8291/8292 VAPID Web Push for PWA/browsers, and a zero-GMS Android foreground WebSocket notification service (`GatewayNotificationService`) with deep-link navigation to conversations.
- **Control Center "About" Tab with PC & Android Auto-Update**: Added the redesigned **About** page featuring GitHub links, embedded official SVG brand icons for AnGe Market and ecosystem links, live update checks, one-click PC gateway hot self-update (`syscall.Exec`), and Android in-app APK download/SHA-256 verification/installer handoff via gateway proxy streaming.
- **Genuine Native Mobile Gestures, Lightbox & Theme Polish**: Enabled true native iOS `WKWebView` swipe-back with a History-Sentinel overlay stack (unwinding fullscreen/panels/lightboxes before routes), fixed lightbox safe-area overlap and added native photo/video touch gestures, restored HTML5 video fullscreen & true system light/dark theme sync, calibrated app icon safe padding, and restored the 2-column Automations/Plugins sidebar row.
- **Stable macOS Signing**: Signed `agy` consistently with fixed identifier `com.ange.gravity.agy` to eliminate repeated macOS TCC Documents permission prompts across rebuilds and self-updates.
