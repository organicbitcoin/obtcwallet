# Contributing to OBTCWallet

For a node, DNS or sponsorship offer, use
[Get involved](https://www.organicbitcoin.org/get-involved.html).
No coding is required.

For a reproducible report or an existing proposal, start with the
[project guidelines](https://github.com/organicbitcoin/obtcd/blob/master/CONTRIBUTING.md).

Follow the [wallet build steps](README.md#build) with a sibling
`../obtcd` checkout. Run commands below in `obtcwallet`.

## Test the wallet

Put `bitcoind` on your PATH to run the full suite. [Wallet CI](.github/workflows/obtc-wallet-smoke.yml)
uses Bitcoin Core 30.2 for `TestBitcoindEvents`. The fixture runs in temporary
regtest directories with local peers. Run the [nested module tests](scripts/test-nested-modules.sh)
separately.

```bash
go test -mod=readonly ./... -count=1
bash scripts/test-nested-modules.sh
```

Without Bitcoin Core, add `-skip '^TestBitcoindEvents$'` to the first command
and report that omission. For address scan or locking changes, also run
`go test -mod=readonly -race -count=1 ./waddrmgr`. See the
[wallet test matrix](WALLET_LIFECYCLE_TESTS.md#commands) for focused checks.

## Submit a change

Record the operating system, `go version`, wallet and node commit hashes, exact
commands, and results. Do not claim a full test pass when any package was
excluded or failed.

Never import a Bitcoin seed, private key, or wallet file into experimental OBTC
software. Use only testnet or regtest funds in public reproductions. Keep wallet
and node RPC listeners on `127.0.0.1`, and remove passphrases, credentials,
wallet material, private endpoints, and personal paths from reports.

Use
[private vulnerability reporting](https://github.com/organicbitcoin/obtcwallet/security/advisories/new)
for sensitive reports. Public issues should include a commit hash, network,
reproduction steps, expected and actual results, and redacted evidence.

Pull requests that affect signing, key management, renewal behavior, expiry
boundaries, network selection, RPC exposure, or funds require positive,
negative, and boundary tests plus an explanation of compatibility and safety
effects. Format Go code with `gofmt` and keep commits focused.

By participating, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
