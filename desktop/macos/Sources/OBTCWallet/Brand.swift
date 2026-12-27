import SwiftUI

extension Color {
    init(hex: UInt32) {
        self.init(
            red: Double((hex >> 16) & 255) / 255,
            green: Double((hex >> 8) & 255) / 255,
            blue: Double(hex & 255) / 255
        )
    }

    static let pine = Color(hex: 0x12604D)
    static let deep = Color(hex: 0x102F29)
    static let ink = Color(hex: 0x192F2B)
    static let muted = Color(hex: 0x60736D)
    static let mist = Color(hex: 0xE7F2EC)
    static let paper = Color(hex: 0xF5F7F4)
    static let line = Color(hex: 0xDFE6E0)
    static let lime = Color(hex: 0xD5F392)
    static let amber = Color(hex: 0x985314)
    static let danger = Color(hex: 0xB03C2C)
}

// The split ring follows the Organic Bitcoin mark. Every size, including
// the application icon, is drawn locally without a remote asset.
struct BrandMark: View {
    let size: CGFloat
    var color: Color = .white
    var accent: Color = .lime

    var body: some View {
        ZStack {
            Circle().trim(from: 0.045, to: 0.79)
                .stroke(color, style: StrokeStyle(lineWidth: size * 0.085, lineCap: .round))
            Circle().trim(from: 0.842, to: 0.992)
                .stroke(accent, style: StrokeStyle(lineWidth: size * 0.085, lineCap: .round))
            Image(systemName: "bitcoinsign")
                .font(.system(size: size * 0.59, weight: .semibold))
                .foregroundStyle(color)
        }
        .frame(width: size * 0.9, height: size * 0.9)
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

struct Brand: View {
    var body: some View {
        HStack(spacing: 11) {
            BrandMark(size: 34)
            HStack(spacing: 5) {
                Text("OBTC").fontWeight(.bold)
                Text("Wallet").fontWeight(.regular)
            }
            .font(.system(size: 18))
            .foregroundStyle(.white)
        }
        .accessibilityElement(children: .combine)
    }
}

struct Forest: View {
    var body: some View {
        ZStack {
            LinearGradient(colors: [Color(hex: 0x194D40), Color(hex: 0x0B302B)],
                           startPoint: .topLeading, endPoint: .bottomTrailing)
            Canvas { context, size in
                let w = size.width, h = size.height
                for i in 0..<42 {
                    let k = CGFloat(i) / 41
                    var path = Path()
                    path.move(to: CGPoint(x: -0.02*w, y: (0.32 + k * 0.66)*h))
                    path.addCurve(
                        to: CGPoint(x: 1.05*w, y: (0.04 + k * 0.80)*h),
                        control1: CGPoint(x: (0.61 - 0.47*k)*w, y: (0.96 + 0.4*k)*h),
                        control2: CGPoint(x: (0.72 + 0.07*k)*w, y: (-0.23 + 1.37*k)*h)
                    )
                    context.stroke(path, with: .color(Color.lime.opacity(0.10 + 0.12*k)), lineWidth: 0.8)
                }
            }
        }
        .accessibilityHidden(true)
    }
}

struct Medallion: View {
    var body: some View {
        GeometryReader { proxy in
            let side = min(proxy.size.width, proxy.size.height)
            ZStack {
                ForEach(0..<3, id: \.self) { i in
                    Circle()
                        .stroke(.white.opacity(0.15 - Double(i)*0.036), lineWidth: 0.9)
                        .padding(side * 0.055 * CGFloat(i))
                }
                Circle()
                    .fill(LinearGradient(colors: [Color(hex: 0xF1FFBF), Color(hex: 0x97CB7A)],
                                         startPoint: .topLeading, endPoint: .bottomTrailing))
                    .overlay(Circle().inset(by: 5).stroke(Color.deep.opacity(0.15), lineWidth: 1))
                    .overlay(Circle().stroke(.white.opacity(0.65), lineWidth: 1))
                    .padding(side * 0.17)
                    .shadow(color: Color.black.opacity(0.25), radius: 25, y: 14)
                BrandMark(size: side * 0.42, color: .deep, accent: .pine)
                ForEach([22.0, 159.0, 256.0], id: \.self) { angle in
                    Circle().fill(Color.lime)
                        .frame(width: side * 0.022)
                        .offset(x: side * (angle == 22 ? 0.39 : 0.445))
                        .rotationEffect(.degrees(angle))
                }
            }.frame(width: side, height: side)
        }
        .aspectRatio(1, contentMode: .fit)
        .accessibilityHidden(true)
    }
}
