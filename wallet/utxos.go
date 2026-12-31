// Copyright (c) 2016 The Decred developers
// Copyright (c) 2017 The btcsuite developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package wallet

import (
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/btcutil/psbt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/btcsuite/btcwallet/wtxmgr"
)

var (
	// ErrNotMine is an error denoting that a Wallet instance is unable to
	// spend a specified output.
	ErrNotMine = errors.New("the passed output does not belong to the " +
		"wallet")
)

// OutputSelectionPolicy describes the rules for selecting an output from the
// wallet.
type OutputSelectionPolicy struct {
	Account               uint32
	RequiredConfirmations int32
	IncludeExpired        bool
}

func (p *OutputSelectionPolicy) meetsRequiredConfs(txHeight,
	curHeight int32) bool {

	return hasMinConfs(p.RequiredConfirmations, txHeight, curHeight)
}

// IsImmatureCoinbase reports whether the network's coinbase maturity rule
// prevents spending an output at the next block. This check is independent
// of the caller's minimum confirmation policy.
func (w *Wallet) IsImmatureCoinbase(output *TransactionOutput, tipHeight int32) bool {
	return output.OutputKind == OutputKindCoinbase && !hasMinConfs(
		int32(w.chainParams.CoinbaseMaturity), output.ContainingBlock.Height, tipHeight,
	)
}

// UnspentOutputs fetches all unspent outputs from the wallet that match rules
// described in the passed policy.
func (w *Wallet) UnspentOutputs(policy OutputSelectionPolicy) ([]*TransactionOutput, error) {
	var outputResults []*TransactionOutput
	err := walletdb.View(w.db, func(tx walletdb.ReadTx) error {
		addrmgrNs := tx.ReadBucket(waddrmgrNamespaceKey)
		txmgrNs := tx.ReadBucket(wtxmgrNamespaceKey)

		syncBlock := w.Manager.SyncedTo()

		// TODO: actually stream outputs from the db instead of fetching
		// all of them at once.
		outputs, err := w.TxStore.UnspentOutputs(txmgrNs)
		if err != nil {
			return err
		}

		for i := range outputs {
			output, err := w.selectCredit(addrmgrNs, policy, syncBlock.Height, &outputs[i])
			if err != nil {
				return err
			}
			if output != nil {
				outputResults = append(outputResults, output)
			}
		}

		return nil
	})
	return outputResults, err
}

// selectCredit applies the same account, confirmation and expiry constraints
// to bulk listings and explicit selections.
func (w *Wallet) selectCredit(ns walletdb.ReadBucket, policy OutputSelectionPolicy,
	tip int32, c *wtxmgr.Credit) (*TransactionOutput, error) {

	if !policy.meetsRequiredConfs(c.Height, tip) ||
		(!policy.IncludeExpired && IsExpiredForSpending(w.chainParams, c.Height, tip)) {
		return nil, nil
	}

	_, addrs, _, err := txscript.ExtractPkScriptAddrs(c.PkScript, w.chainParams)
	if err != nil || len(addrs) == 0 {
		return nil, nil
	}
	_, account, err := w.Manager.AddrAccount(ns, addrs[0])
	if err != nil || account != policy.Account {
		return nil, err
	}
	kind := OutputKindNormal
	if c.FromCoinBase {
		kind = OutputKindCoinbase
	}
	return &TransactionOutput{
		OutPoint:        c.OutPoint,
		Output:          wire.TxOut{Value: int64(c.Amount), PkScript: c.PkScript},
		OutputKind:      kind,
		ContainingBlock: BlockIdentity(c.Block),
		ReceiveTime:     c.Received,
	}, nil
}

// ErrLeaseExpired indicates that a specifically requested lease no longer exists.
var ErrLeaseExpired = errors.New("required output lease is missing or expired")

// SelectedUnspentOutputs returns exactly the requested credits in request order.
// A nil leaseID requires unlocked credits. A non-nil ID requires a live lease
// with that ID on every credit. Never unlock outputs to inspect a reservation.
func (w *Wallet) SelectedUnspentOutputs(policy OutputSelectionPolicy,
	points []wire.OutPoint, leaseID *wtxmgr.LockID) ([]*TransactionOutput, error) {

	if len(points) == 0 {
		return nil, fmt.Errorf("outpoints must not be empty")
	}
	positions := make(map[wire.OutPoint]int, len(points))
	for i, op := range points {
		if _, exists := positions[op]; exists {
			return nil, fmt.Errorf("duplicate outpoint %s", op)
		}
		positions[op] = i
	}

	outputs := make([]*TransactionOutput, len(points))
	err := walletdb.View(w.db, func(tx walletdb.ReadTx) error {
		addrNS := tx.ReadBucket(waddrmgrNamespaceKey)
		ns := tx.ReadBucket(wtxmgrNamespaceKey)
		tip := w.Manager.SyncedTo().Height

		// Read credits and leases in the same DB snapshot. The store's
		// generic UnspentOutputs excludes even the caller's own leases.
		locks, err := w.TxStore.ListLockedOutputs(ns)
		if err != nil {
			return err
		}
		leases := make(map[wire.OutPoint]wtxmgr.LockID)
		for _, lock := range locks {
			if _, selected := positions[lock.Outpoint]; selected {
				leases[lock.Outpoint] = lock.LockID
			}
		}

		seen := make(map[chainhash.Hash]bool)
		for _, op := range points {
			if seen[op.Hash] {
				continue
			}
			seen[op.Hash] = true
			d, err := w.TxStore.TxDetails(ns, &op.Hash)
			if err != nil {
				return err
			}
			if d == nil {
				return fmt.Errorf("%s: %w", op, wtxmgr.ErrUnknownOutput)
			}
			coinbase := blockchain.IsCoinBaseTx(&d.MsgTx)
			for _, c := range d.Credits {
				// TxDetails also marks credits spent by unmined transactions.
				point := wire.OutPoint{Hash: op.Hash, Index: c.Index}
				i, ok := positions[point]
				if !ok || c.Spent {
					continue
				}
				output, err := w.selectCredit(addrNS, policy, tip, &wtxmgr.Credit{
					OutPoint: point, BlockMeta: d.Block, Amount: c.Amount,
					PkScript: d.MsgTx.TxOut[c.Index].PkScript,
					Received: d.Received, FromCoinBase: coinbase,
				})
				if err != nil {
					return err
				}
				outputs[i] = output
			}
		}
		for i, op := range points {
			if outputs[i] == nil {
				return fmt.Errorf("%s: %w", op, wtxmgr.ErrUnknownOutput)
			}
			id, locked := leases[op]
			if locked && (leaseID == nil || id != *leaseID) {
				return fmt.Errorf("%s: %w", op, wtxmgr.ErrOutputAlreadyLocked)
			}
			if !locked && leaseID != nil {
				return fmt.Errorf("%s: %w", op, ErrLeaseExpired)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return outputs, nil
}

// FetchInputInfo queries for the wallet's knowledge of the passed outpoint. If
// the wallet determines this output is under its control, then the original
// full transaction, the target txout, the derivation info and the number of
// confirmations are returned. Otherwise, a non-nil error value of ErrNotMine
// is returned instead.
//
// NOTE: This method is kept for compatibility.
func (w *Wallet) FetchInputInfo(prevOut *wire.OutPoint) (*wire.MsgTx,
	*wire.TxOut, *psbt.Bip32Derivation, int64, error) {

	tx, txOut, confs, err := w.FetchOutpointInfo(prevOut)
	if err != nil {
		return nil, nil, nil, 0, err
	}

	derivation, err := w.FetchDerivationInfo(txOut.PkScript)
	if err != nil {
		return nil, nil, nil, 0, err
	}

	return tx, txOut, derivation, confs, nil
}

// fetchOutputAddr attempts to fetch the managed address corresponding to the
// passed output script. This function is used to look up the proper key which
// should be used to sign a specified input.
func (w *Wallet) fetchOutputAddr(script []byte) (waddrmgr.ManagedAddress, error) {
	_, addrs, _, err := txscript.ExtractPkScriptAddrs(script, w.chainParams)
	if err != nil {
		return nil, err
	}

	// If the case of a multi-sig output, several address may be extracted.
	// Therefore, we simply select the key for the first address we know
	// of.
	for _, addr := range addrs {
		addr, err := w.AddressInfo(addr)
		if err == nil {
			return addr, nil
		}
	}

	return nil, ErrNotMine
}

// FetchOutpointInfo queries for the wallet's knowledge of the passed outpoint.
// If the wallet determines this output is under its control, the original full
// transaction, the target txout and the number of confirmations are returned.
// Otherwise, a non-nil error value of ErrNotMine is returned instead.
func (w *Wallet) FetchOutpointInfo(prevOut *wire.OutPoint) (*wire.MsgTx,
	*wire.TxOut, int64, error) {

	// We manually look up the output within the tx store.
	txid := &prevOut.Hash
	txDetail, err := UnstableAPI(w).TxDetails(txid)
	if err != nil {
		return nil, nil, 0, err
	} else if txDetail == nil {
		return nil, nil, 0, ErrNotMine
	}

	// With the output retrieved, we'll make an additional check to ensure
	// we actually have control of this output. We do this because the
	// check above only guarantees that the transaction is somehow relevant
	// to us, like in the event of us being the sender of the transaction.
	numOutputs := uint32(len(txDetail.TxRecord.MsgTx.TxOut))
	if prevOut.Index >= numOutputs {
		return nil, nil, 0, fmt.Errorf("invalid output index %v for "+
			"transaction with %v outputs", prevOut.Index,
			numOutputs)
	}

	// Exit early if the output doesn't belong to our wallet. We know it's
	// our UTXO iff the `TxDetails` has a credit record on this output.
	if !hasOutput(txDetail, prevOut.Index) {
		return nil, nil, 0, ErrNotMine
	}

	pkScript := txDetail.TxRecord.MsgTx.TxOut[prevOut.Index].PkScript

	// Determine the number of confirmations the output currently has.
	client, err := w.requireChainClient()
	if err != nil {
		return nil, nil, 0, err
	}
	_, currentHeight, err := client.GetBestBlock()
	if err != nil {
		return nil, nil, 0, fmt.Errorf("unable to retrieve current "+
			"height: %w", err)
	}

	confs := int64(0)
	if txDetail.Block.Height != -1 {
		confs = int64(currentHeight - txDetail.Block.Height)
	}

	return &txDetail.TxRecord.MsgTx, &wire.TxOut{
		Value:    txDetail.TxRecord.MsgTx.TxOut[prevOut.Index].Value,
		PkScript: pkScript,
	}, confs, nil
}

// FetchDerivationInfo queries for the wallet's knowledge of the passed
// pkScript and constructs the derivation info and returns it.
func (w *Wallet) FetchDerivationInfo(pkScript []byte) (*psbt.Bip32Derivation,
	error) {

	addr, err := w.fetchOutputAddr(pkScript)
	if err != nil {
		return nil, err
	}

	pubKeyAddr, ok := addr.(waddrmgr.ManagedPubKeyAddress)
	if !ok {
		return nil, ErrNotMine
	}
	keyScope, derivationPath, _ := pubKeyAddr.DerivationInfo()

	derivation := &psbt.Bip32Derivation{
		PubKey:               pubKeyAddr.PubKey().SerializeCompressed(),
		MasterKeyFingerprint: derivationPath.MasterKeyFingerprint,
		Bip32Path: []uint32{
			keyScope.Purpose + hdkeychain.HardenedKeyStart,
			keyScope.Coin + hdkeychain.HardenedKeyStart,
			derivationPath.Account,
			derivationPath.Branch,
			derivationPath.Index,
		},
	}

	return derivation, nil
}

// hasOutpoint takes an output identified by its output index and determines
// whether the TxDetails contains this output. If the TxDetails doesn't have
// this output, it means this output doesn't belong to our wallet.
//
// TODO(yy): implement this method on `TxDetails` and update the package
// `wtxmgr` instead.
func hasOutput(t *wtxmgr.TxDetails, outputIndex uint32) bool {
	for _, cred := range t.Credits {
		if outputIndex == cred.Index {
			return true
		}
	}

	return false
}
