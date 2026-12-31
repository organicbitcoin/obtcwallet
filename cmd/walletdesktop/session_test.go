package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/wallet"
	"github.com/btcsuite/btcwallet/wallet/txauthor"
	"github.com/stretchr/testify/require"
)

func TestTestnetLifecycle(t *testing.T) {
	s := service{root: t.TempDir()}
	t.Cleanup(func() { require.NoError(t, s.close()) })
	seed := strings.Repeat("1234abcd", 8)
	pass := "  only for a test   "
	_, err := s.handle(request{Action: "open", Passphrase: pass})
	require.EqualError(t, err, "missingWallet")
	_, err = s.handle(request{Action: "create", Passphrase: pass, Seed: seed})
	require.NoError(t, err)

	a := s.active
	require.False(t, a.demo())
	require.True(t, a.wallet.Locked())
	state, err := a.snapshot()
	require.NoError(t, err)
	require.False(t, state.Network.Ready)
	require.False(t, state.Network.Running)
	require.Empty(t, state.Transactions)
	require.Empty(t, state.Coins)
	require.Nil(t, a.node)
	_, err = s.handle(request{Action: "mine"})
	require.EqualError(t, err, "notReady")
	_, err = a.sign(request{Passphrase: pass})
	require.EqualError(t, err, "notReady")
	require.True(t, a.wallet.Locked())

	first, err := a.receive(false)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(first, "obtct1"))
	again, err := a.receive(false)
	require.NoError(t, err)
	require.Equal(t, first, again)
	second, err := a.receive(true)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	testPayments(t, a, first)
	testReviewOutputs(t, a, first)

	require.NoError(t, s.close())
	path := filepath.Join(s.walletDir(1), wallet.WalletDBName)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Zero(t, info.Mode().Perm()&0077)
	_, err = s.handle(request{Action: "restore", Passphrase: pass, Seed: seed})
	require.EqualError(t, err, "exists")
	_, err = s.handle(request{Action: "open", Passphrase: strings.TrimSpace(pass)})
	require.EqualError(t, err, "wrongPassword")
	require.Nil(t, s.active)

	_, err = s.handle(request{Action: "open", Passphrase: pass})
	require.NoError(t, err)
	reopened, err := s.active.receive(false)
	require.NoError(t, err)
	require.Equal(t, second, reopened)
	require.NoError(t, s.close())

	// Restore beside the original, without opening it or knowing its password.
	_, err = s.handle(request{Action: "restore", Wallet: 2, Seed: strings.Repeat("1234ABCD ", 8), Passphrase: "another test only"})
	require.NoError(t, err)
	recovered, err := s.active.receive(false)
	require.NoError(t, err)
	require.Equal(t, first, recovered)
	genesis := chaincfg.ObtcTestNetParams.GenesisBlock.Header.Timestamp
	require.False(t, s.active.wallet.Manager.Birthday().After(genesis))
	require.EqualValues(t, 2, s.active.id)
	require.NoError(t, s.close())
	saved, err := s.welcome()
	require.NoError(t, err)
	require.Equal(t, []uint32{1, 2}, saved.Wallets)
	_, err = s.handle(request{Action: "open", Wallet: 1, Passphrase: pass})
	require.NoError(t, err)
	original, err := s.active.receive(false)
	require.NoError(t, err)
	require.Equal(t, second, original)
}

func testPayments(t *testing.T, a *session, own string) {
	t.Helper()
	pay := func(address string, amount int64) error {
		out, err := a.payment(request{Address: address, Amount: amount})
		if err == nil {
			require.Equal(t, amount, out.Value)
		}
		return err
	}
	require.NoError(t, pay(own, 123456789))
	require.NoError(t, pay(own, btcutil.MaxSatoshi))
	for _, n := range []int64{0, -1, btcutil.MaxSatoshi + 1} {
		require.EqualError(t, pay(own, n), "amount")
	}
	require.EqualError(t, pay(own, 1), "dust")
	require.EqualError(t, pay("obtc:"+own, 100000), "address")
	for _, net := range []*chaincfg.Params{
		&chaincfg.MainNetParams, &chaincfg.ObtcRegTestParams,
		&chaincfg.ObtcMainNetParams, &chaincfg.TestNet3Params,
	} {
		address, err := btcutil.NewAddressWitnessPubKeyHash(make([]byte, 20), net)
		require.NoError(t, err)
		require.EqualError(t, pay(address.EncodeAddress(), 100000), "address")
	}
}

func testReviewOutputs(t *testing.T, a *session, own string) {
	t.Helper()
	other, err := btcutil.NewAddressWitnessPubKeyHash(make([]byte, 20), a.wallet.ChainParams())
	require.NoError(t, err)
	payment := request{Address: other.EncodeAddress(), Amount: 50000}
	dest, err := a.payment(payment)
	require.NoError(t, err)
	change, err := a.payment(request{Address: own, Amount: 30000})
	require.NoError(t, err)
	tx := txauthor.AuthoredTx{Tx: &wire.MsgTx{TxOut: []*wire.TxOut{dest}}, ChangeIndex: -1}
	r, err := a.reviewOutputs(&tx, payment)
	require.NoError(t, err)
	require.Equal(t, payment.Address, r.Address)
	require.False(t, r.Own)
	require.Zero(t, r.Change)

	tx.Tx.TxOut = []*wire.TxOut{change, dest}
	tx.ChangeIndex = 0
	r, err = a.reviewOutputs(&tx, payment)
	require.NoError(t, err)
	require.Equal(t, change.Value, r.Change)
	// A mismatched amount, unexpected recipient, foreign change or
	// additional output must never reach the broadcast dialog.
	_, err = a.reviewOutputs(&tx, request{Address: payment.Address, Amount: payment.Amount + 1})
	require.EqualError(t, err, "signFailed")
	_, err = a.reviewOutputs(&tx, request{Address: own, Amount: payment.Amount})
	require.EqualError(t, err, "signFailed")
	tx.Tx.TxOut = []*wire.TxOut{dest, dest}
	_, err = a.reviewOutputs(&tx, payment)
	require.EqualError(t, err, "signFailed")
	tx.Tx.TxOut = []*wire.TxOut{change, dest, dest}
	_, err = a.reviewOutputs(&tx, payment)
	require.EqualError(t, err, "signFailed")
	tx.Tx.TxOut = []*wire.TxOut{dest}
	_, err = a.reviewOutputs(&tx, request{Outpoints: []string{"selected"}})
	require.EqualError(t, err, "signFailed")
}

func TestProtocolRejectsMalformedRequests(t *testing.T) {
	s := service{root: t.TempDir()}
	var lines bytes.Buffer
	s.serve(strings.NewReader(strings.Join([]string{
		`{"action":"welcome"}`,
		`{"action":"sign","amount":1.2}`,
		`{"action":"open","password":"not-a-real-password"}`,
		`{"action":"demo"}{"action":"demo"}`,
		`{"action":"open","unknown":true}`,
		`{"action":"unknown"}`,
		`{"action":"create","seed":"baddata","passphrase":"not-a-real-password"}`,
		`{"action":"restore","seed":"` + strings.Repeat("c", 64) + `","passphrase":"short"}`,
		`{"action":"state"}`,
		`{"action":"broadcast"}`,
	}, "\n")), &lines)
	require.NotContains(t, lines.String(), "not-a-real-password")
	require.NotContains(t, lines.String(), s.root)
	decoder := json.NewDecoder(&lines)
	for _, want := range []string{
		"", "invalidRequest", "invalidRequest", "invalidRequest", "invalidRequest",
		"closed", "seed", "password", "closed", "closed",
	} {
		var got response
		require.NoError(t, decoder.Decode(&got))
		require.Equal(t, want, got.Error)
	}
	require.NoDirExists(t, s.walletsDir())
}

func TestWalletDiscovery(t *testing.T) {
	s := service{root: t.TempDir()}
	for _, name := range []string{"1", "12", "2", "0", "03", "other"} {
		dir := filepath.Join(s.walletsDir(), name)
		require.NoError(t, os.MkdirAll(dir, 0700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, wallet.WalletDBName), nil, 0600))
	}
	// An unfinished setup directory is invisible.
	require.NoError(t, os.MkdirAll(filepath.Join(s.walletDir(3), ".setup-incomplete"), 0700))
	got, err := s.welcome()
	require.NoError(t, err)
	require.Equal(t, []uint32{1, 2, 12}, got.Wallets)

	other := t.TempDir()
	if err := os.Symlink(other, s.walletDir(4)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err = s.handle(request{Action: "restore", Wallet: 4})
	require.EqualError(t, err, "storage")
	require.NoFileExists(t, filepath.Join(other, wallet.WalletDBName))
}

func TestReviewAndInputValidation(t *testing.T) {
	id := strings.Repeat("a", 64) + ":4"
	for _, ids := range [][]string{
		nil, {id, id}, {"bad"}, {strings.ToUpper(id)}, {id + "x"}, {id + ":0"},
		{strings.Repeat("f", 64) + ":-1"}, make([]string, 101),
	} {
		_, err := selected(ids)
		require.EqualError(t, err, "selection")
	}
	points, err := selected([]string{id})
	require.NoError(t, err)
	require.Equal(t, id, points[0].String())

	s := session{pending: &prepared{
		review: review{Ticket: "expired"}, deadline: time.Now().Add(-time.Second),
	}}
	_, err = s.broadcast("expired")
	require.EqualError(t, err, "stale")
	require.Nil(t, s.pending)
}

func TestPeerConfiguration(t *testing.T) {
	for _, peer := range []string{
		"http://localhost:19528", "host:0", "127.0.0.1:0", "--obtcmainnet", "0.0.0.0:80",
		"localhost:19527", "1.2.3.4:19527\n--listen", "[::1%net]:19527",
	} {
		_, err := testnetPeers(peer)
		require.EqualError(t, err, "invalidPeer")
	}
	for _, peer := range []string{"127.0.0.1:19527", "[::1]:19527"} {
		args, err := testnetPeers(peer)
		require.NoError(t, err)
		require.Equal(t, []string{"--connect=" + peer}, args)
	}
}
