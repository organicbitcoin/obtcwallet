package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcwallet/chain"
)

// Only the bundled node is ever contacted via RPC. Its credentials are
// private to this process pair and are never passed as command arguments.
type node struct {
	cmd    *exec.Cmd
	client *chain.RPCClient
	exited chan struct{}
}

func (n *node) alive() bool {
	select {
	case <-n.exited:
		return false
	default:
		return !n.client.Disconnected()
	}
}

func (n *node) stop() {
	n.client.Stop()
	n.client.WaitForShutdown()
	n.stopProcess()
}

func (n *node) stopProcess() {
	_ = n.cmd.Process.Signal(os.Interrupt)
	select {
	case <-n.exited:
	case <-time.After(12 * time.Second):
		_ = n.cmd.Process.Kill()
		<-n.exited
	}
}

func testnetPeers(custom string) ([]string, error) {
	if custom != "" {
		addr, err := netip.ParseAddrPort(custom)
		if err != nil || addr.Port() == 0 || addr.Addr().Zone() != "" ||
			addr.Addr().IsUnspecified() || addr.Addr().IsMulticast() {
			return nil, fault("invalidPeer")
		}
		return []string{"--connect=" + addr.String()}, nil
	}

	// A single stale seed must not prevent the node from starting.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var peers []string
	for i := 1; i <= 3; i++ {
		host := fmt.Sprintf("seed%d.testnet.organicbitcoin.org", i)
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err == nil && len(ips) != 0 {
			peers = append(peers, "--addpeer="+net.JoinHostPort(
				ips[0].String(), chaincfg.ObtcTestNetParams.DefaultPort,
			))
		}
	}
	return peers, nil
}

func (a *session) connect(executable, peer string) error {
	if a.demo() || a.node != nil {
		return fault("invalidRequest")
	}
	args, err := testnetPeers(peer)
	if err != nil {
		return err
	}
	n, err := launchNode(executable, a.root, &chaincfg.ObtcTestNetParams, append(args, "--nolisten"))
	if err != nil {
		return fault("nodeFailed")
	}
	a.node = n
	a.wallet.SynchronizeRPC(n.client)
	return nil
}

func (a *session) disconnect() {
	a.pending = nil
	if a.node != nil {
		a.wallet.Stop()
		a.wallet.WaitForShutdown()
		a.node.stop()
		a.node = nil
		a.wallet.SetChainSynced(false)
		a.wallet.Start()
	}
}

func launchNode(executable, root string, params *chaincfg.Params, extra []string) (*node, error) {
	dir := filepath.Join(root, "node")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := listener.Addr().String()
	defer listener.Close()

	conf, err := os.CreateTemp(dir, ".rpc-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(conf.Name())
	pass := rand.Text()
	_, err = fmt.Fprintf(conf, "rpcuser=desktop\nrpcpass=%s\n", pass)
	closeErr := conf.Close()
	if err != nil || closeErr != nil {
		return nil, fault("storage")
	}
	client, err := chain.NewRPCClient(params, addr, "desktop", pass, nil, true, 1)
	if err != nil {
		return nil, err
	}
	args := []string{
		"--" + params.Name, "--configfile=" + conf.Name(),
		"--datadir=" + filepath.Join(dir, "data"),
		"--logdir=" + filepath.Join(dir, "logs"),
		"--rpclisten=" + addr, "--notls", "--nodnsseed",
		"--txindex", "--expiryindex", "--debuglevel=warn",
	}
	cmd := exec.Command(executable, append(args, extra...)...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir}
	n := &node{cmd: cmd, client: client, exited: make(chan struct{})}
	_ = listener.Close()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		_ = cmd.Wait()
		close(n.exited)
		// Abort outstanding RPC calls if the node exits unexpectedly.
		client.Shutdown()
	}()

	// Bound the RPC handshake as well as the wait for a listening socket.
	// When the process exits, the waiter above aborts pending RPC calls.
	deadline := time.AfterFunc(45*time.Second, n.stopProcess)
	defer deadline.Stop()
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-n.exited:
			n.stop()
			return nil, fault("nodeFailed")
		case <-tick.C:
			c, err := net.DialTimeout("tcp4", addr, 150*time.Millisecond)
			if err != nil {
				continue
			}
			_ = c.Close()
			// Start checks the network magic. Also pin the genesis block.
			if err := client.Start(context.Background()); err != nil {
				n.stop()
				return nil, err
			}
			hash, err := client.GetBlockHash(0)
			if err != nil || hash == nil || *hash != *params.GenesisHash {
				n.stop()
				return nil, fault("wrongNetwork")
			}
			if !deadline.Stop() {
				n.stop()
				return nil, fault("nodeFailed")
			}
			return n, nil
		}
	}
}

// Mine a handful of real rewards to this disposable wallet. Use a separate
// destination for the remaining maturity blocks, so a first-time user sees
// three spendable outputs instead of a hundred immature ones. The isolated
// node never listens for peers or uses the public wallet directory.
func (a *session) fundDemo(executable string) error {
	if !a.demo() {
		return fault("invalidRequest")
	}
	params := a.wallet.ChainParams()
	address, err := a.receive(false)
	if err != nil {
		return err
	}
	miner := func(addr string) (*node, error) {
		return launchNode(executable, a.root, params, []string{"--nolisten", "--miningaddr=" + addr})
	}
	first, err := miner(address)
	if err != nil {
		return fault("nodeFailed")
	}
	_, err = first.client.Generate(3)
	first.stop()
	if err != nil {
		return fault("fundingFailed")
	}

	var other [20]byte
	_, _ = rand.Read(other[:])
	dest, err := btcutil.NewAddressWitnessPubKeyHash(other[:], params)
	if err != nil {
		return err
	}
	a.node, err = miner(dest.EncodeAddress())
	if err != nil {
		return fault("nodeFailed")
	}
	// Start just inside the first output's renewal warning window.
	if _, err := a.node.client.Generate(130); err != nil {
		return fault("fundingFailed")
	}
	a.wallet.SynchronizeRPC(a.node.client)
	return nil
}
