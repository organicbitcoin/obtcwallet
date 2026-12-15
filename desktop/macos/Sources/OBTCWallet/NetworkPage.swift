import SwiftUI

struct NetworkPage: View {
    @Environment(WalletModel.self) private var model
    let snapshot: Snapshot
    private var t: Language { model.language }

    var body: some View {
        @Bindable var model = model
        let n = snapshot.network
        Card {
            VStack(alignment: .leading, spacing: 15) {
                HStack {
                    SectionHeading(title: snapshot.networkName)
                    Spacer()
                    Text(t.status(n)).foregroundStyle(n.ready ? Color.pine : Color.amber)
                }
                Divider()
                PropertyLine(name: t("钱包高度", "Wallet height"), value: String(n.height))
                PropertyLine(name: t("节点高度", "Node height"), value: n.connected ? String(n.nodeHeight) : "—")
                if !snapshot.demo {
                    PropertyLine(name: t("对等节点", "Peers"), value: n.connected ? String(n.peers) : "—")
                }
                Identifier(title: t("钱包最新区块哈希", "Wallet tip hash"), value: n.hash)
            }
        }
        if snapshot.demo {
            Notice(text: t("体验钱包在隔离的本地回归测试链上运行。点击「生成区块」可确认交易并推进到期时间。离开后会删除本次体验数据。",
                           "This wallet runs on an isolated local chain. Mine a block to confirm transactions and advance expiry. Leaving clears this session’s data."),
                   symbol: "testtube.2")
        } else {
            Card {
                VStack(alignment: .leading, spacing: 16) {
                    SectionHeading(title: t("内置测试网节点", "Bundled testnet node"))
                    if !n.running {
                        Text(t("连接后将通过 P2P 下载并在这台 Mac 上存储测试链数据。留空使用项目的公开测试网节点。",
                               "Connecting downloads and stores testnet chain data on this Mac over P2P. Leave the field blank for the project’s public testnet peers."))
                            .foregroundStyle(Color.muted).lineSpacing(3)
                            .fixedSize(horizontal: false, vertical: true)
                        FormField(label: t("指定对等节点（可选）", "Custom peer (optional)")) {
                            TextField(t("IP 地址和 P2P 端口，例如 127.0.0.1:19527", "IP address and P2P port, e.g. 127.0.0.1:19527"), text: $model.peer)
                                .autocorrectionDisabled()
                        }
                    } else if !n.ready {
                        if !n.connected {
                            Notice(text: t("节点断开，请断开连接后重新启动。", "Node unavailable. Disconnect and start it again."), tint: .amber)
                        } else if n.peers == 0 {
                            Notice(text: t("尚未连接到对等节点。可尝试断开后指定正在运行的测试网 P2P 节点。",
                                           "No peers yet. You can disconnect and specify an active testnet P2P peer."), tint: .amber)
                        } else {
                            let target = max(n.peerHeight, n.nodeHeight, 1)
                            ProgressView(value: min(Double(n.height) / Double(target), 1))
                            Text(t("正在同步区块和扫描钱包。链尖过旧时需等待新区块。",
                                   "Syncing blocks and scanning the wallet. A stale tip requires a new block."))
                                .foregroundStyle(Color.muted)
                        }
                    }
                    Button(action: model.connect) {
                        Label(n.running ? t("断开连接", "Disconnect") : t("连接测试网", "Connect to testnet"),
                              systemImage: n.running ? "pause.fill" : "network")
                    }.buttonStyle(ActionStyle(tone: n.running ? .secondary : .primary))
                }
            }
        }
        Card(padding: 16) {
            HStack {
                Label(t("界面语言", "Language"), systemImage: "character.bubble")
                Spacer()
                LanguageButton().foregroundStyle(Color.pine)
            }
            if !snapshot.demo {
                Divider().padding(.vertical, 8)
                Label(t("5 分钟无操作后自动锁定钱包。", "Wallet locks after 5 minutes of inactivity."), systemImage: "lock")
                    .foregroundStyle(Color.muted)
            }
        }
    }
}
