import SwiftUI

struct ExpiryPage: View {
    @Environment(WalletModel.self) private var model
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        let selected = snapshot.coins.filter { model.selection.contains($0.id) && $0.eligible }
        let total = selected.reduce(Int64.zero) { $0 + $1.amount }
        if !snapshot.network.ready { NetworkPrompt(snapshot: snapshot) }
        VStack(alignment: .leading, spacing: 7) {
            Text(t("每笔已确认的资金都有到期高度。续期会将所选资金扣除手续费后，转到本钱包的新地址。",
                   "Each confirmed output has an expiry height. Renewal moves selected funds, less the fee, to a new address in this wallet."))
            Text(t("必须在到期高度之前确认。当前周期为 \(snapshot.window) 个区块，提前 \(snapshot.warning) 个区块提醒。",
                   "Renewals must confirm before expiry. The window is \(snapshot.window) blocks with a \(snapshot.warning)-block warning."))
        }.foregroundStyle(Color.muted).lineSpacing(3).fixedSize(horizontal: false, vertical: true)

        Card {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    SectionHeading(title: t("选择资金", "Choose outputs"))
                    Spacer()
                    Button(t("选择临期资金", "Select due soon")) {
                        model.selection = Set(snapshot.urgent.filter(\.eligible).prefix(100).map(\.id))
                    }
                    .disabled(snapshot.urgent.isEmpty)
                    Button(t("清空", "Clear")) { model.selection = [] }.disabled(model.selection.isEmpty)
                }.buttonStyle(.borderless)
                if snapshot.coins.isEmpty {
                    BlankState(icon: "clock", title: t("暂无已确认的资金", "No confirmed outputs"),
                               detail: t("收到确认后会显示预计到期高度。", "Expiry estimates appear after confirmation."))
                } else {
                    Divider()
                    ScrollView {
                        LazyVStack(spacing: 0) {
                            ForEach(snapshot.coins) { coin in
                                CoinRow(coin: coin, window: snapshot.window)
                            }
                        }
                    }
                    .frame(height: CGFloat(min(snapshot.coins.count, 5)) * 67)
                    Divider()
                    HStack {
                        Text(t("已选 \(selected.count) 笔", "\(selected.count) selected"))
                            .foregroundStyle(Color.muted)
                        Spacer()
                        Text(model.hidden ? "•••• OBTC" : "\(Money.format(total)) OBTC")
                            .font(.system(size: 17, weight: .semibold)).monospacedDigit()
                    }
                    SignControls(snapshot: snapshot, disabled: selected.isEmpty) { password in
                        model.sign(Request(action: "sign", passphrase: password, outpoints: selected.map(\.id)))
                    }
                }
            }
        }
    }
}

struct CoinRow: View {
    @Environment(WalletModel.self) private var model
    let coin: Coin
    let window: Int

    private var color: Color {
        switch coin.risk {
        case "near_expiry", "expired", "too_late_next_block": .danger
        case "expiring": .amber
        case "immature", "locked": .muted
        default: .pine
        }
    }

    var body: some View {
        let t = model.language
        let selection = Binding(get: { model.selection.contains(coin.id) }, set: { checked in
            if checked { model.selection.insert(coin.id) } else { model.selection.remove(coin.id) }
        })
        HStack(spacing: 14) {
            Toggle(coin.id, isOn: selection).toggleStyle(.checkbox).labelsHidden()
                .disabled(!coin.eligible || (!selection.wrappedValue && model.selection.count >= 100))
            VStack(alignment: .leading, spacing: 4) {
                Text(model.hidden ? "•••• OBTC" : "\(Money.format(coin.amount)) OBTC")
                    .font(.system(size: 14, weight: .semibold)).monospacedDigit()
                Text(coin.id.shortened).font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(Color.muted)
            }.frame(width: 190, alignment: .leading)
            VStack(alignment: .leading, spacing: 7) {
                Text(t("剩余 \(coin.remaining) 个区块", "\(coin.remaining) blocks left"))
                    .font(.system(size: 13, weight: .medium))
                GeometryReader { proxy in
                    let fraction = min(CGFloat(coin.remaining) / CGFloat(max(1, window)), 1)
                    Capsule().fill(Color.line).overlay(alignment: .leading) {
                        Capsule().fill(color).frame(width: proxy.size.width * fraction)
                    }
                }
                .frame(height: 6)
                .accessibilityHidden(true)
            }.frame(maxWidth: .infinity, alignment: .leading)
            VStack(alignment: .trailing, spacing: 5) {
                Text(t.risk(coin.risk)).fontWeight(.medium).foregroundStyle(color)
                Text(coin.pastDeadline ? t("到期高度 #\(coin.expiry)", "Expiry #\(coin.expiry)") :
                         t("最迟确认 #\(coin.latest)", "Confirm by #\(coin.latest)"))
                    .foregroundStyle(Color.muted).font(.system(size: 12))
            }.frame(width: 145, alignment: .trailing)
            IconButton(symbol: "info.circle", label: t("查看输出详情", "Output details")) {
                model.panel = .output(coin.id)
            }.foregroundStyle(Color.pine)
        }.frame(height: 67)
    }
}
