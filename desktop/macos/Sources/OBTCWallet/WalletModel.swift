import AppKit
import Observation

enum Page: String, CaseIterable {
    case overview, receive, send, activity, expiry, network

    var icon: String {
        switch self {
        case .overview: return "square.grid.2x2"
        case .receive: return "arrow.down.left"
        case .send: return "arrow.up.right"
        case .activity: return "list.bullet.rectangle"
        case .expiry: return "clock.arrow.circlepath"
        case .network: return "network"
        }
    }

    func title(_ t: Language) -> String {
        switch self {
        case .overview: return t("钱包总览", "Overview")
        case .receive: return t("收款", "Receive")
        case .send: return t("发送", "Send")
        case .activity: return t("交易记录", "Activity")
        case .expiry: return t("到期与续期", "Expiry & renewal")
        case .network: return t("网络设置", "Network")
        }
    }
}

enum Panel {
    case review(Review)
    case result(id: String, uncertain: Bool)
    case detail(String)
    case output(String)
    case leaveDemo
}

@MainActor @Observable
final class WalletModel {
    var language: Language = Language(rawValue: UserDefaults.standard.string(forKey: "language") ?? "") ?? .chinese {
        didSet { UserDefaults.standard.set(language.rawValue, forKey: "language") }
    }

    var selectedWallet = 1
    var welcome: Welcome? {
        didSet {
            if let welcome, !welcome.wallets.contains(selectedWallet) {
                selectedWallet = welcome.wallets.first ?? 1
            }
        }
    }
    var state: Snapshot?
    var page: Page = .overview
    var panel: Panel?
    var address = ""
    var hidden = false
    var busy: String?
    var error: String?
    var toast: String?
    var selection: Set<String> = []
    var peer = ""
    var lastInteraction = Date()
    private let engine: Engine
    private var generation = 0
    private var needsLock = false
    private var toastTask: Task<Void, Never>?

    init(engine: Engine = Engine()) {
        self.engine = engine
    }

    func navigate(_ page: Page) {
        guard busy == nil else { return }
        error = nil
        self.page = page
        if page == .receive { receive() }
    }

    func notify(_ message: String) {
        toastTask?.cancel()
        toast = message
        toastTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(2))
            if !Task.isCancelled { self?.toast = nil }
        }
    }

    func copy(_ string: String) {
        let board = NSPasteboard.general
        board.clearContents()
        if board.setString(string, forType: .string) {
            notify(language("已复制", "Copied"))
        }
    }

    func perform(_ name: String, _ body: @escaping @MainActor () async throws -> Void) {
        guard busy == nil else { return }
        busy = name
        error = nil
        generation += 1
        Task {
            defer {
                busy = nil
                if needsLock {
                    needsLock = false
                    lock()
                }
            }
            do {
                try await body()
            } catch {
                await handleFailure(error)
            }
        }
    }

    private func handleFailure(_ failure: Error) async {
        let code = (failure as? EngineError)?.code ?? "walletError"
        if ["engineLost", "closed", "lockFailed"].contains(code) {
            // Never drop the ID of an interrupted broadcast. Keep its
            // result sheet open even if the wallet has to be reopened.
            let result = panel
            reset()
            if case .result = result { panel = result }
            welcome = nil
            await engine.close()
            welcome = try? await engine.call(Request(action: "welcome"))
        }
        self.error = code
    }

    func load() {
        perform("welcome") { self.welcome = try await self.engine.call(Request(action: "welcome")) }
    }

    func open(_ request: Request) {
        perform(request.action) {
            do {
                self.state = try await self.engine.call(request)
                if let state = self.state, !state.demo { self.selectedWallet = state.wallet }
                self.lastInteraction = Date()
                self.page = .overview
            } catch {
                // A failed open after creation must not offer to overwrite it.
                self.welcome = try? await self.engine.call(Request(action: "welcome"))
                throw error
            }
        }
    }

    private func reset() {
        state = nil
        panel = nil
        selection = []
        address = ""
        peer = ""
        toast = nil
        page = .overview
    }

    func lock() {
        if busy != nil {
            needsLock = true
            return
        }
        guard state != nil else { return }
        reset()
        welcome = nil
        perform("close") {
            self.welcome = try await self.engine.call(Request(action: "close"))
        }
    }

    private func update(_ next: Snapshot) {
        state = next
        selection.formIntersection(next.coins.filter(\.eligible).map(\.id))
    }

    func refresh() {
        perform("state") {
            let next: Snapshot = try await self.engine.call(Request(action: "state"))
            self.update(next)
        }
    }

    func poll() async {
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(state?.network.running == true && state?.network.ready == false ? 1 : 5))
            guard !Task.isCancelled, let state, busy == nil else { continue }
            if !state.demo && Date().timeIntervalSince(lastInteraction) > 300 {
                lock()
                continue
            }
            guard state.network.running else { continue }
            let started = generation
            do {
                let next: Snapshot = try await engine.call(Request(action: "state"))
                if generation == started { update(next) }
            } catch {
                guard generation == started else { continue }
                await handleFailure(error)
            }
        }
    }

    func connect() {
        let command = state?.network.running == true ? "disconnect" : "connect"
        let address = peer.trimmingCharacters(in: .whitespacesAndNewlines)
        perform(command) {
            self.update(try await self.engine.call(Request(action: command, peer: address)))
        }
    }

    func receive(fresh: Bool = false, fill: ((String) -> Void)? = nil) {
        perform("receive") {
            let current: String = try await self.engine.call(Request(action: "receive", fresh: fresh))
            self.address = current
            fill?(current)
        }
    }

    func sign(_ request: Request) {
        perform("sign") {
            let review: Review = try await self.engine.call(request)
            self.panel = .review(review)
        }
    }

    func dismiss() {
        guard busy == nil else { return }
        if case .review = panel {
            perform("discard") {
                _ = try await self.engine.call(Request(action: "discard"), as: Bool.self)
            }
        }
        panel = nil
    }

    func publish(_ review: Review) {
        perform("broadcast") {
            do {
                let id: String = try await self.engine.call(Request(action: "broadcast", ticket: review.ticket))
                self.panel = .result(id: id, uncertain: id != review.id)
            } catch {
                let code = (error as? EngineError)?.code
                if code == "stale" || code == "selection" {
                    self.panel = nil
                    throw error
                }
                // Never retry an interrupted write. Keep the known ID visible.
                self.panel = .result(id: review.id, uncertain: true)
                if code != "broadcastUnknown" { throw error }
            }
            self.selection = []
            self.page = .activity
            self.update(try await self.engine.call(Request(action: "state")))
        }
    }

    func mine() {
        perform("mine") {
            _ = try await self.engine.call(Request(action: "mine"), as: Bool.self)
            self.update(try await self.engine.call(Request(action: "state")))
            self.panel = nil
            self.notify(self.language("已生成本地区块", "Local block generated"))
        }
    }
}
