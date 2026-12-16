import SwiftUI

struct Dashboard: View {
    @Environment(WalletModel.self) private var model
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        HStack(spacing: 0) {
            sidebar.frame(width: 212)
            VStack(spacing: 0) {
                header
                ScrollView {
                    VStack(alignment: .leading, spacing: 18) {
                        ErrorNotice()
                        switch model.page {
                        case .overview: Overview(snapshot: snapshot)
                        case .receive: ReceivePage(snapshot: snapshot)
                        case .send: SendPage(snapshot: snapshot)
                        case .activity: ActivityPage(snapshot: snapshot)
                        case .expiry: ExpiryPage(snapshot: snapshot)
                        case .network: NetworkPage(snapshot: snapshot)
                        }
                    }
                    .frame(maxWidth: 1020)
                    .padding(.horizontal, 34)
                    .padding(.bottom, 32)
                    .frame(maxWidth: .infinity)
                }
                .id(model.page)
            }
        }
        .background(Color.paper)
        .ignoresSafeArea()
        .disabled(model.busy != nil)
    }

    private var sidebar: some View {
        VStack(alignment: .leading, spacing: 0) {
            Brand().padding(.leading, 9).padding(.bottom, 42)
            VStack(spacing: 7) {
                ForEach(Page.allCases.filter { $0 != .network }, id: \.self) { page in
                    navigationRow(page)
                }
            }
            Spacer()
            VStack(alignment: .leading, spacing: 6) {
                Label(snapshot.demo ? t("体验钱包", "Practice wallet") : t("测试网钱包 \(snapshot.wallet)", "Wallet \(snapshot.wallet)"),
                      systemImage: snapshot.demo ? "testtube.2" : "wallet.pass")
                    .font(.system(size: 14, weight: .semibold)).foregroundStyle(.white)
                Text(snapshot.networkName).foregroundStyle(Color.white.opacity(0.65))
                    .font(.system(size: 12, design: .monospaced))
            }.padding(.horizontal, 14)
            Divider().overlay(.white.opacity(0.13)).padding(.horizontal, 10).padding(.vertical, 19)
            navigationRow(.network)
            Button {
                if snapshot.demo { model.panel = .leaveDemo } else { model.lock() }
            } label: {
                HStack(spacing: 13) {
                    Image(systemName: snapshot.demo ? "rectangle.portrait.and.arrow.right" : "lock")
                        .frame(width: 19)
                    Text(snapshot.demo ? t("退出体验", "Leave demo") : t("锁定钱包", "Lock wallet"))
                        .lineLimit(1).minimumScaleFactor(0.9)
                    Spacer(minLength: 0)
                    Text("⌘L").font(.system(size: 12)).opacity(0.6)
                }
                .padding(.horizontal, 13).frame(height: 44)
                .foregroundStyle(Color.white.opacity(0.83)).contentShape(Rectangle())
            }
            .font(.system(size: 14, weight: .medium))
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 15)
        .padding(.top, 52)
        .padding(.bottom, 18)
        .background(Color.deep)
    }

    private func navigationRow(_ page: Page) -> some View {
        let active = model.page == page
        return Button {
            model.navigate(page)
        } label: {
            HStack(spacing: 13) {
                Image(systemName: page.icon).font(.system(size: 16)).frame(width: 19)
                Text(page.title(t)).lineLimit(1).minimumScaleFactor(0.86)
                Spacer(minLength: 0)
                if page == .expiry && !snapshot.urgent.isEmpty {
                    Text("\(snapshot.urgent.count)").font(.system(size: 11, weight: .bold))
                        .frame(minWidth: 20, minHeight: 20)
                        .padding(.horizontal, 1)
                        .foregroundStyle(Color.deep)
                        .background(Color(hex: 0xFFD59A), in: Capsule())
                }
            }
            .padding(.horizontal, 13).frame(height: 44)
            .foregroundStyle(active ? Color.lime : Color.white.opacity(0.82))
            .background(active ? Color.white.opacity(0.105) : .clear, in: RoundedRectangle(cornerRadius: 10))
            .contentShape(Rectangle())
        }
        .accessibilityAddTraits(active ? .isSelected : [])
        .accessibilityIdentifier(page.rawValue)
        .font(.system(size: 14, weight: active ? .semibold : .medium))
        .buttonStyle(.plain)
    }

    private var header: some View {
        HStack(spacing: 13) {
            Text(model.page.title(t)).font(.system(size: 25, weight: .semibold))
            Spacer()
            if let busy = model.busy {
                ProgressView().controlSize(.small)
                if busy == "connect" { Text(t("连接中…", "Connecting…")) }
            }
            if snapshot.demo {
                Button(action: model.mine) {
                    Label(t("生成区块", "Mine block"), systemImage: "cube")
                }
                .buttonStyle(ActionStyle(tone: snapshot.hasPending ? .primary : .secondary))
                .disabled(!snapshot.network.ready)
                .help(t("为本地体验钱包生成一个区块并确认交易", "Mine one local block to confirm transactions"))
            }
            Button { model.navigate(.network) } label: {
                HStack(spacing: 7) {
                    Circle().fill(snapshot.network.ready ? Color.pine : Color.amber)
                        .frame(width: 7, height: 7)
                    Text(t.status(snapshot.network))
                    if snapshot.network.connected {
                        Text("#\(String(snapshot.network.height))")
                            .font(.system(size: 12, design: .monospaced))
                    }
                }
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(snapshot.network.ready ? Color.pine : Color.amber)
                .padding(.horizontal, 11).padding(.vertical, 7)
                .background(snapshot.network.ready ? Color.mist : Color(hex: 0xFFF0D7), in: Capsule())
            }
            .buttonStyle(.plain)
            .help(Page.network.title(t))
            IconButton(symbol: "arrow.clockwise", label: t("刷新", "Refresh"), action: model.refresh)
                .foregroundStyle(Color.muted)
        }
        .padding(.horizontal, 34)
        .padding(.top, 39)
        .padding(.bottom, 23)
    }
}

struct Overview: View {
    @Environment(WalletModel.self) private var model
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        balance
        if !snapshot.network.ready {
            NetworkPrompt(snapshot: snapshot)
        } else if let first = snapshot.urgent.first ?? snapshot.coins.first {
            expirySummary(first)
        }
        Card(padding: 0) {
            VStack(spacing: 0) {
                HStack {
                    SectionHeading(title: t("最近交易", "Recent activity"))
                    Spacer()
                    Button { model.navigate(.activity) } label: {
                        HStack(spacing: 5) {
                            Text(snapshot.truncated ? t("查看记录", "View activity") : t("查看全部", "View all"))
                            Image(systemName: "chevron.right").font(.system(size: 11))
                        }.foregroundStyle(Color.pine)
                    }.buttonStyle(.plain)
                }.padding(.horizontal, 22).padding(.vertical, 17)
                Divider()
                if snapshot.transactions.isEmpty {
                    BlankState(icon: "tray", title: t("暂无交易", "No transactions"),
                               detail: t("收到或发送测试币后，交易会显示在这里。", "Transfers will appear here when you send or receive test coins."))
                }
                ForEach(snapshot.transactions.prefix(4)) { tx in
                    TransferRow(tx: tx, tip: snapshot.network.height)
                }
            }
        }
    }

    private var balanceTitle: String {
        if snapshot.awaitingFirstSync { return t("等待首次同步", "Awaiting first sync") }
        return snapshot.network.ready ? t("可用余额", "Available balance") : t("上次同步余额", "Last synced balance")
    }

    private var balance: some View {
        HStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 14) {
                HStack(spacing: 5) {
                    Text(balanceTitle)
                        .font(.system(size: 14, weight: .medium))
                    VisibilityButton()
                }.foregroundStyle(.white.opacity(0.87))
                HStack(alignment: .firstTextBaseline, spacing: 10) {
                    Text(snapshot.balance(snapshot.available, hidden: model.hidden, fixed: true))
                        .font(.system(size: 43, weight: .semibold, design: .rounded))
                        .monospacedDigit().minimumScaleFactor(0.60).lineLimit(1)
                    Text("OBTC").foregroundStyle(Color.lime)
                        .font(.system(size: 18, weight: .medium))
                }
                HStack(spacing: 18) {
                    Text(t("待确认  ", "Pending  ") + snapshot.balance(snapshot.unconfirmed, hidden: model.hidden))
                    Text(t("未成熟  ", "Immature  ") + snapshot.balance(snapshot.immature, hidden: model.hidden))
                }.font(.system(size: 13)).monospacedDigit().foregroundStyle(.white.opacity(0.77))
                HStack(spacing: 11) {
                    Button { model.navigate(.receive) } label: {
                        Label(t("收款", "Receive"), systemImage: Page.receive.icon)
                            .frame(minWidth: 68)
                    }.buttonStyle(ActionStyle(tone: .bright))
                    Button { model.navigate(.send) } label: {
                        Label(t("发送", "Send"), systemImage: Page.send.icon)
                            .frame(minWidth: 68)
                    }.buttonStyle(ActionStyle(tone: .glass))
                }.padding(.top, 8)
            }.foregroundStyle(.white)
            Spacer(minLength: 10)
            Medallion().frame(width: 206).padding(.trailing, 10)
        }
        .padding(.horizontal, 29)
        .frame(height: 236)
        .background {
            Forest().overlay(LinearGradient(colors: [Color(hex: 0x154637), Color(hex: 0x154637).opacity(0.88), .clear],
                                             startPoint: .leading, endPoint: .trailing))
        }
        .clipShape(RoundedRectangle(cornerRadius: 19))
    }

    private func expirySummary(_ first: Coin) -> some View {
        let caution = !snapshot.urgent.isEmpty || !first.eligible
        let color = caution ? Color.amber : .pine
        return Button {
            model.navigate(.expiry)
        } label: {
            HStack(spacing: 15) {
                Image(systemName: "clock.arrow.circlepath")
                    .font(.system(size: 19, weight: .medium)).foregroundStyle(color)
                    .frame(width: 39, height: 39)
                    .background(color.opacity(0.09), in: Circle())
                VStack(alignment: .leading, spacing: 5) {
                    let count = snapshot.urgent.count
                    Group {
                        if first.pastDeadline {
                            Text(t.risk(first.risk))
                        } else if count > 0 {
                            Text(t("\(count) 笔资金临近到期", count == 1 ? "1 output due soon" : "\(count) outputs due soon"))
                        } else {
                            Text(t("最近到期的资金", "Next expiry"))
                        }
                    }.font(.system(size: 14, weight: .semibold))
                    Text(first.pastDeadline ?
                         t("已超过续期时间。查看资金详情了解预计返还金额。", "The renewal window has closed. Check the estimated refund in output details.") :
                         t("最早到期高度 #\(first.expiry)，最迟须在 #\(first.latest) 确认续期。",
                           "First expiry at #\(first.expiry). Confirm renewal by #\(first.latest)."))
                        .font(.system(size: 13)).foregroundStyle(Color.muted)
                }
                Spacer()
                Text(t("查看详情", "Review")).fontWeight(.medium).foregroundStyle(color)
                Image(systemName: "chevron.right").foregroundStyle(color)
            }
            .padding(.horizontal, 21).padding(.vertical, 15)
            .background(caution ? Color(hex: 0xFFF4E4) : Color.mist, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(color.opacity(0.15)))
        }.buttonStyle(.plain)
    }
}

struct NetworkPrompt: View {
    @Environment(WalletModel.self) private var model
    let snapshot: Snapshot

    var body: some View {
        let t = model.language
        let message = snapshot.network.running ?
            t("等待节点与钱包同步。同步完成前无法发送或续期。", "Waiting for sync. Sending and renewal are paused.") :
            t("钱包处于离线状态。连接测试网后更新余额和到期时间。", "Wallet offline. Connect to update balances and expiry.")
        HStack {
            Image(systemName: "network")
            Text(message).fixedSize(horizontal: false, vertical: true)
            Spacer()
            Button(Page.network.title(t)) { model.navigate(.network) }
                .buttonStyle(ActionStyle(tone: .secondary))
        }
        .foregroundStyle(Color.pine)
        .padding(15)
        .background(Color.mist, in: RoundedRectangle(cornerRadius: 13))
    }
}
