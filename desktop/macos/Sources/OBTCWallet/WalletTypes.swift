import Foundation
import Security

struct Request: Encodable, Sendable {
    let action: String
    var wallet: Int?
    var passphrase: String?
    var seed: String?
    var address: String?
    var amount: Int64?
    var outpoints: [String]?
    var ticket: String?
    var fresh: Bool?
    var peer: String?
}

struct Welcome: Decodable, Sendable {
    let wallets: [Int]
    var exists: Bool { !wallets.isEmpty }
    var next: Int { (wallets.last ?? 0) + 1 }
}

struct Network: Decodable, Sendable {
    let running, connected, ready: Bool
    let height: Int
    let hash: String
    let nodeHeight, peerHeight, peers: Int
    let current: Bool
}

struct Snapshot: Decodable, Sendable {
    let demo: Bool
    let wallet: Int
    let network: Network
    let available, unconfirmed, immature, feeRate: Int64
    let window, warning: Int
    let coins: [Coin]
    let transactions: [Transfer]
    let truncated: Bool

    var networkName: String { demo ? "OBTC Regtest" : "OBTC Testnet" }
    var urgent: [Coin] { coins.filter { $0.risk == "near_expiry" } }
    var hasPending: Bool { transactions.contains { $0.height < 0 } }
    var awaitingFirstSync: Bool { !network.ready && network.height == 0 }

    func balance(_ amount: Int64, hidden: Bool, fixed: Bool = false) -> String {
        if hidden { return fixed ? "••••••" : "••••" }
        if awaitingFirstSync { return "—" }
        return Money.format(amount, fixed: fixed)
    }
}

struct Coin: Decodable, Identifiable, Sendable {
    let id: String
    let amount, projected: Int64
    let height, expiry, latest, remaining: Int
    let risk: String
    let dust, eligible: Bool
    var pastDeadline: Bool { risk == "too_late_next_block" || risk == "expired" }
}

struct Transfer: Decodable, Identifiable, Sendable {
    let id, kind: String
    let timestamp: Int64
    let height: Int
    let amount, fee: Int64
    let address: String

    var date: Date { Date(timeIntervalSince1970: TimeInterval(timestamp)) }

    func confirmations(at tip: Int) -> Int {
        height < 0 ? 0 : max(0, tip - height + 1)
    }
}

struct Review: Decodable, Identifiable, Sendable {
    let ticket, id, tip: String
    let renewal: Bool
    let address: String
    let own: Bool
    let amount, fee, change: Int64
    let inputs: [String]
    let expires: Int64

    var cost: Int64 { own ? fee : amount + fee }
    var deadline: Date { Date(timeIntervalSince1970: TimeInterval(expires)) }
}

enum Money {
    static let unit: Int64 = 100_000_000

    // Keep currency in integer satoshis on both sides of the pipe. Never
    // silently round an overprecise amount or accept ambiguous grouping.
    static func parse(_ raw: String) -> Int64? {
        let text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = text.split(separator: ".", omittingEmptySubsequences: false)
        guard (1...2).contains(parts.count), parts[0].count <= 8,
              parts.allSatisfy({ !$0.isEmpty && $0.utf8.allSatisfy { (48...57).contains($0) } }),
              let whole = Int64(parts[0]), whole <= 21_000_000 else { return nil }
        let fraction = parts.count == 2 ? String(parts[1]) : ""
        guard fraction.count <= 8, let sats = Int64(fraction.padding(toLength: 8, withPad: "0", startingAt: 0))
        else { return nil }
        let value = whole * unit + sats
        return value > 0 && value <= 21_000_000 * unit ? value : nil
    }

    static func format(_ sats: Int64, signed: Bool = false, fixed: Bool = false) -> String {
        let absolute = sats.magnitude
        let integer = absolute / UInt64(unit)
        let decimal = absolute % UInt64(unit)
        let sign = sats < 0 ? "−" : signed && sats > 0 ? "+" : ""
        var fraction = String(format: "%08lld", Int64(decimal))
        if !fixed {
            while fraction.last == "0" { fraction.removeLast() }
        }
        let suffix = fraction.isEmpty ? "" : "." + fraction
        return "\(sign)\(integer)\(suffix)"
    }
}

enum Seed {
    static func generate() throws -> [String] {
        var bytes = [UInt8](repeating: 0, count: 32)
        guard SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess else {
            throw EngineError("random")
        }
        return stride(from: 0, to: bytes.count, by: 4).map { start in
            bytes[start..<(start + 4)].map { String(format: "%02x", $0) }.joined()
        }
    }

    static func normalized(_ raw: String) -> String? {
        let seed = raw.filter { !$0.isWhitespace }
        guard (32...128).contains(seed.count), seed.count.isMultiple(of: 2),
              seed.allSatisfy({ $0.isASCII && $0.isHexDigit }) else { return nil }
        return seed.lowercased()
    }
}

extension String {
    var shortened: String {
        count > 22 ? "\(prefix(10))…\(suffix(8))" : self
    }
}
