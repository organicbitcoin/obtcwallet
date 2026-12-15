package main

import (
	"sort"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcwallet/wallet"
	"github.com/btcsuite/btcwallet/wallet/txrules"
	"github.com/btcsuite/btcwallet/wtxmgr"
)

type networkStatus struct {
	Running    bool   `json:"running"`
	Connected  bool   `json:"connected"`
	Ready      bool   `json:"ready"`
	Height     int32  `json:"height"`
	Hash       string `json:"hash"`
	NodeHeight int32  `json:"nodeHeight"`
	PeerHeight int32  `json:"peerHeight"`
	Peers      int    `json:"peers"`
	Current    bool   `json:"current"`
}

type snapshot struct {
	Demo         bool          `json:"demo"`
	Wallet       uint32        `json:"wallet"`
	Network      networkStatus `json:"network"`
	Available    int64         `json:"available"`
	Unconfirmed  int64         `json:"unconfirmed"`
	Immature     int64         `json:"immature"`
	FeeRate      int64         `json:"feeRate"`
	Window       uint64        `json:"window"`
	Warning      int32         `json:"warning"`
	Coins        []coin        `json:"coins"`
	Transactions []transaction `json:"transactions"`
	Truncated    bool          `json:"truncated"`
}

type coin struct {
	ID        string `json:"id"`
	Amount    int64  `json:"amount"`
	Projected int64  `json:"projected"`
	Height    int32  `json:"height"`
	Expiry    int32  `json:"expiry"`
	Latest    int32  `json:"latest"`
	Remaining int32  `json:"remaining"`
	Risk      string `json:"risk"`
	Dust      bool   `json:"dust"`
	Eligible  bool   `json:"eligible"`
}

type transaction struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Timestamp int64  `json:"timestamp"`
	Height    int32  `json:"height"`
	Amount    int64  `json:"amount"` // signed change in wallet value, including any fee
	Fee       int64  `json:"fee"`
	Address   string `json:"address"`
}

func (a *session) status() networkStatus {
	b := a.wallet.SyncedTo()
	n := networkStatus{Height: b.Height, Hash: b.Hash.String(), Running: a.node != nil}
	if a.node == nil || !a.node.alive() {
		return n
	}
	client := a.node.client
	hash, height, err := client.GetBestBlock()
	if err != nil || hash == nil {
		return n
	}
	n.NodeHeight = height
	n.Connected = true
	if !a.demo() {
		peers, err := client.GetPeerInfo()
		if err != nil {
			return n
		}
		n.Peers = len(peers)
		for _, peer := range peers {
			n.PeerHeight = max(n.PeerHeight, peer.StartingHeight, peer.CurrentHeight)
		}
		if n.Peers == 0 || n.NodeHeight < n.PeerHeight {
			return n
		}
	}
	n.Current = a.demo() || client.IsCurrent()
	n.Ready = n.Current && a.wallet.ChainSynced() && *hash == b.Hash && height == b.Height
	return n
}

func (a *session) snapshot() (*snapshot, error) {
	if a.pending != nil && time.Now().After(a.pending.deadline) {
		a.pending = nil
	}
	policy, _ := wallet.ResolveExpiryPolicy(a.wallet.ChainParams())
	s := &snapshot{
		Demo: a.demo(), Wallet: a.id, Network: a.status(),
		FeeRate: int64(txrules.DefaultRelayFeePerKb),
		Window:  policy.WindowBlocks, Warning: policy.RenewWarningBlocks,
		Coins: []coin{}, Transactions: []transaction{},
	}
	outputs, err := a.wallet.UnspentOutputs(wallet.OutputSelectionPolicy{
		IncludeExpired: true,
	})
	if err != nil {
		return nil, err
	}
	tip := s.Network.Height
	for _, out := range outputs {
		value := out.Output.Value
		height := out.ContainingBlock.Height
		if height < 0 {
			s.Unconfirmed += value
			continue
		}
		info, err := policy.ExpiryInfo(height, tip, value)
		if err != nil {
			return nil, err
		}
		c := coin{
			ID: out.OutPoint.String(), Amount: value, Height: height,
			Projected: policy.ProjectedReclaimSat(value),
			Expiry:    info.ExpiryHeight, Latest: info.LatestRenewHeight,
			Remaining: info.BlocksToExpiry, Risk: string(info.RenewalRisk),
			Dust: info.DustRisk,
		}
		switch {
		case !info.RenewableInNextBlock:
		case a.wallet.IsImmatureCoinbase(out, tip):
			s.Immature += value
			c.Risk = "immature"
		case a.wallet.LockedOutpoint(out.OutPoint):
			c.Risk = "locked"
		default:
			c.Eligible = true
			s.Available += value
			if info.RenewalRisk == wallet.RenewalRiskOK && info.Status == wallet.ExpiryStatusExpiring {
				c.Risk = "expiring"
			}
		}
		s.Coins = append(s.Coins, c)
	}
	sort.Slice(s.Coins, func(i, j int) bool {
		x, y := s.Coins[i], s.Coins[j]
		if x.Expiry != y.Expiry {
			return x.Expiry < y.Expiry
		}
		return x.ID < y.ID
	})
	if err := a.history(s); err != nil {
		return nil, err
	}
	// A tip change during a read must not let an old snapshot authorize a spend.
	if a.wallet.SyncedTo().Hash.String() != s.Network.Hash {
		s.Network.Ready = false
	}
	return s, nil
}

func (a *session) history(s *snapshot) error {
	const limit = 200
	txs, err := a.wallet.RecentTransactions(limit + 1)
	if err != nil {
		return err
	}
	if len(txs) > limit {
		txs = txs[:limit]
		s.Truncated = true
	}
	for _, tx := range txs {
		s.Transactions = append(s.Transactions, a.describe(tx.Summary, tx.Height))
	}
	return nil
}

// Fold credits and debits by transaction. A self-transfer costs only its fee.
// In particular, never count a REAP batch's unrelated refunds as our sends.
func (a *session) describe(tx wallet.TransactionSummary, height int32) transaction {
	t := transaction{ID: tx.Hash.String(), Timestamp: tx.Timestamp, Height: height, Fee: int64(tx.Fee)}
	params := a.wallet.ChainParams()
	owned := make(map[int]bool) // output index to change flag
	for _, input := range tx.MyInputs {
		t.Amount -= int64(input.PreviousAmount)
	}
	for _, output := range tx.MyOutputs {
		t.Amount += tx.Tx.TxOut[output.Index].Value
		owned[int(output.Index)] = output.Internal
	}
	details := wtxmgr.TxDetails{TxRecord: wtxmgr.TxRecord{MsgTx: *tx.Tx}}
	details.Block.Height = height
	switch {
	case wallet.IsMinedREAP(&details, params):
		t.Kind = "reap"
		t.Fee = 0
		return t
	case blockchain.IsCoinBaseTx(tx.Tx):
		t.Kind = "reward"
	case tx.Label == "obtc.renew":
		t.Kind = "renew"
	case len(tx.MyInputs) == 0:
		t.Kind = "receive"
	case len(owned) == len(tx.Tx.TxOut):
		t.Kind = "self"
	default:
		t.Kind = "send"
	}
	for i, out := range tx.Tx.TxOut {
		internal, mine := owned[i]
		if mine == (t.Kind == "send") || (t.Kind == "self" && internal) {
			continue
		}
		_, addrs, _, err := txscript.ExtractPkScriptAddrs(out.PkScript, params)
		if err == nil && len(addrs) == 1 {
			t.Address = addrs[0].EncodeAddress()
			break
		}
	}
	return t
}
