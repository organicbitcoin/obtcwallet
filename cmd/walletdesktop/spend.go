package main

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/wallet"
	"github.com/btcsuite/btcwallet/wallet/txauthor"
	"github.com/btcsuite/btcwallet/wallet/txrules"
)

const feeRate = txrules.DefaultRelayFeePerKb

type review struct {
	Ticket  string   `json:"ticket"`
	Tip     string   `json:"tip"`
	ID      string   `json:"id"`
	Renewal bool     `json:"renewal"`
	Address string   `json:"address"`
	Own     bool     `json:"own"`
	Amount  int64    `json:"amount"`
	Fee     int64    `json:"fee"`
	Change  int64    `json:"change"`
	Inputs  []string `json:"inputs"`
	Expires int64    `json:"expires"`
}

type prepared struct {
	review
	tx       *wire.MsgTx
	deadline time.Time
}

func (a *session) payment(r request) (*wire.TxOut, error) {
	if r.Amount <= 0 || r.Amount > btcutil.MaxSatoshi {
		return nil, fault("amount")
	}
	params := a.wallet.ChainParams()
	addr, err := btcutil.DecodeAddress(r.Address, params)
	if err != nil || !addr.IsForNet(params) ||
		!strings.EqualFold(addr.EncodeAddress(), r.Address) {
		return nil, fault("address")
	}
	script, err := txscript.PayToAddrScript(addr)
	if err != nil {
		return nil, fault("address")
	}
	out := wire.NewTxOut(r.Amount, script)
	if err := txrules.CheckOutput(out, feeRate); err != nil {
		return nil, fault("dust")
	}
	return out, nil
}

func selected(ids []string) ([]wire.OutPoint, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, fault("selection")
	}
	points := make([]wire.OutPoint, 0, len(ids))
	seen := make(map[wire.OutPoint]bool)
	for _, id := range ids {
		op, err := wire.NewOutPointFromString(id)
		if err != nil || op.String() != id || seen[*op] {
			return nil, fault("selection")
		}
		points = append(points, *op)
		seen[*op] = true
	}
	return points, nil
}

func (a *session) checkInputs(points []wire.OutPoint, height int32) error {
	outputs, err := a.wallet.SelectedUnspentOutputs(
		wallet.OutputSelectionPolicy{RequiredConfirmations: 1}, points, nil,
	)
	if err != nil {
		return fault("selection")
	}
	for _, out := range outputs {
		if a.wallet.LockedOutpoint(out.OutPoint) || a.wallet.IsImmatureCoinbase(out, height) {
			return fault("selection")
		}
	}
	return nil
}

// Sign only in response to an explicit user action. The reviewed wire
// transaction stays in this process and cannot be edited by the UI.
func (a *session) sign(r request) (*review, error) {
	a.pending = nil
	status := a.status()
	if !status.Ready || a.wallet.Manager.WatchOnly() {
		return nil, fault("notReady")
	}

	var outs []*wire.TxOut
	var inputs []wire.OutPoint
	renewal := len(r.Outpoints) > 0
	if renewal {
		// With the exact input set and no external payment the wallet
		// returns the entire value minus fees to one new change address.
		if r.Address != "" || r.Amount != 0 {
			return nil, fault("selection")
		}
		var err error
		inputs, err = selected(r.Outpoints)
		if err != nil {
			return nil, err
		}
		if err := a.checkInputs(inputs, status.Height); err != nil {
			return nil, err
		}
	} else {
		output, err := a.payment(r)
		if err != nil {
			return nil, err
		}
		outs = []*wire.TxOut{output}
	}

	pass := []byte(r.Passphrase)
	defer clear(pass)
	if a.demo() {
		pass = a.demoPass
	}
	if err := a.wallet.Unlock(pass, time.After(30*time.Second)); err != nil {
		return nil, fault("wrongPassword")
	}
	tx, err := a.wallet.CreateSimpleTx(
		nil, waddrmgr.DefaultAccountNum, outs, 1, feeRate,
		wallet.CoinSelectionLargest, false,
		wallet.WithCustomSelectUtxos(inputs),
		wallet.WithCustomChangeScope(&waddrmgr.KeyScopeBIP0084),
	)
	a.wallet.Lock()
	if !a.wallet.Locked() {
		return nil, fault("lockFailed")
	}
	if err != nil {
		var insufficient txauthor.InputSourceError
		if errors.As(err, &insufficient) {
			return nil, fault("insufficient")
		}
		return nil, fault("signFailed")
	}
	if len(tx.Tx.TxOut) == 0 {
		return nil, fault("dust")
	}
	if status.Hash != a.wallet.SyncedTo().Hash.String() {
		return nil, fault("stale")
	}

	details, err := a.reviewOutputs(tx, r)
	if err != nil {
		return nil, err
	}
	for _, in := range tx.Tx.TxIn {
		details.Inputs = append(details.Inputs, in.PreviousOutPoint.String())
	}
	if renewal && !slices.Equal(
		slices.Sorted(slices.Values(details.Inputs)),
		slices.Sorted(slices.Values(r.Outpoints)),
	) {
		return nil, fault("signFailed")
	}
	fee := tx.TotalInput - txauthor.SumOutputValues(tx.Tx.TxOut)
	if fee <= 0 {
		return nil, fault("signFailed")
	}
	deadline := time.Now().Add(2 * time.Minute)
	details.Fee = int64(fee)
	details.Ticket = rand.Text()
	details.ID = tx.Tx.TxHash().String()
	details.Tip = status.Hash
	details.Expires = deadline.Unix()
	a.pending = &prepared{review: details, tx: tx.Tx, deadline: deadline}
	return &a.pending.review, nil
}

// Account for every output of the signed transaction. Never show a change
// amount unless it really is controlled by this wallet.
func (a *session) reviewOutputs(tx *txauthor.AuthoredTx, r request) (review, error) {
	result := review{Renewal: len(r.Outpoints) > 0}
	for i, out := range tx.Tx.TxOut {
		_, addrs, _, err := txscript.ExtractPkScriptAddrs(
			out.PkScript, a.wallet.ChainParams(),
		)
		if err != nil || len(addrs) != 1 || txrules.CheckOutput(out, feeRate) != nil {
			return review{}, fault("signFailed")
		}
		own, err := a.wallet.HaveAddress(addrs[0])
		if err != nil || (i == tx.ChangeIndex && !own) {
			return review{}, fault("signFailed")
		}
		if i == tx.ChangeIndex && !result.Renewal {
			result.Change = out.Value
			continue
		}
		if result.Address != "" {
			return review{}, fault("signFailed")
		}
		result.Address = addrs[0].EncodeAddress()
		result.Amount = out.Value
		result.Own = own
	}
	if result.Renewal {
		if !result.Own || tx.ChangeIndex != 0 {
			return review{}, fault("signFailed")
		}
	} else if result.Amount != r.Amount || !strings.EqualFold(result.Address, r.Address) {
		return review{}, fault("signFailed")
	}
	return result, nil
}

func (a *session) broadcast(ticket string) (string, error) {
	p := a.pending
	a.pending = nil // consume before any RPC, even if its outcome is uncertain
	if p == nil || p.Ticket != ticket || time.Now().After(p.deadline) {
		return "", fault("stale")
	}
	n := a.status()
	if !n.Ready || p.Tip != n.Hash {
		return "", fault("stale")
	}
	points := make([]wire.OutPoint, len(p.tx.TxIn))
	for i, in := range p.tx.TxIn {
		points[i] = in.PreviousOutPoint
	}
	if err := a.checkInputs(points, n.Height); err != nil {
		return "", err
	}
	label := ""
	if p.Renewal {
		label = "obtc.renew"
	}
	if err := a.wallet.PublishTransaction(p.tx, label); err != nil {
		return "", fault("broadcastUnknown")
	}
	return p.ID, nil
}
