# AnGe-Antigravity (`aggy`)

<p align="center">
  <strong>专为私网与反向代理打造的多用户双引擎远程网关与统一工作台（AnGe-Gravity）—— 支持 Antigravity 与 ChatGPT · Codex 同屏切换、标准 OIDC 单点登录与项目级权限隔离</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">文档中心</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">安全架构</a>
</p>

---

## 界面预览

### 统一登录入口（本地账号密码 + OIDC 单点登录）

![统一登录页](docs/screenshots/auth-login.png)

### 桌面端 Antigravity 工作台（原生中文界面 · 双引擎切换 · 项目权限隔离）

![桌面端 Antigravity 工作台](docs/screenshots/desktop-workbench.png)

### 桌面端 ChatGPT · Codex 工作台（共享 Daemon 实时接管桌面任务）

![桌面端 ChatGPT · Codex 工作台](docs/screenshots/chatgpt-workbench.png)

### 统一设置中心（网关设置 · AntiGravity · ChatGPT 三段切换）

![统一设置中心](docs/screenshots/control-center.png)

### 多用户管理、OIDC 配置与个人设置

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-console.png" alt="接入平台与运行条件预检" />
      <br />
      <sub>网关管理 `/admin`：双引擎接入开关、运行条件预检与默认入口</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-users.png" alt="成员与项目级权限管理" />
      <br />
      <sub>用户与权限：按成员控制平台开关、项目白名单与执行/沙盒上限</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/admin-oidc.png" alt="OIDC 单点登录配置" />
      <br />
      <sub>OIDC 单点登录：支持 Authentik / Keycloak / Authelia，密钥本地加密封存</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/my-profile.png" alt="普通成员极简个人设置" />
      <br />
      <sub>普通成员个人设置：昵称与邮箱修改、OIDC 绑定、改密与多端会话管理</sub>
    </td>
  </tr>
</table>

### 移动端自适应视图（Web / PWA / iOS / Android）

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-auth.png" alt="移动端登录页" width="260" />
      <br />
      <sub>移动端登录页（支持账号密码与系统浏览器 PKCE OIDC 登录）</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-workbench.png" alt="移动端 Antigravity 工作台" width="260" />
      <br />
      <sub>移动端 Antigravity 工作台（双引擎切换、项目过滤与紧凑输入栏）</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-chatgpt-workbench.png" alt="移动端 ChatGPT · Codex 工作台" width="260" />
      <br />
      <sub>移动端 ChatGPT · Codex 工作台（实时接管桌面任务与沙盒权限控制）</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-control-center.png" alt="移动端个人设置" width="260" />
      <br />
      <sub>移动端个人设置（个人资料、OIDC 绑定状态与多端活跃会话）</sub>
    </td>
  </tr>
</table>

---

## 项目简介

**AnGe-Antigravity** 是基于 Go 单二进制（CLI 命令 `aggy`）构建的远程开发网关与统一工作台。同一台宿主机上的 **Antigravity** 与 **ChatGPT（Work / Codex 本地项目任务）** 可通过一个入口统一接入，PC、手机、平板浏览器及 iOS / Android 客户端共享同一套界面，添加到桌面或主屏幕的应用名称为 **`AnGe-Gravity`**。

项目不包含第三方公网穿透、云端中继或默认外部推送服务器，专注于**纯私网（局域网 / Tailscale / WireGuard / ZeroTier）**与**自建反向代理（Nginx / Caddy / Traefik / Lucky）**部署。对话内容、项目文件与登录凭据仅在你自己的主机和设备之间传输。

---

## v2.0 多用户账号、OIDC 单点登录与项目级权限隔离

自 **v2.0.0** 起，网关全面切换为多用户账号与细粒度权限控制体系（`accounts_v2`），替代早期单一设备扫码配对与私网免密模式：

- **统一认证边界**：无论本机、局域网、反向代理还是 iOS / Android 原生客户端，所有访问均经 `/auth` 使用本地账号密码或 OIDC 单点登录，并通过带 CSRF 校验的 `HttpOnly` 会话 Cookie 维持状态。
- **按成员分配平台、项目与权限上限**：管理员在 `/admin` 的「用户与权限」面板可创建或停用成员，并分别控制：
  - 可访问平台（仅 Antigravity、仅 ChatGPT · Codex，或双平台同开）；
  - 可见项目范围（无权限 / 指定项目白名单 / 全部项目），跨 Antigravity、ChatGPT · Codex 与 Hub 多节点一致生效；
  - 是否允许创建或克隆新项目；
  - 执行与沙盒上限（Antigravity 的 `strict / auto / turbo` 档位；Codex 的 `read-only / workspace-write / danger-full-access` 档位）。
- **实时权限回收**：修改成员权限、重置密码或停用账号时，网关立即断开目标用户的活跃 WebSocket / SSE 连接并过滤其推送通知，无需重启服务。
- **标准 OIDC 单点登录（Web & 移动端）**：
  - 支持接入 Authentik、Keycloak、Authelia 等标准 OIDC 提供方（Authorization Code + S256 PKCE + `state` + `nonce`）；
  - `client_secret` 使用宿主机本地 32 字节密钥以 AES-256-GCM 封存落盘，管理页支持带审计记录的明文查看与一键 Discovery 探测；
  - 首次通过 OIDC 登录的新账号默认以零权限落库等待管理员审批；若外部用户名或邮箱与已有账号冲突，网关拒绝自动合并，防止账号被冒领；
  - iOS（`ASWebAuthenticationSession`）与 Android（Chrome Custom Tabs）通过一次性 PKCE 交换码回传应用完成登录，后端内置 Provider 缓存与回调防断连复用机制。
- **分角色设置中心与会话管理**：
  - 管理员保留完整的「网关管理 / 个人设置 / 系统信息」侧栏（含接入平台、用户与权限、OIDC 登录、网络地址、热升级等）；
  - 普通成员的设置页自动收敛为「我的信息 / 外观与任务 / 提醒偏好 / 关于」四项，支持自助修改昵称与邮箱、改密、绑定/解绑 OIDC 及踢出其他登录设备。

---

## 双引擎接入：同时支持 Antigravity 与 ChatGPT · Codex

管理员可在 `/admin` 的「接入平台」面板按需启用平台，网关支持三种组合并即时生效：

| 运行模式 | 适用场景 | 行为说明 |
| :--- | :--- | :--- |
| **双引擎同开（推荐）** | 宿主机同时使用 Antigravity 与 `ChatGPT.app` | 在 `/admin` 指定默认进入平台；桌面与移动端工作台左上角提供平台下拉菜单随时热切换，并显示另一平台的在线状态与待审批数字角标。 |
| **仅开 Antigravity** | 仅使用 Antigravity | 不启动任何 Codex 守护进程。 |
| **仅开 ChatGPT · Codex** | 宿主机未安装或未启动 Antigravity | 关闭 Antigravity 进程探测与轮询，网关直接提供内嵌的 `/chatgpt` 响应式工作台。 |

### ChatGPT · Codex 原生接管与核心能力

- **启用前运行条件预检（Preflight Gate）**：在 `/admin` 启用 `Antigravity` 或 `ChatGPT · Codex` 时，网关会检查本地客户端、同源 `codex` 二进制、协议支持、账号登录态与接管状态；缺少必要条件时直接拦截并列出缺失项。
- **macOS `ChatGPT.app` 共享 Daemon 零重启接管**：通过 `/Applications/ChatGPT.app` 同源 `codex` 二进制连接本机共享 `codex app-server daemon`（`CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`）。网关重启或热升级时不再重启桌面 `ChatGPT.app`；在电脑上发起的 Codex 任务，离开电脑后可在手机或异地浏览器直接接续：
  - 查看实时流式输出、推理摘要、命令执行日志与代码 Diff；
  - 任务运行中途支持 `turn/steer` 插话引导与 `turn/interrupt` 停止；
  - 远程批准命令执行与文件补丁（带幂等校验与高危分级，批准后桌面弹窗同步关闭）；
  - 顶栏提供接管状态指示灯与一键重挂，并监测 `ChatGPT.app` 版本更新。
- **零构建自托管 `/chatgpt` 工作台**：内置原生前端，与 Antigravity 工作台共享同一套视觉变量、6 档全局圆角、浅/深色主题与左下角「设置 · 语言 · 账号 · 退出」底栏。支持任务/已完成/项目筛选、定时任务（Automations）、插件管理、模型与推理强度选择、沙盒权限上限控制、5 小时 / 每周额度监控、轮次导航以及 HTML/SVG 代码块沙盒预览。
- **跨引擎共享网关基建**：
  - 跨引擎通知深链（`cx_<threadId>`）：手机收到 APNs / WebPush / Android 锁屏提醒后点击直达对应引擎的会话与审批卡片；
  - 共享跨端漫游草稿、大附件上传、宿主机工作区/Git 分支切换与文件预览、按引擎引用计数的防休眠守护，以及 `aggy hub` / `aggy node` 异构双引擎多机聚合。

> **能力边界说明**：`ChatGPT · Codex` 引擎接入的是本机 `ChatGPT.app` 的本地项目任务（Work / Codex），不包含纯云端 `chatgpt.com` 网页闲聊会话；Windows 平台因不支持共享 Unix Socket daemon，暂不支持桌面接管模式。

---

## 其他核心特性

- **原生多语言适配与精简代理层**：直接启用 Antigravity 2.43+ 内置 `/i18n/<locale>.json` 多语言资源，移除历史静态词典补丁与全页 DOM 翻译监听；`/main.js` 保持跨语言单份共享缓存，降低内存占用与首屏延迟。
- **统一工作台增强套件**：
  - PC、平板、手机浏览器及原生客户端共享同一套增强工作台，支持安装为 `AnGe-Gravity` 桌面/主屏应用；
  - 顶部三段统一设置中心（`网关设置 / AntiGravity / ChatGPT`）、多账号额度与 Token 统计、产物文档智能翻译、轮次大纲跳转、移动端紧凑 `^ 当前/总计 v` 轮次导航、跨端草稿箱同步与私网直连文件流式下载。
- **零第三方公网中继**：默认不外联任何调度器、隧道或推送中继，离线私网可直接运行。
- **开箱即用的私网与多机聚合**：
  - 原生识别 RFC 1918 局域网（`10/8`、`172.16/12`、`192.168/16`）、**Tailscale CGNAT (`100.64.0.0/10`)**、`*.ts.net`、`.local` 与 IPv6 ULA；
  - 支持 IPv4/IPv6 双栈监听（`-ipv6`）、可选原生 HTTPS（`-tls-cert` / `-tls-key`，证书每 30 秒热重载）以及纯私网多机集群（`aggy hub` / `aggy node`）。
- **反向代理安全适配（Nginx / Caddy / Traefik）**：
  - `MULTIGRAVITY_PUBLIC_URL`（或 `-public-url`）用于自动生成 OIDC 回调地址与 Origin 白名单，兼容自定义端口；
  - `MULTIGRAVITY_TRUSTED_PROXIES` 信任独立反代主机或容器网段，解析 `X-Forwarded-*`、`Forwarded` 与 PROXY protocol v1/v2；
  - 对外开放前请先完成 `admin` 初始化并配置 HTTPS。
- **macOS 原生应用包与事务自更新**：`make install-local` 与 `aggy update` 在 macOS 上将网关安装为带稳定签名的 `~/Applications/AnGe-Gravity.app`（CLI 软链至 `~/.local/bin/aggy`），避免 macOS TCC 权限反复弹窗，升级失败时自动回滚。

---

## 快速开始

### 1. 从源码编译安装（推荐）

需要 Go 1.26.9+ 环境：

```bash
git clone https://github.com/liandu2024/AnGe-Antigravity.git
cd AnGe-Antigravity

# 编译单二进制（内嵌 Antigravity 增强脚本与 ChatGPT · Codex 工作台）
make build

# 本地安装（macOS 自动打包签名 ~/Applications/AnGe-Gravity.app 并软链 ~/.local/bin/aggy）
make install-local
```

### 2. 启动网关

```bash
# 默认监听 :58900（全网卡 IPv4）
aggy

# 仅监听本机（推荐配合同机 Nginx / Caddy 反向代理）
aggy -host 127.0.0.1 -port 58900 -public-url https://agy.example.com

# 开启 IPv4/IPv6 双栈监听
aggy -ipv6

# 安装为开机自启后台服务
aggy service install
```

### 3. 初始化账号与接入设备

1. 在网关主机打开 `http://127.0.0.1:58900/admin`，首次设置 `admin` 密码（至少 8 位）。已有 v1.9 管理密码的主机，直接使用 `admin` 和原密码登录即可。
2. 在「接入平台」启用 Antigravity 或 ChatGPT · Codex 并选择默认入口。在「用户与权限」创建成员，按需分配平台、项目白名单和执行/沙盒权限上限。
3. 可选在「OIDC 登录」填写提供方 Issuer URL、Client ID 与 Client Secret，并将页面显示的回调地址填入提供方应用设置。首次经 OIDC 登录的新账号需由管理员在「用户与权限」分配权限后方可使用工作台。
4. 在浏览器或 v2.0.0+ 的 iOS / Android 客户端输入网关地址，用账号密码或 OIDC 登录。`/desktop` 打开 Antigravity，`/chatgpt` 打开 ChatGPT · Codex，在「个人设置 → 我的信息」管理个人资料与活跃会话。

**从 v1.x 升级提示**：升级前请先备份数据目录（默认 `~/.agy`），并同步升级网关和 iOS / Android 客户端（最低客户端版本要求 `v2.0.0`）。旧版设备扫码配对、私网免密与旧 E2EE 中继已在 v2.0.0 下线，升级后所有设备需重新登录。

**本机恢复命令**：忘记密码或 OIDC 提供方异常时，可在宿主机直接执行 `aggy reset-password`（重置 `admin` 密码）、`aggy reset-password --user alice`（重置指定成员密码）或 `aggy oidc disable`（暂停 OIDC 并保留配置）。若网关使用自定义端口，追加 `--port <端口>`。命令会优先通知运行中的本机网关，停机状态下则加锁数据目录离线完成恢复。

---

## 反向代理部署指南

建议将网关绑定到本机（`MULTIGRAVITY_HOST=127.0.0.1`）或内网 IP，并配置外部反代地址：

```bash
# ~/.agy/.env
MULTIGRAVITY_HOST=127.0.0.1
MULTIGRAVITY_PORT=58900
MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# 若反向代理与网关不在同一台机器，添加反代主机 IP 或容器网段：
# MULTIGRAVITY_TRUSTED_PROXIES=192.168.1.1,172.17.0.0/16
```

### Caddy（自动 HTTPS 与 WebSocket 透传）

```caddyfile
agy.example.com {
    reverse_proxy 127.0.0.1:58900
}
```

### Nginx（支持标准 443 及自定义高位端口）

```nginx
server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name agy.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    client_max_body_size 200m;

    location / {
        proxy_pass http://127.0.0.1:58900;
        proxy_http_version 1.1;

        # 使用 $http_host 以保留非标准外部端口（如 :8443）
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Port $server_port;

        # WebSocket 与流式响应必需
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}
```

### Traefik（动态配置示例）

```yaml
http:
  routers:
    agy:
      rule: "Host(`agy.example.com`)"
      entryPoints: ["websecure"]
      tls: {}
      service: agy-svc
  services:
    agy-svc:
      loadBalancer:
        servers:
          - url: "http://127.0.0.1:58900"
```

> **反代与 OIDC 注意事项**：登录必须使用网关对外的 HTTPS 地址；启用 OIDC 时，请确认提供方登记的回调地址与 `/admin#oidc` 页面生成的地址逐字一致（包括非标准端口号）。

---

## 私网组网（Tailscale / WireGuard / 局域网）

- **局域网直连**：在手机或平板上输入网关的局域网地址，用账号密码或 OIDC 登录即可使用。
- **Tailscale / WireGuard**：网关自动识别 `100.64.0.0/10`（Tailscale IPv4）、`*.ts.net` 与 IPv6 ULA，支持 WebSocket 直连与跨节点 `aggy hub` / `aggy node` 双引擎集群聚合。

---

## 常用命令与环境变量

### CLI 命令

| 命令 | 说明 |
| :--- | :--- |
| `aggy` / `aggy run` | 启动网关主服务 |
| `aggy reset-password [--user <用户名>]` | 重置本地密码（默认 `admin`）并吊销目标账号旧会话 |
| `aggy oidc disable` | 暂停 OIDC 单点登录并保留原有配置 |
| `aggy pair -hub` | 签发 Hub 节点接入确认码，仅用于多机网关组网 |
| `aggy hub` / `aggy node` | 启动或管理多机私网聚合集群（支持异构双引擎节点） |
| `aggy service install \| status \| restart` | 安装与管理开机后台服务 |
| `aggy update` | 检查并在线更新网关版本（含事务回滚） |
| `aggy cockpit` | 配置本地额度监控 |
| `aggy help` | 查看完整参数说明 |

### 关键环境变量（完整列表见 [env.example](env.example)）

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `MULTIGRAVITY_HOST` | `""` | 监听地址（推荐反代同机部署设为 `127.0.0.1`） |
| `MULTIGRAVITY_PORT` | `58900` | HTTP / WebSocket 监听端口 |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | 设为 `1` 开启 IPv4/IPv6 双栈监听 |
| `MULTIGRAVITY_PUBLIC_URL` | `""` | 反向代理完整访问地址（如 `https://agy.example.com:8443`） |
| `MULTIGRAVITY_TRUSTED_PROXIES` | `""` | 受信任反向代理 IP/CIDR（逗号分隔，loopback 默认受信任） |
| `MULTIGRAVITY_ALLOWED_ORIGINS` | `""` | 额外允许的 Origin 白名单 |
| `MULTIGRAVITY_ADMIN_TOKEN` | 自动生成 | 本机恢复及 Hub 运维令牌 |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` | `""` | 可选原生 HTTPS 证书与私钥（独立端口 `MGY_TLS_PORT=58943`） |

---

## 开发与测试

```bash
# 运行全部 Go 静态检查与竞态单测
go vet ./...
go test -race -count=1 ./...

# 校验内嵌前端（含认证、管理台、ChatGPT · Codex 工作台与桌面增强脚本）语法及单测
for f in web/js/*.js web/sw.js web/auth.js web/admin.js web/_chatgpt/assets/*.js internal/proxy/*.js; do node --check "$f"; done
node --test web/*_test.mjs
```

---

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
