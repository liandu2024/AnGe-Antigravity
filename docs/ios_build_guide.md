# AnGe-Antigravity iOS 原生应用本地构建与真机调试指南

> 🌐 **简体中文** | [English](ios_build_guide_en.md)

> 💡 **说明**：本指南面向希望从源码编译、二次开发或自行重签真机调试 iOS 原生客户端的开发者。日常使用也可直接通过 Safari 访问网关内置的 Web / PWA 工作台。

---

## 🛠️ 1. 环境准备要求

- **操作系统**：macOS Sequoia (15.0) 或更高版本
- **开发工具**：Xcode 16.0+（当前 `v1.3.0` 推荐使用最新 Xcode 26 / 27，以完整支持 Liquid Glass 视觉与 **iPhone Duo** 折叠形态 SDK）
- **部署目标**：**iOS 18.0+**（自动兼容 iOS 18 回退样式、iOS 26 Liquid Glass 以及 iOS 27.1+ iPhone Duo 折痕分栏）
- **调试设备**：物理 iPhone / iPad（iOS 18.0+）或 Xcode Simulator（iOS 18.0+）
- **Apple ID**：支持个人免费 Apple 账号（7 天有效期本地调试）或付费 Apple Developer Program 账号

> **关于自签与推送权限**：本项目默认不外联任何第三方 APNs 推送中继服务器，私网与反向代理对话及前台体验完全正常。如需远程 APNs 推送，可配合付费 Apple 开发者账号部署私有 APNs 转发端点，并在网关 `.env` 中配置 `APNS_ENABLED=1` 与 `APNS_RELAY_URL`。

---

## 📂 2. 工程目录结构

iOS 原生客户端位于仓库根目录的 `ios/` 下，包含主 App 与 Widget/Live Activity 扩展两个 Target：

```text
ios/
├── Multigravity.xcodeproj          # Xcode 主工程（含 Multigravity & ActivityExtension 双 Target）
├── Info.plist                      # 主应用 Info.plist
├── ActivityExtension-Info.plist    # 灵动岛 / 锁屏实时活动 / 小组件扩展 Info.plist
├── Multigravity/                   # 主应用 SwiftUI 源码与资源
│   ├── Models/                     # 协议模型、会话状态、Live Activity 属性与小组件共享模型
│   ├── ViewModels/                 # 核心状态机、流式渲染与配额引擎
│   ├── Services/                   # 网络层、WS 长连接、语音通话与内置 Demo/ 离线演示数据
│   ├── Views/                      # 对话流、审批卡片、Swarm 蜂群、配额看板、设置与 iPhone Duo 布局
│   ├── Resources/                  # 离线 KaTeX/mhchem 资源与系统提示音效
│   └── Assets.xcassets/            # 应用图标与配色资产
└── ActivityExtension/              # WidgetKit & ActivityKit 扩展
    ├── AgentActivityView.swift     # 灵动岛 & 锁屏实时活动视图（含三档摘要隐私控制）
    ├── AgentStatusWidgetView.swift # 活跃对话监控小组件
    ├── QuotaWidgetView.swift       # 全尺寸 5h/7d 额度小组件（含 CarPlay / StandBy）
    └── Localizable.xcstrings       # 四语本地化字符串
```

---

## 🚀 3. 打开工程与 SPM 依赖解析

1. **打开工程**：
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **自动解析 Swift Package 依赖**：
   工程使用纯原生 **Swift Package Manager (SPM)**（无 CocoaPods / Carthage），仅引入相册多选库 **`ZLPhotoBrowser`**。Xcode 打开后会自动拉取；若网络中断，可在菜单栏手动执行 **File ➔ Packages ➔ Resolve Package Versions**。

---

## ✍️ 4. 一键参数化 Bundle ID 与配置签名

工程已将主应用与扩展的 Bundle ID 统一参数化为 **`APP_BUNDLE_ID_BASE`**，无需逐个 Target 手改：

1. 在 Xcode 左侧导航栏点击顶部的 **`Multigravity` 蓝底工程图标**；
2. 选中 **PROJECT ➔ Multigravity ➔ Build Settings**，搜索 **`APP_BUNDLE_ID_BASE`**，改为你的专属前缀（例如 `com.yourname.multigravity`）：
   - 主 Target `Multigravity` 会自动生效为 `$(APP_BUNDLE_ID_BASE)`；
   - 扩展 Target `ActivityExtension` 会自动生效为 `$(APP_BUNDLE_ID_BASE).ActivityExtension`。
3. 分别进入 `Multigravity` 与 `ActivityExtension` 的 **Signing & Capabilities**：
   - 勾选 **Automatically manage signing**，选择你的 **Team**（个人 Apple ID）；
   - *仅限免费个人 Apple ID*：如遇 Push Notifications / App Groups 能力受限报错，可移除主 Target 的 `Push Notifications` 能力；若仅需调试主 App，也可暂时从 Embed Foundation Extensions 中移除 `ActivityExtension`。

---

## 📱 5. 真机连接与无线调试避坑

1. 使用数据线将 iPhone / iPad 连接 Mac，在手机端点击 **「信任此电脑」**；
2. 确认已在手机端开启 **设置 ➔ 隐私与安全性 ➔ 开发者模式**；
3. 在 Xcode 顶部设备栏选择你的真机。

> 🚨 **无线调试常见排错**：
> - 若 Mac 已插有线以太网且无线调试出现设备 `unavailable` 或 `RSD` 超时，建议先关闭 Mac 本机 Wi-Fi，避免双网卡引发 mDNS/Bonjour 非对称路由；
> - 确保系统代理（Clash / Surge 等）已绕过 `localhost`、`*.local`、`*.coredevice.local` 及内网网段（`192.168.0.0/16`、`10.0.0.0/8`、`172.16.0.0/12`）。

---

## 🔨 6. 本地构建与无头编译校验

### 方式 A：Xcode 图形界面安装真机
直接按 **`Cmd + R`** 编译并安装到手机。首次安装如提示「不受信任的开发者」，前往手机 **设置 ➔ 通用 ➔ VPN 与设备管理** 信任对应开发者证书即可。

### 方式 B：命令行无头编译校验（不触发签名，`/tmp` 隔离缓存）

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

终端输出 `** BUILD SUCCEEDED **` 即表示 iOS 工程编译通过。

---

## 🔑 7. 启动网关并登录

1. 在电脑终端启动 AnGe-Gravity 网关：
   ```bash
   aggy
   ```
2. 在电脑浏览器打开 `http://127.0.0.1:58900/admin`，完成首次初始化或确认现有账号。
3. 在 iPhone 上输入手机可达的网关地址，保存后使用账号密码或已启用的 OIDC 登录。升级时需同步更新客户端和网关。
