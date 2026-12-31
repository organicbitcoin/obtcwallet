// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package legacyrpc

import (
	"bytes"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcjson"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/mining/reap"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/wallet"
	"github.com/btcsuite/btcwallet/walletdb"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb"
	"github.com/btcsuite/btcwallet/wtxmgr"
	"github.com/stretchr/testify/require"
)

func TestREAPHistory(t *testing.T) {
	net := &chaincfg.ObtcRegTestParams
	loader := wallet.NewLoader(net, t.TempDir(), true, time.Second, 0)
	w, err := loader.CreateNewWatchingOnlyWallet([]byte("public"), time.Unix(1, 0))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, loader.UnloadWallet()) })

	addr, err := btcutil.NewAddressWitnessPubKeyHash(make([]byte, 20), net)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	other := append([]byte(nil), script...)
	other[len(other)-1] ^= 1

	// Record only wallet credits. The store derives debits and spentness.
	store := func(t *testing.T, msg *wire.MsgTx, h int32, internal bool) {
		t.Helper()
		rec, err := wtxmgr.NewTxRecordFromMsgTx(msg, time.Unix(1, 0))
		require.NoError(t, err)
		block := &wtxmgr.BlockMeta{
			Block: wtxmgr.Block{Height: h, Hash: chainhash.Hash{byte(h), byte(h >> 8)}},
			Time:  time.Unix(int64(h), 0),
		}
		require.NoError(t, walletdb.Update(w.Database(), func(tx walletdb.ReadWriteTx) error {
			ns := tx.ReadWriteBucket([]byte("wtxmgr"))
			if err := w.TxStore.InsertTx(ns, rec, block); err != nil {
				return err
			}
			for i, out := range msg.TxOut {
				if bytes.Equal(out.PkScript, script) {
					if err := w.TxStore.AddCredit(ns, rec, block, uint32(i), internal); err != nil {
						return err
					}
				}
			}
			return nil
		}))
	}
	for i, tc := range []struct {
		name                               string
		amount, extra, refund              int64
		mixed, internal, spent, creditOnly bool
	}{
		{name: "shared batch", amount: 100000, refund: 70000, mixed: true},
		{name: "spent internal refund", amount: 100000, refund: 70000, mixed: true, internal: true, spent: true},
		{name: "two inputs share a refund", amount: 100000, extra: 200000, refund: 210000, mixed: true},
		{name: "all inputs owned", amount: 1028, refund: 720},
		{name: "no refund", amount: 719},
		{name: "only foreign refund", amount: 719, mixed: true},
		{name: "refund with missing input history", amount: 100000, refund: 70000, mixed: true, creditOnly: true, spent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Disjoint block ranges let all cases share the watch-only wallet.
			height := int32(242 + i*150)
			created := height - 144
			funding := wire.NewMsgTx(2)
			funding.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: uint32(i + 1)}, nil, nil))
			if tc.mixed {
				funding.AddTxOut(wire.NewTxOut(900000, other))
			}
			funding.AddTxOut(wire.NewTxOut(tc.amount, script))
			if tc.extra != 0 {
				funding.AddTxOut(wire.NewTxOut(tc.extra, script))
			}
			if !tc.creditOnly {
				store(t, funding, created, tc.internal)
			}
			view := blockchain.NewUtxoViewpoint()
			var inputs []wire.OutPoint
			for i, out := range funding.TxOut {
				op := wire.OutPoint{Hash: funding.TxHash(), Index: uint32(i)}
				inputs = append(inputs, op)
				view.Entries()[op] = blockchain.NewUtxoEntry(out, created, false)
			}
			tx, err := reap.BuildBlueprint(
				reap.REAPPlan{Height: height, Inputs: inputs}, view,
				reap.DefaultREAPParamsForNet(net, reap.SortModeStrict),
			)
			require.NoError(t, err)
			store(t, tx, height, tc.internal)
			var refundIndex uint32
			if tc.refund > 0 {
				found := false
				for i, out := range tx.TxOut {
					if bytes.Equal(out.PkScript, script) {
						refundIndex = uint32(i)
						found = true
					}
				}
				require.True(t, found)
			}
			if tc.spent {
				child := wire.NewMsgTx(2)
				child.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: tx.TxHash(), Index: refundIndex}, nil, nil))
				child.AddTxOut(wire.NewTxOut(tc.refund-1000, other))
				store(t, child, height+1, false)
			}

			// Compare both RPC representations without depending on row order.
			var want []btcjson.GetTransactionDetailsResult
			if !tc.creditOnly {
				want = append(want, btcjson.GetTransactionDetailsResult{
					Category: "send",
					Amount:   btcutil.Amount(-tc.amount - tc.extra).ToBTC(),
					Vout:     uint32(len(tx.TxOut) - 1),
				})
			}
			if tc.refund > 0 {
				want = append(want, btcjson.GetTransactionDetailsResult{
					Category: "receive",
					Amount:   btcutil.Amount(tc.refund).ToBTC(),
					Address:  addr.EncodeAddress(), Vout: refundIndex,
				})
			}
			history, err := w.ListSinceBlock(height, height, height+1)
			require.NoError(t, err)
			var rows []btcjson.GetTransactionDetailsResult
			for _, r := range history {
				require.Equal(t, tx.TxHash().String(), r.TxID)
				rows = append(rows, btcjson.GetTransactionDetailsResult{
					Category: r.Category, Address: r.Address, Vout: r.Vout,
					Amount: r.Amount, Fee: r.Fee,
				})
			}
			require.ElementsMatch(t, want, rows)
			result, err := getTransaction(&btcjson.GetTransactionCmd{Txid: tx.TxHash().String()}, w)
			require.NoError(t, err)
			got := result.(btcjson.GetTransactionResult)
			require.Equal(t, btcutil.Amount(tc.refund).ToBTC(), got.Amount)
			require.Zero(t, got.Fee)
			require.ElementsMatch(t, want, got.Details)
		})
	}
}
