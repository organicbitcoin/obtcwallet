# OBTCWallet

[**What is OBTC?**](https://www.organicbitcoin.org/) · [Project status](https://www.organicbitcoin.org/mainnet-candidate.html) · [**Get involved**](https://www.organicbitcoin.org/get-involved.html)

OBTCWallet is the experimental wallet for Organic Bitcoin. Use it to
inspect expiry dates, renew test outputs or preview a batch renewal.
Use disposable test keys only. Never import a Bitcoin wallet.

[Wallet guide](docs/README.md) · [Shared node and wallet handbook](https://github.com/organicbitcoin/obtcd/blob/master/docs/index.md) · [Report a sensitive issue](SECURITY.md)

This project is a fork of `btcwallet`. The current binary name and Go module
path still inherit that upstream shape, so examples use `btcwallet` and
`renewall` unless otherwise noted.

## Status

The wallet is under technical review. No public mainnet launch date has
been announced. Record the node and wallet commits together when
reproducing a result. The [version guide](https://www.organicbitcoin.org/versions.html)
distinguishes current source from earlier reviews.

### Historical references

- [Testnet preview v0.1.0](https://github.com/organicbitcoin/obtcwallet/releases/tag/obtcwallet-testnet-v0.1.0)
  is a source-only prerelease.
- The [closed July 2026 milestone](https://github.com/organicbitcoin/obtcwallet/milestone/1)
  records the first mainnet candidate review (MC1). Its wallet baseline
  was `ea0070517641fa9f0ba5731b903aae1c57f24d5a`.
- For the original pairing, see the
  [MC1 release notes](https://github.com/organicbitcoin/obtcd/blob/master/MAINNET_CANDIDATE_RELEASE_NOTES.md).

## What is included

- Native OBTC network flags:
  - `--obtcmainnet`
  - `--obtctestnet`
  - `--obtcregtest`
- OBTC node RPC defaults:
  - mainnet: `9528`
  - testnet: `19528`
  - regtest: `29528`
- OBTC wallet legacy RPC defaults:
  - mainnet: `9554`
  - testnet: `19554`
  - regtest: `29554`
- Legacy RPC methods:
  - `obtc.getexpiry`
  - `obtc.renew`
- Batch renewal planning:
  - `renewall --dry-run`
- Local signer path for controlled renewal workflows.
- Local wallet UI:
  - [OBTC Wallet for macOS](docs/macos-wallet.md) bundles a native SwiftUI
    app, a private wallet helper and an OBTC node for testnet and local regtest.
  - `walletapp` for balance, receive, send, expiry inspection, and manual
    renewal through the existing legacy wallet RPC.

## Wallet Namespace Policy

New wallets created with OBTC network flags use OBTC HD coin types for the
default wallet scopes:

| Network | HD coin type |
|---|---:|
| OBTC mainnet | `20260` |
| OBTC testnet | `20261` |
| OBTC regtest | `20262` |

The policy applies to the default BIP44, BIP49, BIP84, and BIP86 wallet scopes.
Native OBTC account public key exports use the active OBTC chain's extended
public key version bytes.

Imported Bitcoin SLIP-0132 account public keys are accepted only as compatibility
aliases on OBTC networks: mainnet accepts `ypub` and `zpub`, while testnet and
regtest accept `upub` and `vpub`. The wallet logs a warning for these imports
and stores the account under the OBTC coin-type scope for the active network.
Prefer native OBTC account public key versions for new integrations. Older
developer wallets created before this policy may contain legacy coin-type `0`
scopes and should be recreated or explicitly re-imported for namespace-isolated
OBTC operation.

## Known limits

- This is not production financial infrastructure.
- The [MC1 evidence summary](docs/mainnet-readiness.md) distinguishes
  manual and batch testnet renewal from unattended scheduling.
- `renewall` does not support the `publish_only` signer backend yet.
- Remote signer code exists, but it is outside the v0.1 release scope.
- Auto-renew is opt-in via `--autorenew`, disabled by default, and not
  recommended as an MC1 operator path. See the separate
  [funded scheduler check](https://github.com/organicbitcoin/obtcwallet/issues/4).
- Funded-wallet failure-mode guidance is recorded in
  [`WALLET_OPERATOR_RISK_REVIEW.md`](WALLET_OPERATOR_RISK_REVIEW.md).
- The repository still inherits upstream `btcwallet` package names, paths, and
  some documentation structure.

## Requirements

Use Git and Go 1.24.6 or newer. The [wallet module](go.mod) resolves
`github.com/btcsuite/btcd` to **`../obtcd`** at build time. Keep both
repositories in sibling directories even when building just the wallet.
See the [shared build guide](https://github.com/organicbitcoin/obtcd/blob/master/docs/engineering.md#build-both-programs)
for node binaries and paired revision checks.

## Build

### macOS desktop preview

On macOS 14 or newer with Swift 6, Go and a compatible sibling `../obtcd`
checkout, run these commands from the wallet repository.

```bash
scripts/build-macos-wallet.sh --node-ref origin/master --test
open "dist/OBTC Wallet.app"
```

Choose **体验本地钱包** (Try a local wallet) for a disposable local chain with
test coins. Use **English** to switch languages. Saved testnet wallets start
offline. The app keeps its data separate from CLI wallets. See the
[desktop guide](docs/macos-wallet.md) for seed recovery limits, network
settings and build options. Never enter a mainnet seed.

### Command-line tools

Start in an empty directory. If both repositories are already present, run
the commands after `cd obtcwallet` from the wallet checkout.

```bash
git clone https://github.com/organicbitcoin/obtcd.git
git clone https://github.com/organicbitcoin/obtcwallet.git
cd obtcwallet
git rev-parse HEAD
git -C ../obtcd rev-parse HEAD
go list -m -f '{{.Dir}}' github.com/btcsuite/btcd
go build -o ./btcwallet .
go build -o ./renewall ./cmd/renewall
go build -o ./walletapp ./cmd/walletapp
```

Check that the printed module directory is the intended node checkout.
These commands build the binaries without starting either program.

The MC1 review covered source only. The project distributed no wallet
archive or `SHA256SUMS` for that review. The following command builds
local artifacts and checksums for an operator drill.

```bash
scripts/release/build_release_artifacts.sh --version technical-review-dev
```

## Test

Follow the [wallet test instructions](CONTRIBUTING.md#test-the-wallet) for
the root module, nested libraries and optional Bitcoin Core regtest fixture.

## Minimal OBTC testnet flow

1. Follow the [testnet node guide](https://github.com/organicbitcoin/obtcd/blob/master/docs/testnet-join.md)
   to connect and sync the node. This step requires no coins.
2. Follow the [wallet operations guide](https://github.com/organicbitcoin/obtcd/blob/master/WALLET_OPERATOR_RUNBOOK.md)
   to create a fresh wallet, connect over loopback, inspect expiry and preview
   a batch. A dry run requires no wallet passphrase.
3. For a transfer and renewal, arrange coins with the inviting operator
   before starting the [shared testnet exercise](https://github.com/organicbitcoin/obtcd/blob/master/docs/limited-public-testnet-user-test.md).
   There is no public faucet. The [local lab](https://github.com/organicbitcoin/obtcd/blob/master/RUN_LOCAL_DEMO.md)
   requires no invitation.

### Local wallet UI

For the optional UI, keep the wallet running. Set `OBTC_WALLET_RPC_USER`
and `OBTC_WALLET_RPC_PASS` locally to the wallet RPC credentials. Keep
the private wallet passphrase separate.

```bash
./walletapp --wallet-rpc=http://127.0.0.1:19554/
```

Open <http://127.0.0.1:19580/>.  The app is a local operator panel for an
already-running `btcwallet` process.  It does not create or import wallets; it
uses the legacy wallet RPC for receive addresses, temporary unlock, normal
`sendtoaddress` transfers, `obtc.getexpiry`, and manual `obtc.renew`.

By default `walletapp` refuses non-loopback listen addresses.  Passing
`--allow-non-loopback` is an explicit operator decision and should not be used
for reviewer laptops or unattended machines.

## RPC surfaces

Wallet clients can use two local RPC surfaces:

- Legacy JSON-RPC, used for compatibility-oriented wallet calls and OBTC methods
  such as `obtc.getexpiry`.
- Experimental gRPC, used by the controlled renewal automation surface and
  `renewall`.

The gRPC API is not stable and is feature gated behind
`--experimentalrpclisten`.

## Upstream attribution

OBTCWallet is derived from
[btcsuite/btcwallet](https://github.com/btcsuite/btcwallet). The upstream
project's architecture, wallet database, key management, and RPC foundations
remain visible throughout this repository. OBTC-specific changes are layered on
top for network selection, expiry awareness, renewal workflows, and engineering
preview validation.

## Issues

For wallet-only questions or bugs, use the
[wallet issue chooser](https://github.com/organicbitcoin/obtcwallet/issues/new/choose).
For network operations or resource offers, see
[Get involved](https://www.organicbitcoin.org/get-involved.html).

For sensitive reports, follow [SECURITY.md](SECURITY.md).
See [CONTRIBUTING.md](CONTRIBUTING.md) for proposed changes.

## License

OBTCWallet is licensed under the liberal ISC License.
