import SwiftUI

/// Compatibility wrapper for iOS 26+ `GlassEffectContainer` that passes content through unchanged on iOS 18.
struct GlassEffectContainerCompat<Content: View>: View {
    let spacing: CGFloat?
    @ViewBuilder let content: () -> Content

    init(spacing: CGFloat? = nil, @ViewBuilder content: @escaping () -> Content) {
        self.spacing = spacing
        self.content = content
    }

    var body: some View {
        if #available(iOS 26.0, *) {
            if let spacing {
                GlassEffectContainer(spacing: spacing) {
                    content()
                }
            } else {
                GlassEffectContainer {
                    content()
                }
            }
        } else {
            content()
        }
    }
}

private struct OnyxGlassFieldModifier: ViewModifier {
    @Environment(\.onyxRadii) private var radii
    let tint: Color?
    let interactive: Bool

    @ViewBuilder
    func body(content: Content) -> some View {
        let shape = radii.fieldShape
        if #available(iOS 26.0, *) {
            if let tint {
                content.glassEffect(
                    interactive ? .regular.tint(tint).interactive() : .regular.tint(tint),
                    in: shape
                )
            } else {
                content.glassEffect(
                    interactive ? .regular.interactive() : .regular,
                    in: shape
                )
            }
        } else {
            content
                .background {
                    ZStack {
                        shape.fill(.regularMaterial)
                        if let tint {
                            shape.fill(tint)
                        }
                    }
                }
                .overlay {
                    shape
                        .strokeBorder(Color.primary.opacity(0.12), lineWidth: 0.5)
                }
                .shadow(color: Color.black.opacity(0.10), radius: 8, x: 0, y: 3)
        }
    }
}

private struct OnyxGlassButtonStyleModifier: ViewModifier {
    @Environment(\.onyxRadii) private var radii
    let prominent: Bool

    @ViewBuilder
    func body(content: Content) -> some View {
        if #available(iOS 26.0, *) {
            if prominent {
                content.buttonStyle(.glassProminent)
            } else {
                content.buttonStyle(.glass)
            }
        } else {
            if prominent {
                content
                    .buttonStyle(.borderedProminent)
                    .buttonBorderShape(.roundedRectangle(radius: radii.fieldRadius))
            } else {
                content
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.roundedRectangle(radius: radii.fieldRadius))
            }
        }
    }
}

extension View {
    /// Applies native Liquid Glass field styling on iOS 26+ and a frosted material fallback on iOS 18, strictly bound to `onyxRadii.fieldShape`.
    func mgyGlassCapsule(tint: Color? = nil, interactive: Bool = true) -> some View {
        modifier(OnyxGlassFieldModifier(tint: tint, interactive: interactive))
    }

    /// Applies `.glass` / `.glassProminent` button style on iOS 26+ and `onyxRadii.fieldRadius` `.bordered` / `.borderedProminent` on iOS 18.
    func mgyGlassButtonStyle(prominent: Bool = false) -> some View {
        modifier(OnyxGlassButtonStyleModifier(prominent: prominent))
    }
}
