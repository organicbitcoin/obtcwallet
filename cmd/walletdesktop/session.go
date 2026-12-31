package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/wallet"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb"
)

type service struct {
	root       string
	executable string
	active     *session
}

type session struct {
	root     string
	id       uint32
	loader   *wallet.Loader
	wallet   *wallet.Wallet
	demoPass []byte
	node     *node
	pending  *prepared
}

func (s *service) walletsDir() string {
	return filepath.Join(s.root, chaincfg.ObtcTestNetParams.Name)
}

// Only numeric IDs cross the pipe. A restore always creates a separate
// database, including when a user has forgotten the original password.
func (s *service) walletDir(id uint32) string {
	return filepath.Join(s.walletsDir(), strconv.FormatUint(uint64(id), 10))
}

type welcome struct {
	Wallets []uint32 `json:"wallets"`
}

func (s *service) welcome() (welcome, error) {
	state := welcome{Wallets: []uint32{}}
	dir := s.walletsDir()
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil || !info.IsDir() {
		return welcome{}, fault("storage")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return welcome{}, fault("storage")
	}
	for _, entry := range entries {
		id, err := strconv.ParseUint(entry.Name(), 10, 32)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != entry.Name() {
			continue
		}
		if !entry.IsDir() {
			return welcome{}, fault("storage")
		}
		file, err := os.Lstat(filepath.Join(dir, entry.Name(), wallet.WalletDBName))
		if os.IsNotExist(err) {
			continue // setup in progress or interrupted
		}
		if err != nil || !file.Mode().IsRegular() {
			return welcome{}, fault("storage")
		}
		state.Wallets = append(state.Wallets, uint32(id))
	}
	slices.Sort(state.Wallets)
	return state, nil
}

func (s *service) open(r request) error {
	if r.Action == "demo" {
		return s.startDemo()
	}

	state, err := s.welcome()
	if err != nil {
		return err
	}
	if r.Wallet == 0 {
		r.Wallet = 1
	}
	exists := slices.Contains(state.Wallets, r.Wallet)
	if r.Action == "open" && !exists {
		return fault("missingWallet")
	}
	if r.Action != "open" && exists {
		return fault("exists")
	}
	pass := []byte(r.Passphrase)
	defer clear(pass)
	if len(pass) == 0 || len(pass) > 1024 {
		return fault("password")
	}
	dir := s.walletDir(r.Wallet)
	if r.Action != "open" {
		if utf8.RuneCountInString(strings.TrimSpace(r.Passphrase)) < 10 {
			return fault("password")
		}
		seed, err := hex.DecodeString(strings.Join(strings.Fields(r.Seed), ""))
		defer clear(seed)
		if err != nil || len(seed) < hdkeychain.MinSeedBytes ||
			len(seed) > hdkeychain.MaxSeedBytes ||
			(r.Action == "create" && len(seed) != 32) {
			return fault("seed")
		}
		birthday := time.Now()
		if r.Action == "restore" {
			// Start at genesis, even for an old CLI default account.
			birthday = chaincfg.ObtcTestNetParams.GenesisBlock.Header.Timestamp
		}
		if err := createDatabase(dir, pass, seed, birthday); err != nil {
			return err
		}
	}

	loader := wallet.NewLoader(
		&chaincfg.ObtcTestNetParams, dir, true, time.Second, 250,
	)
	w, err := loader.OpenExistingWallet(pass, false)
	if err != nil {
		if waddrmgr.IsError(err, waddrmgr.ErrWrongPassphrase) {
			return fault("wrongPassword")
		}
		return fault("openFailed")
	}
	s.active = &session{root: s.root, id: r.Wallet, wallet: w, loader: loader}
	return nil
}

// Initialize in a private staging directory. Linking a closed database
// publishes a complete file atomically and never replaces an existing wallet,
// even if two application instances finish setup at the same time.
func createDatabase(dir string, pass, seed []byte, birthday time.Time) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fault("storage")
	}
	tmp, err := os.MkdirTemp(dir, ".setup-")
	if err != nil {
		return fault("storage")
	}
	defer os.RemoveAll(tmp)
	loader := wallet.NewLoader(
		&chaincfg.ObtcTestNetParams, tmp, true, time.Second, 0,
	)
	// Encrypt wallet metadata as well as the private keys. The address
	// manager derives independent public and private encryption keys.
	w, err := loader.CreateNewWallet(pass, pass, seed, birthday)
	if err != nil {
		return fault("createFailed")
	}
	if err := loader.UnloadWallet(); err != nil {
		return fault("storage")
	}
	w.Manager.Close()
	err = os.Link(
		filepath.Join(tmp, wallet.WalletDBName),
		filepath.Join(dir, wallet.WalletDBName),
	)
	if errors.Is(err, os.ErrExist) {
		return fault("exists")
	}
	if err != nil {
		return fault("storage")
	}
	return nil
}

func (s *service) startDemo() error {
	dir, err := os.MkdirTemp("", "obtc-regtest-")
	if err != nil {
		return fault("storage")
	}
	defer func() {
		if s.active == nil {
			_ = os.RemoveAll(dir)
		}
	}()

	params := &chaincfg.ObtcRegTestParams
	loader := wallet.NewLoader(params, dir, true, time.Second, 0)
	pass := []byte(rand.Text())
	w, err := loader.CreateNewWallet(
		pass, pass, nil, params.GenesisBlock.Header.Timestamp,
	)
	if err != nil {
		clear(pass)
		return fault("createFailed")
	}
	a := &session{root: dir, wallet: w, loader: loader, demoPass: pass}
	s.active = a
	if err := a.fundDemo(s.executable); err != nil {
		_ = s.close()
		return err
	}
	return nil
}

func (a *session) demo() bool {
	return a.wallet.ChainParams().Net == chaincfg.ObtcRegTestParams.Net
}

func (s *service) close() error {
	a := s.active
	if a == nil {
		return nil
	}
	s.active = nil
	a.pending = nil
	clear(a.demoPass)
	if a.demo() {
		defer os.RemoveAll(a.root)
	}
	err := a.loader.UnloadWallet()
	a.wallet.Manager.Close()
	if a.node != nil {
		a.node.stop()
	}
	return err
}

func (a *session) receive(fresh bool) (string, error) {
	scope := waddrmgr.KeyScopeBIP0084
	var (
		addr btcutil.Address
		err  error
	)
	switch {
	case a.node == nil:
		addr, err = a.wallet.OfflineReceiveAddress(0, scope, fresh)
	case !a.node.alive():
		return "", fault("nodeFailed")
	case fresh:
		addr, err = a.wallet.NewAddress(0, scope)
	default:
		addr, err = a.wallet.CurrentAddress(0, scope)
	}
	if err != nil {
		return "", fault("addressFailed")
	}
	return addr.EncodeAddress(), nil
}
