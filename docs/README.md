# OBTC wallet documentation

[**What is OBTC?**](https://www.organicbitcoin.org/) · [Project status](https://www.organicbitcoin.org/mainnet-candidate.html) · [**Get involved**](https://www.organicbitcoin.org/get-involved.html)

Start with the [OBTC handbook](https://github.com/organicbitcoin/obtcd/blob/master/docs/index.md)
and [wallet operations and recovery](https://github.com/organicbitcoin/obtcd/blob/master/WALLET_OPERATOR_RUNBOOK.md).
Record the commits of both repositories when reproducing a test. Use a fresh
wallet with local regtest or public testnet coins.

## Operator references

- [Native macOS wallet, local demo and testnet recovery](macos-wallet.md)
- [Wallet RPC fields and renewal flags](../WALLET_RENEWAL_RUNBOOK.md)
- [Scheduler defaults and safeguards](../AUTO_RENEW_SAFETY_NOTES.md)
- [Operator risks and recovery checks](../WALLET_OPERATOR_RISK_REVIEW.md)
- [Historical MC1 scope](mainnet-readiness.md) and [release notes](releases/)

## Source map

The node owns expiry enforcement, the expiry index, REAP and mining templates.
The wallet reads network parameters from the sibling `obtcd` checkout and
builds wallet-side projections, warnings and renewal transactions.

| Task | Implementation |
|---|---|
| Run the macOS wallet | [SwiftUI app](../desktop/macos/) and [wallet helper](../cmd/walletdesktop/) |
| Resolve network parameters and effective expiry | [Policy](../wallet/expiry_policy.go) and [expiry calculation](../wallet/expiry.go) |
| Inspect or renew a specific output | [Legacy RPC](../rpc/legacyrpc/obtc_methods.go) |
| Inspect leases and preview, sign or submit a renewal | [Agent RPC](../rpc/rpcserver/agentwallet_server.go) and [wallet selection](../wallet/utxos.go) |
| Filter a batch or repeat a run | [renewall CLI](../cmd/renewall/main.go) |
| Inspect the opt-in timer, amount budget and backoff | [Scheduler](../wallet/autorenew.go) |

See the [lifecycle test matrix](../WALLET_LIFECYCLE_TESTS.md) for commands
and outstanding funded tests. The [February 2026 simnet record](phase5-validation.md)
preserves historical RPC responses and a transaction ID. Its compatibility
window and sample responses predate current OBTC parameters.

[User guides](user/) and [developer guides](developer/) include inherited
btcwallet material. Use the OBTC handbook for network-specific settings.
