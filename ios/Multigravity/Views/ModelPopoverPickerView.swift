import SwiftUI
import UIKit

/// Native Antigravity 2.37.0 Anchored Model & Thinking Effort Popover.
/// Opens directly 6pt ABOVE the model trigger button (overlapping the composer textarea
/// and outer #F9F9F9 context bar — never separated above the composer with a gap).
public struct ModelPopoverPickerOverlay: View {
    @ObservedObject private var uiPrefs = OnyxUIPrefs.shared
    @Bindable var state: ModelSlidePickerState
    let isRunning: Bool
    let onSelectModel: (String) -> Void
    let onOpenQuota: (() -> Void)?

    @State private var expandedRowIndex: Int? = nil

    public init(
        state: ModelSlidePickerState,
        isRunning: Bool = false,
        onSelectModel: @escaping (String) -> Void,
        onOpenQuota: (() -> Void)? = nil
    ) {
        self.state = state
        self.isRunning = isRunning
        self.onSelectModel = onSelectModel
        self.onOpenQuota = onOpenQuota
    }

    public var body: some View {
        if state.isPresented, !state.rows.isEmpty {
            let containerW = state.containerSize.width > 0 ? state.containerSize.width : UIScreen.main.bounds.width
            let containerH = state.containerSize.height > 0 ? state.containerSize.height : UIScreen.main.bounds.height
            let hMargin: CGFloat = 12
            let gapAboveTrigger: CGFloat = 6
            let isCompactMobile = containerW < 680
            let cardW = isCompactMobile
                ? max(240, containerW - hMargin * 2)
                : min(340, max(240, containerW - hMargin * 2))
            let anchorTop = state.anchorRect.minY > 40 ? state.anchorRect.minY : (containerH - 64)
            let maxCardH = max(180, min(460, anchorTop - gapAboveTrigger - 18))
            let cardLeft = isCompactMobile
                ? hMargin
                : min(max(hMargin, state.anchorRect.minX), max(hMargin, containerW - cardW - hMargin))
            let bottomOffset = max(12, containerH - anchorTop + gapAboveTrigger)

            ZStack(alignment: .bottomLeading) {
                Color.black.opacity(0.001)
                    .ignoresSafeArea()
                    .contentShape(Rectangle())
                    .onTapGesture {
                        state.dismiss()
                    }

                popoverCard(width: cardW, maxHeight: maxCardH)
                    .padding(.leading, cardLeft)
                    .padding(.bottom, bottomOffset)
                    .transition(.opacity.combined(with: .scale(scale: 0.97, anchor: .bottomLeading)))
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)
            .zIndex(520)
            .onAppear {
                if let activeIdx = state.rows.firstIndex(where: { r in
                    r.variantsTopToBottom.contains(where: { $0.id == state.activeModelID })
                }), state.rows[activeIdx].hasSubmenu {
                    expandedRowIndex = activeIdx
                } else {
                    expandedRowIndex = nil
                }
            }
        }
    }

    private func popoverCard(width: CGFloat, maxHeight: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            // Top Header
            HStack {
                Text(String(localized: "模型"))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(OnyxTheme.inkMuted)
                Spacer()
                if isRunning {
                    Text(String(localized: "运行中 · 下轮生效"))
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(OnyxTheme.warning)
                }
            }
            .padding(.horizontal, 10)
            .padding(.top, 7)
            .padding(.bottom, 4)

            ScrollView(.vertical, showsIndicators: false) {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(Array(state.rows.enumerated()), id: \.element.id) { idx, row in
                        modelRowBlock(row: row, index: idx)
                    }
                }
            }
            .frame(maxHeight: max(120, maxHeight - 82))

            if let onOpenQuota {
                Divider()
                    .overlay(OnyxTheme.border)
                    .padding(.vertical, 4)
                    .padding(.horizontal, 4)

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    state.dismiss()
                    onOpenQuota()
                } label: {
                    HStack(spacing: 8) {
                        Image(systemName: "gauge.with.needle")
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(OnyxTheme.inkSecondary)
                        Text(String(localized: "查看额度使用"))
                            .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                            .foregroundColor(OnyxTheme.ink)
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(OnyxTheme.inkMuted)
                    }
                    .padding(.horizontal, 10)
                    .frame(height: 36)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(6)
        .frame(width: width)
        .background(OnyxTheme.elevated)
        .clipShape(RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: uiPrefs.panelRadius, style: .continuous)
                .stroke(OnyxTheme.cardEdge, lineWidth: 1)
        )
        .shadow(color: Color.black.opacity(0.16), radius: 22, x: 0, y: 10)
    }

    @ViewBuilder
    private func modelRowBlock(row: ModelPickerRow, index: Int) -> some View {
        let activeVariant = row.variantsTopToBottom.first(where: { $0.id == state.activeModelID })
        let isActive = activeVariant != nil
        let isExpanded = expandedRowIndex == index && row.hasSubmenu
        let displayVariant = activeVariant ?? row.variantsTopToBottom[safe: row.defaultVariantIndex] ?? row.variantsTopToBottom.first
        let effortLabel = displayVariant.flatMap { effortDisplayText(for: $0, usesEffort: row.usesEffortLabels) }
        let quotaPct = ModelPickerQuotaCache.shared.remainingPercent(
            for: row,
            weekly: AppSettings.shared.modelPickerQuotaWeekly
        )

        VStack(alignment: .leading, spacing: 4) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if !row.hasSubmenu, let first = row.variantsTopToBottom.first {
                    onSelectModel(first.id)
                    state.dismiss()
                } else if isExpanded {
                    if let target = activeVariant ?? row.variantsTopToBottom[safe: row.defaultVariantIndex] ?? row.variantsTopToBottom.first {
                        onSelectModel(target.id)
                        state.dismiss()
                    }
                } else {
                    withAnimation(.spring(response: 0.22, dampingFraction: 0.88)) {
                        expandedRowIndex = index
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Text(row.providerKind == .orchestrator ? "Orchestrator" : row.title)
                        .font(OnyxFont.sans(OnyxFont.compact, weight: .medium))
                        .foregroundColor(OnyxTheme.ink)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)

                    if let effortLabel, !effortLabel.isEmpty {
                        Text(effortLabel)
                            .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                            .foregroundColor(OnyxTheme.inkMuted)
                            .lineLimit(1)
                            .truncationMode(.tail)
                    }

                    Spacer(minLength: 4)

                    if let pct = quotaPct {
                        Text("\(Int(pct.rounded()))%")
                            .font(OnyxFont.sans(OnyxFont.xs, weight: pct <= 20 ? .semibold : .regular).monospacedDigit())
                            .foregroundColor(pct <= 20 ? OnyxTheme.error : OnyxTheme.inkMuted)
                    }

                    if isActive {
                        Image(systemName: "checkmark")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(OnyxTheme.ink)
                    }
                    if row.hasSubmenu {
                        Image(systemName: "chevron.down")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(isExpanded ? OnyxTheme.ink : OnyxTheme.inkMuted)
                            .rotationEffect(.degrees(isExpanded ? 180 : 0))
                    }
                }
                .padding(.horizontal, 10)
                .frame(minHeight: 36)
                .background(
                    RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                        .fill(isActive ? OnyxTheme.selectedRow : (isExpanded ? OnyxTheme.muted : Color.clear))
                )
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                VStack(alignment: .leading, spacing: 6) {
                    Text(String(localized: "思考程度"))
                        .font(OnyxFont.sans(OnyxFont.sm, weight: .regular))
                        .foregroundColor(OnyxTheme.inkMuted)
                        .padding(.leading, 2)

                    HStack(spacing: 3) {
                        ForEach(row.variantsTopToBottom, id: \.id) { variant in
                            let selected = variant.id == state.activeModelID
                            let segTitle = compactSegmentTitle(for: variant, usesEffort: row.usesEffortLabels)
                            Button {
                                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                onSelectModel(variant.id)
                                state.dismiss()
                            } label: {
                                Text(segTitle)
                                    .font(.system(size: 12, weight: selected ? .semibold : .medium))
                                    .foregroundColor(selected ? OnyxTheme.actionFg : OnyxTheme.inkSecondary)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.8)
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 30)
                                    .background(
                                        uiPrefs.innerFieldShape
                                            .fill(selected ? OnyxTheme.actionBg : Color.clear)
                                    )
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(3)
                    .background(OnyxTheme.surface)
                    .clipShape(RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: uiPrefs.fieldRadius, style: .continuous)
                            .stroke(OnyxTheme.border, lineWidth: 1)
                    )
                }
                .padding(8)
                .background(OnyxTheme.muted)
                .clipShape(RoundedRectangle(cornerRadius: uiPrefs.cardRadius, style: .continuous))
                .padding(.horizontal, 2)
                .padding(.bottom, 4)
                .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
    }

    private func effortDisplayText(for variant: ModelVariant, usesEffort: Bool) -> String? {
        guard usesEffort else { return nil }
        switch variant.effortRank?.rawValue {
        case 0: return "Low"
        case 1: return "Medium"
        case 2: return "High"
        case 3: return "Extra High"
        default: return variant.label
        }
    }

    private func compactSegmentTitle(for variant: ModelVariant, usesEffort: Bool) -> String {
        guard usesEffort else { return variant.label }
        switch variant.effortRank?.rawValue {
        case 0: return String(localized: "低")
        case 1: return String(localized: "中")
        case 2: return String(localized: "高")
        case 3: return "Extra High"
        default: return variant.label
        }
    }
}

private extension Array {
    subscript(safe index: Int) -> Element? {
        indices.contains(index) ? self[index] : nil
    }
}
