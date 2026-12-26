# AnGe-Gravity 可配置双引擎架构：原生接入 ChatGPT (Work / Codex) 与移动端全面接管规划简报

* **Author:** AnGe (`liandu2024`)
* **Date:** 2026-12-22

## Goldfish 多视角审查完成状态

| 审查视角（Goldfish Lens） | 子代理标识 | 状态 |
| :--- | :--- | :--- |
| 系统架构与敌意设计审查 | `egm-design` | `completed` |
| 代码库细节与复用审计 | `egm-codebase-details` | `completed` |
| 怀疑论极简与 YAGNI 架构 | `egm-zoom-out` | `completed` |
| 零背景可读性与交互体验 | `egm-comprehension` | `completed` |
| 工程落地与迁移兼容审查 | `egm-implementation-readiness` | `completed` |
| 路由拓扑与契约结构完整性 | `egm-structural` | `completed` |
| TRIZ 系统矛盾消解催化 | `egm-inventive-catalyst` | `completed` |

---

## Overview

本方案为 `AnGe-Gravity`（Go 网关 `aggy` 及 Web / iOS / Android 客户端）增加对本机 macOS `ChatGPT.app`（内置 `Work / Codex` 本地项目 Agent 引擎）的原生支持，并将网关从“单一定死 Antigravity 上游”升级为**可配置的单/双引擎工作台**。

管理员可在 `/admin`（扫码配对后台管理页）独立开启 `Antigravity`、独立开启 `ChatGPT · Codex`，或同时开启双引擎并指定默认进入的产品；**在后台配置或勾选开启任一引擎时，网关即时执行该引擎的本机运行条件预检（Preflight Check），不满足硬性运行条件时当场拦截并给出具体缺失项与修复动作**：
- **单引擎独立运行**：仅开启 `ChatGPT · Codex` 时，宿主机无需安装或启动 Antigravity，网关直接提供内嵌的 Codex Web 工作台；仅开启 `Antigravity` 时，行为与现有 `v1.7.0` 完全一致。
- **双引擎同开协同（Stitch v2 定稿）**：桌面端与移动端工作台均去掉 `AnGe-Gravity` 品牌文字与页签栏，直接在左上角标题位置采用**平台标题下拉框**切换 `Antigravity` 与 `ChatGPT · Codex`，并实时展示另一平台的运行态与后台待审批数字角标；`/admin` 管理后台采用左右 `1:1` 对称极简 `2×2` 四卡片布局（左上「接入平台」、左下「网络地址」、右上「扫码配对」、右下「已配对设备」）。
- **手机端全面实时接管桌面任务**：通过托管并共享与 `/Applications/ChatGPT.app` 同源的 `codex app-server daemon`（`~/.codex/app-server-control/app-server-control.sock` + `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`），用户在 Mac 桌面窗口发起的运行中任务，离开电脑后可在手机端无缝查看实时流式输出、中途 `turn/steer` 插话引导、`turn/interrupt` 紧急停止、远程批准命令与文件补丁（批准后桌面端审批弹窗同步自动关闭），并完整复用网关现有的扫码鉴权、公网 E2EE 端到端加密、APNs / FCM / WebPush / Android 锁屏提醒与宿主机防休眠能力。

---

## Analysis

基于对新版统一桌面端 `/Applications/ChatGPT.app`（`v26.1215.61830`，`CFBundleIdentifier = com.openai.codex`，内置 `codex-cli 0.179.0` `codex app-server` JSON-RPC 2.0 协议及 `~/.codex/*.sqlite` 本地状态库）的实测验证与 7 个独立 Goldfish 审查视角，核心架构设计收敛如下：

### 1. 平级联邦分治：零手术冻结 `internal/proxy`，新建独立 `internal/codex`
- **拒绝大一统重构陷阱**（`egm-zoom-out`、`egm-inventive-catalyst`）：现有 [`internal/proxy`](../../internal/proxy/proxy.go) 含 114 个 `.go` 文件，深度耦合 Antigravity 闭源 Jetbox 静态注入与 `CORTEX_STEP_TYPE_*` 步骤折叠。强行抽离 15+ 方法的巨型 `EngineProvider` 接口只会制造高回归风险。
- **并列挂载 + 3 个极薄桥接点**：
  1. 冻结 `internal/proxy` 作为 `antigravity` 专职实现（当 `/admin` 未启用 `antigravity` 时，彻底不启动 `Inspector`、`CLISupervisor`、`StartDesktopFocusWatcher` 与 `Cockpit` 轮询，消除后台 `ps`/`lsof` 空转）。
  2. 新建平级包 `internal/codex`，在 [`cmd/gateway/main.go`](../../cmd/gateway/main.go) 的 `rootMux` 直接挂载 `/chatgpt`（自托管前端）与 `/gateway/codex/*`（REST + WebSocket），天然继承最外层的 `AuthMiddleware`、`e2ee.Handler` 与 `AdaptiveListener`。
  3. 仅做三处薄桥接：
     - **推送与锁屏提醒**：在 [`internal/notifier/notifier.go`](../../internal/notifier/notifier.go) 暴露引擎无关的 `Dispatch` 入口，`internal/codex` 基于 JSON-RPC 事件（`item/*/requestApproval`、`turn/completed`、`error`）直接触发 APNs / FCM / WebPush 与 `/gateway/events` `alert` 帧（无需改动轮询器 [`internal/notifier/watcher.go`](../../internal/notifier/watcher.go)）。
     - **防休眠引用计数**：将 [`internal/power/guard.go`](../../internal/power/guard.go) 封装为按引擎维度上报 `SetEngineActive(engineID, active)`，取 `antigravityActive || chatgptActive` 布尔或，解决单开 ChatGPT 时宿主机休眠断网问题。
     - **健康探针与心跳聚合**：`GET /readyz`、`GET /gateway/status` 与 `/gateway/events` 的 `beat.desktop` 改为“任一已启用引擎健康即就绪/在线”，并扩展 `engines: { antigravity, chatgpt }` 结构化分项状态。

```mermaid
flowchart LR
    subgraph Clients["手机 / 浏览器 / iOS / Android"]
        Web["浏览器 / WebView"]
        Push["APNs / FCM / WebPush<br/>Android 锁屏通知服务"]
    end

    subgraph Gateway["AnGe-Gravity (aggy 网关)"]
        AuthE2EE["Auth 鉴权 + E2EE 端到端加密层 + /admin"]
        Router["显式路径与 cx_ 前缀分流层<br/>/ , /desktop , /chatgpt , /c/{id}"]
        Proxy["internal/proxy (冻结)<br/>Antigravity 专职代理"]
        Codex["internal/codex (新增)<br/>Daemon 监管 + JSON-RPC 桥 + 活跃 Turn/审批表"]
        Infra["共享基建：Notifier / PowerGuard / Drafts / Attachments / Git"]
    end

    subgraph Host["本机运行时"]
        AGY["Antigravity language_server<br/>(按配置可选启停)"]
        Daemon["共享 codex app-server daemon<br/>app-server-control.sock"]
        CApp["/Applications/ChatGPT.app<br/>(CODEX_APP_SERVER_USE_LOCAL_DAEMON=1)"]
    end

    Web --> AuthE2EE --> Router
    Router -->|"/desktop , /exa.*"| Proxy --> AGY
    Router -->|"/chatgpt , /gateway/codex/*"| Codex
    Codex -->|"codex app-server proxy --sock"| Daemon
    CApp --> Daemon
    Proxy --> Infra
    Codex --> Infra
    Infra --> Push
```

### 2. 共享 `codex app-server daemon` 接管机制、自升级哨兵与生命周期护栏
- **同源二进制 + 官方 `proxy --sock` 传输桥**（`egm-implementation-readiness`、`egm-design`）：
  - `app-server-control.sock` 承载私有控制握手帧，网关**不裸写 Unix Socket 控制协议**，而是强制调用 `/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex`（与桌面端 100% 同源二进制，严禁混用 `$PATH` 异构版本）执行 `codex app-server daemon start` 拉起共享守护进程，并通过受监管子进程 `codex app-server proxy --sock <path>` 收发标准 `stdio` JSON-RPC 2.0 NDJSON（网关热重启 `execve` 或退出前显式关闭 `stdin` 并回收子进程）。
- **Sparkle 自动升级防分脑哨兵**（`egm-inventive-catalyst`、`egm-implementation-readiness`）：
  - `ChatGPT.app` 启动时通过 `codex app-server daemon version` 校验版本，若驻留旧版 daemon 会发生静默回退。网关内置 `CodexBundleSentinel` 监控 Bundle 内 `codex` 二进制 `(mtime, version)` 与 `.sock` Inode：检测到 `ChatGPT.app` 发生 Sparkle 更新时，无活跃 Turn 则立即热轮转 daemon 至新二进制；有活跃 Turn 则标记 `draining`，在 `turn/completed` 瞬间自动滚动重启。
- **开机竞态与私有 `stdio` 孤岛态三态闭环**（`egm-comprehension`、`egm-implementation-readiness`）：
  - 启用 `chatgpt` 引擎时，网关立即在 macOS 用户会话执行 `launchctl setenv CODEX_APP_SERVER_USE_LOCAL_DAEMON 1`（禁用或 `aggy service uninstall` 时对称执行 `launchctl unsetenv`；实测确认 `app.asar` 在 `.sock` 不存在时有 `try/catch` 安全回退至 `stdio`，不会导致客户端白屏致残）。
  - 网关绝不盲信环境变量，而是检查运行中 `ChatGPT.app` 的子进程树：在 `/admin` 与手机工作台顶栏以三态指示灯呈现——**绿灯（全面接管就绪）**、**黄灯（桌面独立运行中 · 待切换接管）**、**灰灯（桌面未启动，网关可直接后台代跑）**。处于黄灯时提供二次确认弹窗（明确提示“请确认桌面无正在生成的响应，重启将中断当前未受管轮次”），确认后优雅退出并以新环境重启 `ChatGPT.app` 汇入共享 daemon。

### 3. 并发状态机、中途接管快照与背压保护
- **单一真源（SSOT）与活跃 Turn 内存镜像**（`egm-zoom-out`、`egm-design`）：
  - 以共享 `codex app-server daemon` JSON-RPC 为 100% 唯一真源（不直读拼合 `~/.codex/*.sqlite`，规避 Schema 漂移与 WAL 锁竞争）。
  - 网关常驻连接 daemon，监听全局 `thread/started`（配合 `thread/loaded/list` 对齐）自动附着活跃线程，在内存中维护当前运行中 Turn 的已聚合文本/命令输出快照与未决 `ServerRequest` 审批表。手机在桌面任务跑到一半时打开页面，先拿完整内存快照再接续实时 delta，不断层、不漏审批。
- **审批 CAS 幂等与 `turn/steer` 防丢字**（`egm-design`）：
  - 网关以 `(threadId, turnId, itemId)` 维护 CAS 状态（`Pending -> Submitting -> Resolved`）：手机与桌面同时点击审批或弱网重试时，仅首个响应写回 JSON-RPC Response，收到服务端广播 `serverRequest/resolved` 后立即原子撤回全端审批卡片与推送状态。
  - `turn/steer` 强制携带 `expectedTurnId`；若该轮恰好刚结束，返回 `409 turn_already_completed`，前端保留用户输入框文字不清空，提示作为新 Turn 发送。
- **零阻塞 Socket 排空与 30fps 微批节流**（`egm-design`）：
  - 网关读取 `proxy --sock` stdout 的协程绝对非阻塞（绝不等待慢速手机 WebSocket I/O，防止反向卡死桌面 `ChatGPT.app`）；对下游流式 delta 按 `33ms–50ms` 微批合并下发，单个 `commandExecution` 实时输出采用有界环形缓冲（首 64KB + 尾 256KB），审批与完成事件零延迟直发。

### 4. 正交 URL 拓扑、E2EE/SW 白名单兼容与零原生代码深链跳转
- **正交路径契约（拒绝 Cookie 切根路径 `/`）**（`egm-structural`、`egm-design`、`egm-codebase-details`）：
  - E2EE 中继模式下 [`web/sw.js`](../../web/sw.js) 会剥离所有 `Cookie` 头，且同源 Cookie 会导致 PC 多标签页互相串台。
  - 固定路由划分：`GET /desktop` 承载 Antigravity 原生反代视图；`GET /chatgpt` 承载网关 `web/` 内嵌的零构建依赖（原生 ES Modules + CSS Variables）ChatGPT/Codex 工作台，其静态资产全部收敛于 `/_chatgpt/assets/*?v=<hash>`；`GET /` 作为无状态入口（保留扫码配对 `/?pair_code=` 与 Relay 引导壳），按 `URL 参数 > 客户端 localStorage 最近切换记忆 > /admin 默认引擎` 进入对应视图。
  - 同步放行三处白名单：`/chatgpt` 与 `/_chatgpt/assets/*` 加入 [`internal/auth/middleware.go`](../../internal/auth/middleware.go) `IsWhitelistedPath`、[`internal/e2ee/http.go`](../../internal/e2ee/http.go) `isRelayStaticWebPath` 及 [`web/sw.js`](../../web/sw.js) 路由策略；`/gateway/codex/ws` 加入 `isWebSocketPath`（支持 `ws-ticket` 且不包 Gzip）。
- **URL 安全的 `cx_<threadId>` 前缀与零改原生 App 通知深链**（`egm-structural`、`egm-implementation-readiness`）：
  - 现有 iOS（[`DesktopWorkbenchWebView.swift`](../../ios/Multigravity/DesktopWorkbenchWebView.swift)）与 Android（[`MainActivity.kt`](../../android/app/src/main/java/com/antigravity/mobile/MainActivity.kt)）点击通知时统一调用 `window.__agyOpenCascade(cid)` 或打开 `/c/<cid>`。
  - 将所有跨端事件/推送中的 Codex 会话主键统一编码为无特殊转义字符的 **`cx_<threadId>`**：在 Antigravity 注入包（`/gateway/desktop-bundle.js`）、ChatGPT 工作台与服务端 `GET /c/{id}` 中对称识别 `cx_` 前缀自动跨视图跳转。**iOS 与 Android 客户端无需改动一行 Swift/Kotlin 代码即可支持点击通知自动切引擎定位审批**。
  - 漫游草稿复用 `/gateway/drafts`，遵循 [`internal/proxy/drafts.go`](../../internal/proxy/drafts.go) 白名单契约使用 `conv:cx_<threadId>` 与 `new:project:cx_<cwdHash>`。

### 5. `/admin` 引擎运行条件前置预检契约（Preflight Gate）、安全边界与可观测性
- **后台配置前置运行条件预检（强制门禁）**：
  - 打开 `/admin` 及勾选/保存 `Antigravity` 或 `ChatGPT · Codex` 时，调用 `GET/POST /api/v1/admin/engines/preflight` 对目标引擎执行实时环境校验，区分**硬性阻断项（Blocker，禁止勾选/保存开启）**与**就绪/待激活提示（Warning，允许开启并附一键拉起或重挂动作）**：
    - **`Antigravity` 运行条件检测**：
      1. *安装包/CLI 检测（硬条件）*：本机是否存在 Antigravity 桌面客户端（如 `/Applications/Antigravity.app` 或平台对应安装路径）或可执行 `agy` CLI（支持 `remote-control serve`）；若两者均不存在，直接阻断开启并提示先安装 Antigravity。
      2. *服务连通与登录态检测（状态分级）*：探测 `~/.gemini/antigravity/daemon/*.json` 与 `language_server` `GetStatus` 握手及本机登录凭据；已安装但当前未运行时标记为“已安装（未运行，支持工作台远程拉起）”，正在运行时标记为“运行条件就绪”。
    - **`ChatGPT · Codex` 运行条件检测**：
      1. *客户端与同源 `codex` 二进制检测（硬条件）*：检测 `/Applications/ChatGPT.app`（或显式指定的 `codex` 路径）是否存在，校验包内 `codex` 可执行文件版本及是否支持 `app-server daemon` 与 `proxy --sock`（对不支持共享 Unix Socket daemon 的平台如 Windows，明确阻断“桌面全面接管模式”并说明原因）。
      2. *账号登录态检测（硬条件）*：通过 `~/.codex/auth.json` 存在性及短超时 `account/read` 握手确认已完成 ChatGPT 账号登录；未登录时直接阻断开启并提示先在本机 `ChatGPT.app` 完成登录。
      3. *全面接管挂载态检测（即时收编引导）*：检测当前是否已有裸开的私有 `stdio` `ChatGPT.app` 进程；若命中，在 `/admin` 配置界面当场提示“运行环境就绪，但当前桌面 `ChatGPT.app` 处于独立模式，需切换至共享守护模式以启用手机全面接管”，提供当场一键重启重挂按钮。
- **安全护栏**（`egm-design`）：`~/.codex/app-server-control` 目录校验 `0700`/Socket `0600`；`/admin` 提供“远程客户端允许的最高沙盒档位”（默认上限 `workspace-write`，防误触 `danger-full-access`），并在 `aggy lan` 免配对会话下禁止提权或提交 `acceptForSession`；Windows 因不支持 Unix Socket daemon 且本地明文 WS 存在浏览器 CSWSH 劫持风险，严禁开启无鉴权回环 WS。
- **可观测性**（`egm-codebase-details`）：`GET /gateway/status` 暴露 `engines.chatgpt` 详细握手状态码（`daemon_mode`、`codex_version`、`loaded_thread_count`、`pending_approvals_count`、`reason_code`）；所有 Codex RPC 携带 `(engine="chatgpt", rpc_id, method, thread_id, turn_id, duration_ms)` 写入 `logx.RingBuffer`。

---

## Goals vs. Non-Goals

* **In-Scope Goals:**
  1. `/admin` 管理台新增引擎管理卡片与**强制运行条件预检门禁（Preflight Gate）**：配置或开启 `Antigravity` / `ChatGPT · Codex` 时实时校验客户端/二进制安装、版本协议能力、账号登录态与共享接管挂载态（不满足硬条件时当场拦截并提示缺失项）；支持独立启停单引擎或双引擎同开（强制校验至少开启 1 个引擎，存量 `v1.7.0` 升级默认保持仅开启 `Antigravity` 零打扰），双引擎同开时可指定默认进入引擎并即时热生效。
  2. macOS（及支持 `codex app-server daemon` 的 POSIX 环境）下通过同源二进制共享 daemon + `proxy --sock` 实现手机/网页端对桌面 `ChatGPT.app` Work/Codex 任务的全生命周期实时接管，并提供三态接管状态灯与私有 `stdio` 态防误伤一键重挂。
  3. 首发收敛 12 个核心 JSON-RPC 客户端方法（`initialize`、`model/list`、`account/read`、`account/rateLimits/read`、`thread/list`、`thread/loaded/list`、`thread/read`、`thread/resume`、`thread/start`、`thread/archive`、`turn/start`、`turn/steer`、`turn/interrupt`）与 3 类服务端审批/提问回包（`item/commandExecution/requestApproval`、`item/fileChange/requestApproval`、`item/tool/requestUserInput`，复用 `buildApprovalPreview` 高危命令与 Diff 风险分级）。
  4. `web/` 内嵌零构建链的 ChatGPT · Codex 响应式工作台（`/chatgpt`），桌面端与移动端均去掉 `AnGe-Gravity` 品牌文字与页签栏，统一在左上角标题位置采用**平台标题下拉框**切换 `Antigravity` 与 `ChatGPT · Codex`（含运行态指示与后台待审批数字角标）；`/admin` 采用左右 `1:1` 对称极简 `2×2` 四卡片布局（左上「接入平台」、左下「网络地址」、右上「扫码配对」、右下「已配对设备」）。
  5. 打通扫码配对、公网 E2EE、漫游草稿、200MB 附件上传、宿主机文件预览/Git、防休眠 `power.Guard`、全渠道推送通知、`cx_<threadId>` 跨引擎通知深链以及 `aggy hub` 多机引擎能力握手。

* **Out-of-Scope Non-Goals:**
  1. **不接入纯云端 `chatgpt.com` 日常网页闲聊会话**（界面显式标注 `ChatGPT · Codex（本地项目任务）` 并做空状态自解释）。
  2. **不重构 `internal/proxy` 内部 Antigravity ConnectRPC 协议栈**，也不编写将 Codex 伪装成 `exa.language_server_pb.*` 的仿真层。
  3. **首发不封装 Codex 低频外围管理 RPC**：包括 MCP Server 增删/OAuth 编排、Skills/Plugins 市场管理、Realtime 实时语音流、云端远程容器编排、多账号自动无感切号（`AutoSwitchRuntime`）及可视化分支回滚树。
  4. **不修改 iOS Swift / Android Kotlin 原生客户端源码**（首发通过 `cx_<threadId>` 复用现有 WebView 容器与推送通道；Codex 专属细粒度 iOS 灵动岛步数定制留作后续可选迭代）。
  5. **不在 Windows 上开启无强鉴权的回环 WebSocket 共享桌面模式**（Windows 仅支持网关独立托管 `codex app-server` CLI `stdio` 模式或置灰提示）。

---

## Alternatives Weighed

1. **将 `internal/proxy`（114 个文件）重构为统一 `EngineProvider` 抽象接口**：Rejected — 过度泛化高风险方案。两套引擎在前端是显式切换独立工作台而非混排同一前端 Bundle，平级新增 `internal/codex` + 顶层薄路由分流可规避 70% 以上代码改动与回归风险。
2. **将 Codex 协议翻译伪装成 Antigravity `LanguageServerService` ConnectRPC 以直接复用上游 Jetbox `main.js`**：Rejected — 当用户仅配置启用 `ChatGPT` 且本机未安装/未运行 Antigravity 时，根本无法从上游获取闭源 `main.js` 静态资源，无法满足单 `ChatGPT` 独立运行要求。
3. **网关直读 `~/.codex/*.sqlite` 并与 `codex app-server` 内存态做双源合并**：Rejected — 共享 `codex app-server daemon` 本身即是 SQLite 与 rollout 的官方读写引擎；双源读取会引入 Schema 升级漂移、WAL 未提交帧延迟与复杂的去重墓碑逻辑，仅以 daemon JSON-RPC 作为唯一真源最稳健。
4. **使用同源 Cookie 在根路径 `/` 动态切换返回两套引擎的 HTML**：Rejected — 公网 E2EE 中继模式下 `sw.js` 会剥离所有 `Cookie` 头导致切换失效，且同浏览器多标签页共享 Cookie 会导致刷新串台；采用 `/desktop` 与 `/chatgpt` 显式路径隔离最干净。
5. **在 `/` 外层套常驻 Host Shell 并用 `<iframe>` 同时嵌套保活两套前端**：Rejected as MVP baseline — `<iframe>` 嵌套闭源 Jetbox 前端需要额外桥接 `window.webkit.messageHandlers.agyNative`、安全区 CSS 变量、推送 `postMessage` 与键盘弹起视口高度，且移动端双 DOM 内存翻倍；显式路径切换 + 左上角平台标题下拉框组件更稳妥。
6. **Go 网关直接 `net.Dial("unix", "app-server-control.sock")` 裸发 JSON-RPC**：Rejected — 该控制套接字包含私有控制帧，官方 `codex app-server proxy --sock` 子进程桥专为解耦内部握手而设，直接复用官方 `proxy` 可避免小版本协议破损。
7. **接入纯云端 `chatgpt.com` 日常网页问答**：Rejected by author — 用户明确仅需 `Work / Codex` 模式，且 `ChatGPT.app` 未对纯云端网页会话暴露任何本地接口。

---

## Key Decisions & Staging for Next Steps

正式技术设计与实施拆分为 4 个渐进可验收阶段：

1. **阶段一：多引擎配置状态机、前置运行条件预检器与生命周期解耦**
   - 实现 `Antigravity` 与 `ChatGPT · Codex` 的本机运行条件预检器（`GET/POST /api/v1/admin/engines/preflight`，并在 `POST /api/v1/admin/config` 启用引擎时强制复验安装包/CLI、协议能力、登录态与接管状态）；
   - 扩展 `AdminConsoleConfig`（`*bool` 零破坏迁移，默认仅启用 `antigravity`，强制非空校验与 `defaultEngine` 自动回退）；
   - 解耦 `main.go` 启动管线、`GET /readyz`、`GET /gateway/status`、`/gateway/events` `beat` 与 `power.Guard` 多引擎引用计数，确保单开 `chatgpt` 时零 Antigravity 后台轮询且探针绿灯。
2. **阶段二：`internal/codex` 共享 Daemon 监管、版本哨兵与 JSON-RPC 核心桥**
   - 实现同源二进制寻址、`codex app-server daemon` 拉起、`launchctl setenv/unsetenv` 对称管理、私有 `stdio` 孤岛态进程树探测与一键重挂、`CodexBundleSentinel` Sparkle 升级平滑轮转；
   - 实现 `proxy --sock` 非阻塞 JSON-RPC 客户端、活跃 Turn 内存快照、审批 CAS 幂等表（复用 `buildApprovalPreview`）、30fps 流式节流及 `Notifier` 推送对接。
3. **阶段三：自托管 `/chatgpt` Web 工作台、左上角平台标题下拉框与 `/admin` 对称 `2×2` 四卡片**
   - 在 `web/` 实现零构建依赖的 `/chatgpt` 工作台（静态资源 `/_chatgpt/assets/*` 同步注册 Auth / E2EE / `sw.js` 白名单，漫游草稿对接 `conv:cx_<threadId>`，附件对接 `/api/v1/attachments`）；
   - 桌面端与移动端工作台均去掉 `AnGe-Gravity` 品牌文字与页签栏，在 `/chatgpt` 与 `/gateway/desktop-bundle.js` 左上角标题位置对称实现**平台标题下拉框**（切换 `Antigravity` 与 `ChatGPT · Codex` 并展示后台待审批角标）及 `window.__agyOpenCascade("cx_...")` / `GET /c/cx_...` 跨引擎通知深链；`/admin` 落地左右 `1:1` 对称极简 `2×2` 四卡片布局（左上「接入平台」、左下「网络地址」、右上「扫码配对」、右下「已配对设备」，遵循 Google Stitch v2 定稿）。
4. **阶段四：Cockpit 配额视图扩展与 `aggy hub` 异构节点能力握手**
   - 将 Codex `account/read` 与 `account/rateLimits/read` 接入配额看板；在 `Hub` 注册协议中增加 `enabledEngines` 能力声明与 `cx_` 前缀分流探测。
