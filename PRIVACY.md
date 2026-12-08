# Privacy Policy / 隐私政策

**Effective Date / 生效日期:** 2026-12-08  
**Project / 项目:** AnGe-Antigravity (`https://github.com/liandu2024/AnGe-Antigravity`)

## 1. Local & Private-Network First / 本地与私网优先

AnGe-Antigravity operates as a self-hosted gateway running directly on your own computer. It does **not** connect to any built-in public tunnel, third-party relay server, analytics service, or crash telemetry service by default.

AnGe-Antigravity 是运行在您自己主机上的自托管网关，默认**不会**连接任何第三方公网穿透、云端中继、数据统计或遥测服务。

## 2. Data Storage / 数据存储

All conversations, workspace files, device pairing credentials (`~/.agy/auth_store.json`), E2EE keys (`~/.agy/e2ee_identity.json`), and admin console hashes (`~/.agy/admin_console.json`) remain solely on your own host and your paired devices.

所有会话记录、工作区文件、设备配对凭证、E2EE 密钥与配置台哈希密码均仅保存在您的本机与已配对设备中。

## 3. Reverse Proxy & Optional Features / 反向代理与可选功能

- When you deploy AnGe-Antigravity behind your own reverse proxy (Nginx / Caddy / Traefik), network traffic flows exclusively between your client devices and your proxy/host. You may optionally enable `MGY_FORCE_E2EE=1` to add application-layer AES-256-GCM encryption.
- Push notifications (APNs / FCM) are disabled by default and are only used if you explicitly configure your own relay/endpoint.
- Optional version update checks query GitHub Releases (`liandu2024/AnGe-Antigravity`) and can be disabled completely by setting `MULTIGRAVITY_UPDATE_CHECK=0`.

## 4. Contact / 反馈渠道

For privacy questions or security reports, please open an issue or private advisory at:  
https://github.com/liandu2024/AnGe-Antigravity
