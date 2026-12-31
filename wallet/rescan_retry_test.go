// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/chain"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/wtxmgr"
	"github.com/stretchr/testify/require"
)

type retryRescanClient struct {
	mockChainClient
	calls   chan chainhash.Hash
	results chan error
	quit    <-chan struct{}
}

func (c *retryRescanClient) Rescan(h *chainhash.Hash, _ []btcutil.Address,
	_ map[wire.OutPoint]btcutil.Address) error {
	select {
	case c.calls <- *h:
	case <-c.quit:
		return ErrWalletShuttingDown
	}
	select {
	case err := <-c.results:
		return err
	case <-c.quit:
		return ErrWalletShuttingDown
	}
}

func TestWalletRescanRetryAfterRPCFailure(t *testing.T) {
	w, cleanup := testWalletWithChainParams(t, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	client := &retryRescanClient{
		calls:   make(chan chainhash.Hash, 4),
		results: make(chan error, 4),
		quit:    w.quitChan(),
	}
	w.chainClient = client
	w.wg.Add(2)
	go w.rescanBatchHandler()
	go w.rescanRPCHandler()
	defer func() {
		if !w.ShuttingDown() {
			w.Stop()
		}
		w.WaitForShutdown()
		require.NoError(t, w.db.Close())
	}()

	submit := func(id byte) <-chan error {
		return w.SubmitRescan(&RescanJob{
			// Tag the batch so progress can be attributed to the right job.
			Addrs: make([]btcutil.Address, id),
			BlockStamp: waddrmgr.BlockStamp{
				Hash: chainhash.Hash{id}, Height: int32(id),
			},
		})
	}
	expect := func(id byte) {
		t.Helper()
		select {
		case h := <-client.calls:
			require.Equal(t, chainhash.Hash{id}, h)
		case <-time.After(2 * time.Second):
			t.Fatalf("backend never received rescan %d", id)
		}
	}
	result := func(done <-chan error, want error) {
		t.Helper()
		select {
		case err := <-done:
			require.ErrorIs(t, err, want)
		case <-time.After(2 * time.Second):
			t.Fatal("missing rescan RPC result")
		}
	}

	failure := errors.New("backend unavailable")
	// A synchronous error has no accompanying RescanFinished notification.
	first := submit(1)
	expect(1)
	client.results <- failure
	result(first, failure)
	second := submit(2)
	expect(2)

	// A queued request must also be released after failure.
	third := submit(3)
	fourth := submit(4)
	client.results <- failure
	result(second, failure)
	expect(3)
	client.results <- nil
	result(third, nil)
	result(fourth, nil)

	// Successful RPC submission still requires an actual backend notification
	// before promoting another batch.
	finish := func(height int32) {
		t.Helper()
		select {
		case w.rescanNotifications <- &chain.RescanFinished{Height: height}:
		case <-time.After(2 * time.Second):
			t.Fatal("rescan handler stalled")
		}
		select {
		case completed := <-w.rescanFinished:
			require.Equal(t, height, completed.Notification.Height)
		case <-time.After(2 * time.Second):
			t.Fatal("missing successful rescan notification")
		}
	}
	fifth := submit(5)
	finish(3)
	expect(5)

	// A completion notification can reach the handler before a late
	// RPC error. The old error must not retire the next batch.
	sixth := submit(6)
	finish(5)
	client.results <- failure
	result(fifth, failure)
	expect(6)
	client.results <- nil
	result(sixth, nil)

	// Both pending callers must be released even though the previous
	// successful RPC is still waiting for the finish notification.
	seventh := submit(7)
	select {
	case w.rescanNotifications <- &chain.RescanProgress{Height: 6}:
	case <-time.After(2 * time.Second):
		t.Fatal("rescan progress handler stalled")
	}
	select {
	case progress := <-w.rescanProgress:
		require.Len(t, progress.Addresses, 6)
	case <-time.After(2 * time.Second):
		t.Fatal("missing progress for active batch")
	}
	eighth := submit(8)
	w.Stop()
	result(seventh, ErrWalletShuttingDown)
	result(eighth, ErrWalletShuttingDown)
}

func TestRescanBatchMergeOutpoints(t *testing.T) {
	first := wire.OutPoint{Index: 1}
	second := wire.OutPoint{Index: 2}
	for _, ops := range []map[wire.OutPoint]btcutil.Address{
		nil, {first: nil},
	} {
		job := &RescanJob{OutPoints: ops}
		w := &Wallet{rescanAddJob: make(chan *RescanJob, 2)}
		result1 := w.SubmitRescan(job)
		result2 := w.SubmitRescan(job)
		batch := (<-w.rescanAddJob).batch()
		retry := (<-w.rescanAddJob).batch()
		require.NotEqual(t, result1, result2)
		require.Nil(t, job.err)
		batch.merge(&RescanJob{OutPoints: map[wire.OutPoint]btcutil.Address{second: nil}})
		require.Contains(t, batch.outpoints, second)
		require.NotContains(t, ops, second)
		require.NotContains(t, retry.outpoints, second)
		if ops != nil {
			require.Contains(t, batch.outpoints, first)
		}
	}
}

func TestRescanCreditWithoutAddress(t *testing.T) {
	// A wallet credit can parse as a script without yielding an address.
	// Reject the whole request before submitting a partial watch set.
	quit := make(chan struct{})
	close(quit)
	w := &Wallet{chainParams: &chaincfg.ObtcRegTestParams, quit: quit}
	start := &waddrmgr.BlockStamp{}
	good := wtxmgr.Credit{PkScript: append([]byte{txscript.OP_0, txscript.OP_DATA_20}, make([]byte, 20)...)}
	require.ErrorIs(t, w.rescanWithTarget(nil, []wtxmgr.Credit{good}, start), ErrWalletShuttingDown)
	for _, tc := range []struct {
		name   string
		script []byte
	}{
		{"empty", nil},
		{"null data", []byte{txscript.OP_RETURN, txscript.OP_0}},
		{"nonstandard", []byte{txscript.OP_TRUE}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := wtxmgr.Credit{OutPoint: wire.OutPoint{Index: 1}, PkScript: tc.script}
			err := w.rescanWithTarget(nil, []wtxmgr.Credit{good, bad}, start)
			require.ErrorContains(t, err, "no address")
			require.ErrorContains(t, err, bad.OutPoint.String())
		})
	}
}
