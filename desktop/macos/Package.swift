// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "OBTCWallet",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(name: "OBTCWallet"),
        .testTarget(name: "WalletTests", dependencies: ["OBTCWallet"])
    ]
)
