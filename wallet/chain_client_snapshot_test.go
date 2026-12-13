// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/stretchr/testify/require"
)

func TestSynchronizingToNetworkDuringStop(t *testing.T) {
	w := &Wallet{quit: make(chan struct{}), chainClient: &mockChainClient{}}
	require.True(t, w.SynchronizingToNetwork())
	start, done := make(chan struct{}), make(chan struct{})
	go func() {
		<-start
		w.Stop()
		close(done)
	}()
	close(start)
	_ = w.SynchronizingToNetwork()
	<-done
	require.False(t, w.SynchronizingToNetwork())
}

func TestDisconnectedChainOperations(t *testing.T) {
	params := &chaincfg.ObtcRegTestParams
	w, cleanup := testWalletWithChainParams(t, params)
	defer cleanup()
	defer func() { w.Stop(); w.WaitForShutdown() }()
	scope := waddrmgr.KeyScopeBIP0084
	address, err := w.CurrentAddress(0, scope)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(address)
	require.NoError(t, err)
	tx := &wire.MsgTx{TxIn: []*wire.TxIn{{}}, TxOut: []*wire.TxOut{wire.NewTxOut(100000, script)}}
	addUtxo(t, w, tx)

	w.chainClientLock.Lock()
	backend := w.chainClient
	w.chainClient = nil
	w.chainClientLock.Unlock()
	const inactive = "blockchain RPC is inactive"
	_, _, _, err = w.FetchOutpointInfo(&wire.OutPoint{Hash: tx.TxHash()})
	require.ErrorContains(t, err, inactive)
	_, _, _, err = w.FetchOutpointInfo(&wire.OutPoint{})
	require.ErrorIs(t, err, ErrNotMine)
	_, err = w.GetTransactions(NewBlockIdentifierFromHeight(0), nil, "", nil)
	require.NoError(t, err)
	private, err := btcec.NewPrivateKey()
	require.NoError(t, err)
	wif, err := btcutil.NewWIF(private, params, true)
	require.NoError(t, err)
	err = w.ImportPublicKey(private.PubKey(), waddrmgr.WitnessPubKey)
	require.ErrorContains(t, err, inactive)
	_, err = w.ImportTaprootScript(waddrmgr.KeyScopeBIP0086, &waddrmgr.Tapscript{}, &waddrmgr.BlockStamp{}, 1, false)
	require.ErrorContains(t, err, inactive)
	_, err = w.ImportPrivateKey(scope, wif, &waddrmgr.BlockStamp{}, false)
	require.ErrorContains(t, err, inactive)

	// A disconnected attempt must not leave the key already imported.
	w.chainClientLock.Lock()
	w.chainClient = backend
	w.chainClientLock.Unlock()
	require.NoError(t, w.ImportPublicKey(private.PubKey(), waddrmgr.WitnessPubKey))
}
