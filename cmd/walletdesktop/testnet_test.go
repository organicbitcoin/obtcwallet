package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/stretchr/testify/require"
)

// Drive the production testnet path against an isolated loopback P2P peer.
// The two nodes have independent chain databases. No public seeds are queried.
func TestDesktopTestnetPeer(t *testing.T) {
	exe := os.Getenv("OBTC_DESKTOP_NODE")
	if exe == "" {
		t.Skip("set OBTC_DESKTOP_NODE to test isolated testnet P2P")
	}

	seed := make([]byte, 32)
	_, _ = rand.Read(seed)
	pass := rand.Text()
	s := service{root: t.TempDir(), executable: exe}
	t.Cleanup(func() { require.NoError(t, s.close()) })
	require.NoError(t, s.open(request{
		Action: "create", Seed: hex.EncodeToString(seed), Passphrase: pass,
	}))
	receive, err := s.active.receive(false)
	require.NoError(t, err)

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	peer := listener.Addr().String()
	require.NoError(t, listener.Close())
	params := &chaincfg.ObtcTestNetParams
	source, err := launchNode(exe, t.TempDir(), params, []string{
		"--listen=" + peer, "--miningaddr=" + receive,
	})
	require.NoError(t, err)
	t.Cleanup(source.stop)
	// Exercise the live testnet transaction rules after replay protection
	// activates, while all original rewards are still unexpired.
	const start = 133
	_, err = source.client.Generate(start)
	require.NoError(t, err)

	require.NoError(t, s.active.connect(exe, peer))
	configs, err := filepath.Glob(filepath.Join(s.root, "node", ".rpc-*"))
	require.NoError(t, err)
	require.Empty(t, configs)
	initial := syncedAt(t, s.active, start)
	require.Equal(t, 1, initial.Network.Peers)
	require.Len(t, initial.Coins, start)
	require.Equal(t, "near_expiry", initial.Coins[0].Risk)
	require.Equal(t, int64(5700*btcutil.SatoshiPerBitcoin), initial.Available)
	require.Equal(t, int64(950*btcutil.SatoshiPerBitcoin), initial.Immature)
	_, err = s.handle(request{Action: "mine"})
	require.EqualError(t, err, "notReady")
	_, err = s.active.sign(request{Passphrase: pass, Outpoints: []string{initial.Coins[start-1].ID}})
	require.EqualError(t, err, "selection")

	// Pay a different testnet address and check the exact net cost.
	var hash [20]byte
	_, _ = rand.Read(hash[:])
	other, err := btcutil.NewAddressWitnessPubKeyHash(hash[:], params)
	require.NoError(t, err)
	payment := request{Action: "sign", Amount: 87654321, Address: other.EncodeAddress()}
	_, err = s.active.sign(payment)
	require.EqualError(t, err, "wrongPassword")
	require.True(t, s.active.wallet.Locked())
	payment.Passphrase = pass
	beforeBalance := initial.Available + initial.Immature
	p, err := s.active.sign(payment)
	require.NoError(t, err)
	require.False(t, p.Own)
	require.True(t, s.active.wallet.Locked())
	id, err := s.active.broadcast(p.Ticket)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		pool, err := source.client.GetRawMempool()
		return err == nil && len(pool) == 1 && pool[0].String() == id
	}, 30*time.Second, 200*time.Millisecond)
	blocks, err := source.client.Generate(1)
	require.NoError(t, err)
	after := syncedAt(t, s.active, start+1)
	// This fixture mines to the same wallet, so the new (immature)
	// reward includes the fee paid by our outgoing transaction.
	block, err := source.client.GetBlock(blocks[0])
	require.NoError(t, err)
	reward := block.Transactions[0].TxOut[0].Value
	require.Equal(t, 50*btcutil.SatoshiPerBitcoin+p.Fee, reward)
	require.Equal(t, beforeBalance+reward-p.Amount-p.Fee, after.Available+after.Immature)
	require.True(t, hasPayment(after, id, -(p.Amount+p.Fee)))

	s.active.disconnect()
	require.False(t, s.active.status().Ready)
	_, err = s.active.sign(payment)
	require.EqualError(t, err, "notReady")
	require.NoError(t, s.active.connect(exe, peer))
	require.Equal(t, after.Available, syncedAt(t, s.active, start+1).Available)

	// A restore with a new passphrase must discover the same receiving
	// addresses, spent outputs and change across the full chain.
	require.NoError(t, s.close())
	s.root = t.TempDir()
	require.NoError(t, s.open(request{
		Action: "restore", Seed: hex.EncodeToString(seed), Passphrase: rand.Text(),
	}))
	require.NoError(t, s.active.connect(exe, peer))
	restored := syncedAt(t, s.active, start+1)
	require.Equal(t, after.Available, restored.Available)
	require.Equal(t, after.Immature, restored.Immature)
	require.True(t, hasPayment(restored, id, -(p.Amount+p.Fee)))

	// Cross the history page boundary and process expiry on the P2P path.
	_, err = source.client.Generate(76)
	require.NoError(t, err)
	later := syncedAt(t, s.active, start+77)
	require.True(t, later.Truncated)
	require.Len(t, later.Transactions, 200)
	require.EqualValues(t, start+77, later.Transactions[0].Height)
	require.True(t, hasPayment(later, id, -(p.Amount+p.Fee)))
	var reaps int
	for _, row := range later.Transactions {
		if row.Kind == "reap" {
			reaps++
			require.Negative(t, row.Amount)
			require.Zero(t, row.Fee)
		}
	}
	require.Positive(t, reaps)
}

func hasPayment(s *snapshot, id string, net int64) bool {
	for _, tx := range s.Transactions {
		if tx.ID == id && tx.Kind == "send" && tx.Amount == net && tx.Height > 0 {
			return true
		}
	}
	return false
}
