# OBTC Wallet Lifecycle Tests

This report summarizes wallet-side tests for OBTC expiry visibility, manual
renewal, batch renewal, and auto-renew safety. It is a reviewer aid, not a
protocol specification.

## Scope

These tests cover local wallet behavior. The [wallet reference](WALLET_RENEWAL_RUNBOOK.md)
explains compatibility and [the operations guide](https://github.com/organicbitcoin/obtcd/blob/master/WALLET_OPERATOR_RUNBOOK.md)
covers funded test drills.

## Coverage Matrix

| Area | Test | Coverage |
|---|---|---|
| Refund estimate | `TestProjectedReclaimMatchesOBTCInputRules` | Dust, threshold, rounding and large amounts. |
| Balances | `TestSpendableViewsSkipExpiredOBTCUtxos` | Separates expired, spendable and unmined balances. |
| Agent reservations | `TestReservedRenewalLookup`, `TestSelectedUnspentOutputsPolicy` | Uses a temporary regtest wallet with a mock backend for lease checks, signing, simulated submission and release. |
| Renewal query | `TestRenewalQueryFiltersBeforeLimit`, `TestRenewAllTruncationWarning` | Applies optional server filters before truncation and warns if a result may be incomplete. |
| `obtc.getexpiry` fields | `TestMakeGetExpiryResultLifecycleFieldMatrix` | Verifies outpoint, amount, create height, expiry height, blocks to expiry, days to expiry, status, dust risk, and renewal risk fields. |
| `obtc.getexpiry` ordering and filters | Existing `TestMakeGetExpiryResultDirect`, `TestMakeGetExpiryResultLimitAndFilter`, `TestMakeGetExpiryResultNearExpiryFields` | Verifies expiry/outpoint ordering, limit, before-height filtering, and near-expiry fields. |
| `obtc.renew` parameter failures | `TestGetRenewDirectErrorsIncludeActionableReasons`, existing parse tests | Verifies empty/invalid outpoint, fee limit, amount, and minconf errors are surfaced before wallet interaction. |
| Renewal transaction generation | `TestRenewalSelectedOutpointCreatesSignedTransaction` | Verifies selected outpoint is the only input, target output is created, fee is positive, and the transaction validates. |
| Locked wallet guard state | `TestWalletLockedStateObservableForRenewalGuards` | Verifies wallet locked state is observable for renewal and auto-renew guard checks. |
| Agent expiry risk fields | `TestBuildExpiryRiskItemsLifecycleFields` | Verifies agent gRPC expiry risk field mapping for ok, expiring, and expired UTXOs. |
| Agent audit reasons | `TestBuildPreviewDecisionReasonsAreAuditable` | Verifies preview decision logs include selected outpoints count, policy source, fee rate, minconf, target amount, target address, reservation, and dry-run notice without secret-like fields. |
| Agent outpoint errors | `TestParseOutPointStringsUniqueErrorsAreActionable` | Verifies empty, malformed, and duplicate outpoint errors include actionable reasons. |
| `renewall` status filters | `TestSelectOutpointsLifecycleFiltersDirect` | Verifies ok, expiring, expired, near-expiry, and window-based selection behavior. |
| `renewall --dry-run` | Existing `TestRunRenewAllOnceDryRunUsesAgentRiskQuery`, new `TestRunRenewAllOnceDryRunNoCandidatesIsClearNoop` | Verifies dry-run queries risk, prints selected outpoints, does not preview or submit, and reports no candidates as a normal result. |
| `renewall` execution | Existing `TestRunRenewAllOnceExecutesViaAgentFlow` | Verifies capability, signer session, preview, submit, cleanup, and output reporting. |
| `renewall` fee/minconf/target and partial failures | `TestRunRenewAllOncePassesFeeMinconfTargetAndReportsFailures` | Verifies max fee rate, minconf, target address, amount, outpoint, and failure reasons reach the agent flow and stderr. |
| `renewall` agent RPC failures | New `TestRunRenewAllOnceReportsWalletStateRPCFailure`, `TestRunRenewAllOnceReportsExpiryRiskRPCFailure` | Verifies an unreachable agent stops before the expiry query, and a failed expiry query stops before any capability or signer session, with the transport error kept in the message the operator sees. |
| `renewall` insufficient funds | New `TestRunRenewAllOnceReportsInsufficientFunds` | Verifies the agent's balance refusal is reported for the outpoint on stderr, no success line is printed, and the capability and signer session are still cleaned up. |
| Auto-renew defaults | Existing `TestDefaultAutoRenewPolicyDirect`, `TestDefaultAutoRenewRuntimeConfigDirect`, `TestAutoRenewRuntimeConfigFromOptionsDisabled` | Verifies auto-renew is disabled by default. |
| Auto-renew config validation | Existing `TestValidateAutoRenewPolicyDirect`, `TestValidateAutoRenewRuntimeConfigDirect`, `config_autorenew_test.go` | Verifies invalid amount, fee rate, minconf, interval, expiry window, and budget settings are rejected. |
| Auto-renew window and max UTXOs | Existing `TestIsInAutoRenewWindowDirect`, `TestSelectAutoRenewCandidatesDirect`, new `TestAutoRenewBuildCandidatesAppliesWindowAmountCapAndOrder` | Verifies candidate window bounds, max UTXOs per run, amount threshold, and deterministic order. |
| Auto-renew budget and backoff | Existing `TestLimitAutoRenewCandidatesByBudgetDirect`, `TestAutoRenewBackoffDirect` | Verifies per-run budget truncation and failure backoff state transitions. |

## Commands

Focused tests:

```bash
go test ./wallet -run 'Test(SelectedUnspent|SpendableViews|ProjectedReclaim|RenewalSelectedOutpoint|AutoRenewBuildCandidates|AutoRenew|DefaultAutoRenew|ValidateAutoRenew|LimitAutoRenew|IsInAutoRenew|SelectAutoRenew|NormalizeAutoRenew)' -count=1 -v
go test ./rpc/legacyrpc -run 'Test(MakeGetExpiryResult|ParseRenew|GetRenew)' -count=1 -v
go test ./rpc/rpcserver -run 'Test(ReservedRenewal|RenewalQuery|BuildExpiryRiskItems|BuildPreviewDecisionReasons|ParseOutPointStringsUnique|WarningsFromExpiryRisks|PolicyVerdict)' -count=1 -v
go test ./cmd/renewall -run 'Test(RenewAllTruncation|SelectOutpoints|RunRenewAllOnce|NewRenewFilter|ParseLoop|RPCConnect)' -count=1 -v
go test ./cmd/renewall -run 'TestRunRenewAllOnceReports' -count=1 -v
```

Broader validation:

```bash
go test ./wallet ./rpc/legacyrpc ./rpc/rpcserver ./cmd/renewall -count=1
go test ./... -count=1
bash scripts/test-nested-modules.sh
```

The root command stops at module boundaries. The [library test script](scripts/test-nested-modules.sh)
creates a temporary Go workspace for the local wallet, sibling `../obtcd`,
`wallet/txauthor`, `wallet/txrules`, `wallet/txsizes`, `walletdb` and `wtxmgr`.
This lets the signing tests use OBTC txscript and the transaction manager
use the local wallet build package. The script removes the workspace on exit.
CI runs it with both the pinned node and the current node default branch.
Release builds keep their original dependency graph.

## Failure-Path Coverage (#17)

Issue #17 asks which renewal failure paths are automated and which need a
reproduction. This table answers that for the `renewall` CLI. It does not claim
coverage of the wallet's signing paths.

| Path | Status | Evidence |
|---|---|---|
| Agent unreachable (wallet state) | automated | `TestRunRenewAllOnceReportsWalletStateRPCFailure` |
| Agent unreachable (expiry risk) | automated | `TestRunRenewAllOnceReportsExpiryRiskRPCFailure` |
| Wallet not synced | automated | `TestRunRenewAllOnceRejectsUnsyncedWalletState` |
| Insufficient funds | automated at the CLI reporting layer | `TestRunRenewAllOnceReportsInsufficientFunds`; the balance check itself lives on the agent |
| Locked wallet | partly automated | `TestWalletLockedStateObservableForRenewalGuards` proves the guard state is observable; the funded `obtc.renew` locked refusal stays manual |
| Wrong network | manual operator check | Before a dry-run, compare the agent’s reported `WalletState.active_network` with the intended testnet or regtest. A synced agent on another network can return a successful dry-run for that network. |

The dry-run success path is the runbook's "View Expiry" and "Dry-Run Batch
Renewal" sections (`WALLET_RENEWAL_RUNBOOK.md`); the tests above pin the failure
behaviour around it.

## Current Findings

- Locked state is observable to wallet guards, and auto-renew checks
  `w.Locked()` before running. This plan does not prove the legacy `obtc.renew`
  RPC locked-signing failure with a funded wallet. Human product review should
  decide whether a stable user-facing locked-wallet wrapper is required.
- Legacy `obtc.renew` success is not isolated behind an interface. The direct
  RPC method uses concrete `*wallet.Wallet`, so the automated success coverage
  is at the wallet transaction generation layer and the agent/renewall flow
  layer. A funded regtest or testnet RPC run should still be captured for
  release evidence.
- Auto-renew uses the configured maximum fee rate as the transaction fee-rate
  input. It does not independently estimate a network fee and then skip when
  that estimate exceeds a maximum. Human product review should confirm whether
  the current behavior is sufficient for Mainnet Candidate.

## Remaining Manual Evidence

The following are intentionally not proven by unit tests in this plan:

- funded `obtc.renew` broadcast on regtest/testnet with txid and resulting new
  UTXO expiry height;
- locked-wallet `obtc.renew` RPC failure with a concrete funded wallet and the
  final user-facing error string;
- non-dry-run `renewall` against a funded controlled wallet;
- long-running auto-renew scheduler observation across wallet restart;
- wrong-network mismatch on a live wallet: `renewall` never reads
  `WalletState.active_network`, so there is no refusal to reproduce; the run
  proceeds on whatever network the agent is on. Confirming that on a live
  wallet, and deciding whether `renewall` should refuse instead, is the manual
  step;
- operator log capture proving no sensitive key material is logged during
  renewal failures.
