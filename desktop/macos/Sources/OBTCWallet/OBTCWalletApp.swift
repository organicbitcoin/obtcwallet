import SwiftUI

@main
struct OBTCWalletApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @State private var model = WalletModel()

    init() {
        // A terminated helper must surface an error, never kill the UI.
        signal(SIGPIPE, SIG_IGN)
    }

    var body: some Scene {
        Window("OBTC Wallet", id: "wallet") {
            RootView()
                .environment(model)
                .environment(\.locale, model.language.locale)
                .tint(Color.pine)
                .preferredColorScheme(.light)
                .frame(minWidth: 960, minHeight: 660)
                .onAppear {
                    delegate.model = model
                    model.load()
                }
                .task { await model.poll() }
                .onReceive(NSWorkspace.shared.notificationCenter.publisher(for: NSWorkspace.willSleepNotification)) { _ in
                    if model.state?.demo == false { model.lock() }
                }
                .onReceive(NSWorkspace.shared.notificationCenter.publisher(for: NSWorkspace.sessionDidResignActiveNotification)) { _ in
                    if model.state?.demo == false { model.lock() }
                }
        }
        .defaultSize(width: 1100, height: 740)
        .windowStyle(.hiddenTitleBar)
        .windowResizability(.contentMinSize)
        .commands {
            CommandGroup(replacing: .newItem) {}
            CommandMenu(model.language("钱包", "Wallet")) {
                Group {
                    Button(model.language("刷新", "Refresh")) { model.refresh() }
                        .keyboardShortcut("r")
                    Button(model.language("锁定钱包", "Lock wallet")) {
                        if model.state?.demo == true { model.panel = .leaveDemo } else { model.lock() }
                    }
                    .keyboardShortcut("l")
                    Divider()
                    ForEach(Array(Page.allCases.enumerated()), id: \.offset) { index, page in
                        Button(page.title(model.language)) { model.navigate(page) }
                            .keyboardShortcut(KeyEquivalent(Character(String(index + 1))))
                    }
                }
                .disabled(model.state == nil || model.busy != nil || model.panel != nil)
            }
        }
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    weak var model: WalletModel?
    private var monitor: Any?

    func applicationDidFinishLaunching(_ notification: Notification) {
        monitor = NSEvent.addLocalMonitorForEvents(matching: [.leftMouseDown, .rightMouseDown, .keyDown, .scrollWheel]) { [weak self] event in
            self?.model?.lastInteraction = Date()
            return event
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

struct RootView: View {
    @Environment(WalletModel.self) private var model

    var body: some View {
        Group {
            if let snapshot = model.state {
                Dashboard(snapshot: snapshot)
            } else {
                Onboarding()
            }
        }
        .foregroundStyle(Color.ink)
        .background(Color.paper.ignoresSafeArea())
        .overlay(alignment: .bottom) {
            if model.panel == nil { Toast() }
        }
        .sheet(isPresented: Binding(
            get: { model.panel != nil },
            set: { if !$0 { model.dismiss() } }
        )) {
            WalletPanel()
                .environment(model)
                .interactiveDismissDisabled(model.busy != nil)
                .overlay(alignment: .bottom) { Toast() }
        }
    }
}
