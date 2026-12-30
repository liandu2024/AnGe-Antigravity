# AnGe-Antigravity v1.9.0

## 主要更新

- **多会话排序更稳定。** 多个 ChatGPT 任务同时输出或等待审批时，侧栏保持当前顺序。每轮结束后再按完成时间排序。旧轮次迟到的消息不会把新任务移出「进行中」。
- **长对话打开更快。** 点击后立即显示目标标题，优先呈现最近几轮，再分批加载历史。网关从历史文件末尾读取所需内容，并合并重复的详情请求。
- **原生项目管理。** 可以在工作台创建项目、重命名、调整源文件夹或移除项目。Hub 按节点区分同路径项目，编辑时保留原有配置。
- **跟进队列与内容预览。** 支持将追问排队，在本轮完成后按顺序发送。HTML 和 SVG 代码块支持预览、全屏和源码下载。启用 AI 助手后可查看活动摘要和下一步建议。
- **草稿、附件与通知。** 修复跨端草稿误删、重复发送、附件遗漏、部分完成通知丢失，以及手机点击通知后打开错误会话等问题。改进备用地址切换和服务升级失败后的恢复。

### 升级提示

- 多节点用户建议同步更新 Hub 和各节点，再重新加载工作台。旧版页面修改 Codex 项目时如未指定节点，会收到 HTTP 409。
- 发送结果不明时，工作台会保留本地副本。请先检查对话是否已送达，再决定是否手动重发。
- 网关可用 `aggy update` 更新。iOS 提供未签名 IPA，需自行签名安装。本次公开发行不含 Android APK。

## Highlights

- **Stable task order.** Concurrent ChatGPT tasks keep their positions while streaming or waiting for approval. Completed turns are sorted by finish time. A late event from an earlier turn no longer moves an active task into Completed.
- **Faster conversation switching.** The selected title appears immediately. Recent messages render first, with older turns loaded in batches. The gateway reads from the end of the history file and combines overlapping detail requests.
- **Native projects.** Create, rename and remove projects or edit their source folders. Hub keeps projects on different nodes separate, even when their paths match.
- **Follow-ups and previews.** Queue follow-ups for the next turn, preview HTML and SVG in the conversation or in full screen, and download the source. AI Assist can provide activity summaries and next-step suggestions.
- **Reliability.** Improved draft sync, attachment delivery, completion notifications, mobile deep links, endpoint failover and recovery after a failed gateway update.

### Upgrade notes

Update the Hub and its nodes together, then reload the workbench. Older clients that omit the target node on a multi-node Codex project change will receive HTTP 409. When delivery is uncertain, check the conversation before resending a saved local copy.

Run `aggy update` to update the gateway. The iOS IPA requires your own signature. This public release does not include an Android APK.
