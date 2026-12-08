import SwiftUI
import UIKit

// MARK: - Text Selection Card Sheet (Fine-grained Text Selection, Onyx v2)

public struct TextSelectionSheet: View {
    @Environment(\.dismiss) var dismiss
    public let title: String
    public let content: String

    public init(title: String = String(localized: "选择文本"), content: String) {
        self.title = title
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            OnyxSheetHeader(
                title: title,
                subtitle: String(localized: "长按拖动手柄可精细选择局部文本"),
                showBottomDivider: true,
                onDismiss: { dismiss() }
            ) {
                OnyxIconActionButton(
                    systemName: "doc.on.doc",
                    accessibilityLabel: String(localized: "全部复制")
                ) {
                    copyAllText()
                }
            }

            SelectableTextViewRepresentable(
                text: content,
                fontSize: OnyxFont.md * AppSettings.shared.fontSizeScale.bodyScale
            )
            .background(OnyxTheme.surface)
        }
        .onyxSheetSurface()
    }

    private func copyAllText() {
        let formatted = content.hasSuffix("\n") ? content : "\(content)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制全部文字"))
    }
}

// MARK: - Selectable UITextView Representable

struct SelectableTextViewRepresentable: UIViewRepresentable {
    let text: String
    var fontSize: CGFloat = OnyxFont.md

    func makeUIView(context: Context) -> CustomSelectableTextView {
        let textView = CustomSelectableTextView()
        textView.isEditable = false
        textView.isSelectable = true
        textView.isScrollEnabled = true
        textView.alwaysBounceVertical = true
        textView.backgroundColor = .clear
        textView.font = .systemFont(ofSize: fontSize)
        textView.textColor = .label
        textView.tintColor = UIColor { traits in
            traits.userInterfaceStyle == .dark
                ? UIColor(red: 96.0 / 255.0, green: 165.0 / 255.0, blue: 250.0 / 255.0, alpha: 1.0)
                : UIColor(red: 47.0 / 255.0, green: 117.0 / 255.0, blue: 195.0 / 255.0, alpha: 1.0)
        }
        textView.textContainerInset = UIEdgeInsets(top: 14, left: 16, bottom: 24, right: 16)
        textView.text = text
        return textView
    }

    func updateUIView(_ uiView: CustomSelectableTextView, context: Context) {
        if uiView.text != text {
            uiView.text = text
        }
        if uiView.font?.pointSize != fontSize {
            uiView.font = .systemFont(ofSize: fontSize)
        }
    }
}

// MARK: - Custom UITextView Intercepting Selection Copy with Linebreak

final class CustomSelectableTextView: UITextView {
    override func copy(_ sender: Any?) {
        guard let selectedRange = selectedTextRange,
              let selectedText = text(in: selectedRange),
              !selectedText.isEmpty else {
            super.copy(sender)
            return
        }

        let formatted = selectedText.hasSuffix("\n") ? selectedText : "\(selectedText)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show(String(localized: "已复制选中文本"))
    }
}
