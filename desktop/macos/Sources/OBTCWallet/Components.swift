import SwiftUI

enum ButtonTone {
    case primary, secondary, bright, glass

    var background: Color {
        switch self {
        case .primary: .pine
        case .secondary: .white
        case .bright: .lime
        case .glass: .white.opacity(0.13)
        }
    }

    var foreground: Color {
        switch self {
        case .primary, .glass: .white
        case .secondary: .pine
        case .bright: .deep
        }
    }
}

struct ActionStyle: ButtonStyle {
    @Environment(\.isEnabled) private var enabled
    var tone: ButtonTone = .primary
    var large = false
    var fill = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: large ? 15 : 14, weight: .semibold))
            .foregroundStyle(tone.foreground)
            .padding(.horizontal, large ? 20 : 16)
            .frame(maxWidth: fill ? .infinity : nil)
            .frame(height: large ? 48 : 38)
            .background(tone.background, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(
                tone == .secondary ? Color.line : Color.white.opacity(0.12), lineWidth: 1
            ))
            .opacity(enabled ? (configuration.isPressed ? 0.72 : 1) : 0.48)
            .contentShape(Rectangle())
    }
}

struct IconButton: View {
    var symbol: String
    var label: String
    var action: () -> Void
    @State private var hovered = false

    var body: some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: 14, weight: .medium))
                .frame(width: 30, height: 30)
                .background(.primary.opacity(hovered ? 0.08 : 0), in: RoundedRectangle(cornerRadius: 7))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
        .accessibilityLabel(label)
        .help(label)
    }
}

struct VisibilityButton: View {
    @Environment(WalletModel.self) private var model

    var body: some View {
        IconButton(symbol: model.hidden ? "eye.slash" : "eye",
                   label: model.hidden ? model.language("显示金额", "Show amounts") : model.language("隐藏金额", "Hide amounts")) {
            model.hidden.toggle()
        }
    }
}

struct LanguageButton: View {
    @Environment(WalletModel.self) private var model

    var body: some View {
        Button {
            model.language = model.language == .chinese ? .english : .chinese
        } label: {
            Label(model.language("English", "简体中文"), systemImage: "globe")
                .font(.system(size: 13, weight: .medium))
                .padding(.vertical, 7)
                .padding(.horizontal, 10)
                .contentShape(Rectangle())
        }.buttonStyle(.plain)
    }
}

struct Card<Content: View>: View {
    var padding: CGFloat = 22
    @ViewBuilder var content: () -> Content

    var body: some View {
        content()
            .padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(.white, in: RoundedRectangle(cornerRadius: 16))
            .overlay(RoundedRectangle(cornerRadius: 16).strokeBorder(Color.line))
    }
}

struct Notice: View {
    var text: String
    var symbol = "info.circle"
    var tint: Color = .pine

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 9) {
            Image(systemName: symbol)
            Text(text)
                .lineSpacing(3)
                .fixedSize(horizontal: false, vertical: true)
        }
        .font(.system(size: 13))
        .foregroundStyle(tint)
        .padding(13)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(tint.opacity(0.07), in: RoundedRectangle(cornerRadius: 10))
    }
}

struct ErrorNotice: View {
    @Environment(WalletModel.self) private var model

    var body: some View {
        if let code = model.error {
            HStack(spacing: 0) {
                Notice(text: model.language.message(code), symbol: "exclamationmark.circle", tint: .danger)
                IconButton(symbol: "xmark", label: model.language("关闭提示", "Dismiss")) { model.error = nil }
            }
        }
    }
}

struct FormField<Content: View>: View {
    var label: String
    @ViewBuilder var content: () -> Content
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(label).font(.system(size: 13, weight: .medium)).foregroundStyle(Color.ink)
            HStack(spacing: 8) { content() }
                .textFieldStyle(.plain)
                .font(.system(size: 15))
                .focused($focused)
                .padding(.horizontal, 13)
                .frame(height: 44)
                .background(.white, in: RoundedRectangle(cornerRadius: 9))
                .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(
                    focused ? Color.pine : Color.line, lineWidth: focused ? 1.5 : 1
                ).allowsHitTesting(false))
        }
    }
}

struct SectionHeading: View {
    var title: String
    var body: some View {
        Text(title).font(.system(size: 17, weight: .semibold)).foregroundStyle(Color.ink)
    }
}

struct PropertyLine: View {
    let name: String
    let value: String
    var emphasis = false

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Text(name).foregroundStyle(Color.muted)
            Spacer()
            Text(value).monospacedDigit().fontWeight(emphasis ? .semibold : .medium)
                .multilineTextAlignment(.trailing).textSelection(.enabled)
        }
        .font(.system(size: emphasis ? 16 : 14))
    }
}

struct Identifier: View {
    @Environment(WalletModel.self) private var model
    let title: String
    let value: String

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            HStack {
                Text(title).font(.system(size: 13)).foregroundStyle(Color.muted)
                Spacer()
                IconButton(symbol: "doc.on.doc", label: model.language("复制", "Copy")) {
                    model.copy(value)
                }.foregroundStyle(Color.pine)
            }
            Text(value)
                .font(.system(size: 13, design: .monospaced))
                .lineSpacing(3).textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}

struct BlankState: View {
    var icon: String
    var title: String
    var detail: String

    var body: some View {
        VStack(spacing: 10) {
            Image(systemName: icon).font(.system(size: 24)).foregroundStyle(Color.pine)
            Text(title).font(.system(size: 16, weight: .medium))
            Text(detail).foregroundStyle(Color.muted).multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(25)
        .frame(maxWidth: .infinity)
    }
}

struct Toast: View {
    @Environment(WalletModel.self) private var model

    var body: some View {
        if let text = model.toast {
            Label(text, systemImage: "checkmark.circle.fill")
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(.white).padding(.horizontal, 18).padding(.vertical, 12)
                .background(Color.deep, in: Capsule())
                .shadow(color: .black.opacity(0.13), radius: 8, y: 3)
                .padding(.bottom, 22)
                .allowsHitTesting(false)
        }
    }
}
