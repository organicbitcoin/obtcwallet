import CoreImage
import Foundation
import Testing
@testable import OBTCWallet

@Test func exactAmounts() {
    #expect(Money.parse("0.00000001") == 1)
    #expect(Money.parse(" 42.03040050 ") == 4_203_040_050)
    #expect(Money.parse("21000000.00000000") == 2_100_000_000_000_000)
    #expect(Money.format(1, signed: true) == "+0.00000001")
    #expect(Money.format(-100) == "−0.000001")
    #expect(Money.format(0, fixed: true) == "0.00000000")
    for value: Int64 in [1, 200, 1_000_000, 99_999_999, 100_000_000, 11_223_344_555, 2_099_999_999_999_999] {
        #expect(Money.parse(Money.format(value)) == value)
        #expect(Money.parse(Money.format(value, fixed: true)) == value)
    }
}

@Test(arguments: [
    "", "-1", "+0.1", "0", "0.0000000001", "21000000.00000001", "21000001",
    "1e2", "1.1.1", "1,023", ".1", "1.", "１２", "1 000", "NaN", "inf",
    "9999999999999999999999999"
])
func invalidAmount(text: String) {
    #expect(Money.parse(text) == nil)
}

@Test func backupRoundTrip() throws {
    let groups = try Seed.generate()
    #expect(groups.count == 8)
    #expect(groups.allSatisfy { $0.count == 8 })
    let backup = groups.joined(separator: " \n")
    #expect(Seed.normalized(backup.uppercased()) == groups.joined())
    #expect(Seed.normalized(String(repeating: "a", count: 32)) != nil)
    #expect(Seed.normalized(String(repeating: "0", count: 128)) != nil)
    #expect(Seed.normalized(String(repeating: "a", count: 33)) == nil)
    #expect(Seed.normalized(String(repeating: "b", count: 130)) == nil)
    #expect(Seed.normalized(String(repeating: "Z", count: 64)) == nil)
}

@Test func qrContainsOnlyTheAddress() throws {
    let address = "obtct1qexampleaddressforqrencodingonly"
    let image = try #require(AddressQR.image(address))
    let detector = try #require(CIDetector(ofType: CIDetectorTypeQRCode, context: nil,
                                          options: [CIDetectorAccuracy: CIDetectorAccuracyHigh]))
    let codes = detector.features(in: CIImage(cgImage: image)).compactMap { $0 as? CIQRCodeFeature }
    #expect(codes.map(\.messageString) == [address])
}

// Exercise the actual Swift-to-Go wire format, a private database and the
// exact helpers from the app. No public connection or user wallet is needed.
@Test(.enabled(if: ProcessInfo.processInfo.environment["OBTC_DESKTOP_ENGINE"] != nil))
func bundledEngine() async throws {
    let exe = try #require(ProcessInfo.processInfo.environment["OBTC_DESKTOP_ENGINE"])
    let home = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    try FileManager.default.createDirectory(at: home, withIntermediateDirectories: false)
    defer { try? FileManager.default.removeItem(at: home) }
    let engine = Engine(executable: URL(fileURLWithPath: exe), home: home.path)

    let first: Welcome = try await engine.call(Request(action: "welcome"))
    #expect(!first.exists)
    let seed = try Seed.generate().joined()
    let password = UUID().uuidString
    let offline: Snapshot = try await engine.call(Request(action: "create", passphrase: password, seed: seed))
    #expect(!offline.demo && !offline.network.running)
    #expect(offline.wallet == 1 && offline.awaitingFirstSync)
    #expect(offline.balance(offline.available, hidden: false) == "—")
    let address: String = try await engine.call(Request(action: "receive"))
    #expect(address.hasPrefix("obtct1"))
    let info: Welcome = try await engine.call(Request(action: "close"))
    #expect(info.wallets == [1] && info.next == 2)
    await #expect(throws: EngineError("wrongPassword")) {
        try await engine.call(Request(action: "open", passphrase: "invalid"), as: Snapshot.self)
    }
    _ = try await engine.call(Request(action: "open", passphrase: password), as: Snapshot.self)
    let saved: String = try await engine.call(Request(action: "receive"))
    #expect(saved == address)
    _ = try await engine.call(Request(action: "close"), as: Welcome.self)

    let restored: Snapshot = try await engine.call(Request(action: "restore", wallet: info.next,
                                                           passphrase: UUID().uuidString, seed: seed))
    #expect(restored.wallet == 2)
    let recovered: String = try await engine.call(Request(action: "receive"))
    #expect(recovered == address)
    try await inactivityLock(engine, restored, recovered)
    let profiles: Welcome = try await engine.call(Request(action: "close"))
    #expect(profiles.wallets == [1, 2])

    var state: Snapshot = try await engine.call(Request(action: "demo"))
    for _ in 0..<120 where !state.network.ready {
        try await Task.sleep(for: .milliseconds(150))
        state = try await engine.call(Request(action: "state"))
    }
    try #require(state.demo && state.network.ready)
    try #require(state.coins.count == 3 && state.urgent.count == 1)
    #expect(state.coins[0].projected == 35 * Money.unit)
    let own: String = try await engine.call(Request(action: "receive", fresh: true))
    #expect(own.hasPrefix("obtcrt1"))
    let send: Review = try await engine.call(Request(action: "sign", address: own, amount: 12_345_678))
    #expect(send.own && send.cost == send.fee && !send.renewal)
    #expect(send.tip == state.network.hash)
    _ = try await engine.call(Request(action: "discard"), as: Bool.self)
    await #expect(throws: EngineError("stale")) {
        try await engine.call(Request(action: "broadcast", ticket: send.ticket), as: String.self)
    }
    let ids = state.urgent.map(\.id)
    let review: Review = try await engine.call(Request(action: "sign", outpoints: ids))
    #expect(review.inputs == ids && review.renewal && review.own)
    let id: String = try await engine.call(Request(action: "broadcast", ticket: review.ticket))
    #expect(id == review.id)
    _ = try await engine.call(Request(action: "mine"), as: Bool.self)
    let initialHeight = state.network.height
    for _ in 0..<60 where state.network.height == initialHeight {
        try await Task.sleep(for: .milliseconds(100))
        state = try await engine.call(Request(action: "state"))
    }
    let recent = try #require(state.transactions.first)
    #expect(recent.id == id && recent.kind == "renew")
    #expect(recent.confirmations(at: state.network.height) == 1)
    let closed: Welcome = try await engine.call(Request(action: "close"))
    #expect(closed.wallets == [1, 2])

    // If the engine is gone at publication, the user must still be able
    // to check the original ID. No automated retry is permitted.
    await engine.close()
    try await interruptedReview(engine, review)
    await engine.close()
}

@MainActor
private func inactivityLock(_ engine: Engine, _ state: Snapshot, _ address: String) async throws {
    let model = WalletModel(engine: engine)
    model.state = state
    model.address = address
    model.page = .receive
    model.lastInteraction = Date(timeIntervalSinceNow: -301)
    let poll = Task { await model.poll() }
    defer { poll.cancel() }
    for _ in 0..<250 where model.welcome == nil {
        try await Task.sleep(for: .milliseconds(50))
    }
    #expect(model.state == nil && model.page == .overview)
    #expect(model.address.isEmpty)
    #expect(model.welcome?.wallets == [1, 2])
    await #expect(throws: EngineError("closed")) {
        try await engine.call(Request(action: "state"), as: Snapshot.self)
    }
}

@MainActor
private func interruptedReview(_ engine: Engine, _ review: Review) async throws {
    let model = WalletModel(engine: engine)
    model.panel = .review(review)
    model.publish(review)
    for _ in 0..<200 where model.busy != nil {
        try await Task.sleep(for: .milliseconds(50))
    }
    #expect(model.busy == nil && model.state == nil)
    #expect(model.welcome?.wallets == [1, 2])
    guard case let .result(id, uncertain) = model.panel else {
        Issue.record("Lost the reviewed ID after an interrupted broadcast")
        return
    }
    #expect(uncertain && id == review.id)
    model.dismiss()
    #expect(model.panel == nil)
}
