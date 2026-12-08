import SwiftUI

public struct TipsAndGesturesGuideView: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.onyxRadii) private var radii

    public init() {}

    public var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 18) {
                // Header Hero Banner
                OnyxGroupedCard(padding: 18) {
                    VStack(spacing: 10) {
                        ZStack {
                            radii.fieldShape
                                .fill(OnyxTheme.frame)
                                .frame(width: 48, height: 48)
                                .overlay(
                                    radii.fieldShape
                                        .stroke(OnyxTheme.border, lineWidth: 0.8)
                                )
                            Image(systemName: "hand.tap")
                                .font(OnyxFont.sans(22, weight: .medium))
                                .foregroundColor(OnyxTheme.inkPrimary)
                        }

                        Text(String(localized: "使用技巧与快捷手势"))
                            .font(OnyxFont.sans(OnyxFont.lg, weight: .bold))
                            .foregroundColor(OnyxTheme.inkPrimary)

                        Text(String(localized: "掌握核心快捷手势与高效入口，无需繁琐步骤，在日常交互中获得更顺手的操控体验。"))
                            .font(OnyxFont.sans(OnyxFont.compact))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .multilineTextAlignment(.center)
                    }
                    .frame(maxWidth: .infinity)
                }

                // 1. 会话列表管理
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "会话列表管理"))
                    OnyxGroupedCard {
                        TipRow(
                            icon: "trash",
                            title: String(localized: "左滑会话卡片"),
                            description: String(localized: "向左轻扫任意会话，呼出快捷删除操作。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "pin",
                            title: String(localized: "右滑固定置顶"),
                            description: String(localized: "向右轻扫会话卡片，一键将当前重点会话固定在列表最顶端。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "folder",
                            title: String(localized: "点击左下角项目图标"),
                            description: String(localized: "轻按卡片左下角的文件夹或气泡图标，一键聚合筛选该项目的所有会话；在聚合模式下可切换排序并直接在该项目里新建对话。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "archivebox",
                            title: String(localized: "左滑归档会话"),
                            description: String(localized: "向左轻扫会话卡片可一键归档，保持列表清爽；在聚合模式下选择「已归档」，即可随时找到已归档的会话。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "desktopcomputer",
                            title: String(localized: "多主机快捷切换"),
                            description: String(localized: "长按顶部「AnGe-Gravity」标题并下滑可添加或切换多台电脑网关；绑定 2 台及以上主机后，左右轻扫标题可快速轮换。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "gearshape",
                            title: String(localized: "长按设置复制现场日志"),
                            description: String(localized: "短按首页齿轮打开设置；长按可一键复制脱敏的现场诊断日志（含闪退堆栈、客户端与网关最近日志），方便反馈排查问题。")
                        )
                    }
                }

                // 2. 对话与模型调度
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "对话与模型调度"))
                    OnyxGroupedCard {
                        TipRow(
                            icon: "cpu",
                            title: String(localized: "轻点输入栏模型名称"),
                            description: String(localized: "轻点输入框底部的模型名称，在锚定浮窗中快速切换模型与思考强度。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "sparkles",
                            title: String(localized: "提示词建议胶囊"),
                            description: String(localized: "短按建议胶囊可将其填入输入框方便修改；长按 1.5 秒待进度条走满后直接发送，提前松手即可取消防误触。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "text.badge.plus",
                            title: String(localized: "Workflow 提示词模板"),
                            description: String(localized: "短按打开提示词模板库；长按上滑可极速将高频工程模板填入输入框。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "wrench.and.screwdriver",
                            title: String(localized: "工具与任务看板"),
                            description: String(localized: "轻点秒开控制看板，随时查看当前 MCP 工具、系统技能与后台任务；并可按需调整当前对话权限模式或开启旁路快问。")
                        )
                    }
                }

                // 3. 照片与媒体功能
                VStack(alignment: .leading, spacing: 0) {
                    OnyxSectionHeader(String(localized: "照片与媒体功能"))
                    OnyxGroupedCard {
                        TipRow(
                            icon: "photo.on.rectangle.angled",
                            title: String(localized: "相册顶部标题切换文件夹"),
                            description: String(localized: "在照片选择抽屉中，轻点顶部「最近项目」标题即可呼出相册选择器，精准定位「截屏」或指定相册。")
                        )
                        OnyxHairlineDivider(leadingInset: 50)
                        TipRow(
                            icon: "mic",
                            title: String(localized: "双模语音交互"),
                            description: String(localized: "空闲时轻按右下角语音按钮开启实时全双工语音通话；长按则直接唤起系统高精度语音听写转文字。")
                        )
                    }
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
        }
        .background(OnyxTheme.shell.ignoresSafeArea())
        .modifier(DisableScrollEdgeEffectIfAvailable())
        .navigationTitle(String(localized: "手势与使用技巧"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

private struct TipRow: View {
    @Environment(\.onyxRadii) private var radii
    let icon: String
    let title: String
    let description: String

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                    .fill(OnyxTheme.frame)
                    .frame(width: 30, height: 30)
                    .overlay(
                        RoundedRectangle(cornerRadius: radii.sheetIconRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 0.75)
                    )

                Image(systemName: icon)
                    .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                    .foregroundColor(OnyxTheme.inkPrimary)
            }
            .padding(.top, 1)

            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(OnyxFont.sans(OnyxFont.base, weight: .semibold))
                    .foregroundColor(OnyxTheme.inkPrimary)

                Text(description)
                    .font(OnyxFont.sans(OnyxFont.sm))
                    .foregroundColor(OnyxTheme.inkMuted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }
}
