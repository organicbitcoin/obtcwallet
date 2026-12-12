# Wallet renewal reference

[OBTC handbook](https://github.com/organicbitcoin/obtcd/blob/master/docs/index.md) · [Wallet operations and recovery](https://github.com/organicbitcoin/obtcd/blob/master/WALLET_OPERATOR_RUNBOOK.md) · [Wallet documentation](docs/README.md)

Follow the operations guide for setup, funding, backup, recovery and incident
handling. This reference describes the current wallet checkout. Check each
binary's `--help` before using an older release. Use disposable keys and
test coins only. Keep both wallet listeners local.

## Choose a rehearsal network

The default build produces `btcwallet` and `renewall`. Use the wallet agent
port explicitly configured for the chosen lab. Verify the network, height
and block hash independently before selecting any outputs. A synced wallet
on a different network can also return a successful dry run.

| Lab | Wallet flag | Node RPC | Wallet JSON-RPC | Agent gRPC example |
|---|---|---:|---:|---:|
| Regtest | `--obtcregtest` | 29528 | 29554 | 29556 |
| Testnet | `--obtctestnet` | 19528 | 19554 | 19556 |

## View Expiry

With the operations guide's local testnet configuration, this read-only
request prompts for the wallet RPC password. For regtest use port 29554.

```bash
curl --noproxy '*' --silent --show-error --user wallet \
  -H 'Content-Type: application/json' \
  --data-binary '{"jsonrpc":"1.0","id":"expiry","method":"obtc.getexpiry","params":[20]}' \
  http://127.0.0.1:19554/
```

Check the JSON `error` field. `obtc.getexpiry` reports confirmed outputs of
the default account in ascending order of effective expiry and outpoint.
The first two positional arguments are `limit` (default 100, zero for all)
and `before_height` (inclusive). Wallet policy overrides affect the displayed
projection only. The network activation height still applies.

| Field | How to interpret it |
|---|---|
| `outpoint`, `amount_sat`, `create_height` | Identify the input, amount and creation height. |
| `nominal_expiry_height` | Creation height plus the network lifetime. |
| `expiry_height` | Later of nominal expiry and `expiry_enable_height`. |
| `latest_renew_height` | Last possible confirmation height, one block before effective expiry. |
| `renewable_in_next_block` | Stop if false, even when `status` still reads `expiring`. |
| `blocks_to_expiry`, `days_to_expiry` | Remaining blocks and approximate whole days at 144 blocks per day. |
| `status`, `renewal_risk` | Wallet classification and advisory confirmation risk. |
| `dust_risk` | Single-input projected refund falls below the threshold before grouping refunds to matching scripts. |

For the fixed candidate parameters, a height 600,000 output has nominal
expiry 962,880 and effective expiry 1,002,016. At tip 1,002,015 the next
block is too late. Positive inputs below 720 sat have zero projected refund.
For 1,028 sat, the tax rounds down to 308 sat and the refund is 720 sat.
An expired credit can remain in the account total. `getunconfirmedbalance`
counts unmined credits only.

## Dry-Run Batch Renewal

Use this selection-only command for a loopback regtest agent configured
without TLS. The example uses the 144-block lifetime and leaves a warning
margin. Use port 19556 for the equivalent testnet lab.

```bash
./renewall --connect=127.0.0.1:29556 --notls --dry-run \
  --amount=0.0001 --minconf=1 --fetchlimit=1000 --limit=5 \
  --window-start=144 --window-end=13
```

- Without a window the default selection covers expiring outputs. Both
  bounds are inclusive. An explicit window can also select healthy outputs.
- The CLI normally skips the last 12 blocks. `--include-near-expiry` does
  not guarantee confirmation. Use `--include-expired` for inspection only.
- Dry runs print outpoints or `no renew candidates selected`. They do not
  open a signer session, create a preview, sign or broadcast.
- The optional `GetExpiryRisk.renewal_filter` runs before the server applies
  the result limit. Omitting it preserves the ordinary risk query. Current
  servers report `renewal_filter_applied` and `truncated`. The CLI also filters
  locally for older servers. If an old server fills `--fetchlimit` or a new
  server reports truncation, treat the scan as incomplete even if selection
  is empty. Increase `--fetchlimit` or update the server and repeat the dry run.

## Manual Renew

`obtc.renew` takes explicit `["TXID:VOUT"]` inputs, one target amount in
coins and optional target address, fee rate in coins per kB and minimum
confirmations. An omitted destination creates a wallet address. Use the
[single-output procedure](https://github.com/organicbitcoin/obtcd/blob/master/WALLET_OPERATOR_RUNBOOK.md#renew-one-active-test-output)
for unlocking, submission, relocking and confirmation checks. A transaction
ID alone does not establish renewal.

## Execute Renewall

A controlled batch requires a synced funded test wallet and a supported
signer. `--walletpass` passes sensitive data via process arguments. Avoid
shared hosts and keep secrets out of logs, commands saved in shell history
and support requests. The CLI does not support a `publish_only` backend.

- `--limit` caps displayed candidates in dry runs and successful submissions
  during execution. Zero removes this cap. After individual failures the CLI
  can consider later candidates that the dry run did not display.
- Individual preview and submit errors appear on stderr. By default they
  allow the run to complete with a zero exit status. `--strict-exit` keeps
  scanning the current batch, then exits nonzero on any such failure and
  stops scheduled repeats. Review `renewed`, `failed` and `unattempted`.
- Neither mode reverses successful transactions. Check wallet history,
  the destination and change before retrying an ambiguous result.
- Agent integrations must provide explicit, distinct outpoints for
  `ReserveUtxos` and `PreviewRenewal`. Pass the matching `reservation_id`
  for a leased selection. Preview, signing and publication each check
  that the required lease remains active. After release or expiry, inspect
  the current wallet state and create a fresh selection.

## Configure Auto-Renew

Automatic renewal is disabled by default. Keep it off outside a specific
test of the scheduler. The default trigger range of 25,920–52,560 blocks
cannot select ordinary 144-block lab outputs or the oldest inherited
outputs at the fork. The wallet warns about unreachable windows and does
not widen them. For a short-lifetime lab, review an explicit range such as
`autorenewwindowstart=144` and `autorenewwindowend=13`.

The scheduler takes `autorenewmaxfeerate` in sat per kB as construction input.
The CLI takes `--maxfeerate` in coins per kB. Review the amount, per-run
budget, confirmation policy, backoff and transaction count before testing.
A configuration change invalidates pending timers. An in-flight send may
still finish. See [scheduler safeguards](AUTO_RENEW_SAFETY_NOTES.md),
[operator risks](WALLET_OPERATOR_RISK_REVIEW.md) and
[coverage and evidence gaps](WALLET_LIFECYCLE_TESTS.md).
