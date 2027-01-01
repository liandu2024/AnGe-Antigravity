# AnGe-Antigravity v2.0.0

## 主要更新

- **多用户账号与项目级权限隔离。** 网关从单一设备配对升级为多用户账号模式。管理员可在 `/admin` 创建和停用成员，按人控制 Antigravity 与 ChatGPT · Codex 平台开关、可访问的项目白名单、新建项目权限以及命令执行/沙盒上限。权限变更或禁用账号后会立即断开对应成员的活跃连接。
- **标准 OIDC 单点登录（Web 与移动端）。** 支持接入 Authentik、Keycloak、Authelia 等标准 OIDC 提供方，使用本地 AES-256-GCM 密钥封存 Client Secret，并提供在线 Discovery 探测与自动回调地址生成。首次通过 OIDC 登录的新账号默认零权限，等待管理员授权后再进入工作台；遇到同名或同邮箱冲突时拒绝自动合并。移动端通过系统浏览器与 PKCE 一次性交换码完成登录，后端增加 Provider 缓存与回调防断连复用。
- **分角色个人设置与会话管理。** 普通成员打开设置页仅展示「我的信息」「外观与任务」「提醒偏好」「关于」四项，可自助修改昵称与邮箱、改密、绑定或解绑 OIDC，并查看或踢出各端登录会话。管理员保留完整的平台接入、成员管理、OIDC 与网络配置面板。
- **适配 Antigravity 2.43+ 原生多语言并精简代理层。** 直接启用 Antigravity 客户端自带的多语言资源包，移除大量过时的静态汉化词典、全页 DOM 翻译监听与旧版排序脚本。`/main.js` 恢复跨语言单份缓存，首屏加载和运行开销更低。
- **ChatGPT · Codex 共享 Daemon 零重启接管与体验对齐。** macOS 升级或重启网关时不再重启 `ChatGPT.app`，直接连接本机共享 `codex app-server daemon`。补全工具输出渲染、项目权限过滤以及与 Antigravity 工作台一致的左下角设置/语言/账号底栏。
- **本机恢复命令。** 新增 `aggy reset-password [--user <用户名>]` 与 `aggy oidc disable`，方便在本机忘记密码或 OIDC 提供方异常时快速恢复访问。

### 升级提示（重大变更）

- **架构升级，所有设备需重新登录。** 设备扫码配对、私网免密登录和旧 E2EE 中继已在 v2.0.0 下线。升级前请先备份数据目录（默认 `~/.agy`），并同步更新网关与 iOS / Android 客户端（最低要求 v2.0.0）。
- **已有管理员密码平滑沿用。** 若 v1.9 已设置管理后台密码，升级后直接使用用户名 `admin` 与原密码登录即可；未设置过密码的主机首次打开 `/admin` 时初始化 `admin` 密码。
- **获取方式。** 网关可使用 `aggy update` 更新。iOS 提供未签名 IPA，需自行签名安装。本次公开发行不含已签名的 Android APK。

## Highlights

- **Multi-user accounts and project-level RBAC.** Replaces single-host QR pairing with local accounts and role-based access control. Administrators manage members in `/admin`, granting per-user access to Antigravity or ChatGPT · Codex, selected project allowlists, project creation permissions, and execution/sandbox ceilings. Permission updates and account suspensions terminate active connections immediately.
- **Standard OIDC SSO across web and mobile.** Supports Authentik, Keycloak, Authelia, and other standard OIDC providers with locally sealed Client Secrets (AES-256-GCM), live discovery tests, and conflict-safe onboarding where new OIDC users start with zero permissions until approved. Mobile apps sign in via system browsers using single-use PKCE exchange codes, backed by provider caching and disconnect-resilient callback handling.
- **Role-scoped settings and session control.** Members see a focused settings view for profile details (display name and email), password changes, OIDC linking, appearance, notifications, active session revocation, and About. Administrators retain full platform, user, OIDC, and network controls.
- **Native Antigravity 2.43+ i18n and leaner proxy layer.** Switches to Antigravity's built-in locale bundles and removes legacy static translation dictionaries, full-page DOM observers, and obsolete sorting patches, returning `/main.js` to a single shared cross-locale cache.
- **Non-disruptive ChatGPT · Codex daemon attach.** Gateway restarts and upgrades on macOS reuse the shared local `codex app-server daemon` without restarting `ChatGPT.app`, alongside aligned workbench footers, tool output rendering, and project-scoped access filtering.
- **Local recovery CLI.** Adds `aggy reset-password [--user <username>]` and `aggy oidc disable` for direct host recovery.

### Upgrade notes (breaking changes)

- **Breaking auth change — re-login required.** QR device pairing, passwordless LAN trust, and the legacy E2EE relay are removed in v2.0.0. Back up `~/.agy` before upgrading and update the gateway together with your iOS and Android apps (minimum client version: v2.0.0).
- **Existing admin password preserved.** Hosts that already configured a v1.9 console password can sign in as `admin` with that same password. Fresh installs set the `admin` password on first visit to `/admin`.
- **Distribution.** Update the gateway with `aggy update`. The attached iOS IPA is unsigned and requires your own signature. This public release does not include a signed Android APK.
