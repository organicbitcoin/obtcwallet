import SwiftUI

struct ActivityPage: View {
    @Environment(WalletModel.self) private var model
    @State private var search = ""
    @State private var filter = "all"
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        let rows = snapshot.transactions.filter { tx in
            let match = search.isEmpty || [tx.id, tx.address, t.kind(tx.kind)].contains {
                $0.localizedCaseInsensitiveContains(search)
            }
            return match && (filter == "all" || (filter == "pending" && tx.height < 0)
                              || (filter == "in" && tx.amount > 0) || (filter == "out" && tx.amount < 0))
        }
        HStack(spacing: 18) {
            HStack {
                Image(systemName: "magnifyingglass").foregroundStyle(Color.muted)
                TextField(t("搜索交易 ID 或地址", "Search transaction ID or address"), text: $search)
                    .textFieldStyle(.plain)
                if !search.isEmpty {
                    IconButton(symbol: "xmark.circle.fill", label: t("清除", "Clear")) { search = "" }
                }
            }
            .padding(.horizontal, 12).frame(height: 37)
            .background(.white, in: RoundedRectangle(cornerRadius: 9))
            .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(Color.line))
            Picker(t("筛选", "Filter"), selection: $filter) {
                Text(t("全部", "All")).tag("all")
                Text(t("转入", "In")).tag("in")
                Text(t("转出", "Out")).tag("out")
                Text(t("待确认", "Pending")).tag("pending")
            }
            .labelsHidden().pickerStyle(.segmented).frame(maxWidth: 315)
        }
        if snapshot.truncated {
            Text(t("显示最近 200 笔交易", "Showing the 200 most recent transactions")).foregroundStyle(Color.muted)
        }
        Card(padding: 0) {
            if rows.isEmpty {
                BlankState(icon: "tray", title: t("没有匹配的交易", "No transactions found"),
                           detail: t("检查筛选条件，或等待钱包同步。", "Check the filters or wait for the wallet to sync."))
            } else {
                LazyVStack(spacing: 0) {
                    ForEach(rows) { tx in
                        TransferRow(tx: tx, tip: snapshot.network.height)
                    }
                }
            }
        }
    }
}

struct TransferRow: View {
    @Environment(WalletModel.self) private var model
    @State private var hovered = false
    let tx: Transfer
    let tip: Int

    private var symbol: String {
        switch tx.kind {
        case "reward": "cube"
        case "renew": "clock.arrow.circlepath"
        case "self": "arrow.triangle.2.circlepath"
        case "reap": "scissors"
        case "send": "arrow.up.right"
        default: "arrow.down.left"
        }
    }

    var body: some View {
        let t = model.language
        let count = tx.confirmations(at: tip)
        Button { model.panel = .detail(tx.id) } label: {
            HStack(spacing: 13) {
                Image(systemName: symbol)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(tx.amount < 0 ? Color.ink : Color.pine)
                    .frame(width: 35, height: 35)
                    .background(tx.amount < 0 ? Color.paper : Color.mist, in: Circle())
                VStack(alignment: .leading, spacing: 5) {
                    Text(t.kind(tx.kind)).font(.system(size: 14, weight: .medium))
                    Text(tx.date.formatted(.dateTime.locale(t.locale).month().day().hour().minute()))
                        .foregroundStyle(Color.muted).font(.system(size: 12))
                }
                Spacer(minLength: 10)
                Text(tx.id.shortened).font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(Color.muted).lineLimit(1)
                Spacer(minLength: 10)
                VStack(alignment: .trailing, spacing: 5) {
                    Text(model.hidden ? "•••• OBTC" : "\(Money.format(tx.amount, signed: true)) OBTC")
                        .foregroundStyle(tx.amount > 0 ? Color.pine : Color.ink)
                        .font(.system(size: 14, weight: .semibold)).monospacedDigit()
                    Text(count == 0 ? t("待确认", "Pending") : t("\(count) 次确认", count == 1 ? "1 confirmation" : "\(count) confirmations"))
                        .font(.system(size: 12)).foregroundStyle(count == 0 ? Color.amber : .muted)
                }
                .frame(minWidth: 162, alignment: .trailing)
                Image(systemName: "chevron.right").font(.system(size: 11)).foregroundStyle(Color.muted)
            }
            .padding(.horizontal, 22).frame(height: 65)
            .background(hovered ? Color.paper : Color.clear)
            .overlay(alignment: .bottom) {
                Rectangle().fill(Color.line.opacity(0.75)).frame(height: 0.6)
                    .padding(.leading, 70).padding(.trailing, 22)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
    }
}
