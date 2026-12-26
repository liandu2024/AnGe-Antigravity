# AnGe-Antigravity (`aggy`)

<p align="center">
  <strong>专为私网与反向代理打造的双引擎远程网关与统一工作台（AnGe-Gravity）—— 支持同时接入 Antigravity 与 ChatGPT · Codex</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">文档中心</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">安全架构</a>
</p>

---

## 界面预览

### 桌面端双引擎统一工作台（Antigravity + 左上角一键切 ChatGPT · Codex）

![桌面端双引擎统一工作台](docs/screenshots/desktop-workbench.png)

### 桌面端 ChatGPT · Codex 工作台（共享 Daemon 实时接管桌面任务）

![桌面端 ChatGPT · Codex 工作台](docs/screenshots/chatgpt-workbench.png)

### 网关设置台 `/admin`（双引擎接入开关 · 运行条件预检 · 默认入口）

![网关设置台 /admin](docs/screenshots/admin-console.png)

### 主对话全屏模式与单行悬浮输入胶囊

![主对话全屏模式](docs/screenshots/desktop-fullscreen.png)

### 统一设置中心（网关设置 · AntiGravity · ChatGPT 三段切换与额度监控）

![统一设置中心](docs/screenshots/control-center.png)

### 移动端双引擎统一工作台（手机端自适应）

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-home.png" alt="移动端首页与任务列表" width="260" />
      <br />
      <sub>移动端首页与任务列表（左上角支持双引擎切换，可安装为 <code>AnGe-Gravity</code> 主屏应用）</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-workbench.png" alt="移动端 Antigravity 对话工作台" width="260" />
      <br />
      <sub>移动端 Antigravity 对话工作台（文件更改审查、紧凑 <code>^ 轮次 v</code> 导航、上下文仪表）</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-chatgpt-workbench.png" alt="移动端 ChatGPT · Codex 对话工作台" width="260" />
      <br />
      <sub>移动端 ChatGPT · Codex 工作台（实时接管桌面 Codex 任务、分支上下文与沙盒权限控制）</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/mobile-control-center.png" alt="移动端统一设置中心" width="260" />
      <br />
      <sub>移动端统一设置中心（网关设置 / AntiGravity / ChatGPT 三段切换与多池额度监控）</sub>
    </td>
  </tr>
</table>

---

## 项目简介

**AnGe-Antigravity** 是基于 Go 单二进制（CLI 命令 `aggy`）构建的远程开发网关与统一增强工作台。现在它已从单引擎升级为**可配置的双引擎工作台**：同一套网关可同时接入本机的 **Antigravity** 与 **ChatGPT（Work / Codex 本地项目任务）**，PC、手机、平板浏览器及 iOS / Android 客户端全部统一接入，添加到桌面或主屏幕的应用名称为 **`AnGe-Gravity`**。

项目移除了第三方公网穿透、云端中继与默认外部推送外联，专注于**纯私网（局域网 / Tailscale / WireGuard / ZeroTier）**与**自建反向代理（Nginx / Caddy / Traefik / Lucky）**部署，对话、代码文件与访问凭据只流转在你自己的主机与设备之间。

---

## 双引擎接入：同时支持 Antigravity 与 ChatGPT · Codex

管理员可在 `/admin` 的「接入平台」面板按需启用平台，网关支持三种组合并即时生效：

| 运行模式 | 适用场景 | 行为说明 |
| :--- | :--- | :--- |
| **双引擎同开（推荐）** | 宿主机同时使用 Antigravity 与 ChatGPT.app | 在 `/admin` 指定默认进入平台；桌面与移动端工作台左上角提供平台下拉菜单随时热切换，并显示另一平台的在线状态与待审批数字角标。 |
| **仅开 Antigravity** | 仅使用 Antigravity | 与历史版本保持一致，不启动任何 Codex 守护进程。 |
| **仅开 ChatGPT · Codex** | 宿主机未安装或未启动 Antigravity | 彻底关闭 Antigravity 进程探测与轮询，网关直接提供内嵌的 `/chatgpt` 响应式工作台。 |

### ChatGPT · Codex 原生接管与核心能力

- **启用前运行条件预检（Preflight Gate）**：在 `/admin` 勾选启用 `Antigravity` 或 `ChatGPT · Codex` 时，网关实时检测客户端/同源 `codex` 二进制、协议支持、账号登录态与接管状态；缺少硬性条件时当场拦截并提示具体缺失项。
- **macOS 桌面 `ChatGPT.app` 实时接管**：调用与 `/Applications/ChatGPT.app` 同源的 `codex` 二进制拉起共享 `codex app-server daemon`（通过官方 `proxy --sock` 通信并自动配置 `CODEX_APP_SERVER_USE_LOCAL_DAEMON=1`）。在电脑上发起的 Codex 任务，离开电脑后可在手机端直接接续：
  - 查看实时流式输出、推理摘要、命令执行日志与代码 Diff；
  - 任务运行中途支持 `turn/steer` 插话引导与 `turn/interrupt` 停止；
  - 远程批准命令执行与文件补丁（审批带幂等校验与高危分级，批准后桌面弹窗同步关闭）；
  - 顶栏提供三态接管指示灯与一键重挂，并内置 `ChatGPT.app` 更新哨兵防止升级后 daemon 分脑。
- **零构建自托管 `/chatgpt` 工作台**：内置原生前端，与 Antigravity 工作台共享同一套视觉语言、全局圆角与浅/深色主题。支持任务/已完成/项目三栏筛选、定时任务（Automations）、插件管理、模型与推理强度选择、沙盒权限上限控制、5 小时 / 每周额度监控、轮次导航以及全屏单行悬浮输入胶囊。
- **跨引擎共享网关基建**：
  - 统一扫码配对、反向代理鉴权与公网可选 AES-256-GCM 端到端加密（E2EE）；
  - 跨引擎通知深链（`cx_<threadId>`）：手机收到 APNs / WebPush / Android 锁屏提醒后点击直达对应引擎的会话与审批卡片；
  - 共享跨端漫游草稿、大附件上传、宿主机工作区/Git 分支切换与文件预览、按引擎引用计数的防休眠守护，以及 `aggy hub` / `aggy node` 异构双引擎多机聚合。

> **能力边界说明**：`ChatGPT · Codex` 引擎接入的是本机 `ChatGPT.app` 的本地项目任务（Work / Codex），不包含纯云端 `chatgpt.com` 网页闲聊会话；Windows 平台因不支持共享 Unix Socket daemon，暂不支持桌面接管模式。

---

## 其他核心特性

- **统一工作台体验（全端一套界面）**：
  - PC、平板、手机浏览器及原生客户端共享同一套增强工作台，支持安装为 `AnGe-Gravity` 桌面/主屏应用；
  - **主对话全屏沉浸模式**：标题栏一键全屏/恢复，底部收起为单行居中悬浮输入胶囊（运行态实时展示工作状态），点击展开并自动留出底部滚动边距；
  - **产物文档智能翻译**：打开非目标语言产物自动翻译，整篇已是目标语言时自动保持按钮禁用避免误触；
  - **效率增强套件**：统一设置中心（顶部 `网关设置 / AntiGravity / ChatGPT` 三段切换，集成多账号额度、Token 价值统计、AI 辅助与外观圆角）、轮次大纲跳转、移动端紧凑 `^ 当前/总计 v` 轮次导航、跨端草稿箱同步与私网直连文件流式下载。
- **零第三方公网中继**：默认不外联任何调度器、隧道或推送中继，离线私网可直接运行。
- **开箱即用的私网与多机聚合**：
  - 原生识别 RFC 1918 局域网（`10/8`、`172.16/12`、`192.168/16`）、**Tailscale CGNAT (`100.64.0.0/10`)**、`*.ts.net`、`.local` 与 IPv6 ULA；
  - 支持 IPv4/IPv6 双栈监听（`-ipv6`）、可选原生 HTTPS（`-tls-cert` / `-tls-key`，证书每 30 秒热重载）以及纯私网多机集群（`aggy hub` / `aggy node`）。
- **反向代理安全适配（Nginx / Caddy / Traefik）**：
  - `MULTIGRAVITY_PUBLIC_URL`（或 `-public-url`）统一驱动配对二维码、多端点下发与 Origin 白名单，兼容自定义高位端口；
  - `MULTIGRAVITY_TRUSTED_PROXIES` 信任独立反代主机/容器网段，准确解析 `X-Forwarded-*`、`Forwarded` 与 PROXY protocol v1/v2；
  - `/admin` 首次初始化限制本机/私网直连（或携带 `MULTIGRAVITY_ADMIN_TOKEN`），杜绝反代暴露期间被抢注；可选开启 `MGY_FORCE_E2EE=1` 在 HTTPS 之上叠加应用层 E2EE。
- **macOS 原生应用包安装与稳定签名**：`make install-local` 与 `aggy update` 在 macOS 上将网关安装为带稳定开发者签名的 `~/Applications/AnGe-Gravity.app`（CLI 软链至 `~/.local/bin/aggy`），避免 macOS TCC 权限反复弹窗，升级失败时自动回滚。

---

## 快速开始

### 1. 从源码编译安装（推荐）

需要 Go 1.24+ 环境：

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

### 3. 开启双引擎与扫码配对

1. **本机打开配置台**：访问 `http://127.0.0.1:58900/admin`，首次设置管理密码。
2. **启用平台引擎**：在「接入平台」页签确认本机运行条件预检绿灯，按需开启 `Antigravity` 和/或 `ChatGPT · Codex`，并选定默认打开平台。
3. **本机访问工作台**：直接访问 `http://127.0.0.1:58900`（`/desktop` 为 Antigravity，`/chatgpt` 为 ChatGPT · Codex，本机回环直连免配对）。
4. **手机/平板扫码接入**：在 `/admin` 的「扫码配对」页签或终端运行 `aggy pair -open` 展示高清二维码，使用手机浏览器或 iOS / Android 客户端扫码配对。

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

> **反代安全说明**：网关会自动检测 `X-Forwarded-For` / `X-Forwarded-Proto` / `X-Forwarded-Host` / `Forwarded` 等代理头，所有经反向代理进入的请求均强制要求设备配对凭据，不会误触发本机或私网免密策略。

---

## 私网组网（Tailscale / WireGuard / 局域网）

- **局域网直连**：手机/平板与宿主机在同一 Wi-Fi 时，直接访问 `http://<局域网IP>:58900` 或扫码配对即可。
- **Tailscale / WireGuard**：网关自动识别 `100.64.0.0/10`（Tailscale IPv4）、`*.ts.net` 与 IPv6 ULA，支持 WebSocket 直连与跨节点 `aggy hub` / `aggy node` 双引擎集群聚合。
- **私网免密开关（可选）**：仅推荐在完全可信的家庭或个人 WireGuard/Tailscale 私网下通过 `aggy lan` 开启 `MULTIGRAVITY_TRUST_LAN=1`（反代流量不受此开关影响，且免密会话下禁止 Codex 沙盒提权）。

---

## 常用命令与环境变量

### CLI 命令

| 命令 | 说明 |
| :--- | :--- |
| `aggy` / `aggy run` | 启动网关主服务 |
| `aggy pair [-open \| -png \| -copy \| -uri]` | 签发新设备配对码 / 高清二维码 |
| `aggy lan` | 交互式配置私网安全配对策略 |
| `aggy list` / `aggy clear all` | 查看或吊销已配对设备 |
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
| `MULTIGRAVITY_TRUST_LAN` | `0` | 私网直连免配对（反代流量始终需要鉴权） |
| `MULTIGRAVITY_ADMIN_TOKEN` | 自动生成 | 管理员 Bearer Token |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` | `""` | 可选原生 HTTPS 证书与私钥（独立端口 `MGY_TLS_PORT=58943`） |
| `MGY_FORCE_E2EE` | `0` | 设为 `1` 为反代/外部流量强制启用应用层 E2EE 加密 |

---

## 开发与测试

```bash
# 运行全部 Go 静态检查与竞态单测
go vet ./...
go test -race -count=1 ./...

# 校验内嵌前端（含 ChatGPT · Codex 工作台与桌面增强脚本）语法及单测
for f in web/js/*.js web/sw.js web/admin.js web/_chatgpt/assets/*.js internal/proxy/*.js; do node --check "$f"; done
node --test web/media_render_test.mjs web/chatgpt_workbench_test.mjs web/chatgpt_ui_parity_test.mjs web/desktop_drafts_p0_test.mjs
```

---

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
