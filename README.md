# AnGe-Antigravity (`agy`)

<p align="center">
  <strong>专为私网与反向代理打造的 Antigravity 统一远程网关与增强工作台（AnGe-Gravity）</strong>
</p>

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp;
  <a href="README_EN.md">English</a> &nbsp;|&nbsp;
  <a href="docs/README.md">文档中心</a> &nbsp;|&nbsp;
  <a href="SECURITY.md">安全架构</a>
</p>

---

## 界面预览

### 桌面端统一工作台

![桌面端统一工作台](docs/screenshots/desktop-workbench.png)

### 主对话全屏模式与单行悬浮输入胶囊

![主对话全屏模式](docs/screenshots/desktop-fullscreen.png)

### 统一设置中心（额度监控 · Token 统计 · 智能翻译 · 外观圆角）

![统一设置中心](docs/screenshots/control-center.png)

### 移动端统一工作台（手机端自适应）

<table>
  <tr>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-home.png" alt="移动端首页与任务列表" width="260" />
      <br />
      <sub>移动端首页与任务列表（支持一键添加到主屏幕 <code>AnGe-Gravity</code>）</sub>
    </td>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-workbench.png" alt="移动端对话工作台" width="260" />
      <br />
      <sub>移动端对话工作台（紧凑 <code>^ 轮次 v</code> 导航、跨端草稿箱、上下文仪表）</sub>
    </td>
    <td align="center" width="33%">
      <img src="docs/screenshots/mobile-control-center.png" alt="移动端统一设置中心" width="260" />
      <br />
      <sub>移动端统一设置中心（额度监控、Token 统计、AI 辅助、外观与提醒）</sub>
    </td>
  </tr>
</table>

### 网关配置台（`/admin`）

![网关配置台 /admin](docs/screenshots/admin-console.png)

---

## 项目简介

**AnGe-Antigravity** 是基于 Go 单二进制构建的 **Antigravity 远程伴侣与统一工作台增强网关**。PC、手机与平板浏览器全部统一接入同一套增强工作台，添加到桌面或主屏幕的应用名称统一为 **`AnGe-Gravity`**。

本项目**彻底移除第三方公网穿透、云端中继与外部推送默认外联**，专注于**纯私网（局域网 / Tailscale / WireGuard / ZeroTier）**与**自建反向代理（Nginx / Caddy / Traefik / Lucky）**部署，确保全部对话、代码文件与访问凭据仅流转于您自己的主机与设备之间。

---

## 核心特性

- **统一工作台体验（全端一套界面）**：
  - PC、平板、手机统一接入增强版 Antigravity 工作台，不再维护割裂的旧版独立 PWA；
  - 支持添加到主屏幕 / 桌面应用安装（统一命名 `AnGe-Gravity`），支持离线检测与 E2EE Service Worker 媒体桥接；
  - **主对话全屏沉浸模式**：标题栏一键全屏/恢复，底部收起为四周 `8px` 均匀内边距的单行悬浮输入胶囊（运行态实时展示 `[动态图标] 工作中... | 输入任意内容`），点击展开并动态适配底部滚动安全边距；代码/文件全屏自动隐藏原生悬浮框避免遮挡；
  - **产物文档（Artifact）智能翻译**：打开非目标语言产物自动翻译，整篇已是目标语言时翻译按钮自动置灰禁用且不误触发；
  - **效率增强套件**：统一控制中心（多账号额度、Token 价值统计、AI 辅助、全局圆角与主题）、轮次大纲与虚线圆角跳转高亮、移动端紧凑 `^ 当前/总计 v` 轮次导航、跨端草稿箱同步、私网直连无限制文件预览与流式下载。
- **零第三方公网中继**：默认不连接任何外部调度器、隧道或推送中继；无后台下载 `cloudflared`，离线私网可开箱运行。
- **开箱即用的私网支持**：
  - 原生支持 RFC 1918 局域网（`10/8`、`172.16/12`、`192.168/16`）、**Tailscale CGNAT (`100.64.0.0/10`)**、`*.ts.net`、`.local` 及 IPv6 ULA；
  - 支持 IPv4/IPv6 双栈监听（`-ipv6`）与可选原生 HTTPS 直出（`-tls-cert` / `-tls-key`，支持 ACME 证书每 30 秒热重载）；
  - 支持纯私网多机聚合集群（`agy hub` / `agy node`）。
- **深度适配反向代理（Nginx / Caddy / Traefik）**：
  - 通过 `MULTIGRAVITY_PUBLIC_URL`（或 `-public-url`）统一驱动配对二维码、多端点下发与 Origin 白名单；
  - 通过 `MULTIGRAVITY_TRUSTED_PROXIES` 信任独立主机/容器/软路由上的反代 IP 或 CIDR，准确解析 `X-Forwarded-For`、`X-Real-IP`、RFC 7239 `Forwarded`、`X-Forwarded-Host` 与 PROXY protocol v1/v2；
  - 自动兼容高位端口反代、HTTPS Cookie `Secure` / HSTS、WebSocket 与长连接流式响应；
  - `/admin` 配置台首次初始化严格限制为本机/私网直连（或携带 `MULTIGRAVITY_ADMIN_TOKEN`），杜绝反代暴露期间被抢注；
  - 可选开启 `MGY_FORCE_E2EE=1`，在 HTTPS 之上为自建反代/CDN 叠加应用层 AES-256-GCM 端到端加密。

---

## 快速开始

### 1. 从源码编译安装（推荐）

需要 Go 1.24+ 环境：

```bash
git clone https://github.com/liandu2024/AnGe-Antigravity.git
cd AnGe-Antigravity

# 编译单二进制（自动内嵌前端增强资源）
make build

# 安装到 ~/.local/bin/agy
make install-local
```

### 2. 启动网关

```bash
# 默认监听 :58900（全网卡 IPv4）
agy

# 仅监听本机（推荐配合同机 Nginx / Caddy 反向代理）
agy -host 127.0.0.1 -port 58900 -public-url https://agy.example.com

# 开启 IPv4/IPv6 双栈监听
agy -ipv6

# 安装为开机自启后台服务
agy service install
```

### 3. 本地 / 私网访问与配对

- **本机访问**：浏览器直接打开 `http://127.0.0.1:58900`（本机回环直连免配对）。
- **配置台 `/admin`**：在本机或私网打开 `http://127.0.0.1:58900/admin`，首次设置管理密码后，可一键选择局域网/Tailscale IP、配置反向代理地址、热刷新二维码及管理已配对设备。
- **终端发码**：运行 `agy pair` 或 `agy pair -open` 在浏览器展示高清配对二维码。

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

### Caddy（最简，自动 HTTPS 与 WebSocket 透传）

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

> **反代安全说明**：网关会自动检测 `X-Forwarded-For` / `X-Forwarded-Proto` / `X-Forwarded-Host` / `Forwarded` 等代理头，所有经反向代理进入的请求均强制要求设备配对凭据，绝不会误触发本机或私网免密策略。

---

## 私网组网（Tailscale / WireGuard / 局域网）

- **局域网直连**：手机/平板与宿主机在同一 Wi-Fi 时，直接访问 `http://<局域网IP>:58900` 或扫码配对即可。
- **Tailscale / WireGuard**：网关自动识别 `100.64.0.0/10`（Tailscale IPv4）与 `*.ts.net`、IPv6 ULA，支持直接访问 WebSocket 与跨节点 `agy hub` / `agy node` 集群聚合。
- **私网免密开关（可选）**：仅推荐在完全可信的家庭或个人 WireGuard/Tailscale 私有网络下通过 `agy lan` 开启 `MULTIGRAVITY_TRUST_LAN=1`（反代流量不受此开关影响）。

---

## 常用命令与环境变量

### CLI 命令

| 命令 | 说明 |
| :--- | :--- |
| `agy` / `agy run` | 启动网关主服务 |
| `agy pair [-open \| -png \| -copy \| -uri]` | 签发新设备配对码 / 高清二维码 |
| `agy lan` | 交互式配置私网安全配对策略 |
| `agy list` / `agy clear all` | 查看或吊销已配对设备 |
| `agy hub` / `agy node` | 启动或管理多机私网聚合集群 |
| `agy service install \| status \| restart` | 安装与管理开机后台服务 |
| `agy update` | 检查并在线更新网关版本 |
| `agy cockpit` | 配置本地额度监控 |
| `agy help` | 查看完整参数说明 |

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
# 运行全部 Go 单元测试与静态检查
go vet ./...
go test ./...

# 校验内嵌前端与桌面增强脚本语法
for f in web/js/*.js web/sw.js web/admin.js internal/proxy/*.js; do node --check "$f"; done
```

---

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
