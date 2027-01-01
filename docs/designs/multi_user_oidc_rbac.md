# AnGe-Gravity 多用户账号、单 OIDC 与双平台权限设计文档

*   **Author:** AnGe
*   **Status:** Proposed
*   **Date:** 2026-12-31

--------------------------------------------------------------------------------

## Overview

本设计规划 **AnGe-Gravity `v2.0.0`** 的认证、会话与权限重构：彻底废除现有的二维码配对（`aggy pair`）、`relay_v1` E2EE 中继、`localhost` / `TrustLAN` 免密直通以及割裂的 `/admin` 独立密码体系，建立统一的多用户账号与服务端可吊销会话架构。

安装启动后，打开任意 Web 入口（`/`、`/desktop`、`/chatgpt`、`/admin`）即引导设置内置管理员 `admin` 密码；初始化完成后，Web、iOS 与 Android 客户端统一复用同一套 Web 登录页，通过账号密码或管理员配置的单个标准 OIDC 提供方完成多端登录。管理员可在后台创建与管理普通用户，聚焦 **Antigravity** 与 **ChatGPT · Codex** 两个工作台平台，精细授予平台访问权、项目范围、新建项目权限以及两平台各自的原生执行/本地权限上限。

## The Problem

当前 `v1.9.x` 认证架构围绕单人单机扫码配对演进，已暴露出四类结构性痛点：

1. **交互落后且维护三套割裂入口**：移动端和异地浏览器必须先在电脑终端或 `/admin` 生成 5 分钟一次性二维码/配对码（[pairing.go](../../internal/auth/pairing.go)）完成设备配对；同时工作台（`auth_store.json` + `agy_dt`）、配置台（`admin_console.json` + `mgy_admin_sess`）与本机/局域网免密（`admin-local` / `lan-*`）三套身份机制并存，安全边界混乱。
2. **无法支撑多用户协作与按需授权**：除针对局域网访客（`lan-*`）的少量硬编码限制外，所有已配对终端均等同于宿主机完整所有者，无法向协作者仅开放特定平台（例如只用 Codex 或只用 Antigravity）、指定代码项目，或限制其是否可新建项目。
3. **两平台原生执行权限缺乏用户级封顶**：Antigravity 的「本地权限」（`请求审查` / `自动` / `极速`）依赖宿主机共享全局配置（`~/.gemini/config/config.json`），ChatGPT · Codex 的「执行权限」（`只读分析` / `读写工作区` / `完全访问`）由前端传参决定。若管理员本机开启了「极速」或「完全访问」，普通协作者接入后要么直接继承高危执行权，要么修改宿主机全局设置反过来影响管理员。
4. **单租户广播与中继历史包袱**：项目/会话缓存、`/gateway/events`、`/gateway/codex/ws` 及 APNs/WebPush/Android 推送均按单用户全局广播，未做调用方权限过滤；同时 `relay_v1` E2EE 中继强耦合在扫码配对公钥钉扎与 Service Worker 拦截层上，无法兼容标准外部 OIDC 浏览器重定向流程。

本方案通过收敛单一用户会话层、引入标准单 OIDC 接入、在网关入口挂载统一声明式策略闸门（Policy Gate）并下线扫码与 `relay_v1` 历史包袱，一次性解决上述问题。

## Goals

*   **单一认证与会话体系**：彻底移除扫码配对（`/api/v1/auth/pair`、`aggy pair`、`agy://pair`、`auth_store.json`）、`relay_v1`（`/api/v1/e2ee/*`、`MGY_FORCE_E2EE`）、`localhost` 免密与 `TrustLAN`（`aggy lan`），统一为服务端可吊销会话（`agy_sess` `HttpOnly` Cookie + 活跃 WS/SSE 连接注销表），保留 Hub 节点间认证（`X-Mgy-Hub-Token`）与本机 Loopback `admin_token` 运维通道。
*   **开箱即初始化 `admin`**：首次安装（尚未初始化用户库）时，无论来自本机、局域网还是反向代理，访问任意页面均直接呈现「初始化管理员 `admin` 密码」界面，无需额外 `setup_token`，提交成功后立即登录进入工作台或管理台。
*   **多端统一登录与并发会话管理**：Web、iOS（`WKWebView`）与 Android（`WebView`）统一复用同一套 Web 初始化/登录/等待页，支持同一账号多终端同时在线、个人查看与踢出自己的活跃会话、管理员强制踢下线或禁用账号并立即中断其活跃长连接（HTTP + WS/SSE）。
*   **单个标准 OIDC 接入与零权限防接管建号**：管理员可配置一个标准 OIDC 提供方（基于 `coreos/go-oidc/v3` + `golang.org/x/oauth2`，Code + PKCE `S256` + `state` + `nonce`，`client_secret` 本地 AES-256-GCM 加密封存并支持管理员「小眼睛」按需解密查看/复制）；外部 OIDC 账号按 `(issuer, sub)` 匹配，首次登录若无重名/重邮箱冲突则自动创建**零权限账号**并停留在“等待管理员分配权限”页，存在冲突时拒绝静默合并并给出明确指引；移动端通过系统浏览器（`ASWebAuthenticationSession` / Chrome Custom Tabs）+ PKCE 一次性交换码安全回传至 WebView。
*   **聚焦双平台的细粒度授权与强制封顶**：管理员可新建、编辑、启停和重置普通用户密码，按用户维度配置：
    1. 平台权限：`antigravity`、`chatgpt` 独立开关；
    2. 项目权限：`none`（无项目）/ `selected`（跨引擎规范键 `node:<id>|root:<realPath>` 指定项目白名单）/ `all`（全部项目）；`none` 与 `selected` 模式默认隔离无项目会话（`outside-of-project` / `projectlessThreadIds`）；
    3. 新建项目权限：`can_create_project`；在 `selected` 模式下收紧为仅允许在管理员预设的 `allowed_project_roots` 内新建空白子目录或克隆仓库（禁止绑定宿主机已有任意目录或修改 `rootPaths[]`），新建项目自动加入创建人项目白名单；
    4. 原生执行/本地权限上限：Antigravity（`strict` < `auto` < `turbo`）与 ChatGPT · Codex（`read-only` < `workspace-write` < `danger-full-access`），后端强制封顶（禁止普通用户修改宿主机全局权限或继承高于其上限的宿主机全局档位，且禁止降级他人高权限活跃会话），前端将超限档位展示为带原因说明的锁定态。
*   **全链路数据、事件与推送隔离**：所有列表缓存、原始 ConnectRPC、WS `rpc-mux`、`/gateway/events`、`/gateway/codex/ws`、文件/Git/搜索接口、Hub 多节点聚合以及 APNs/FCM/WebPush/Android 后台通知均按调用方 `Principal` 执行严格权限过滤；所有宿主机全局管理路由（用户/OIDC/平台/网络/Hub/Cockpit/插件/MCP/自动化/Web 终端/更新/诊断日志）严格限定 `admin`。
*   **可观测的迁移与应急恢复**：`v1.9.x → v2.0.0` 升级自动迁移已有 `admin_console.json` 密码哈希为 `admin` 账号（保留 `.v1.bak`），退役的 `/api/v1/auth/pair` 返回 `410 Gone` 提示升级，自更新拦截跨主版本升级并要求显式确认；提供 `aggy reset-password`（支持运行中热更新与离线文件锁回退）与 `aggy oidc disable` 应急恢复命令。

## Non-Goals

*   **宿主机 OS 容器/系统用户级强隔离**：不创建多系统账号、Docker 容器或 chroot 沙箱运行多实例 Antigravity IDE 或 Codex 守护进程；本设计的隔离边界为网关与应用层 RBAC + 双平台原生沙箱/执行权限上限。
*   **多 OIDC 提供方 / LDAP / SAML / OIDC 组映射**：`v2.0.0` 仅支持配置单个标准 OIDC 提供方，不实现按 OIDC `groups` Claim 自动授予项目或管理员权限。
*   **复杂自定义角色树与多级租户**：仅区分内置超级管理员 `admin` 与普通用户 `user`，权限采用平铺结构直接挂在用户记录上。
*   **Hub 向子节点同步用户与权限库**：用户认证、会话管理与 RBAC 策略只在用户接入的入口网关/Hub 执行，子节点仅信任 `X-Mgy-Hub-Token`。
*   **`relay_v1` E2EE 加密中继支持**：随扫码配对同步彻底下线，不再为中继隧道维护登录密钥协商或 Service Worker 请求劫持。
*   **草稿库（`drafts.go`）底层多租户重写**：首期保持现有草稿数据结构，仅在读写入口按用户项目 ACL 过滤，避免改动 4395 行同步引擎引发高回归风险。
*   **开放自助注册与邮件找回密码**：普通用户仅由管理员创建或 OIDC 首次登录生成；密码遗忘由管理员后台重置，管理员遗忘通过本机 `aggy reset-password` 恢复。

## Open Questions

*   所有核心架构边界已在评审与第二章方案中收敛（无未决阻塞项）；若在审阅第二章时对「已有本地账号关联 OIDC 的双入口设计」或「移动端仅保留纯 URL 录入（无二维码）」有调整需求，可直接提出修改。

## Critical User Journeys (CUJs)

### CUJ 1: 首次安装与 `admin` 密码初始化

*   **Given**: 用户在 macOS / Linux / Windows / VPS 上全新安装并启动 `aggy`（数据目录下无 `users.json` 且无旧 `admin_console.json` 密码哈希）。
*   **When**: 用户通过本机浏览器、局域网设备或反向代理公网域名打开任意入口（`/`、`/desktop`、`/chatgpt` 或 `/admin`），输入 8 位及以上管理员密码并确认提交（输入框配套「小眼睛」显隐与复制按钮）。
*   **Then**: 服务端以原子写锁创建内置 `admin` 用户、签发服务端持久化会话并写入 `HttpOnly` Cookie（`agy_sess`），自动跳转至默认工作台；此后任何重复调用初始化接口的请求均返回 `409 Conflict`。

### CUJ 2: Web、iOS 与 Android 多端统一登录与会话管理

*   **Given**: 网关已完成初始化，并在公网反代或局域网运行；用户在 iOS / Android App 的主机设置页输入或粘贴网关 URL（无扫码配对入口）保存主机。
*   **When**: 用户在 PC 浏览器、iOS App 和 Android App 上打开该网关，在完全一致的 Web 登录页输入账号密码（或点击 OIDC 登录）完成认证；随后用户在“个人设置 → 登录会话”中注销其中一个旧终端（或管理员禁用该用户）。
*   **Then**: 三个终端在登录期间独立保持会话且移动端正确通过 `/api/v1/auth/me` 完成 `gatewayIDVerified` 与后台推送/事件绑定；当某会话被注销或账号被禁用时，对应终端的 HTTP 请求立即返回 `401` 且其活跃 WebSocket 连接在秒级内被服务端主动关闭并回退登录页。

### CUJ 3: 管理员配置单 OIDC 提供方与外部用户零权限准入

*   **Given**: `admin` 已登录网关设置台，并拥有一个标准 OIDC 提供方（如 Authentik / Keycloak / Authelia / Logto）。
*   **When**: `admin` 在「OIDC 登录」页签复制自动生成的只读 Callback URL，填写 Issuer URL（点击自动发现填充端点）、Client ID 与 Client Secret（点击测试连通性验证通过后保存）；随后外部成员 Alice 首次点击「OIDC 登录」（Web 直接跳转，iOS/Android 经 `ASWebAuthenticationSession` / Custom Tabs + PKCE 交换码回传 WebView）。
*   **Then**: 网关验证 ID Token（`iss`、`aud`、`nonce`、签名）后检查本地无重名/重邮箱冲突，自动创建零权限账号 `alice` 并落盘 `(issuer, sub)` 绑定，登录进入“等待管理员分配权限”页（展示账号信息、一键复制发给管理员、重新检查权限与退出切换账号按钮）；若外部 OIDC 用户的 `username` 或 `email` 与现有本地账号冲突，则拒绝自动合并并提示联系管理员处理，防止账号接管。

### CUJ 4: 管理员按双平台精细授权限域

*   **Given**: `admin` 在「用户与权限」页签看到待分配权限的 OIDC 用户 `alice` 或新建的本地用户 `bob`。
*   **When**: `admin` 为 `alice` 启用账号，仅勾选 `Antigravity` 与 `ChatGPT · Codex`，项目权限设为「指定项目」并勾选 `~/Code/AppA`，关闭或开启「新建项目权限」（若开启则受限于管理员预设的 `allowed_project_roots`），并将 Antigravity 本地权限上限设为 `自动`、Codex 执行权限上限设为 `读写工作区`，保存配置。
*   **Then**: `alice` 刷新权限后进入工作台，只能看到 `AppA` 及其关联会话与实时事件，看不到其他项目、无项目会话、网关管理页签与宿主机全局控制项；在两个平台底部权限菜单中，高于上限的 `极速` 与 `完全访问` 显示为带“管理员上限”说明的锁定态，即使手工构造请求携带 `turbo` 或 `danger-full-access`，服务端也会在策略闸门强制拦截或封顶。

### CUJ 5: 受限用户在 `selected` 模式下安全新建项目

*   **Given**: 管理员已配置允许新建项目的根目录 `allowed_project_roots = ["/Users/dev/Workspaces"]`，并为 `bob` 开启了 `projects: selected` 与 `can_create_project = true`。
*   **When**: `bob` 在工作台新建项目目录 `/Users/dev/Workspaces/demo-api`（或克隆仓库到该目录下），随后尝试通过接口将宿主机私有目录 `/Users/dev/SecretRepo` 绑定为新项目或修改已有项目的 `rootPaths[]`。
*   **Then**: `demo-api` 创建成功并自动追加至 `bob` 的项目白名单，可立即在两个平台内正常发起会话；绑定宿主机已有目录与修改 `rootPaths[]` 的请求均被服务端返回 `403 Forbidden` 并记录审计日志。

### CUJ 6: `v1.9.x → v2.0.0` 平滑升级与 `admin` 忘密恢复

*   **Given**: 一台已配置过 `/admin` 密码的 `v1.9.x` 网关准备升级至 `v2.0.0`，且此前有旧版 v1.9.0 移动端 App 配对过。
*   **When**: 管理员在确认主版本破坏性升级提示后完成升级；旧版 App 仍尝试调用 `/api/v1/auth/pair`；后续管理员如遗忘 `admin` 密码，在宿主机终端执行 `aggy reset-password`。
*   **Then**: `v2.0.0` 首次启动自动把 `admin_console.json` 中的密码哈希无损迁移为 `admin` 用户（保留 `admin_console.json.v1.bak`），清空旧配对设备并要求所有端重新登录；旧版 App 收到 `410 Gone` 及明确升级提示；`aggy reset-password` 通过本机 Loopback `admin_token` RPC 实时更新运行中网关的 `admin` 密码并踢出全部旧会话（服务离线时自动回退文件锁安全写盘）。

## Technical Plan (Architecture)

### 1. 总体请求管线与分层架构

网关采用单一认证层 + 单一声明式策略闸门（Policy Gate）架构，所有外部 HTTP、ConnectRPC、WebSocket（含 `rpc-mux` 内部多路复用帧）与 Hub 聚合请求均通过同一套 `Principal` 上下文判定权限，彻底消除此前 `/admin`、工作台、本机免密与 E2EE 中继多轨并存的缝隙。

```mermaid
flowchart TD
    Req["Web / iOS / Android 请求 (HTTPS / LAN)"] --> Sec["SecurityHeadersMiddleware"]
    Sec --> LocalBridge["Codex Local Daemon WS Bridge (仅直连 Loopback + 64-hex Key)"]
    LocalBridge --> Auth["AuthMiddleware (agy_sess Cookie / ws-ticket / Hub Token / Loopback CLI Token)"]
    Auth --> BodyLim["MaxBytesMiddlewareFunc"]
    BodyLim --> Gate["PolicyGateMiddleware (平台 + 项目 ACL + 执行权限封顶 + Admin-Only)"]
    Gate --> HubWrap["Hub.WrapHandler (多节点聚合与逐条权限过滤)"]
    HubWrap --> Mux["rootMux"]
    Mux --> AuthAPI["/api/v1/auth/* & /api/v1/admin/*"]
    Mux --> Proxy["Antigravity Proxy (HTTP + ConnectRPC + rpc-mux + Events)"]
    Mux --> Codex["ChatGPT · Codex Handler (REST + WS + Projects)"]
    Proxy -.->|"muxOpen 帧复用 Principal + 实时重验会话"| Gate
```

*   **移除旧外层包裹**：彻底下线 `e2ee.RelayGuardMiddlewareWithOptions`、`/api/v1/e2ee/*` 与 `web/js/e2ee.js` 中继拦截层；移除 `AuthMiddleware` 中对 `localhost`（`admin-local`）与 `TrustLAN`（`lan-*`）的隐式放行以及 `AUTH_DISABLED` 后门。
*   **保留两类非用户机器通道**：
    1. **Hub 节点间认证**：继续使用 `X-Mgy-Hub-Token`（`hub-node:*` 仅限 `POST /api/v1/hub/internal/event`，`hub-controller:*` 仅由已通过 Hub 入口 RBAC 校验的转发请求携带）。
    2. **本机运维 CLI 通道**：继续使用 `~/.agy/admin_token`（`0600`），且严格限定仅接受非反代 Loopback 请求（`!IsProxiedRequest && IsLoopbackAddr`）用于 `/api/v1/internal/cli/*`（`aggy reset-password`、`aggy oidc disable`、`aggy hub`/`node` 本地管理），严禁浏览器 Cookie 使用。

### 2. 数据模型与持久化存储（`~/.agy/` 原子 JSON）

延续现有高可靠原子写盘模式（`0600` 临时文件 + `os.Rename` + SHA-256 并发冲突保护与读写锁分离防抖队列），将低频身份/权限配置与高频会话活跃时间拆分为两份独立文件，避免高并发请求抢锁：

#### A. 用户、权限与单 OIDC 配置（`~/.agy/users.json`，权限 `0600`）

```json
{
  "schema_version": 2,
  "allowed_project_roots": ["/workspace/Code"],
  "oidc": {
    "enabled": false,
    "display_name": "SSO 登录",
    "issuer_url": "https://auth.example.com/application/o/ange-gravity/",
    "client_id": "ange-gravity-web",
    "client_secret_sealed": "<base64url(AES-256-GCM nonce||ciphertext)>",
    "client_secret_mask": "sk_••••9f2a",
    "scopes": ["openid", "profile", "email"],
    "allow_private_discovery": false,
    "updated_at": "2026-12-31T01:45:00+08:00"
  },
  "users": [
    {
      "id": "usr_admin",
      "username": "admin",
      "display_name": "Administrator",
      "email": "",
      "role": "admin",
      "enabled": true,
      "password_kdf": "pbkdf2-sha256-120k",
      "password_salt": "<hex>",
      "password_hash": "<hex>",
      "password_version": 1,
      "oidc_binding": null,
      "permissions": {
        "platforms": { "antigravity": true, "chatgpt": true },
        "project_mode": "all",
        "project_keys": [],
        "can_create_project": true,
        "antigravity_max_permission": "turbo",
        "codex_max_sandbox": "danger-full-access"
      },
      "acl_version": 1,
      "created_at": "2026-12-31T01:45:00+08:00",
      "updated_at": "2026-12-31T01:45:00+08:00",
      "last_login_at": "2026-12-31T01:45:00+08:00"
    }
  ]
}
```

*   **密钥本地封存（OIDC `client_secret`）**：首次保存 OIDC 密钥时生成主机本地 32 字节封存密钥 `~/.agy/secret_seal.key`（权限 `0600`，不随配置导出流转），复用现有 AES-256-GCM 原语（从 [crypto.go](../../internal/e2ee/crypto.go) 抽离至 `internal/auth/seal.go`，绑定 AAD `"oidc:client_secret"`）加密落盘。配置查询接口仅返回脱敏前后缀 `client_secret_mask`；编辑时留空保持原密文不变；管理员点击「小眼睛」时调用 `POST /api/v1/admin/oidc/reveal-secret`（仅限 Web 管理员会话，响应带 `Cache-Control: no-store` 并写入审计日志）解密返回明文与一键复制。
*   **规范化跨平台项目键（Canonical Project Key）**：
    *   本地目录工作区：`node:<nodeId>|root:<canonicalRealPath>`（单机模式 `nodeId = "local"`，经 `filepath.Clean` + `filepath.EvalSymlinks` 归一化，macOS/Windows 兼容大小写折叠）。管理员勾选一次项目目录即同时覆盖 Antigravity 与 ChatGPT · Codex 两平台，不受项目重命名或重启影响。
    *   远程工作区（SSH / WSL URI）：`node:<nodeId>|remote:<normalizedURI>`。
    *   无独立根路径的虚拟 Antigravity 项目：`node:<nodeId>|agy:<projectId>`。
*   **密码哈希与平滑兼容**：继续兼容从 `v1.9.x` `admin_console.json` 迁移的 PBKDF2-HMAC-SHA256（120,000 次迭代，改用 Go 1.26 标准库 `crypto/pbkdf2`），新设与修改密码统一要求至少 8 个字符并递增 `password_version`。
*   **网关基础配置解耦**：原有 `admin_console.json` 中的非认证字段（`public_url`、`lan_host`、`ddns_host`、`antigravityEnabled`、`chatgptEnabled`、`defaultEngine`、`codexBinPath`）保留在 `gateway_config.json`（启动迁移时生成并保留 `admin_console.json.v1.bak`）。

#### B. 服务端可吊销会话与活跃连接注销表（`~/.agy/sessions.json`，权限 `0600`）

*   **数据结构**：每条会话包含 `session_id`、`user_id`、`token_hash`（加盐 SHA-256 `s256:<hex>`）、`client_type`（`web` / `ios` / `android`）、`client_name`（基于 UA / 原生标识提取）、`created_at`、`expires_at`（默认 30 天滑动续期）、`last_seen_at`、`last_seen_ip`。
*   **写盘防抖**：复用 [store.go](../../internal/auth/store.go) 的单后台 `lastSeenWorker` 通道 + 30 秒内存去抖 + 60 秒落盘节流 + `saveMu`/`saveSeq` 原子写盘。
*   **活跃连接实时中断（`ActiveConnRegistry`）**：所有长连接（`/gateway/rpc-mux`、`/gateway/events`、`/gateway/codex/ws`、`/gateway/cascade/stream`、`/connect-websocket`、`/voice/ws`）在升级成功后向 `ActiveConnRegistry` 注册 `(user_id, session_id) -> cancelFunc`。当发生以下任一事件时，立即同步吊销对应会话并触发 `cancelFunc()` 强制断开连接：
    1. 用户退出登录或注销单个会话；
    2. 管理员禁用/删除用户、强制踢下线或重置该用户密码；
    3. 用户自己修改密码（除当前会话外全部注销）；
    4. 管理员收紧该用户的平台/项目/执行权限上限（递增 `acl_version` 并触发受影响长连接重连与权限重算）。

#### C. 个人状态按用户分区

将原先单租户共享的个人偏好迁至 `~/.agy/users/<user_id>/` 目录（升级时将现有根目录文件迁移归属到 `usr_admin`）：
*   `ui_prefs.json`（全局圆角等外观偏好）与 `ui_preferences.json`（主题、语言、发送快捷键、任务保留时长）；
*   `conversation_order.json`（会话排序偏好）；
*   `codex_task_reads.json`（Codex 已读标记）；
*   `notification_prefs.json`（个人提醒开关与免打扰偏好）；
*   `hub_filter.json`（Hub 视图筛选偏好，从全局迁移为按用户隔离）。

`drafts.go`（4395 行）首期保持底层文件格式不变，仅在读写入口按调用方项目 ACL 过滤。

### 3. 认证 API、单 OIDC 流程与移动端回调协议

#### A. 统一 API 契约

| 路由 | 鉴权 | 职责与安全约束 |
| :--- | :--- | :--- |
| `GET /api/v1/auth/status` | 公开 | 返回 `{initialized, authenticated, oidc_enabled, oidc_display_name, version, auth_mode: "accounts_v2", min_client_version: "2.0.0"}`（绝不泄露用户列表或内部路径） |
| `POST /api/v1/auth/setup` | 公开（仅未初始化） | 接收 `{password, confirm_password}`（>=8 字符），原子创建 `usr_admin`，写入 `agy_sess` Cookie；若已初始化直接返回 `409 Conflict`；带 IP 限流 |
| `POST /api/v1/auth/login` | 公开 | 接收 `{username, password, client_type?, client_name?}`，校验账号启用状态与密码，签发服务端会话并设置 `HttpOnly; SameSite=Lax; Path=/; Secure(HTTPS)` Cookie `agy_sess`；实行 `(IP)` + `(IP, username)` 双维 LRU 限流 |
| `GET /api/v1/auth/oidc/start` | 公开（`mode=bind` 需已登录） | 生成加密 `state` + `nonce` + IdP 侧 PKCE `S256`；支持 `?client=web\|mobile&code_challenge=<mobile_pkce>&mode=login\|bind`，302 跳转至 OIDC Authorization Endpoint |
| `GET /api/v1/auth/oidc/callback` | 公开（验 `state`） | 由网关调用 `coreos/go-oidc/v3` 换取并校验 ID Token（`iss`/`aud`/`exp`/`nonce`/JWKS 签名）→ 执行绑定/冲突检测/零权限建号逻辑；Web 端直接种 `agy_sess` 跳转 `/`；移动端签发 60 秒一次性交换码（绑定 `mobile_pkce`）302 跳转 `agy://auth/callback?code=...&state=...` |
| `POST /api/v1/auth/mobile-exchange` | 公开（验一次性码 + PKCE） | 移动端 WebView 内调用，提交 `{code, code_verifier}`，校验通过后签发会话并在 WebView Cookie Jar 种下 `agy_sess` |
| `GET /api/v1/auth/me` | 已登录任意用户 | 返回当前用户信息、`role`、`effective_permissions`（已与宿主机启用引擎取交集）、`has_any_access`、`gateway_id`、`gateway_name`、`oidc_bound`；移动端用此接口完成 `gatewayIDVerified` 校验 |
| `POST /api/v1/auth/logout` | 已登录任意用户 | 吊销当前会话、中断关联 WS、清理推送 Token 绑定并清除 `agy_sess` Cookie（带 CSRF 校验） |
| `POST /api/v1/auth/password` | 已登录任意用户 | 修改本人密码（验证旧密码，OIDC 纯账号可设置本地密码），注销本人其他会话 |
| `GET /api/v1/auth/sessions`<br>`DELETE /api/v1/auth/sessions/{id}` | 已登录任意用户 | 查看与注销本人各终端活跃会话 |
| `POST /api/v1/auth/ws-ticket` | 已登录任意用户 | 复用 [ws_ticket.go](../../internal/auth/ws_ticket.go) 签发 30 秒一次性票据，绑定 `(user_id, session_id)` |
| `POST /api/v1/auth/pair`<br>`POST /api/v1/e2ee/pair`<br>`POST /api/v1/auth/session` | 公开 | 固定返回 `410 Gone`：`{"code":"pairing_retired","upgrade_required":true,"min_client_version":"2.0.0"}` |
| `GET/POST /api/v1/admin/users`<br>`PATCH/DELETE /api/v1/admin/users/{id}`<br>`POST /api/v1/admin/users/{id}/{reset-password,unbind-oidc}`<br>`DELETE /api/v1/admin/users/{id}/sessions` | 仅 `admin` | 完整用户生命周期、权限配置、强制重置密码、解绑 OIDC、一键踢下线（保护规则：禁止禁用/删除内置 `usr_admin`） |
| `GET/PUT /api/v1/admin/oidc`<br>`POST /api/v1/admin/oidc/{test,reveal-secret}` | 仅 `admin` | 单 OIDC 提供方配置、自动发现探测与连接测试、带审计日志与 `no-store` 的密钥明文查看 |
| `GET /api/v1/admin/projects/assignable` | 仅 `admin` | 聚合本机及 Hub 节点上的 Antigravity 与 Codex 项目列表，返回规范化 `project_key`、显示名、短路径与所属节点/平台 |
| `POST /api/v1/internal/cli/{reset-password,oidc-disable}` | 仅非反代 Loopback + `admin_token` | 供 `aggy` 本机运维 CLI 热更新运行中网关，绕过 `savedConfigHash` 并发冲突 |

#### B. OIDC 账号匹配、冲突拦截与已有账号关联逻辑

1. **ID Token 校验**：使用 `coreos/go-oidc/v3` 校验 `iss`、`aud`、`exp`、`nonce` 及 JWKS 签名；提取 `sub`、规范化后的候选 `username`（优先 `preferred_username`，回退 `email` 前缀或 `oidc_<短哈希>`）与 `email`（仅在 `email_verified == true` 时视为已验证邮箱参与冲突检测）。
2. **绑定模式（`mode=bind`，已登录用户主动发起）**：验证 `(issuer, sub)` 未被其他用户占用后，直接绑定到当前已登录用户（包括 `admin`）；若已被占用返回明确错误。
3. **登录模式（`mode=login`）**：
   *   **命中已有绑定**：查找 `oidc_binding.issuer == issuer && oidc_binding.sub == sub` 的用户 → 检查 `enabled == true` 后直接签发会话。
   *   **检测重名/重邮箱冲突（严禁静默合并）**：若无 `(issuer, sub)` 绑定，检查候选 `username` 或 `email` 是否与任意已有用户的 `username`/`email` 重复 → 若命中冲突，**拒绝登录并重定向至错误提示页**（说明存在同名/同邮箱账号，请联系管理员排查或在已登录账号内手动关联 OIDC），绝不自动合并到 `admin` 或他人本地账号。
   *   **自动创建零权限新账号**：无冲突且当前处于零权限待分配状态的自动建号用户数未达上限（默认上限 50 防开放 IdP 灌库）时，创建 `role = "user"`、`enabled = true`、`platforms = {antigravity: false, chatgpt: false}`、`project_mode = "none"`、`can_create_project = false`、`antigravity_max_permission = "strict"`、`codex_max_sandbox = "read-only"` 的新账号并保存 `(issuer, sub)` 绑定，登录进入“等待管理员分配权限”页。
4. **更换 Issuer 防护**：当 `admin` 修改 OIDC `issuer_url` 时，系统明确提示并失效旧 `issuer` 的 `oidc_binding`（匹配逻辑本身按 `(issuer, sub)` 严格双键校验，天然杜绝跨 IdP `sub` 碰撞）。
5. **SSRF 防护**：Discovery 与 JWKS 请求默认禁止访问回环与云元数据网段（`127.0.0.0/8`、`::1`、`169.254.169.254`）；若用户内网自建 Authentik/Keycloak 位于私网 IP，提供显式开关 `allow_private_discovery`（仍永久阻断 `169.254.169.254` 元数据地址）。

#### C. 移动端（iOS / Android）Web 登录页复用与 OIDC 原生桥接时序

```mermaid
sequenceDiagram
    participant WV as "iOS/Android WebView (复用 Web 登录页)"
    participant App as "原生壳 (Swift / Kotlin)"
    participant SysB as "ASWebAuthenticationSession / Custom Tabs"
    participant GW as "AnGe-Gravity Gateway"
    participant IdP as "外部 OIDC IdP"

    WV->>App: JS Bridge postMessage({type: "startOidcLogin", origin})
    App->>App: 生成随机 32B PKCE code_verifier & code_challenge (S256)
    App->>SysB: 打开 <origin>/api/v1/auth/oidc/start?client=mobile&code_challenge=...
    SysB->>GW: GET /api/v1/auth/oidc/start
    GW-->>SysB: 302 跳转 IdP 授权页 (带 IdP PKCE + state + nonce)
    SysB->>IdP: 用户完成 SSO / Passkey / MFA 登录
    IdP-->>SysB: 302 回调 <origin>/api/v1/auth/oidc/callback?code=...&state=...
    SysB->>GW: 网关校验 ID Token + 建号/匹配
    GW-->>SysB: 302 跳转 agy://auth/callback?code=<60s一次性码>
    SysB-->>App: 系统回调捕获 agy://auth/callback?code=...
    App->>WV: 调用 JS window.__agyCompleteMobileOidc(code, code_verifier)
    WV->>GW: POST /api/v1/auth/mobile-exchange {code, code_verifier}
    GW-->>WV: 200 OK + Set-Cookie: agy_sess (HttpOnly)
    WV->>GW: GET /api/v1/auth/me (同步 gatewayIDVerified 并进入工作台/等待页)
```

### 4. 统一策略闸门（Policy Gate）与双平台权限封顶

在 `Proxy.ServeHTTP`、`HandleRPCMux`（每帧内部派发前重验 `sessions` 与 `acl_version`）与 `codex.Handler.ServeHTTP` 之前建立统一的声明式策略模块 `internal/auth/rbac.go` + `internal/proxy/policy_gate.go`：

#### A. 默认拒绝（Default-Deny）与路由分级

*   **Admin-Only 路由（非 `admin` 统一返回 `403 Forbidden`）**：
    *   `/api/v1/admin/*`、`/gateway/hub/*`（除个人视图筛选外）、`/api/v1/hub/*`（除节点事件 Token 外）；
    *   `/api/v1/cockpit/*`、`/gateway/account/gemini-api-key`、`/gateway/rescan`、`/gateway/upstream/launch`、`/gateway/codex/takeover`；
    *   `/gateway/self/*`、`/gateway/desktop/*`、`/gateway/diagnostics/logs`、`/gateway/file-limits`、`/api/v1/audit/cache-miss`；
    *   `/gateway/terminal*`（宿主机 PTY 终端）、`/gateway/permissions`（宿主机全局权限写）、`PATCH /gateway/codex/settings`（写 `~/.codex/config.toml` & `AGENTS.md`）；
    *   `/gateway/plugins*`、`/gateway/marketplace/*`、`/gateway/mcp/*`、`/gateway/oauth/callback-forward`、`/gateway/sidecar-ui/*`、`/gateway/automations*`、`/gateway/remotes*`、`/gateway/environments`、`/gateway/remote-agents`、`/gateway/remote-plugins`、`/gateway/browser/*`、`/gateway/subagent/browser*`、`/gateway/memories`、`/gateway/ai-assist/{prefs,logs,activity-summary}`、`/gateway/codex/{plugins*,automations*}`；
    *   项目破坏性/路径变更：`POST /gateway/projects/{update,delete,archive,trust,alias}`、`POST /gateway/codex/projects/{update,delete}`。
*   **Antigravity 原始 ConnectRPC 与 `rpc-mux` 白名单**：
    *   普通用户仅放行明确声明的白名单方法（如 `GetAllCascadeTrajectories`、`ReadProjects`、`GetCascadeTrajectory`、`StartCascade`、`SendUserCascadeMessage`、`CancelCascadeInvocation`、`ForceStopCascadeTree`、`DeleteCascadeTrajectory`、`DeleteAgentMessage`、`SearchConversations`、`UpdateConversationAnnotations`、`GetAuthStatus`、`GetCascadeNuxes` 等），其余未登记方法（如 `UpdatePermissionSettings`、`WriteProjects`、`DeleteProject`、`StreamTerminalOutput`）一律拒绝；
    *   普通用户调用受保护写 RPC 或过滤型读 RPC 时，若 `Content-Type` 为不透明二进制 `application/proto` / `application/connect+proto` 则拒绝并返回引导错误，要求走语言服务器原生支持的 Connect JSON（避免绕过 JSON 校验/改写）。

#### B. Antigravity 本地权限上限封顶（解决宿主机共享 `config.json` 矛盾）

复用 [phase3_permissions_memories.go](../../internal/proxy/phase3_permissions_memories.go) 的 `permissionPresetRank`（明确排序：`strict(1) < default(2) < auto(3) < turbo(4)`）：

1. **宿主机全局配置隔离**：普通用户禁止写 `/gateway/permissions` 与 `UpdatePermissionSettings`；读取 `/gateway/permissions` 时，返回按 `min(globalPreset, user.antigravity_max_permission)` 封顶后的只读视图，并附带 `userMaxMode` 字段供前端渲染锁定态。
2. **会话级强制封顶与防降级他人会话**：
   *   `StartCascade` / `POST /gateway/cascade/new`：服务端无条件将新建会话的 `ConversationAnnotations.permissionPreset` 显式写入 `min(requestedOrGlobal, user.antigravity_max_permission)`，切断其继承宿主机全局 `turbo` 的路径。
   *   `SendUserCascadeMessage` / `POST /gateway/cascade/permissions` / `UpdateConversationAnnotations` / `HandleCascadeInteraction`：先校验目标会话所属项目在用户 ACL 内；再检查该会话当前实际 `permissionPreset`：
       *   若请求切换的档位高于用户上限 → 返回 `403 permission_ceiling_exceeded`；
       *   若该会话当前已处于高于用户上限的档位（例如管理员用 `turbo` 开的会话）→ 返回 `403 session_exceeds_user_ceiling`，绝不悄悄把管理员活跃会话降级，也不允许普通用户借用 `turbo` 执行；
       *   若会话尚未写显式覆写（`UNSPECIFIED`，意味着会继承宿主机全局）且宿主机全局高于用户上限 → 在转发消息前同步写入会话级覆写为 `user.antigravity_max_permission`，确认成功后再转发消息（失败则 fail-closed 拒绝发送）。

#### C. ChatGPT · Codex 执行权限上限封顶

复用并升级 [supervisor.go](../../internal/codex/supervisor.go) 的 `clampSandboxMode` / `normalizeApprovalPolicy` 与 [handler.go](../../internal/codex/handler.go) 的拦截位点（排序：`read-only(1) < workspace-write(2) < danger-full-access(3)`）：

1. `POST /gateway/codex/threads`（`StartThread`）与 `POST /gateway/codex/threads/{id}/turns`（`StartTurn`）：
   *   校验目标 `cwd` / 所属项目命中用户规范化项目白名单；`projects: selected`/`none` 拒绝无项目（空 `cwd` / `projectless`）新建。
   *   若请求 `sandboxMode` 超过 `user.codex_max_sandbox` → 返回 `403 sandbox_policy_rejected`；若未传则按 `min(defaultSandbox, user.codex_max_sandbox)` 强制注入 `sandboxPolicy` 与匹配的 `approvalPolicy`（`read-only` / `workspace-write` 严禁下发 `approvalPolicy = "never"` 或 `danger-full-access`）。
2. `POST /gateway/codex/threads/{id}/steer` 与 `POST /gateway/codex/approvals/{key}`：校验线程归属项目在 ACL 内，且禁止对 `danger-full-access` 线程或超出用户上限的审批请求执行 `acceptForSession` / 永久放行。
3. `/gateway/codex/status` 下发 `userMaxSandbox` 字段供前端锁定超限菜单项。

#### D. `selected` 模式项目隔离与 `can_create_project` 目录沙箱

*   **文件、Git 与搜索路径收口**：普通用户访问 `/api/v1/files/*`、`/static/artifacts/*`、`/gateway/git/*`、`/gateway/worktree/*`、`/gateway/search/*`、`/gateway/codex/files/search`、`/gateway/context/mentions` 时，目标路径经 `filepath.EvalSymlinks` 解析后必须落在其授权项目的 `rootPaths` 子树内（`brain/<cascadeId>` 产物仅限该用户有权访问的 `cascadeId`）。
*   **新建/克隆项目沙箱**：
    *   当 `user.project_mode == "all"` 且 `can_create_project == true`：允许在允许工作区范围内创建/克隆。
    *   当 `user.project_mode == "selected"` 且 `can_create_project == true`：仅允许在管理员预先配置的 `allowed_project_roots` 目录下**新建不存在的空白子目录或克隆新仓库**（`GET /gateway/fs/dirs` 仅列出 `allowed_project_roots` 子树；`POST /gateway/fs/mkdir`、`POST /gateway/projects/create`、`POST /gateway/projects/clone`、`POST /gateway/codex/projects/create` 均强校验路径不含 `..`、非软链逃逸且目标目录尚不存在/为空），禁止挂载宿主机已有目录。创建成功后原子将新项目 `node:<nodeId>|root:<realPath>` 追加到创建人的 `project_keys` 并递增 `acl_version`。
    *   当 `user.project_mode == "none"`：拒绝新建项目。
*   **跨项目移动会话**：`POST /gateway/conversations/move-project` 要求调用方同时拥有源项目与目标项目权限，且 `selected` 模式禁止移入 `outside-of-project`。

### 5. 缓存、实时事件（WS）、推送与 Hub 聚合隔离

*   **缓存策略**：上游拉取结果（`allTrajectories`、`ReadProjects`、`threadsCache`）仍可在服务端共享原始结构体缓存以保性能，但**严禁直接缓存序列化后的跨用户 HTTP 响应字节**；每次响应均按当前 `Principal` 过滤后再编码，ETag 拼入 `user.id + user.acl_version`。
*   **WS 事件流过滤**：
    *   `/gateway/events`：为每个订阅者保存 `(user_id, session_id)`，推送前过滤 `summaries_delta`（`upserted` 与 `removed`）、`alert`（含 `cx_*`）、`drafts_changed`/`ui_preferences_changed`/`conversation_order_changed`（仅发本人）；`account_switched`、`quota_changed` 仅发 `admin`。
    *   `/gateway/codex/ws`：连接前置校验 `chatgpt` 平台权限；`hello` 帧仅下发有权线程的 `PendingApprovals`，后续每条 `WSEvent` 按 `threadID -> projectKey` 过滤（无法归属项目且非 `all` 模式时 fail-closed 丢弃）。
*   **推送通知隔离（APNs / FCM / WebPush / Live Activity）**：
    *   所有推送设备/订阅记录绑定 `(user_id, session_id)`，用户禁用或会话注销时自动清除；
    *   给 `PushPayload` 附加 `Engine`、`ProjectKey`、`AdminOnly` 元数据，派发前按接收用户的实时 ACL 逐个过滤；配额、Cockpit 与缓存未命中告警强制 `AdminOnly = true`；
    *   `LiveActivityDispatcher` 与前台连接抑制（原 `resolvePairedStreamDeviceID`）改为按 `(user_id, session_id)` 独立隔离。
*   **Hub 多节点路由**：`Hub.WrapHandler` 运行在 `AuthMiddleware` 与 `PolicyGate` 之后，汇总各节点项目/会话时保留 `nodeId`，并以 `node:<nodeId>|root:<realPath>` 对普通用户执行完全一致的项目过滤；节点间仍使用 `X-Mgy-Hub-Token`，不需要把用户表同步到子节点。

### 6. 前端 UI 架构与多端适配

> **视觉出稿约束**：在进入 Phase 3 编写正式前端页面前，所有新增与改版页面均须按全局 `stitch-design` 规范，以项目 `.stitch/DESIGN.md` 为基线先在 Google Stitch 出视觉稿并经用户确认，再严格复用现有 `web/js/` 公共组件落地，严禁另写第二套控件。

*   **统一未登录与引导页（Web / iOS / Android 共享）**：
    1. **初始化 `admin` 密码页**：无门槛直达（本地/局域网/反代一致），复用 `.input-wrap-pwd`（小眼睛显隐 + 一键复制）与 `toast.js`（顶端居中 3 秒绿/红双色浮条）。
    2. **统一登录页**：账号 + 密码表单；若后台已启用 OIDC，下方展示以 `oidc.display_name` 命名的 OIDC 登录按钮（移动端点击触发 JS Bridge 拉起系统浏览器）。
    3. **零权限等待页**：展示当前账号名/邮箱、一键复制信息给管理员、「重新检查权限」与「退出/切换账号」。
    4. **OIDC 冲突提示页**：说明存在重名/同邮箱账号（不泄露他人隐私），提供「返回密码登录」入口。
*   **设置中心角色拆层（复用 `.mgy-sc-*` 双栏外壳）**：
    *   **个人设置（所有已登录用户可见）**：外观与任务、提醒偏好、账号安全（修改本人密码、关联/解绑本人 OIDC）、我的登录会话（查看/注销其他设备）、退出登录。
    *   **网关管理（仅 `admin` 可见，普通用户隐藏入口且后端拦截）**：接入平台、**用户与权限**（新增页签：用户列表含策略摘要如 `AG(自动) · Codex(读写) · 3项目` 与 `待分配权限`/`已禁用` 标签、新建/编辑抽屉、按节点与平台分组的项目勾选器、允许新建项目的根目录配置、重置密码小眼睛复制、踢下线）、**OIDC 登录**（新增页签：只读 Callback URL 一键复制与协议告警、Issuer Discovery 自动填充、加密 `Client Secret` 小眼睛解密/复制、连通性测试）、网络地址、文件限制、关于与主版本确认升级。
*   **工作台双平台权限下拉锁定态**：在 Antigravity 底部本地权限菜单与 ChatGPT 底部执行权限菜单中，高于当前用户上限的档位保持可见但置为锁定不可选状态，并标注 `管理员上限：<档位>`；无 `can_create_project` 时隐藏/禁用新建项目入口。
*   **iOS & Android 原生壳最小改动清单**：
    *   彻底移除 `QRScannerView.swift`、`QRPhotoPicker.swift`、Android ZXing 扫码依赖及 `/api/v1/auth/pair` 拦截脚本；
    *   重构 `GatewaySetupView.swift` / `GatewaySetupScreen.kt` 为纯网关 URL 录入/粘贴（自动补全 `https://` 或私网 `:58900` + 连通性探测）与多主机/备用线路切换（保存主机卡片展示当前已登录用户名）；
    *   新增原生 OIDC Bridge（iOS `ASWebAuthenticationSession` / Android Chrome Custom Tabs + PKCE `S256` + 注册 `agy://auth/callback` 回调并将 `code` + `code_verifier` 传回 WebView 完成 `mobile-exchange`）；
    *   将 `gatewayIDVerified` 判定迁至拦截 `/api/v1/auth/me` 成功响应；
    *   更新 Android `GatewayNotificationService.kt`：将 `DEVICE_COOKIE` 从 `agy_dt` 改为 `agy_sess`，移除 `isPrivateOrLocalHost` 免 Cookie 分支。

### 7. CLI 运维与 `v1.9.x → v2.0.0` 升级迁移

*   **CLI 子命令调整**：
    *   移除 `aggy pair`、`aggy lan`、`aggy list`、`aggy clear`（若误调用给出清晰迁移提示）；
    *   新增 `aggy reset-password [--user <username>]`（默认 `admin`；先检测本机运行中网关经 `~/.agy/admin_token` 调用 Loopback RPC 热改密并立即吊销该用户所有会话与活跃 WS；确认网关离线时加文件锁原子改盘 `users.json`）；
    *   新增 `aggy oidc disable`（OIDC 故障应急关闭，同样支持热更新与离线回退）。
*   **`v1.9.x → v2.0.0` 启动自迁移与防静默升级**：
    *   启动检测无 `users.json` 但存在旧 `admin_console.json`：若已有 `password_hash` + `password_salt`，原样迁移为 `usr_admin`（保留 `.v1.bak` 备份）；旧 `auth_store.json` 备份为 `auth_store.json.v1.bak` 并移除，强制所有旧配对终端重新登录；将根目录个人偏好文件复制到 `~/.agy/users/usr_admin/`。
    *   在 `internal/updater/updater.go` 与 `/gateway/self/update/apply` 增加主版本跨越检测（`1.x → 2.x`）：CLI 要求显式传入 `--allow-major`，Web 升级弹窗要求勾选确认破坏性变更提示（旧扫码设备全部退出、移动端需同步升级至 `v2.0.0`）。

## Alternatives Considered

### Alternative A: 引入 SQLite 存储用户、权限与会话

*   **Pros**: 原生支持多条件过滤、复合索引与复杂事务查询，无需手工管理多文件并发写盘。
*   **Cons**: 引入 `mattn/go-sqlite3` 会引入 CGO，破坏 Go 单二进制无依赖交叉编译与 macOS 稳定签名链；引入 `modernc.org/sqlite` 会显著增大二进制体积并需要额外 Schema 迁移框架。
*   **Reason for Rejection**: 本产品定位自托管个人/小团队网关（1–50 用户、低频写配置与防抖 `last_seen`），复用现有经过验证的原子 JSON 写盘模式（`0600` 临时文件 + `os.Rename` + `saveMu`/`saveSeq` 队列）足以满足并发与持久性要求，且零 CGO 成本。

### Alternative B: 纯 Go 标准库手搓 OIDC Discovery、JWT 与 JWKS 验签

*   **Pros**: 保持 `go.mod` 零新增外部依赖。
*   **Cons**: 自实现 JWT/JWKS 验签极易在 `alg` 混淆、ECDSA P-256/384/521 签名解码、`kid` 轮换缓存、`iss`/`aud`/`azp`/`nonce` 校验和时钟偏移处理上引入高危安全漏洞，维护成本远高于收益。
*   **Reason for Rejection**: 引入纯 Go 零 CGO 的 `github.com/coreos/go-oidc/v3` + `golang.org/x/oauth2` 后，因同步下线扫码可移除 `github.com/skip2/go-qrcode`，直接依赖数量基本持平而安全性大幅提升。

### Alternative C: 保留 `relay_v1` E2EE 中继并改造为登录后 ECDH 密钥协商

*   **Pros**: 在不可信公网中继节点场景下可继续提供应用层端到端加密。
*   **Cons**: 标准外部 OIDC 浏览器重定向无法穿过自定义 E2EE RPC 隧道，继续保留意味着维护两套登录链路、Service Worker 请求劫持和无二维码公钥钉扎下的首跳信任难题。
*   **Reason for Rejection**: Rejected by author: 下线扫码配对模式的同时一并下线 `relay_v1` E2EE 中继层，传输层统一由标准 HTTPS / 反向代理 / 局域网直连承担。

### Alternative D: 公网反代首次初始化 `admin` 密码强制校验一次性 `setup_token`

*   **Pros**: 降低公网 VPS 刚部署完成、尚未打开页面时的窗口期被扫描器抢注 `admin` 密码的风险。
*   **Cons**: 破坏「安装后打开网页即直接设置管理员密码」的开箱即用体验，迫使用户回到终端或容器日志复制口令。
*   **Reason for Rejection**: Rejected by author: 优先保证开箱直达初始化体验，不引入 `setup_token` 门禁；后端以原子写锁保证先提交生效、重复提交返回 `409 Conflict`，并配本机 `aggy reset-password` 兜底恢复。

### Alternative E: `selected` 项目模式下允许有 `can_create_project` 的用户自由挂载宿主机任意目录

*   **Pros**: 用户可以把宿主机上任何已有文件夹直接加为项目，无需管理员预先配置工作区根目录白名单。
*   **Cons**: `selected` 模式的普通用户可直接把 `$HOME` 或管理员私有项目路径注册为新项目并自动获得访问权限，彻底击穿项目权限隔离。
*   **Reason for Rejection**: Rejected by author: `selected` 模式下新建项目必须收紧在管理员预设的 `allowed_project_roots` 内新建空白子目录或克隆仓库，严禁绑定宿主机已有任意路径或修改 `rootPaths[]`。

### Alternative F: iOS / Android 各自开发原生登录页与 Keychain Bearer Token 鉴权体系

*   **Pros**: 移动端后台推送与前台会话完全独立于 WebView Cookie Jar。
*   **Cons**: 需在 SwiftUI 和 Jetpack Compose 中分别维护与 Web 重复的初始化、登录、OIDC、等待授权、改密与多语言表单，违背全仓单源复用原则且显著增加双端回归成本。
*   **Reason for Rejection**: Rejected by author: Web、iOS 与 Android 直接复用同一套 Web 登录与初始化页面，移动端原生壳仅负责主机 URL 管理（去二维码）与系统浏览器 OIDC PKCE 回调换码写入 WebView Cookie。

--------------------------------------------------------------------------------

## Non-Functional Requirements

*   **Security & Privacy**:
    *   密码采用 Go 1.26 标准库 `crypto/pbkdf2`（PBKDF2-HMAC-SHA256，120,000 次迭代，16 字节随机盐）存储，恒定时间比对；新密码 >= 8 位，升级迁移保留兼容旧 `v1.9.x` 哈希。
    *   OIDC `client_secret` 使用主机本地 `0600` 密钥（`~/.agy/secret_seal.key`）以 AES-256-GCM 加密封存，不随配置导出流转；`reveal-secret` 接口仅限 Web 管理员会话、返回 `Cache-Control: no-store` 并写入结构化审计日志。
    *   Session Cookie `agy_sess` 强制 `HttpOnly`、`SameSite=Lax`、`Path=/`，HTTPS 下自动启用 `Secure`；所有 Cookie 写请求与 WS 升级延续 `CookieWriteCSRFOK` / `CookieWSOriginOK` 校验。
    *   登录限流采用 `(IP)` + `(IP, username)` 双维限流，并将 [ratelimit.go](../../internal/auth/ratelimit.go) 满 10,000 键时的全拒绝策略改为 LRU 淘汰，防止恶意 IP 喷射锁死 `admin`。
    *   OIDC Discovery/JWKS 请求默认阻断回环与云元数据地址（`169.254.169.254` 永久阻断）；移动端 `agy://auth/callback` 强制绑定 32 字节 PKCE `S256` + 60 秒单次有效交换码。
    *   所有登录成功/失败、OIDC 冲突拒绝、密码修改/重置、会话吊销、权限变更、密钥 `reveal` 与越权拦截均写入结构化审计日志（附 `user_id`、`session_id`、`ip`、`path`）。
*   **Performance & Latency**:
    *   `sessions.json` 与 `users.json` 分离存盘，`UpdateLastSeen` 通过异步队列 + 30 秒去抖 + 60 秒写盘节流执行，避免阻塞热路径 `RLock`。
    *   上游 `allTrajectories` / `ReadProjects` / Codex `threads` 原始结构体缓存继续复用，仅在响应编码前按调用方 `Principal` 过滤，并用 `user_id + acl_version` 参与 ETag 计算，避免跨用户泄漏同时保持低延迟。
    *   路径白名单校验的 `filepath.EvalSymlinks` 对已授权 `rootPaths` 在配置更新时预归一化缓存，热路径仅对入参路径执行一次解析。
*   **Rollout, Compatibility & Rollback**:
    *   执行 `./scripts/bump-version.sh major` 将 Go 网关、iOS、Android 与 Release 工作流同步递增至 `v2.0.0`。
    *   首次启动迁移前自动保留 `admin_console.json.v1.bak` 与 `auth_store.json.v1.bak`（权限 `0600`），便于回退旧版本。
    *   自更新拦截 `1.x → 2.x` 主版本跨越并要求显式确认；退役的 `/api/v1/auth/pair` 返回 `410 Gone` 引导旧版移动端升级。

--------------------------------------------------------------------------------

### Additional Resources

*   `concepts_brief.md` — 7 路独立架构评审与决策简报
*   [DESIGN.md](../../.stitch/DESIGN.md) — AnGe-Gravity 统一视觉设计系统基线
*   [chatgpt_codex_engine.md](../../docs/designs/chatgpt_codex_engine.md) — 双引擎接入架构参考

### Future Improvements

*   **多 OIDC 提供方与用户组映射**：后续如有企业团队诉求，可在 `users.json` 扩展 `oidc_providers[]` 并支持按 OIDC `groups` Claim 映射到权限模板。
*   **草稿库（`drafts.go`）按用户分区存储**：在确保现有同步协议无回归前提下，将草稿存储键由全局 `ScopeKey` 演进为 `user_id + ScopeKey`。
*   **按用户配额限速**：为共享上游 `language_server` / Codex API 配额增加每用户每小时对话轮次软限额与审计统计。

--------------------------------------------------------------------------------

## Detailed Implementation Plan

### 实施阶段与依赖顺序

严格按 5 个可独立编译、单测全绿的阶段推进（Phase 3 编写前端正式代码前须经 Stitch 视觉稿用户确认）：

1. **Phase 1**：用户库、会话库、密钥本地封存、RBAC 核心逻辑与 `v1.9.x` 迁移器（零破坏现有路由）。
2. **Phase 2**：统一认证中间件、单 OIDC 客户端、活跃连接注销表、Policy Gate 与双平台权限封顶、缓存/WS/推送/Hub 隔离。
3. **Phase 3**：Stitch 视觉出稿确认 → Web 统一初始化/登录/等待页、个人设置拆层、网关管理「用户与权限」「OIDC 登录」页签、双平台权限下拉锁定态。
4. **Phase 4**：彻底移除扫码配对、`relay_v1`、`localhost`/`TrustLAN` 免密与废弃 CLI，上线 `410 Gone`、`aggy reset-password`、`aggy oidc disable` 与主版本自更新门禁。
5. **Phase 5**：iOS & Android 去扫码重构、原生 OIDC 系统浏览器 PKCE 回调、`gatewayIDVerified` 与 Android 后台通知 Cookie 迁移、`v2.0.0` 全端联调发版。

### Target Files to Create / Modify / Delete

#### Phase 1：存储、加密封存与迁移底座

1. **`internal/auth/seal.go`** (Create)
   * **Type / Scope**: Go Auth Crypto Helper
   * **Proposed Changes**: 从 [crypto.go](../../internal/e2ee/crypto.go) 抽离纯 AES-256-GCM 封存/解封工具 `SecretSealer`，管理 `<dataDir>/secret_seal.key`（`0600`），提供 `Seal(aad, plaintext)` / `Open(aad, sealed)` 及脱敏掩码函数 `MaskSecret(raw)`。
2. **`internal/auth/users_store.go`** (Create)
   * **Type / Scope**: Go Persistence Store
   * **Proposed Changes**: 定义 `UsersFile`、`UserRecord`、`UserPermissions`、`OIDCConfig`、`OIDCBinding` 与 `UsersStore`；复用原子写盘与 SHA-256 并发冲突保护；提供 `InitAdmin`（原子防并发返回 `ErrAlreadyInitialized`）、`AuthenticatePassword`、`CreateUser`、`UpdateUser`、`DeleteUser`、`ResetPassword`、`SetOIDCConfig`、`RevealOIDCSecret`、`FindOrProvisionOIDCUser`（实现 `(issuer, sub)` 匹配、重名/重邮箱冲突拒绝、待分配上限 50 与零权限自动建号）、`BindOIDCToUser`、`UnbindOIDC`、`AppendAllowedProjectKey` 与 `MigrateFromLegacyAdminConsole`（迁移 `admin_console.json` 并生成 `.v1.bak`）。
3. **`internal/auth/sessions_store.go`** (Create)
   * **Type / Scope**: Go Session Store & Live Connection Registry
   * **Proposed Changes**: 定义 `SessionRecord`、`SessionStore`（复用 [store.go](../../internal/auth/store.go) 的 `saveMu`/`saveSeq`/`lastSeenWorker` 防抖队列，持久化 `sessions.json`）与 `ActiveConnRegistry`（按 `session_id` 与 `user_id` 追踪并强制 `cancel()` 活跃 WS/SSE 连接）；支持 `CreateSession`、`ValidateToken`、`TouchSession`、`ListUserSessions`、`RevokeSession`、`RevokeUserSessions`（支持保留当前会话用于改密）。
4. **`internal/auth/rbac.go`** (Create)
   * **Type / Scope**: Go Authorization & Canonical Project Key Engine
   * **Proposed Changes**: 定义 `Principal`（挂在 `context.Context`）、规范化项目键函数 `CanonicalLocalProjectKey(nodeID, path)` / `CanonicalRemoteProjectKey(nodeID, uri)` / `CanonicalAGYProjectKey(nodeID, id)`；实现 `CanAccessPlatform`、`CanAccessProject`、`CanAccessPath`（经 `EvalSymlinks` 校验落入授权 `rootPaths`）、`CanCreateProjectAt`（`selected` 模式下强制校验目标位于 `allowed_project_roots` 内且尚不存在）、`ClampAntigravityPermission`、`ClampCodexSandbox` 与 `IsAdmin`。
5. **`internal/auth/ratelimit.go`** (Modify)
   * **Type / Scope**: Go Rate Limiter Hardening
   * **Proposed Changes**: 将满 10,000 键拒绝全部新键的逻辑改为最旧/过期条目 LRU 淘汰，新增双维限流辅助方法，防止单源 IP 喷射锁死 `admin`。
6. **`internal/auth/users_store_test.go`、`sessions_store_test.go`、`rbac_test.go`、`seal_test.go`** (Create)
   * **Type / Scope**: Go Unit Tests
   * **Proposed Changes**: 覆盖首装并发竞态（`409`）、`v1.9.x` 哈希迁移、密码升级、OIDC 绑定/冲突拦截/零权限上限/更换 Issuer 失效、路径穿越与软链逃逸拦截、双平台权限封顶、会话吊销联动中断活跃连接。

#### Phase 2：认证中间件、单 OIDC 客户端、Policy Gate 与隔离

7. **`go.mod` / `go.sum`** (Modify)
   * **Type / Scope**: Go Dependencies
   * **Proposed Changes**: 引入 `github.com/coreos/go-oidc/v3` 与 `golang.org/x/oauth2`；在 Phase 4 移除 `github.com/skip2/go-qrcode`。
8. **`internal/auth/oidc.go` & `oidc_test.go`** (Create)
   * **Type / Scope**: Go Single-Provider OIDC Client + Mobile PKCE Exchange Store
   * **Proposed Changes**: 实现标准 OIDC Discovery（默认阻断回环与 `169.254.169.254`，受 `allow_private_discovery` 控制）、Code + PKCE `S256` + `state` + `nonce` 状态管理、`/api/v1/auth/oidc/start`、`/api/v1/auth/oidc/callback`、移动端 60 秒单次 PKCE 交换码存储与 `/api/v1/auth/mobile-exchange`、`/api/v1/admin/oidc/test` 连通性探针（含 mock OIDC IdP 单测）。
9. **`internal/auth/http_handlers.go`** (Create) & **`internal/auth/admin_console.go` / `admin_engines.go`** (Modify)
   * **Type / Scope**: Go Auth & Admin REST APIs
   * **Proposed Changes**: 实现全套 `/api/v1/auth/*`、`/api/v1/admin/users*`、`/api/v1/admin/oidc*`、`/api/v1/admin/projects/assignable`、`/api/v1/internal/cli/*` 接口；将 `AdminConsole` 收敛为 `GatewayConfigStore`（仅管理网络地址与接入平台配置，鉴权统一改由 `Principal.IsAdmin()` 承担）。
10. **`internal/auth/middleware.go` & `ws_ticket.go`** (Modify)
    * **Type / Scope**: Go Auth Middleware & Ticket Store
    * **Proposed Changes**: 以 `agy_sess` Cookie / `PrincipalContextKey` 取代 `agy_dt` 与 `mgy_admin_sess`；`WSTicketStore` 与 `SidecarSessionStore` 改为绑定 `(user_id, session_id)`；移除 `localhost` 免密、`TrustLAN` 与 `AUTH_DISABLED`；保留 `HubTokenValidator` 与非反代 Loopback `admin_token` 仅限 `/api/v1/internal/cli/*`。
11. **`internal/proxy/policy_gate.go` & `policy_gate_test.go`** (Create)
    * **Type / Scope**: Go Declarative Route & ConnectRPC Policy Gate
    * **Proposed Changes**: 按本文第四章路由分级表拦截全部 Admin-Only 路由、平台门禁、项目级路径/会话校验；对非 `admin` 实施 ConnectRPC 白名单与禁止二进制写帧（`application/proto`）；在 `HandleRPCMux`（[rpc_mux.go](../../internal/proxy/rpc_mux.go)）中每帧重验会话有效性与 `acl_version`，并在连接生命周期内向 `ActiveConnRegistry` 注册注销钩子。
12. **`internal/proxy/proxy_rpc.go`、`phase3_permissions_memories.go`、`projects.go`、`projects_create.go`、`projects_clone.go`、`projects_manage.go`、`files.go`、`git_actions.go`、`events.go`、`ui_prefs.go`、`ui_preferences.go`、`conversation_order_store.go`** (Modify)
    * **Type / Scope**: Go Antigravity Proxy RBAC & Isolation
    * **Proposed Changes**:
      * `phase3_permissions_memories.go` & `proxy_rpc.go`：全局 `/gateway/permissions` 写设为 Admin-only，读返回封顶投影 + `userMaxMode`；`StartCascade` / `SendUserCascadeMessage` / `/gateway/cascade/permissions` / `UpdateConversationAnnotations` 强制封顶并禁止降级他人高权限会话；列表缓存与 ETag 按 `Principal` 过滤与隔离。
      * `projects*.go`、`files.go`、`git_actions.go`：按 `Principal` 过滤项目/会话/搜索/文件/Git；`selected` 模式下屏蔽 `outside-of-project` 并收紧 `/gateway/fs/{dirs,mkdir}`、`/gateway/projects/{create,clone}` 到 `allowed_project_roots`，创建后自动追加创建人项目白名单；`update`/`delete`/`archive`/`trust`/`alias` 设为 Admin-only。
      * `events.go`：为每个 WS 订阅者绑定 `(user_id, session_id)`，逐事件过滤并注册至 `ActiveConnRegistry`。
      * `ui_prefs.go` / `ui_preferences.go` / `conversation_order_store.go`：按 `~/.agy/users/<user_id>/` 分区读写。
13. **`internal/codex/handler.go`、`supervisor.go`、`projects.go`、`task_reads.go`** (Modify)
    * **Type / Scope**: Go Codex RBAC, Sandbox Ceiling & WS Filtering
    * **Proposed Changes**: 以 `Principal` 策略替换 `isGuestLANRequest`；过滤项目/线程/审批/`hello` 与 `WSEvent`（屏蔽无项目线程）；按 `codex_max_sandbox` 封顶 `StartThread`/`StartTurn` 与审批策略；`projects/create` 走 `allowed_project_roots` 沙箱并自动赋权创建人；`settings`/`takeover`/`update`/`delete` 设为 Admin-only；`task_reads.go` 按用户分区；WS 注册至 `ActiveConnRegistry`。
14. **`internal/notifier/notifier.go`、`apns.go`、`apns_store.go`、`fcm.go`、`webpush.go`、`live_activity.go`、`alert_prefs.go`** (Modify)
    * **Type / Scope**: Go Push & Notification Isolation
    * **Proposed Changes**: 推送 Token 与 WebPush 订阅绑定 `(user_id, session_id)`，随注销/禁用清理；`PushPayload` 附加 `Engine`/`ProjectKey`/`AdminOnly` 并按接收者 ACL 过滤；`LiveActivityDispatcher` 与 `AlertPreferencesStore` 按用户分区。
15. **`internal/hub/router.go`、`codex_projects.go`、`events.go`** (Modify)
    * **Type / Scope**: Go Hub Multi-Node RBAC Filtering
    * **Proposed Changes**: 在 Hub 入口层对聚合的项目、会话、Codex 线程与转发事件按 `node:<nodeId>|root:<realPath>` 执行一致的 `Principal` 过滤；集群管理路由设为 Admin-only；`ActiveFilter` 迁至用户偏好分区。

#### Phase 3：Stitch 出稿确认与 Web UI 改造

16. **`.stitch/designs/*` & `.stitch/metadata.json`** (Create / Modify)
    * **Type / Scope**: Google Stitch UI Design Assets
    * **Proposed Changes**: 继承 `.stitch/DESIGN.md` 与项目 Design System（`assets/7abcc001bb3745b2829affc5e38e1e59`），生成首次初始化 `admin` 页、统一多端登录页、零权限等待页、网关管理「用户与权限」页签、网关管理「OIDC 登录」页签与个人设置/移动端主机设置视觉稿，获用户确认后再落地代码。
17. **`web/auth.html`、`web/auth.js`、`web/auth.css`** (Create) & **`web/embed.go`** (Modify)
    * **Type / Scope**: Unified Auth Web UI
    * **Proposed Changes**: 取代 `cmd/gateway/desktop_pairing.go` 内联扫码页，提供统一的 `admin` 初始化、账号密码 + OIDC 登录、零权限等待与 OIDC 冲突提示页面；复用 `web/js/{toast.js,ui-prefs.js,tooltip.js,custom-select.js}` 与 `.input-wrap-pwd` 小眼睛组件；集成移动端 OIDC JS Bridge（`startOidcLogin` / `__agyCompleteMobileOidc`）。
18. **`web/admin.html`、`web/admin.js`、`web/admin.css`** (Modify)
    * **Type / Scope**: Settings Center Role Split + User RBAC & OIDC Console
    * **Proposed Changes**: 移除「扫码配对」「已配对设备」页签；按 `role` 拆分「个人设置」（外观、提醒、改密、OIDC 关联、我的登录会话、退出）与「网关管理」（接入平台、用户与权限、OIDC 登录、网络地址、文件限制、关于升级）；新增用户列表/编辑抽屉、按节点与平台分组的项目选择器、新建项目根目录管理、OIDC Discovery 自动填充/连通测试/加密密钥小眼睛 `reveal` 复制。
19. **`internal/proxy/desktop_power_tools.js`、`desktop_engine_switcher.js`、`web/_chatgpt/assets/app.js`、`web/chatgpt.html`** (Modify)
    * **Type / Scope**: Antigravity & ChatGPT Workbench Integration
    * **Proposed Changes**: 接入 `/api/v1/auth/me` 同步当前用户角色、可用平台、项目新建权限与双平台执行权限上限；渲染底部权限下拉菜单锁定态（“管理员上限：…”）；隐藏无权限平台切换器、新建项目入口与非管理员网关管理页签；补齐账户菜单与退出入口。

#### Phase 4：下线旧认证、E2EE 中继与运维 CLI

20. **`cmd/gateway/main.go`、`update_cli.go`、`internal/updater/updater.go`、`internal/proxy/gateway_self_update.go`** (Modify)
    * **Type / Scope**: Gateway Entrypoint, Retirement & Major Update Gate
    * **Proposed Changes**: 接入新认证管线与启动迁移器；移除 `e2ee` 中继路由与 `TrustLAN` 参数；退役 `/api/v1/auth/pair` 等返回 `410 Gone`；下线 `aggy pair`/`lan`/`list`/`clear`，新增 `aggy reset-password` 与 `aggy oidc disable`；在 `updater` 与自更新接口添加 `1.x → 2.x` 主版本破坏性升级确认门禁。
21. **Delete Legacy Files** (Delete)
    * **Type / Scope**: Cleanup
    * **Proposed Changes**: 移除 `cmd/gateway/desktop_pairing.go`、`cmd/gateway/pair_open.go`、`cmd/gateway/lan_cli.go`、`internal/auth/pairing.go`、`internal/auth/qrcode.go`、`internal/auth/qrcode_export.go`、`internal/auth/store.go`（设备配对库）、`internal/e2ee/{http.go,ws.go,replay.go}`、`web/js/e2ee.js`（清理 `web/sw.js` 中所有 E2EE 中继拦截逻辑）及对应废弃单测，同步刷新 `cmd/gateway/*_test.go` 与 `internal/auth/*_test.go` 测试夹具为多用户会话模式。

#### Phase 5：iOS / Android 改造与 `v2.0.0` 发版

22. **`ios/Multigravity/{ContentView.swift,GatewaySetupView.swift,GatewayStore.swift,DesktopWorkbenchWebView.swift,MultigravityApp.swift}`** (Modify) & **Delete `QRScannerView.swift`、`QRPhotoPicker.swift`**
    * **Type / Scope**: iOS Client
    * **Proposed Changes**: 移除全部扫码入口与 `/api/v1/auth/pair` 拦截；主机设置页改为纯网关 URL 输入/粘贴（自动补全协议与连通探测）+ 已保存主机卡片展示用户名；新增 `ASWebAuthenticationSession` + PKCE `S256` 原生 OIDC 桥接与 `agy://auth/callback` 回调注入 WebView；将 `gatewayIDVerified` 切至 `/api/v1/auth/me`；移除 E2EE 凭据扒取逻辑。
23. **`android/app/src/main/java/com/antigravity/mobile/{MainActivity.kt,GatewayNotificationService.kt,data/GatewayStore.kt,ui/GatewaySetupScreen.kt,ui/WebWorkbenchView.kt}` & `android/app/build.gradle.kts`** (Modify)
    * **Type / Scope**: Android Client
    * **Proposed Changes**: 移除 ZXing 扫码依赖、拍照/相册识码与 `/api/v1/auth/pair` 拦截；重构 `GatewaySetupScreen.kt` 为纯 URL 主机管理；新增 Chrome Custom Tabs + PKCE `S256` 原生 OIDC 桥接与 `agy://auth/callback` `Intent` 处理；将 `gatewayIDVerified` 切至 `/api/v1/auth/me`；更新 `GatewayNotificationService.kt` 校验 `agy_sess` Cookie 并移除 `isPrivateOrLocalHost` 免鉴权分支。
24. **Version Bump & Release Scripts** (Modify via `./scripts/bump-version.sh major`)
    * **Type / Scope**: Release Packaging
    * **Proposed Changes**: 同步递增 Go / iOS / Android / `.github/workflows/release.yml` 至 `v2.0.0`，更新 `.github/release_notes.md` 标明破坏性认证切换与移动端升级要求。

### Verification Plan

*   **Compilation & Build**:
    *   Go 网关：`go build ./...` 与 `make build`
    *   iOS 客户端：`xcodebuild -project ios/Multigravity.xcodeproj -scheme Multigravity -sdk iphonesimulator build`
    *   Android 客户端：`cd android && ./gradlew assembleDebug testDebugUnitTest`
*   **Unit & Security Regression Tests**:
    *   `go test ./internal/auth/... ./internal/proxy/... ./internal/codex/... ./internal/hub/... ./internal/notifier/... ./cmd/gateway/...`
    *   必测安全矩阵用例：未初始化并发设密竞态（`409`）；`v1.9.x` `admin_console.json` 无损迁移；OIDC 正常建零权限号 / 重名冲突拒绝 / 更换 Issuer 失效 / 私网与 `169.254.169.254` SSRF 防护 / `client_secret` 加密封存与 `reveal` 审计；普通用户 ConnectRPC 非白名单与二进制写帧拒绝；Antigravity 全局 `turbo` 下对 `strict`/`auto` 用户强制封顶且不降级管理员活跃会话；Codex `read-only`/`workspace-write` 封顶；`selected` 模式下路径穿越、软链逃逸、`outside-of-project` 与 `UpdateProject` `rootPaths[]` 越权拦截；`can_create_project` 在 `allowed_project_roots` 内外正反用例；禁用/踢下线即时中断活跃 WS 与清理推送 Token；`/api/v1/auth/pair` 返回 `410 Gone`；`aggy reset-password` 在线热更新与离线文件锁双路径验证。
*   **Frontend & Shared Component Checks**:
    *   `node web/shared_components_test.mjs`、`node web/chatgpt_workbench_test.mjs`、`go test ./web/...`
*   **E2E Multi-Client Acceptance**:
    *   全新数据目录启动网关 → 浏览器/反代直达 `admin` 设密 → 登录工作台 → 新建受限用户验证双平台锁定态与项目隔离 → 接入真实/本地 mock OIDC 验证零权限等待与重名冲突 → iOS 模拟器与 Android 真机/模拟器验证纯 URL 连接、Web 登录页、OIDC 系统浏览器回调与后台通知 → 升级验证 `v1.9.0 → v2.0.0`。

--------------------------------------------------------------------------------

*Drafted with EGM*
