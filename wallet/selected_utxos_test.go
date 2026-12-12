package wallet

import (
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/btcsuite/btcwallet/wtxmgr"
	"github.com/stretchr/testify/require"
)

func TestSelectedUnspentOutputsPolicy(t *testing.T) {
	w, cleanup := testWalletWithChainParams(t, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	setWalletSyncedTo(t, w, 241)
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	tx := &wire.MsgTx{
		TxIn: []*wire.TxIn{{}},
		TxOut: []*wire.TxOut{
			wire.NewTxOut(10_000, script),
			wire.NewTxOut(20_000, script),
		},
	}
	addUtxoAtHeight(t, w, tx, 239)
	points := []wire.OutPoint{{Hash: tx.TxHash(), Index: 1}, {Hash: tx.TxHash()}}
	p := OutputSelectionPolicy{RequiredConfirmations: 3}
	selected, err := w.SelectedUnspentOutputs(p, points, nil)
	require.NoError(t, err)
	require.Len(t, selected, 2)
	require.EqualValues(t, 20_000, selected[0].Output.Value)
	require.EqualValues(t, 10_000, selected[1].Output.Value)
	for _, bad := range []OutputSelectionPolicy{{Account: 1}, {RequiredConfirmations: 4}} {
		_, err := w.SelectedUnspentOutputs(bad, points, nil)
		require.ErrorIs(t, err, wtxmgr.ErrUnknownOutput)
	}

	lease := wtxmgr.LockID{1}
	_, err = w.LeaseOutput(lease, points[0], time.Minute)
	require.NoError(t, err)
	// A batch must match in full. One reserved input and one free input
	// are neither an unleased selection nor wholly owned by the lease.
	_, err = w.SelectedUnspentOutputs(p, points, nil)
	require.ErrorIs(t, err, wtxmgr.ErrOutputAlreadyLocked)
	_, err = w.SelectedUnspentOutputs(p, points, &lease)
	require.ErrorIs(t, err, ErrLeaseExpired)
	free, err := w.UnspentOutputs(p)
	require.NoError(t, err)
	require.Len(t, free, 1)
	require.Equal(t, points[1], free[0].OutPoint)

	// A lease does not extend the expiry deadline.
	setWalletSyncedTo(t, w, 382)
	_, err = w.SelectedUnspentOutputs(p, points[:1], &lease)
	require.ErrorIs(t, err, wtxmgr.ErrUnknownOutput)
	p.IncludeExpired = true
	_, err = w.SelectedUnspentOutputs(p, points[:1], &lease)
	require.NoError(t, err)
}

// Compare the former full-wallet read (even without building its string index)
// with the selected read, for a single target among 1,000 distinct transactions.
func BenchmarkSelectedUnspentOutput(b *testing.B) {
	w, cleanup := testWalletWithChainParams(b, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	setWalletSyncedTo(b, w, 200)
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(b, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(b, err)
	var target wire.OutPoint
	err = walletdb.Update(w.db, func(dbtx walletdb.ReadWriteTx) error {
		ns := dbtx.ReadWriteBucket(wtxmgrNamespaceKey)
		for i := int32(0); i < 1_000; i++ {
			tx := &wire.MsgTx{
				TxIn:  []*wire.TxIn{{PreviousOutPoint: wire.OutPoint{Index: uint32(i)}}},
				TxOut: []*wire.TxOut{wire.NewTxOut(20_000, script)},
			}
			rec, err := wtxmgr.NewTxRecordFromMsgTx(tx, time.Unix(1234, 0))
			if err != nil {
				return err
			}
			block := makeTestBlockMeta(100 + i/10)
			if err := w.TxStore.InsertTx(ns, rec, block); err != nil {
				return err
			}
			if err := w.TxStore.AddCredit(ns, rec, block, 0, false); err != nil {
				return err
			}
			target.Hash = rec.Hash
		}
		return nil
	})
	require.NoError(b, err)
	policy := OutputSelectionPolicy{}
	b.Run("list-all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			outputs, err := w.UnspentOutputs(policy)
			if err != nil || len(outputs) != 1_000 {
				b.Fatalf("list: %v, count %d", err, len(outputs))
			}
		}
	})
	b.Run("lookup-one", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			outputs, err := w.SelectedUnspentOutputs(policy, []wire.OutPoint{target}, nil)
			if err != nil || len(outputs) != 1 || outputs[0].OutPoint != target {
				b.Fatalf("lookup: %v, count %d", err, len(outputs))
			}
		}
	})
}
