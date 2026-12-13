// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/mining/reap"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/btcsuite/btcwallet/wtxmgr"
	"github.com/stretchr/testify/require"
)

func recordRollbackTx(t *testing.T, w *Wallet, msg *wire.MsgTx, block *wtxmgr.BlockMeta) {
	t.Helper()
	rec, err := wtxmgr.NewTxRecordFromMsgTx(msg, time.Unix(1, 0))
	require.NoError(t, err)
	require.NoError(t, walletdb.Update(w.db, func(tx walletdb.ReadWriteTx) error {
		return w.addRelevantTx(tx, rec, block)
	}))
}

func disconnectWalletTip(t *testing.T, w *Wallet, tip *wtxmgr.BlockMeta) {
	t.Helper()
	parent := makeTestBlockMeta(tip.Height - 1)
	w.chainClient.(*mockChainClient).getBlockHeader = &wire.BlockHeader{Timestamp: parent.Time}
	w.SetChainSynced(true)
	require.NoError(t, walletdb.Update(w.db, func(tx walletdb.ReadWriteTx) error {
		if err := w.connectBlock(tx, *parent); err != nil {
			return err
		}
		return w.connectBlock(tx, *tip)
	}))

	client := w.NtfnServer.TransactionNotifications()
	defer client.Done()
	require.NoError(t, walletdb.Update(w.db, func(tx walletdb.ReadWriteTx) error {
		return w.disconnectBlock(tx, *tip)
	}))
	synced := w.Manager.SyncedTo()
	require.Equal(t, parent.Height, synced.Height)
	require.Equal(t, parent.Hash, synced.Hash)
	require.NoError(t, walletdb.View(w.db, func(tx walletdb.ReadTx) error {
		h, err := w.Manager.BlockHash(tx.ReadBucket(waddrmgrNamespaceKey), parent.Height)
		if err != nil {
			return err
		}
		require.Equal(t, parent.Hash, *h)
		return nil
	}))
	// Notifications are batched until the replacement branch wins.
	n := w.NtfnServer.currentTxNtfn
	require.NotNil(t, n)
	require.Len(t, n.DetachedBlocks, 1)
	require.Equal(t, tip.Hash, *n.DetachedBlocks[0])
}

func TestWalletDisconnectBlockHash(t *testing.T) {
	w, cleanup := testWalletWithChainParams(t, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	disconnectWalletTip(t, w, makeTestBlockMeta(242))
}

func TestWalletREAPRollback(t *testing.T) {
	net := &chaincfg.ObtcRegTestParams
	const height = 242
	for _, test := range []struct {
		name           string
		amount, refund int64
		spendRefund    bool
	}{
		{"refund", 1028, 720, false},
		{"refund with unmined child", 100000, 70000, true},
		{"dust without refund", 719, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, cleanup := testWalletWithChainParams(t, net)
			defer cleanup()
			addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
			require.NoError(t, err)
			script, err := txscript.PayToAddrScript(addr)
			require.NoError(t, err)
			funding := wire.NewMsgTx(2)
			funding.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: 1}, nil, nil))
			funding.AddTxOut(wire.NewTxOut(test.amount, script))
			const created = height - 144
			recordRollbackTx(t, w, funding, makeTestBlockMeta(created))
			op := wire.OutPoint{Hash: funding.TxHash()}
			view := blockchain.NewUtxoViewpoint()
			view.Entries()[op] = blockchain.NewUtxoEntry(funding.TxOut[0], created, false)
			reclaim, err := reap.BuildBlueprint(reap.REAPPlan{
				Height: height, Inputs: []wire.OutPoint{op},
			}, view, reap.DefaultREAPParamsForNet(net, reap.SortModeStrict))
			require.NoError(t, err)
			tip := makeTestBlockMeta(height)
			setWalletSyncedTo(t, w, height)
			recordRollbackTx(t, w, reclaim, tip)
			hash := reclaim.TxHash()
			details, err := UnstableAPI(w).TxDetails(&hash)
			require.NoError(t, err)
			require.True(t, IsMinedREAP(details, net))
			details.Block.Height = -1
			require.False(t, IsMinedREAP(details, net))
			bal, err := w.CalculateBalance(1)
			require.NoError(t, err)
			require.EqualValues(t, test.refund, bal)

			if test.spendRefund {
				child := wire.NewMsgTx(2)
				child.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: reclaim.TxHash()}, nil, nil))
				child.AddTxOut(wire.NewTxOut(test.refund-1000, script))
				recordRollbackTx(t, w, child, nil)
			}
			disconnectWalletTip(t, w, tip)
			require.NoError(t, walletdb.View(w.db, func(tx walletdb.ReadTx) error {
				pending, err := w.TxStore.UnminedTxHashes(tx.ReadBucket(wtxmgrNamespaceKey))
				require.Empty(t, pending)
				return err
			}))
			// The old output is present again, but the next block is too late
			// to spend it. No orphaned REAP refund should appear as unconfirmed.
			bals, err := w.CalculateAccountBalances(0, 0)
			require.NoError(t, err)
			require.EqualValues(t, test.amount, bals.Total)
			require.Zero(t, bals.Spendable)
			require.Zero(t, bals.Unconfirmed)
			original, err := w.UnspentOutputs(OutputSelectionPolicy{IncludeExpired: true})
			require.NoError(t, err)
			require.Len(t, original, 1)
			require.Equal(t, op, original[0].OutPoint)

			// A replacement branch can mine the same transaction once.
			tip.Hash[31] = 1
			recordRollbackTx(t, w, reclaim, tip)
			setWalletSyncedTo(t, w, height)
			bal, err = w.CalculateBalance(1)
			require.NoError(t, err)
			require.EqualValues(t, test.refund, bal)
		})
	}
}

func TestWalletRollbackPreservesOrdinaryTransactions(t *testing.T) {
	for _, test := range []struct {
		name   string
		net    *chaincfg.Params
		height int32
	}{
		{"before activation", &chaincfg.ObtcRegTestParams, 109},
		{"bitcoin", &chaincfg.RegressionNetParams, 242},
		{"wrong marker height", &chaincfg.ObtcRegTestParams, 243},
		{"wrong digest", &chaincfg.ObtcRegTestParams, 242},
		{"ordinary transfer", &chaincfg.ObtcRegTestParams, 242},
	} {
		t.Run(test.name, func(t *testing.T) {
			w, cleanup := testWalletWithChainParams(t, test.net)
			defer cleanup()
			tip := makeTestBlockMeta(test.height)
			op := wire.OutPoint{Hash: chainhash.Hash{1}}
			view := blockchain.NewUtxoViewpoint()
			view.Entries()[op] = blockchain.NewUtxoEntry(wire.NewTxOut(10000, []byte{txscript.OP_TRUE}), 1, false)
			planHeight := test.height
			if test.name == "wrong marker height" {
				planHeight--
			}
			msg, err := reap.BuildBlueprint(reap.REAPPlan{Height: planHeight, Inputs: []wire.OutPoint{op}}, view, reap.DefaultREAPParams(reap.SortModeStrict))
			require.NoError(t, err)
			switch test.name {
			case "ordinary transfer":
				msg.TxOut = msg.TxOut[:1]
			case "wrong digest":
				msg.TxIn[0].PreviousOutPoint.Index++
			}
			details := &wtxmgr.TxDetails{TxRecord: wtxmgr.TxRecord{MsgTx: *msg}, Block: *tip}
			require.False(t, IsMinedREAP(details, test.net))
			recordRollbackTx(t, w, msg, tip)
			disconnectWalletTip(t, w, tip)
			require.NoError(t, walletdb.View(w.db, func(tx walletdb.ReadTx) error {
				h := msg.TxHash()
				d, err := w.TxStore.UniqueTxDetails(tx.ReadBucket(wtxmgrNamespaceKey), &h, nil)
				require.NotNil(t, d)
				return err
			}))
		})
	}
}
