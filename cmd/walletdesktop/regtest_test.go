package main

import (
	"os"
	"testing"
	"time"

	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/stretchr/testify/require"
)

// Set OBTC_DESKTOP_NODE to a locally built obtcd binary for this integration
// test. It starts only isolated, throwaway OBTC regtest nodes.
func startRegtest(t *testing.T) *service {
	t.Helper()
	exe := os.Getenv("OBTC_DESKTOP_NODE")
	if exe == "" {
		t.Skip("set OBTC_DESKTOP_NODE to run the bundled node test")
	}
	s := service{root: t.TempDir(), executable: exe}
	t.Cleanup(func() { require.NoError(t, s.close()) })
	_, err := s.handle(request{Action: "demo"})
	require.NoError(t, err)
	require.True(t, s.active.demo())
	return &s
}

func syncedAt(t *testing.T, a *session, height int32) *snapshot {
	t.Helper()
	var state *snapshot
	for until := time.Now().Add(45 * time.Second); time.Now().Before(until); {
		var err error
		state, err = a.snapshot()
		require.NoError(t, err)
		if state.Network.Ready && state.Network.Height == height {
			return state
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("wallet did not sync to %d: %+v", height, state.Network)
	return nil
}

func TestDesktopRegtest(t *testing.T) {
	s := startRegtest(t)
	a := s.active
	dir := a.root
	_, err := a.wallet.OfflineReceiveAddress(0, waddrmgr.KeyScopeBIP0084, true)
	require.Error(t, err)

	mine := func() {
		t.Helper()
		_, err := s.handle(request{Action: "mine"})
		require.NoError(t, err)
	}

	state := syncedAt(t, a, 133)
	require.Len(t, state.Coins, 3)
	require.Len(t, state.Transactions, 3)
	require.Equal(t, "near_expiry", state.Coins[0].Risk)
	require.Equal(t, int64(15000000000), state.Available)
	require.True(t, a.wallet.Locked())

	addr, err := a.receive(true)
	require.NoError(t, err)
	_, err = a.sign(request{Address: addr, Amount: state.Available})
	require.EqualError(t, err, "insufficient")
	require.True(t, a.wallet.Locked())
	send := request{Action: "sign", Address: addr, Amount: 123456789}
	p, err := a.sign(send)
	require.NoError(t, err)
	require.True(t, p.Own)
	require.True(t, a.wallet.Locked())
	require.Equal(t, send.Amount, p.Amount)
	require.Positive(t, p.Fee)
	before, err := a.snapshot()
	require.NoError(t, err)
	require.Equal(t, state.Available, before.Available)
	require.Len(t, before.Transactions, 3)
	_, err = a.broadcast("wrong-ticket")
	require.EqualError(t, err, "stale")
	_, err = a.broadcast(p.Ticket)
	require.EqualError(t, err, "stale")

	p, err = a.sign(send)
	require.NoError(t, err)
	mine()
	syncedAt(t, a, 134)
	_, err = a.broadcast(p.Ticket)
	require.EqualError(t, err, "stale")

	p, err = a.sign(send)
	require.NoError(t, err)
	txid, err := a.broadcast(p.Ticket)
	require.NoError(t, err)
	require.Equal(t, p.ID, txid)
	_, err = a.broadcast(p.Ticket)
	require.EqualError(t, err, "stale")
	mempool, err := a.snapshot()
	require.NoError(t, err)
	require.Equal(t, p.Amount+p.Change, mempool.Unconfirmed)
	require.Equal(t, int32(-1), mempool.Transactions[0].Height)
	mine()
	confirmed := syncedAt(t, a, 135)
	require.Equal(t, state.Available-p.Fee, confirmed.Available)
	require.Equal(t, "self", confirmed.Transactions[0].Kind)
	require.Equal(t, addr, confirmed.Transactions[0].Address)

	// A renewal spends only the checked inputs, back to a wallet address.
	x, y := confirmed.Coins[0], confirmed.Coins[1]
	renew, err := a.sign(request{Outpoints: []string{x.ID, y.ID}})
	require.NoError(t, err)
	require.True(t, renew.Own && renew.Renewal)
	require.True(t, a.wallet.Locked())
	require.Equal(t, []string{x.ID, y.ID}, renew.Inputs)
	require.Equal(t, x.Amount+y.Amount, renew.Amount+renew.Fee)
	_, err = a.broadcast(renew.Ticket)
	require.NoError(t, err)
	mine()
	after := syncedAt(t, a, 136)
	require.Equal(t, confirmed.Available-renew.Fee, after.Available)
	require.Equal(t, "renew", after.Transactions[0].Kind)
	replacement := after.Coins[len(after.Coins)-1]
	require.Equal(t, renew.Amount, replacement.Amount)
	require.Greater(t, replacement.Expiry, y.Expiry)
	require.NoError(t, s.close())
	require.NoDirExists(t, dir)
	require.NoDirExists(t, s.walletsDir())
}

// The block before expiry is already too late for a new renewal. At
// expiry the wallet must show the REAP net loss, without reporting the
// refund to the same script as a fee or a new incoming payment.
func TestDesktopExpiryBoundary(t *testing.T) {
	s := startRegtest(t)
	a := s.active
	initial := syncedAt(t, a, 133)
	first := initial.Coins[0]
	const unit = int64(100_000_000)
	require.Equal(t, int32(145), first.Expiry)
	require.Equal(t, int32(144), first.Latest)
	require.Equal(t, 35*unit, first.Projected)
	_, err := a.node.client.Generate(10)
	require.NoError(t, err)
	last := syncedAt(t, a, first.Latest-1)
	require.True(t, last.Coins[0].Eligible)
	require.Equal(t, initial.Available, last.Available)
	renew := request{Outpoints: []string{first.ID}}
	p, err := a.sign(renew)
	require.NoError(t, err)

	_, err = s.handle(request{Action: "mine"})
	require.NoError(t, err)
	late := syncedAt(t, a, first.Latest)
	require.False(t, late.Coins[0].Eligible)
	require.Equal(t, "too_late_next_block", late.Coins[0].Risk)
	require.Equal(t, 100*unit, late.Available)
	_, err = a.broadcast(p.Ticket)
	require.EqualError(t, err, "stale")
	_, err = a.sign(renew)
	require.EqualError(t, err, "selection")

	_, err = s.handle(request{Action: "mine"})
	require.NoError(t, err)
	reaped := syncedAt(t, a, first.Expiry)
	require.Equal(t, "reap", reaped.Transactions[0].Kind)
	require.Equal(t, -15*unit, reaped.Transactions[0].Amount)
	require.Zero(t, reaped.Transactions[0].Fee)
	require.Equal(t, 85*unit, reaped.Available)
	require.Len(t, reaped.Coins, 3)
	require.Equal(t, first.Projected, reaped.Coins[2].Amount)
	require.Equal(t, first.Expiry, reaped.Coins[2].Height)
}
