# AnGe-Antigravity v1.8.0

## 主要更新（中文）

### 双引擎架构：同时接入 Antigravity 与 ChatGPT · Codex
- **灵活启停与前置运行条件预检（Preflight Gate）**：在 `/admin` 的「接入平台」面板中可单独开启 `Antigravity`、单独开启 `ChatGPT · Codex`，或同时开启双引擎并指定默认进入平台。勾选启用任一引擎时实时校验客户端/同源二进制、协议能力、账号登录态与桌面接管状态，条件不足当场拦截并提示缺失项；仅开启 `ChatGPT · Codex` 时彻底关闭 Antigravity 后台轮询。
- **macOS 桌面 `ChatGPT.app` 实时接管**：调用与 `/Applications/ChatGPT.app` 同源的 `codex` 二进制托管共享 `codex app-server daemon`（通过官方 `proxy --sock` 通信并自动配置 `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`）。支持手机/网页中途接管运行中的桌面任务，实时查看流式输出与代码变更、发送 `turn/steer` 中途插话或 `turn/interrupt` 停止、远程幂等审批命令与文件补丁，并提供三态接管指示灯、一键重挂及 `ChatGPT.app` 自动升级防分脑轮转。
- **内置零构建 `/chatgpt` 工作台与双引擎快速切换**：新增原生 `/chatgpt` 响应式工作台（支持任务/已完成/项目筛选、定时任务 Automations、插件管理、模型与推理强度切换、沙盒权限上限控制、5h/7d 额度监控、轮次导航与全屏悬浮输入胶囊），桌面端与移动端统一通过左上角平台标题下拉框热切换 `Antigravity` 与 `ChatGPT · Codex` 并实时显示另一平台待审批角标。
- **跨引擎全链路打通**：新增 `cx_<threadId>` 跨引擎通知深链（APNs / WebPush / Android 锁屏提醒点击直达对应引擎会话）、跨引擎漫游草稿同步、按引擎引用计数的防休眠守护（`power.Guard`），以及 `aggy hub` / `aggy node` 异构双引擎多机能力握手与写归属路由。

### 统一网关设置台、`aggy` CLI 与事务化安装升级
- **统一双栏网关设置台（`/admin`）与三段式设置中心**：`/admin` 升级为与工作台视觉一致的双栏设置壳（涵盖接入平台、扫码配对、网络地址、已配对设备、外观与任务、提醒与文件限制、安全与密码、关于），工作台统一设置中心顶部支持 `网关设置 / AntiGravity / ChatGPT` 三段切换。
- **CLI 命令统一为 `aggy` 与 macOS `.app` Bundle 化**：CLI 统一更名为 `aggy`（发布包保留 `gateway` 兼容）；macOS 本地安装（`make install-local`）与在线更新（`aggy update`）升级为带稳定开发者签名的 `~/Applications/AnGe-Gravity.app` 应用包，减少 TCC 反复弹窗，并支持原子备份、启动探活与失败自动回滚；同步加固 Windows 服务与升级流程。

### 移动端与稳定性修复
- **iOS / Android 客户端与通知链路加固**：完善多主机配对、跨端主题同步、推送投递重试与通知深链打开逻辑，修复移动端窄屏下 ChatGPT Composer 底部长模型名与右侧权限按钮碰撞溢出问题。
- **并发与边界条件回归修复**：覆盖流式缓冲上限、审批幂等防重放、弱网草稿冲突恢复、多节点路由隔离、日志轮转与历史版本配置平滑迁移。

---

## Highlights (English)

- **Configurable Dual-Engine Architecture (Antigravity + ChatGPT · Codex)**: Enable `Antigravity`, `ChatGPT · Codex`, or both simultaneously in `/admin → Platforms` with real-time preflight checks (binary/app presence, protocol capabilities, login status, and takeover attachment) and zero idle Antigravity polling when running Codex standalone.
- **Live macOS `ChatGPT.app` Takeover**: Runs a shared `codex app-server daemon` using the exact bundled `codex` binary inside `/Applications/ChatGPT.app` via `proxy --sock`, supporting mid-turn live stream takeover, `turn/steer` follow-ups, `turn/interrupt`, idempotent remote approvals with desktop sync, one-click reattach for standalone sessions, and Sparkle auto-update daemon rotation.
- **Self-Hosted `/chatgpt` Workbench &amp; Platform Switcher**: Ships a zero-build `/chatgpt` responsive workbench (Tasks/Completed/Projects, Automations, Plugins, model &amp; reasoning effort pickers, sandbox caps, 5h/7d quotas, turn navigation, and fullscreen floating composer) plus a unified top-left platform switcher with cross-engine pending approval badges, `cx_<threadId>` notification deep links, engine-scoped `power.Guard`, and heterogeneous `aggy hub` / `aggy node` routing.
- **Unified `/admin` Console, `aggy` CLI &amp; Signed macOS App Bundle**: Redesigned `/admin` into a two-column console integrated into the 3-scope settings modal (`Gateway / AntiGravity / ChatGPT`), standardized the CLI on `aggy`, and upgraded macOS local installs and self-updates to a stably signed `~/Applications/AnGe-Gravity.app` bundle with health verification and automatic rollback.
- **Mobile &amp; Reliability Fixes**: Hardened iOS/Android pairing and notification delivery, fixed narrow-screen mobile ChatGPT composer toolbar overflow, and added regression coverage across draft conflict recovery, approval idempotency, multi-node isolation, and Windows service lifecycle.
