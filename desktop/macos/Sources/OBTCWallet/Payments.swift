import CoreImage.CIFilterBuiltins
import SwiftUI

enum AddressQR {
    static func image(_ address: String) -> CGImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(address.utf8)
        filter.correctionLevel = "M"
        guard let output = filter.outputImage else { return nil }
        // Render whole modules, including a white four-module quiet zone.
        let bounds = output.extent.insetBy(dx: -4, dy: -4)
        let background = CIImage(color: .white).cropped(to: bounds)
        let padded = output.composited(over: background)
            .transformed(by: CGAffineTransform(scaleX: 10, y: 10))
        return CIContext().createCGImage(padded, from: padded.extent)
    }
}

struct ReceivePage: View {
    @Environment(WalletModel.self) private var model
    @State private var qr: CGImage?
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        Card(padding: 28) {
            VStack(spacing: 17) {
                SectionHeading(title: t("收款地址", "Receive address"))
                Text(snapshot.networkName + "   ·   Native SegWit")
                    .font(.system(size: 13, weight: .medium)).foregroundStyle(Color.pine)
                if !model.address.isEmpty {
                    if let qr {
                        Image(decorative: qr, scale: 1)
                            .interpolation(.none).resizable().frame(width: 218, height: 218)
                            .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(Color.line))
                            .accessibilityLabel(t("收款二维码", "Receive QR code"))
                    }
                    Text(model.address)
                        .font(.system(size: 15, weight: .medium, design: .monospaced))
                        .textSelection(.enabled).multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.horizontal, 16).padding(.vertical, 12)
                        .background(Color.paper, in: RoundedRectangle(cornerRadius: 10))
                } else if model.busy != nil {
                    ProgressView().frame(height: 180)
                }
                HStack(spacing: 12) {
                    Button { model.copy(model.address) } label: {
                        Label(t("复制地址", "Copy address"), systemImage: "doc.on.doc")
                    }
                    .buttonStyle(ActionStyle()).disabled(model.address.isEmpty)
                    Button { model.receive(fresh: true) } label: {
                        Label(t("换新地址", "New address"), systemImage: "arrow.triangle.2.circlepath")
                    }.buttonStyle(ActionStyle(tone: .secondary))
                }.padding(.bottom, 4)
                Text(t("仅接收 \(snapshot.networkName) 测试币。请核对完整地址及网络。",
                       "Only send \(snapshot.networkName) test coins. Check the full address and network."))
                    .font(.system(size: 13)).foregroundStyle(Color.muted)
            }
            .frame(maxWidth: .infinity)
        }
        .onChange(of: model.address, initial: true) { _, value in
            qr = value.isEmpty ? nil : AddressQR.image(value)
        }
        if !snapshot.network.ready { NetworkPrompt(snapshot: snapshot) }
    }
}

struct SendPage: View {
    @Environment(WalletModel.self) private var model
    @State private var recipient = ""
    @State private var amount = ""
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        if !snapshot.network.ready { NetworkPrompt(snapshot: snapshot) }
        Card(padding: 26) {
            VStack(alignment: .leading, spacing: 22) {
                HStack {
                    SectionHeading(title: t("发送 OBTC", "Send OBTC"))
                    Spacer()
                    Text(snapshot.networkName).foregroundStyle(Color.pine).fontWeight(.medium)
                }
                VStack(alignment: .leading, spacing: 9) {
                    FormField(label: t("收款地址", "Recipient address")) {
                        TextField(snapshot.demo ? "obtcrt1…" : "obtct1…", text: $recipient)
                            .font(.system(size: 14, design: .monospaced))
                            .autocorrectionDisabled()
                        IconButton(symbol: "doc.on.clipboard", label: t("粘贴地址", "Paste address")) {
                            recipient = NSPasteboard.general.string(forType: .string) ?? ""
                        }.foregroundStyle(Color.pine)
                    }
                    if snapshot.demo {
                        HStack(spacing: 8) {
                            Text(t("没有其他体验地址？", "No other regtest address?")).foregroundStyle(Color.muted)
                            Button(t("填入自己的收款地址", "Use my receive address")) {
                                model.receive { recipient = $0 }
                            }.buttonStyle(.plain).foregroundStyle(Color.pine).fontWeight(.medium)
                        }.font(.system(size: 13))
                    }
                }
                VStack(alignment: .leading, spacing: 10) {
                    FormField(label: t("发送金额", "Amount")) {
                        TextField("0.00000000", text: $amount).monospacedDigit()
                        Text("OBTC").foregroundStyle(Color.muted).fontWeight(.medium)
                    }
                    HStack {
                        Text(t("可用", "Available"))
                        Text(snapshot.balance(snapshot.available, hidden: model.hidden) + " OBTC")
                            .monospacedDigit().fontWeight(.medium)
                    }.font(.system(size: 13)).foregroundStyle(Color.muted)
                }
                Divider()
                SignControls(snapshot: snapshot, disabled: recipient.isEmpty || amount.isEmpty) { password in
                    guard let value = Money.parse(amount) else { model.error = "amount"; return }
                    guard value <= snapshot.available else { model.error = "insufficient"; return }
                    model.sign(Request(action: "sign", passphrase: password,
                                       address: recipient.trimmingCharacters(in: .whitespacesAndNewlines), amount: value))
                }
            }
        }
        .onChange(of: recipient) { model.error = nil }
        .onChange(of: amount) { model.error = nil }
    }
}

struct SignControls: View {
    @Environment(WalletModel.self) private var model
    @State private var password = ""
    let snapshot: Snapshot
    var disabled: Bool
    var sign: (String) -> Void
    private var t: Language { model.language }

    var body: some View {
        VStack(alignment: .leading, spacing: 15) {
            if !snapshot.demo {
                FormField(label: t("钱包密码", "Wallet password")) {
                    SecureField(t("仅解锁本次签名", "Unlock for this signature only"), text: $password)
                        .disabled(!snapshot.network.ready)
                }
            }
            HStack(spacing: 20) {
                VStack(alignment: .leading, spacing: 5) {
                    Text(t("费率 \(snapshot.feeRate) 聪/kB", "Fee rate \(snapshot.feeRate) sat/kB"))
                        .font(.system(size: 13, weight: .medium))
                    Text(t("下一步核对手续费，确认后才会广播。", "Review fees before confirming broadcast."))
                        .foregroundStyle(Color.muted).font(.system(size: 13))
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 0)
                Button {
                    sign(password)
                    password = ""
                } label: {
                    Label(t("签名并核对", "Sign & review"), systemImage: "signature")
                }
                .buttonStyle(ActionStyle(large: true))
                .disabled(disabled || !snapshot.network.ready || (!snapshot.demo && password.isEmpty))
            }
        }
        .onDisappear { password = "" }
        .onChange(of: snapshot.network.ready) { _, ready in
            if !ready { password = "" }
        }
    }
}
