import SwiftUI

struct Onboarding: View {
    private enum Step { case welcome, add, backup, verify, restore, password }
    @Environment(WalletModel.self) private var model
    @Environment(\.controlActiveState) private var active
    @State private var step: Step = .welcome
    @State private var groups: [String] = []
    @State private var challenge = [0, 1]
    @State private var answers = ["", ""]
    @State private var imported = ""
    @State private var password = ""
    @State private var confirm = ""
    private var t: Language { model.language }
    private var existing: Bool { model.welcome?.exists == true }

    var body: some View {
        GeometryReader { proxy in
            HStack(spacing: 0) {
                intro.frame(width: proxy.size.width * 0.435)
                ZStack {
                    Color.paper
                    VStack(alignment: .leading, spacing: 20) {
                        if model.busy != nil || (model.welcome == nil && model.error == nil) {
                            loading
                        } else {
                            switch step {
                            case .welcome: welcome
                            case .add: newWallet
                            case .backup: backup
                            case .verify: verify
                            case .restore: restore
                            case .password: passwordForm
                            }
                            ErrorNotice()
                        }
                    }
                    .frame(maxWidth: 384)
                    .padding(.horizontal, 34)
                    VStack {
                        HStack {
                            if step != .welcome && model.busy == nil {
                                Button(action: back) {
                                    Label(t("返回", "Back"), systemImage: "chevron.left")
                                }.buttonStyle(.plain)
                            }
                            Spacer()
                            LanguageButton()
                        }
                        Spacer()
                        Label(t("仅供测试，请勿使用主网种子", "Testing only. Never enter a mainnet seed."),
                              systemImage: "shield.lefthalf.filled")
                            .font(.system(size: 12))
                    }
                    .foregroundStyle(Color.muted)
                    .padding(.horizontal, 32)
                    .padding(.vertical, 30)
                }
            }
        }
        .ignoresSafeArea()
        .onChange(of: model.welcome?.wallets) { _, wallets in
            if wallets?.isEmpty == false { clear() }
        }
        .onDisappear { clear() }
    }

    private var intro: some View {
        ZStack {
            Forest()
            Medallion().padding(.horizontal, 52)
            VStack(alignment: .leading, spacing: 10) {
                Brand()
                Spacer()
                Text("ORGANIC BITCOIN")
                    .tracking(2.5).font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Color.lime)
                Text(t("你的钱包，留在这台 Mac 上。", "Your wallet lives on this Mac."))
                    .font(.system(size: 23, weight: .medium))
                    .foregroundStyle(.white)
                    .minimumScaleFactor(0.82)
                    .lineLimit(1)
            }
            .padding(.horizontal, 40)
            .padding(.top, 56).padding(.bottom, 50)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func heading(_ title: String, _ detail: String) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.system(size: 30, weight: .semibold))
                .lineLimit(1).minimumScaleFactor(0.8)
            Text(detail).font(.system(size: 15)).foregroundStyle(Color.muted)
                .lineSpacing(4).fixedSize(horizontal: false, vertical: true)
        }.padding(.bottom, 5)
    }

    @ViewBuilder private var welcome: some View {
        @Bindable var model = model
        if model.welcome == nil {
            heading(t("钱包未连接", "Wallet unavailable"), t("请检查应用和本地存储。", "Check the app and local storage."))
            Button(t("重新连接", "Try again"), action: model.load).buttonStyle(ActionStyle(fill: true))
        } else {
            if existing {
                heading(t("欢迎回来", "Welcome back"), t("输入密码，打开本机的 OBTC 测试网钱包。", "Open your local OBTC testnet wallet."))
                if let wallets = model.welcome?.wallets, wallets.count > 1 {
                    Picker(t("选择钱包", "Choose wallet"), selection: $model.selectedWallet) {
                        ForEach(wallets, id: \.self) { id in
                            Text(t("测试网钱包 \(id)", "Testnet wallet \(id)")).tag(id)
                        }
                    }
                    .controlSize(.large)
                    .onChange(of: model.selectedWallet) { _, _ in
                        password = ""
                        model.error = nil
                    }
                }
                FormField(label: t("钱包密码", "Wallet password")) {
                    SecureField(t("输入密码", "Enter password"), text: $password)
                        .onSubmit { if !password.isEmpty { unlock() } }
                }
                Button(action: unlock) {
                    Label(t("打开钱包", "Open wallet"), systemImage: "lock.open")
                }
                .buttonStyle(ActionStyle(large: true, fill: true))
                .disabled(password.isEmpty)
                Button(t("新建或恢复其他钱包", "Create or restore another wallet")) {
                    password = ""
                    model.error = nil
                    step = .add
                }.buttonStyle(.plain).foregroundStyle(Color.pine)
            } else {
                newWallet
            }
            Divider().padding(.vertical, 5)
            Button {
                password = ""
                model.open(Request(action: "demo"))
            } label: {
                HStack(spacing: 14) {
                    Image(systemName: "play.fill")
                        .foregroundStyle(Color.pine)
                        .frame(width: 42, height: 42)
                        .background(Color.mist, in: Circle())
                    VStack(alignment: .leading, spacing: 5) {
                        Text(t("体验本地钱包", "Try a local wallet")).font(.system(size: 15, weight: .semibold))
                        Text(t("自带测试币，退出体验后自动清除。", "Includes test coins. Cleared when you leave."))
                            .foregroundStyle(Color.muted).font(.system(size: 13))
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer()
                    Image(systemName: "chevron.right").foregroundStyle(Color.muted)
                }.contentShape(Rectangle())
            }
            .buttonStyle(.plain).accessibilityIdentifier("demo")
        }
    }

    @ViewBuilder private var newWallet: some View {
        if existing {
            let id = model.welcome?.next ?? 1
            heading(t("添加测试网钱包 \(id)", "Add testnet wallet \(id)"),
                    t("新钱包保存在单独目录，已有钱包会保留。用同一个种子恢复时，两个钱包控制相同的资金。",
                      "Existing wallets are kept. Restoring the same seed creates a separate file with access to the same funds."))
        } else {
            heading(t("欢迎使用 OBTC", "Welcome to OBTC"),
                    t("创建测试网钱包，或用已有种子恢复钱包。", "Create a testnet wallet or restore one from your seed."))
        }
        VStack(spacing: 12) {
            Button(action: create) {
                Label(t("创建测试网钱包", "Create testnet wallet"), systemImage: "plus")
            }
            .buttonStyle(ActionStyle(large: true, fill: true))
            .accessibilityIdentifier("create")
            Button {
                model.error = nil
                step = .restore
            } label: {
                Label(t("从种子恢复", "Restore from seed"), systemImage: "key")
            }.buttonStyle(ActionStyle(tone: .secondary, large: true, fill: true))
        }
    }

    @ViewBuilder private var backup: some View {
        heading(t("备份恢复种子", "Back up your seed"),
                t("按顺序抄下这 8 组字符，离线保存。下一步会核对其中的两组。",
                  "Write down all eight groups in order and store them offline. You’ll verify two groups next."))
        LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 10) {
            ForEach(groups.indices, id: \.self) { i in
                HStack {
                    Text("\(i + 1)").foregroundStyle(Color.muted).font(.system(size: 12)).frame(width: 16)
                    Text(groups[i]).font(.system(size: 17, weight: .medium, design: .monospaced))
                        .tracking(0.8)
                    Spacer(minLength: 0)
                }
                .padding(13).background(.white, in: RoundedRectangle(cornerRadius: 9))
            }
        }
        .privacySensitive()
        .blur(radius: active == .inactive ? 14 : 0)
        Notice(text: t("持有种子就能控制钱包。请勿截图、分享或保存在云端。",
                       "Anyone with this seed can control the wallet. Do not share it, take screenshots or store it online."),
               symbol: "exclamationmark.triangle", tint: .amber)
        Button(t("已备份，开始核对", "I’ve saved my seed")) { step = .verify }
            .buttonStyle(ActionStyle(large: true, fill: true))
    }

    @ViewBuilder private var verify: some View {
        heading(t("核对备份", "Verify your backup"),
                t("请查看刚才的备份，填写指定的两组字符。", "Use your backup to enter the two groups below."))
        ForEach(0..<2, id: \.self) { i in
            let index = challenge[i] + 1
            FormField(label: t("第 \(index) 组", "Group \(index)")) {
                SecureField(t("8 位字符", "8 characters"), text: $answers[i])
            }
        }
        Button(t("继续", "Continue")) {
            guard challenge.indices.allSatisfy({ answers[$0].lowercased() == groups[challenge[$0]] })
            else { model.error = "verification"; return }
            answers = ["", ""]
            model.error = nil
            step = .password
        }
        .buttonStyle(ActionStyle(large: true, fill: true))
        .disabled(answers.contains(where: { $0.count != 8 }))
    }

    @ViewBuilder private var restore: some View {
        heading(t("恢复测试网钱包", "Restore testnet wallet"),
                t("使用 OBTC 测试网钱包导出的十六进制种子。可包含空格。",
                  "Enter the hexadecimal seed from your OBTC testnet wallet. Spaces are allowed."))
        FormField(label: t("恢复种子", "Recovery seed")) {
            SecureField(t("输入完整的十六进制种子", "Full hexadecimal seed"), text: $imported)
        }
        Notice(text: t("仅恢复默认账户的派生地址。单独导入的私钥、标签和旧版 Bitcoin 路径不包含在内。联网后会从创世区块扫描。",
                       "Restores derived addresses of the default account. Imported keys, labels and legacy Bitcoin paths are excluded. Connect to rescan from genesis."))
        Button(t("设置新密码", "Set a new password")) {
            guard let seed = Seed.normalized(imported) else { model.error = "seed"; return }
            imported = seed
            model.error = nil
            step = .password
        }.buttonStyle(ActionStyle(large: true, fill: true)).disabled(imported.isEmpty)
    }

    @ViewBuilder private var passwordForm: some View {
        heading(t("设置钱包密码", "Set a wallet password"),
                t("打开钱包和签名时都需要这个密码。密码遗失后只能用种子恢复。",
                  "Use this password to open your wallet and sign transactions. Keep the seed for recovery."))
        FormField(label: t("钱包密码", "Wallet password")) {
            SecureField(t("至少 10 个字符", "At least 10 characters"), text: $password)
        }
        FormField(label: t("确认密码", "Confirm password")) {
            SecureField(t("再次输入密码", "Repeat password"), text: $confirm)
                .onSubmit { save() }
        }
        Button(imported.isEmpty ? t("创建钱包", "Create wallet") : t("恢复钱包", "Restore wallet"), action: save)
            .buttonStyle(ActionStyle(large: true, fill: true)).disabled(password.isEmpty || confirm.isEmpty)
    }

    private var loading: some View {
        VStack(spacing: 20) {
            ProgressView().controlSize(.regular)
            if model.busy == "demo" {
                Text(t("正在生成本地测试币…", "Preparing local test coins…"))
                Text(t("首次启动可能需要几秒钟。", "This can take a few seconds."))
                    .foregroundStyle(Color.muted)
            } else {
                Text(t("正在处理钱包…", "Working on your wallet…"))
            }
        }.frame(maxWidth: .infinity)
    }

    private func unlock() {
        model.open(Request(action: "open", wallet: model.selectedWallet, passphrase: password))
        password = ""
    }

    private func create() {
        model.error = nil
        do {
            groups = try Seed.generate()
            challenge = Array(groups.indices.shuffled().prefix(2)).sorted()
            step = .backup
        } catch { model.error = "random" }
    }

    private func save() {
        guard password.trimmingCharacters(in: .whitespacesAndNewlines).count >= 10, password.utf8.count <= 1024
        else { model.error = "password"; return }
        guard password.utf8.elementsEqual(confirm.utf8) else { model.error = "mismatch"; return }
        model.open(Request(action: imported.isEmpty ? "create" : "restore",
                           wallet: model.welcome?.next,
                           passphrase: password, seed: imported.isEmpty ? groups.joined() : imported))
        password = ""
        confirm = ""
    }

    private func back() {
        model.error = nil
        switch step {
        case .verify:
            answers = ["", ""]
            step = .backup
        case .password:
            password = ""
            confirm = ""
            step = imported.isEmpty ? .verify : .restore
        case .backup, .restore:
            clear()
            if existing { step = .add }
        default:
            clear()
        }
    }

    private func clear() {
        groups = []
        answers = ["", ""]
        imported = ""
        password = ""
        confirm = ""
        step = .welcome
    }
}
