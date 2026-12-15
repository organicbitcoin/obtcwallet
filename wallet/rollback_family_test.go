// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/stretchr/testify/require"
)

func TestWalletRollbackSameBlockFamily(t *testing.T) {
	w, cleanup := testWalletWithChainParams(t, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	defer func() {
		w.Stop()
		w.WaitForShutdown()
		require.NoError(t, w.db.Close())
	}()
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	spend := func(source chainhash.Hash, amount int64) *wire.MsgTx {
		tx := wire.NewMsgTx(2)
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: source}, nil, nil))
		tx.AddTxOut(wire.NewTxOut(amount, script))
		return tx
	}
	tip := makeTestBlockMeta(242)
	setWalletSyncedTo(t, w, tip.Height)
	funding := spend(chainhash.Hash{1}, 100000)
	parent := spend(funding.TxHash(), 95000)
	child := spend(parent.TxHash(), 90000)
	pending := spend(child.TxHash(), 85000)
	recordRollbackTx(t, w, funding, makeTestBlockMeta(tip.Height-1))
	recordRollbackTx(t, w, parent, tip)
	recordRollbackTx(t, w, child, tip)
	recordRollbackTx(t, w, pending, nil)
	check := func(expected ...chainhash.Hash) {
		t.Helper()
		require.NoError(t, walletdb.View(w.db, func(tx walletdb.ReadTx) error {
			ns := tx.ReadBucket(wtxmgrNamespaceKey)
			unmined, err := w.TxStore.UnminedTxs(ns)
			if err != nil {
				return err
			}
			require.Len(t, unmined, len(expected))
			for i, tx := range unmined {
				require.Equal(t, expected[i], tx.TxHash())
			}
			outputs, err := w.TxStore.UnspentOutputs(ns)
			if err != nil {
				return err
			}
			require.Len(t, outputs, 1)
			require.Equal(t, wire.OutPoint{Hash: pending.TxHash()}, outputs[0].OutPoint)
			require.EqualValues(t, 85000, outputs[0].Amount)
			return nil
		}))
	}
	check(pending.TxHash())
	disconnectWalletTip(t, w, tip)
	check(parent.TxHash(), child.TxHash(), pending.TxHash())
	tip.Hash[31] = 7
	setWalletSyncedTo(t, w, tip.Height)
	recordRollbackTx(t, w, parent, tip)
	check(child.TxHash(), pending.TxHash())
	recordRollbackTx(t, w, child, tip)
	check(pending.TxHash())
}
