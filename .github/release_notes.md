# AnGe-Antigravity v1.4.0

## 主要更新（中文）

### 统一工作台架构
- **移除旧版独立 PWA 前端**：PC、手机、平板全部统一接入增强版 Antigravity 工作台，不再维护多套前端版本，二进制体积更精简。
- **统一桌面应用名称**：所有多语言 Manifest 与 Web App 元信息统一命名为 **`AnGe-Gravity`**（`start_url: "/"`），旧 `/pwa` 快捷方式自动 302 跳转至 `/`，旧 `/manifest-desktop*.json` 自动平滑兼容。

### 全屏沉浸模式与交互体验
- **主对话区全屏切换**：主会话标题栏新增全屏/恢复按钮，支持全视口沉浸式阅读与单行悬浮输入胶囊（工作态实时显示 `[动态图标] 工作中... | 输入任意内容`，联动实时 DOM、会话元数据与侧栏运行态）。
- **悬浮输入框精修**：四周统一 `8px` 内边距、移除外层双包边、展开时按实际高度动态计算底部滚动安全边距，确保最后一条回复与操作栏不被遮挡；文件/侧栏全屏时自动隐藏原生悬浮框，代码与文档阅读零遮挡。
- **侧栏全屏顶部防重叠**：修复侧栏全屏且收起左侧导航栏时，顶部标签栏与左上角按钮重叠的问题。

### 智能辅助与细节增强
- **产物文档（Artifact）智能自动翻译**：打开非目标语言文档时自动翻译；整篇主体已是目标语言（如简体中文技术清单夹带英文括注/代码标识符）时翻译按钮自动置灰禁用且不误触发翻译。
- **移动端轮次导航与跳转高亮**：窄屏紧凑展示 `^ 当前/总计 v` 轮次导航；轮次跳转高亮升级为半透明设计系统底色 + 虚线描边 + 跟随全局圆角。
- **跨端草稿与大文件直连**：优化跨端草稿箱同步、斜杠指令、产物批注 ProtoJSON 规范化，以及私网直连无限制文件预览与流式下载。

---

## Highlights (English)

- **Unified Single Workbench**: Removed the legacy standalone PWA frontend; desktop, tablet, and mobile browsers now share one unified enhanced workbench with the standardized Home Screen app name **`AnGe-Gravity`**.
- **Main Pane Fullscreen & Floating Composer**: Added native-style fullscreen/restore toggle to the main conversation pane, paired with a uniform-8px single-row floating composer pill (`[live indicator] Working... | Ask anything`), dynamic bottom scroll clearance when expanded, and unobstructed file/side-panel fullscreen viewing.
- **Document-Level Smart Artifact Translation**: Automatically translates non-target-language artifacts on open while accurately detecting whole-document language to keep the translate button disabled when the document is already in the target language.
- **Mobile & Quality Polish**: Compact `^ cur/total v` mobile turn navigation, rounded dashed translucent turn-jump highlight, maximized side-panel header overlap fix, unlimited direct LAN media preview/download, and improved slash commands & roaming drafts.
