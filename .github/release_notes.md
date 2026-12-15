# AnGe-Antigravity v1.5.0

## 主要更新（中文）

### 全新 iOS & Android 原生 PWA 壳客户端
- **100% 统一桌面端增强工作台**：彻底移除旧版双端手写原生 UI 及冗余依赖，iOS（`WKWebView` + SwiftUI，零第三方依赖）与 Android（Chromium `WebView` + Jetpack Compose）全面封装当前 Desktop PWA 工作台，竖屏单栏 / 横屏双栏与电脑端完全一致。
- **原生扫码与相册离线识图**：iOS 接入原生 `AVCaptureSession` 扫码与 `PHPicker` + CoreImage `CIDetector` 相册识图；Android 接入 ZXing 相机扫码与 `MultiFormatReader` 相册离线解图，支持扫码直填自动登录与跨主机自动切换。
- **多主机管理与线路容错**：支持保存多台电脑网关、LAN 与公网/中继备用地址自动回退、局域网自签证书自动放行、原生文件下载、Android 返回键优先关弹窗/回列表及状态栏明暗背景实时联动。
- **统一品牌标识与图标精修**：iOS 与 Android Direct 渠道统一包名为 `com.ange.gravity`、应用名为 **`AnGe-Gravity`**，全套自适应/传统/iOS 图标重绘并留足四周安全内边距。

### 配对界面重构（常驻扫码）
- **常驻二维码配对入口**：直连配对页与 E2EE 中继配对页均升级为常驻「扫描配对二维码」「从相册识别二维码」操作区，并内置输入框一键「粘贴」与原生壳内「切换主机」快捷入口；浏览器端同步支持内置相机实时扫码与图库识码。

### Antigravity 2.40.0 全面适配与体验增强
- **完整接入 Antigravity 2.40.0**：同步补齐 19 个新增 Language Server RPC 接口（共 397 个接口全覆盖），修复全部 5 处上游 `DesktopConvOrder` 注入签名漂移，支持 `model_availabilities` 可用性展示。
- **控制中心与提示词缓存保活（Prompt Cache Keep-Alive）**：按项目统一视觉系统重写控制中心分页与缓存保活配置界面。
- **交互与多媒体精修**：音视频与 SVG 等媒体统一固定为单次播放；修复竖屏顶栏「跨端草稿箱」内联定位导致的闪烁问题；完善附件拖拽排序、Swarm 侧栏与斜杠指令智能翻译。

---

## Highlights (English)

- **All-New Native iOS & Android PWA Shell Apps**: Replaced the legacy hand-coded native clients with ultra-lean native `WKWebView` (SwiftUI, zero third-party deps) and Chromium `WebView` (Jetpack Compose) shells running the full Desktop PWA workbench in portrait and landscape, unified under bundle/application ID `com.ange.gravity` and display name **`AnGe-Gravity`** with freshly calibrated safe-padded icons.
- **Redesigned Pairing Screen with Persistent QR Scan**: Both direct and E2EE relay pairing screens now permanently feature primary **Scan Pairing QR Code** and **Decode QR from Photos** actions, one-tap clipboard paste, and native **Switch Host** access—backed by native iOS (`AVCaptureSession` + `CIDetector`), Android (ZXing camera + offline image decoder), and web camera/photo QR decoding.
- **Antigravity 2.40.0 Full Compatibility**: Ported all 19 new Language Server RPCs (`397` total), repaired all 5 drifted `DesktopConvOrder` injection signatures, and delivered redesigned Control Center tabs, Prompt Cache Keep-Alive controls, and model availability badges.
- **Quality & Polish**: Single-play media playback across audio/video/SVG, flicker-free portrait header mounting for the cross-device drafts inbox button, attachment reordering, and enhanced Swarm/slash-command translation.
