# OBTC Wallet for macOS

This SwiftUI preview runs on macOS 14 and later. It includes a wallet engine
and an OBTC node. Once built, it opens from Finder without a terminal, a
separate node installation, a browser or an RPC password. Use only disposable
regtest coins or OBTC testnet coins. Never enter a seed used on mainnet.

## Build and open

Install Go 1.24.6 or newer, Git and Xcode or Apple Command Line Tools with
Swift 6. Keep the two source checkouts next to one another as `obtcwallet/`
and `obtcd/`. From the wallet repository, run

```bash
scripts/build-macos-wallet.sh --node-ref origin/master --test
open "dist/OBTC Wallet.app"
```

The script uses the locally available `origin/master` of the node checkout.
It prints the exact revision and builds both Go executables against the same
source in a temporary workspace. It does not fetch or change branches.
Use `--node-ref <commit>` for a repeatable pair, `--node /path/to/obtcd` to
choose a different checkout, or omit `--node-ref` to use the node working
tree. Go may need to download dependencies on the first build.

The output targets the current Mac architecture and carries an ad hoc local
signature. It has no Developer ID signature or Apple notarization. Move the
whole app together if relocating it on this Mac. Quit the old copy before
rebuilding. Updates replace only the local build in `dist/`.

## Try a payment and a renewal

The initial UI uses Simplified Chinese. Select **English** in the top right
to switch languages. You can also switch in **Network** after opening a wallet.

1. Select **体验本地钱包** (Try a local wallet). A private OBTC regtest node
   mines three rewards to a temporary wallet, then advances the chain until
   one reward is close to expiry. Wait for **Synced** at height 133.
2. Open **Expiry & renewal**, choose **Select due soon**, and examine the
   output details. **Sign & review** shows the amount returned to your wallet,
   selected inputs and exact fee. Cancel to discard it or select **Broadcast
   now**, then **Mine to confirm**.
3. In **Send**, choose **Use my receive address** and enter `1.25`. Check the
   address, change and net cost on the review screen. Broadcast and mine another
   block. **Activity** will show the fee as the balance change for this
   self-transfer.
4. Choose **Leave demo** to close the node and discard the temporary wallet
   and chain. Saved testnet wallets are unaffected.

For an expiry drill, start a fresh demo and mine without renewing. The first
reward expires at height 145. At height 144 it is already too late for a new
transaction to confirm before expiry. The next block records the REAP and
the net loss. The actual refund depends on the confirmed transaction.

## Save or recover a testnet wallet

- Select **Create testnet wallet**. Write down all eight groups of hexadecimal
  characters in order, keep the backup offline and verify the two requested
  groups. Choose a password of at least ten characters. You need it to open
  the wallet and authorize each signature.
- **Restore from seed** accepts an OBTC testnet seed of 16 to 64 bytes encoded
  in hex. Whitespace between groups is allowed. A restored wallet scans from
  genesis after connecting. For an existing installation, use **Create or
  restore another wallet** on the locked screen, then choose the saved wallet
  by number. An additional restore keeps the earlier database intact.
- Recovery covers derived addresses in the default OBTC testnet account,
  with a lookahead of 250 unused addresses per branch. It cannot reconstruct
  separately imported keys, metadata, extra accounts or legacy Bitcoin paths.
  Long gaps from unused addresses can prevent complete discovery. Keep the
  original wallet and compare addresses, history and balances after sync.
  Two copies of the same seed control the same coins.
- **Receive** shows a native SegWit address and its QR code even when offline.
  Check the network and full address. Balances, activity and expiry estimates
  can be stale until the node and wallet agree on the chain tip.

### Connect when you choose

Open **Network** and select **Connect to testnet**. The first sync downloads
the testnet chain and builds local indexes. By default the node tries the
public peers in the [OBTC testnet guide](https://github.com/organicbitcoin/obtcd/blob/master/docs/testnet-join.md).
You can instead supply a specific P2P peer as a numeric IP and port, for
example `127.0.0.1:19527` for a testnet node already listening on this Mac.
Do not enter an RPC URL, credentials or the RPC port here.

If the peer count stays at zero, disconnect and try a reachable testnet
peer. Check the wallet height, node height and tip hash in **Network**. Sending
and renewal require a connected peer, a recent tip and a synced wallet.
**Disconnect** stops the local node. The next open starts offline.

### Sign and check

Amounts use a decimal point and at most eight decimal places. The app spends
confirmed, mature outputs that are eligible in the next block. Manual renewal
takes up to 100 selected outputs and returns their value less fees to one new
wallet address. It uses the wallet library's default relay fee rate. There is
no background renewal.

**Sign & review** prepares a signed transaction locally and relocks the keys.
Check the full recipient, amount, fee, change, wallet cost and network.
Only **Broadcast now** submits it. A review is valid once, for up to two
minutes, while the chain tip is unchanged. If the result is uncertain, copy
the transaction ID, reconnect and check **Activity** before considering another
payment. The list shows the latest 200 transactions, pending first. The signed
amount in the list is the net change to the wallet, including fees.

Use ⌘1 through ⌘6 to change pages, ⌘R to refresh and ⌘L to lock. A saved
wallet also locks on sleep, user-session switch or five minutes of inactivity.
Locking closes the database and stops the node.

## Data and process boundaries

The SwiftUI app launches `Contents/Helpers/wallet-engine`. Requests and replies
use the child's standard input and output. There is no wallet HTTP or RPC
listener. The engine starts the bundled `obtcd` only for an explicitly
requested testnet connection or the isolated demo. Node RPC uses a random
IPv4 loopback port and a fresh password in a temporary owner-only config.
RPC is unencrypted on loopback. P2P listening is disabled in the app.

Saved data lives under `~/Library/Application Support/OBTC Wallet/`.

| Path | Contents |
| --- | --- |
| `obtctestnet/<number>/wallet.db` | One wallet database per number |
| `node/data/` | Shared local testnet chain and indexes |
| `node/logs/` | Node logs |

Protect the entire directory. The wallet encrypts its address manager and
private keys using the chosen password. Transaction history and node logs
can contain readable data. The app does not open or modify CLI databases.
The demo uses a temporary directory removed on normal shutdown.

## Developer checks

`--test` runs the Go desktop tests and Swift tests against the newly built
helpers before installing the build in `dist/`. The integration tests use
temporary directories and isolated nodes on loopback. They test a local P2P
transfer between two testnet nodes, seed recovery including change, expiry
and REAP accounting, signed renewals, review cancellation and replay,
QR decoding and Swift-to-Go communication. They do not use public peers.

With a compatible sibling checkout, individual checks from the repository root
can also be run after building.

```bash
helpers="$PWD/dist/OBTC Wallet.app/Contents/Helpers"
OBTC_DESKTOP_NODE="$helpers/obtcd" go test -race -count=1 ./cmd/walletdesktop
OBTC_DESKTOP_ENGINE="$helpers/wallet-engine" swift test --package-path desktop/macos
codesign --verify --deep --strict "dist/OBTC Wallet.app"
```

With standalone Command Line Tools, prefer the build script's `--test` option.
It supplies Swift Testing framework paths when needed. The Swift package
alone does not bundle the helpers or application resources.
