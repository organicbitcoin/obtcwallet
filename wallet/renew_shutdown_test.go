// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/stretchr/testify/require"
)

func TestRenewalWalletRestart(t *testing.T) {
	w, cleanup := testWalletWithChainParams(t, &chaincfg.ObtcRegTestParams)
	defer cleanup()
	stop := func() {
		w.Stop()
		w.WaitForShutdown()
	}
	defer stop()
	cfg := DefaultAutoRenewRuntimeConfig()
	cfg.Policy.Enabled = true
	cfg.Amount = 10_000
	cfg.Interval = time.Hour
	require.NoError(t, w.ConfigureAutoRenew(cfg))
	timeout := make(chan time.Time, 1)
	require.NoError(t, w.Unlock([]byte("world"), timeout))
	require.False(t, w.Locked())
	stop()
	require.True(t, w.Manager.IsLocked())
	timeout <- time.Now()

	// Reconfiguration is allowed while stopped, but must not start a worker.
	running := func() bool {
		w.autoRenewMu.Lock()
		defer w.autoRenewMu.Unlock()
		return w.autoRenewLoopRunning
	}
	require.NoError(t, w.ConfigureAutoRenew(cfg))
	require.False(t, running())
	w.Start()
	require.True(t, running())
	require.True(t, w.Locked())

	// Explicit indefinite unlocks retain their existing reconnect semantics.
	require.NoError(t, w.Unlock([]byte("world"), nil))
	stop()
	w.Start()
	require.False(t, w.Locked())
	w.Lock()
	require.True(t, w.Locked())
}

func TestStoppedWalletRequests(t *testing.T) {
	closed := make(chan struct{})
	close(closed)
	w := &Wallet{quit: closed}
	done := make(chan []error, 1)
	go func() {
		w.Lock()
		_, heldErr := w.holdUnlock()
		_, createErr := w.CreateSimpleTx(nil, 0, nil, 1, 1000, nil, true)
		done <- []error{
			heldErr, createErr, w.Unlock(nil, nil),
			w.ChangePrivatePassphrase(nil, nil),
			w.ChangePublicPassphrase(nil, nil),
			w.ChangePassphrases(nil, nil, nil, nil),
		}
	}()
	select {
	case errs := <-done:
		for _, err := range errs {
			require.ErrorIs(t, err, ErrWalletShuttingDown)
		}
		require.True(t, w.Locked())
	case <-time.After(time.Second):
		t.Fatal("stopped wallet blocks requests")
	}
}
