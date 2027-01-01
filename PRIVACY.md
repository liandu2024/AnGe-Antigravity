# Privacy Policy / 隐私政策

**Effective Date / 生效日期:** 2026-12-08  
**Project / 项目:** AnGe-Antigravity (`https://github.com/liandu2024/AnGe-Antigravity`)

## 1. Local & Private-Network First / 本地与私网优先

AnGe-Antigravity operates as a self-hosted gateway running directly on your own computer. It does **not** connect to any built-in public tunnel, third-party relay server, analytics service, or crash telemetry service by default.

AnGe-Antigravity 是运行在您自己主机上的自托管网关，默认**不会**连接任何第三方公网穿透、云端中继、数据统计或遥测服务。

## 2. Data Storage / 数据存储

Conversation records and workspace files remain on your own host and connected devices. The gateway stores accounts, password hashes, permissions and OIDC settings in `~/.agy/users.json` by default. Session records are in `~/.agy/sessions.json`. Clients store a login cookie. On upgrade from v1.9, the gateway imports the existing admin password hash and keeps a backup of the original console configuration.

会话记录和工作区文件保存在您自己的主机与已连接设备中。网关默认将账号、密码哈希、权限和 OIDC 配置保存在 `~/.agy/users.json`，将登录会话保存在 `~/.agy/sessions.json`。客户端保存登录 Cookie。从 v1.9 升级时，网关会导入已有管理密码的哈希并保留原配置备份。

## 3. Reverse Proxy & Optional Features / 反向代理与可选功能

- When you use a reverse proxy, it handles traffic between your devices and gateway. Version 2 retires the optional application-layer E2EE relay.
- If you enable OIDC, your browser and gateway communicate with the configured identity provider during sign-in. The gateway uses identity claims to link or create the local account.
- 使用反向代理时，代理会处理设备与网关之间的流量。v2 已移除旧版可选的应用层 E2EE 中继。
- 启用 OIDC 后，浏览器和网关在登录时会与配置的身份提供方通信。网关使用返回的身份信息关联或创建本地账号。
- Push notifications (APNs / FCM) are disabled by default and are only used if you explicitly configure your own relay/endpoint.
- Optional version update checks query GitHub Releases (`liandu2024/AnGe-Antigravity`) and can be disabled completely by setting `MULTIGRAVITY_UPDATE_CHECK=0`.

## 4. Contact / 反馈渠道

For privacy questions or security reports, please open an issue or private advisory at:  
https://github.com/liandu2024/AnGe-Antigravity
