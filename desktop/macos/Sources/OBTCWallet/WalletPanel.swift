import SwiftUI

struct WalletPanel: View {
    @Environment(WalletModel.self) private var model
    private var t: Language { model.language }

    var body: some View {
        VStack(alignment: .leading, spacing: 17) {
            switch model.panel {
            case .review(let review): confirmation(review)
            case let .result(id, uncertain): result(id, uncertain: uncertain)
            case .detail(let id):
                if let tx = model.state?.transactions.first(where: { $0.id == id }) {
                    detail(tx)
                } else {
                    Notice(text: t("这笔交易已不在最近记录中。", "This transaction is no longer in recent activity."))
                    Identifier(title: t("交易 ID", "Transaction ID"), value: id)
                    done
                }
            case .output(let id):
                if let coin = model.state?.coins.first(where: { $0.id == id }) {
                    output(coin)
                } else {
                    Notice(text: t("这笔资金已不在未花费列表中。", "This output is no longer listed as unspent."))
                    Identifier(title: t("交易 ID 与输出序号", "Transaction ID and output index"), value: id)
                    done
                }
            case .leaveDemo:
                SectionHeading(title: t("退出体验钱包？", "Leave this local wallet?"))
                Text(t("本次体验的测试币、地址和交易记录将随临时钱包一起清除。已保存的测试网钱包不受影响。",
                       "This removes the temporary wallet, its test coins, addresses and activity. Your saved testnet wallet is unaffected."))
                    .lineSpacing(4).fixedSize(horizontal: false, vertical: true)
                HStack {
                    cancel
                    Spacer()
                    Button(t("退出并清除", "Leave and clear"), action: model.lock)
                        .buttonStyle(ActionStyle())
                }
            case nil: EmptyView()
            }
        }
        .disabled(model.busy != nil)
        .padding(28)
        .frame(width: 480)
        .foregroundStyle(Color.ink)
        .background(.white)
    }

    private var cancel: some View {
        Button(t("取消", "Cancel"), action: model.dismiss)
            .buttonStyle(ActionStyle(tone: .secondary)).keyboardShortcut(.cancelAction)
    }

    private var done: some View {
        HStack {
            Spacer()
            Button(t("完成", "Done"), action: model.dismiss)
                .buttonStyle(ActionStyle()).keyboardShortcut(.cancelAction)
        }
    }

    @ViewBuilder private func confirmation(_ review: Review) -> some View {
        HStack {
            SectionHeading(title: review.renewal ? t("核对续期", "Review renewal") : t("核对转账", "Review transfer"))
            Spacer()
            Text(model.state?.networkName ?? "").foregroundStyle(Color.pine).fontWeight(.semibold)
        }
        PropertyLine(name: review.renewal ? t("续期后金额", "Renewed amount") : t("收款金额", "Recipient gets"),
                     value: Money.format(review.amount) + " OBTC", emphasis: true)
        Identifier(title: review.own ? t("收款地址（本钱包）", "Recipient (this wallet)") : t("收款地址", "Recipient"),
                   value: review.address)
        Divider()
        PropertyLine(name: t("输入数量", "Inputs"), value: String(review.inputs.count))
        if review.renewal {
            ScrollView {
                VStack(alignment: .leading, spacing: 7) {
                    ForEach(review.inputs, id: \.self) { input in
                        Text(input).font(.system(size: 12, design: .monospaced))
                            .textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                    }
                }
            }.frame(maxHeight: 75)
        }
        PropertyLine(name: t("网络手续费", "Network fee"), value: "\(review.fee) sat")
        if review.change > 0 {
            PropertyLine(name: t("退回本钱包的找零", "Change to this wallet"), value: Money.format(review.change) + " OBTC")
        }
        PropertyLine(name: t("钱包净支出", "Net cost"), value: Money.format(review.cost) + " OBTC", emphasis: true)
        Notice(text: review.renewal ?
                t("只有在到期前得到区块确认，续期才会生效。", "Renewal takes effect only after confirmation before expiry.") :
                t("请核对完整地址、金额和网络。广播后无法撤销。", "Verify the full address, amount and network. Broadcast cannot be undone."),
               symbol: "exclamationmark.triangle", tint: .amber)
        HStack {
            cancel
            Spacer()
            TimelineView(.periodic(from: .now, by: 1)) { context in
                let remaining = max(0, Int(review.deadline.timeIntervalSince(context.date)))
                let stale = model.state?.network.hash != review.tip
                HStack(spacing: 12) {
                    Text(stale ? t("请重新核对", "Review again") :
                            remaining == 0 ? t("已超时", "Expired") : "\(remaining)s")
                        .monospacedDigit().foregroundStyle(Color.muted)
                    Button {
                        model.publish(review)
                    } label: {
                        Label(t("确认广播", "Broadcast now"), systemImage: "paperplane")
                    }
                    .buttonStyle(ActionStyle())
                    .disabled(stale || remaining == 0 || model.state?.network.ready != true)
                }
            }
        }
    }

    @ViewBuilder private func result(_ id: String, uncertain: Bool) -> some View {
        Image(systemName: uncertain ? "questionmark.circle" : "checkmark.circle.fill")
            .font(.system(size: 34)).foregroundStyle(uncertain ? Color.amber : .pine)
        SectionHeading(title: uncertain ? t("请核对交易记录", "Check transaction activity") :
                            t("交易已广播", "Transaction broadcast"))
        if uncertain {
            Notice(text: t.message("broadcastUnknown"), tint: .amber)
        } else {
            Text(t("交易已提交，仍需区块确认。", "Submitted and waiting for block confirmation."))
                .foregroundStyle(Color.muted)
        }
        Identifier(title: t("交易 ID", "Transaction ID"), value: id)
        if let state = model.state, state.demo && !uncertain && state.hasPending {
            HStack {
                Button(t("稍后确认", "Later"), action: model.dismiss).buttonStyle(ActionStyle(tone: .secondary))
                Spacer()
                Button(t("生成区块并确认", "Mine to confirm"), action: model.mine)
                    .buttonStyle(ActionStyle())
            }
        } else { done }
    }

    @ViewBuilder private func detail(_ current: Transfer) -> some View {
        let count = current.confirmations(at: model.state?.network.height ?? 0)
        HStack {
            SectionHeading(title: t.kind(current.kind))
            VisibilityButton()
        }
        PropertyLine(name: t("余额变动", "Balance change"),
                     value: model.hidden ? "•••• OBTC" : "\(Money.format(current.amount, signed: true)) OBTC", emphasis: true)
        if current.fee > 0 {
            PropertyLine(name: t("已计入手续费", "Fee included"), value: model.hidden ? "•••• sat" : "\(current.fee) sat")
        }
        PropertyLine(name: t("时间", "Time"), value: current.date.formatted(.dateTime.locale(t.locale).year().month().day().hour().minute().second()))
        PropertyLine(name: t("确认次数", "Confirmations"), value: String(count))
        if current.height >= 0 { PropertyLine(name: t("区块高度", "Block height"), value: String(current.height)) }
        Divider()
        if !current.address.isEmpty {
            Identifier(title: t("相关地址", "Address"), value: current.address)
        }
        Identifier(title: t("交易 ID", "Transaction ID"), value: current.id)
        done
    }

    @ViewBuilder private func output(_ coin: Coin) -> some View {
        HStack {
            SectionHeading(title: t("资金详情", "Output details"))
            VisibilityButton()
        }
        PropertyLine(name: t("金额", "Amount"), value: model.hidden ? "•••• OBTC" : "\(Money.format(coin.amount)) OBTC", emphasis: true)
        PropertyLine(name: t("状态", "Status"), value: t.risk(coin.risk))
        PropertyLine(name: t("创建高度", "Created at"), value: String(coin.height))
        PropertyLine(name: t("到期高度", "Expiry height"), value: String(coin.expiry))
        PropertyLine(name: t("最迟确认续期高度", "Last renewal block"), value: String(coin.latest))
        PropertyLine(name: t("到期后预计返还", "Estimated REAP refund"),
                     value: model.hidden ? "•••• OBTC" : "\(Money.format(coin.projected)) OBTC")
        if coin.pastDeadline {
            Notice(text: t("此笔资金已无法续期，可用余额已将其扣除。实际返还以区块确认为准。",
                           "This output can no longer be renewed. It is excluded from the available balance. The confirmed block determines the actual refund."), tint: .amber)
        }
        if coin.dust {
            Notice(text: t("到期回收时有小额输出风险。", "Dust risk on expiry reclaim."), tint: .amber)
        }
        Identifier(title: t("交易 ID 与输出序号", "Transaction ID and output index"), value: coin.id)
        done
    }
}
