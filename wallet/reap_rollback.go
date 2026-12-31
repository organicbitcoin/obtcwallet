// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package wallet

import (
	"math"
	"strconv"
	"strings"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/mining/reap"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/btcsuite/btcwallet/wtxmgr"
)

// rollbackTransactions runs inside the caller's wallet update. The generic
// store moves non-coinbase transactions to the unmined pool. An orphaned
// REAP refund cannot be relayed and must not remain available for spending.
func (w *Wallet) rollbackTransactions(ns walletdb.ReadWriteBucket, height int32) error {
	params := chaincfg.GetExpiryParams(w.chainParams)
	if params == nil {
		return w.TxStore.Rollback(ns, height)
	}

	// Only consider mined records in the range we are about to detach.
	// Retain hashes, not slices backed by the store's read cursor.
	var detached []chainhash.Hash
	start := max(height, params.EnableAtHeight)
	err := w.TxStore.RangeTransactions(ns, start, math.MaxInt32, func(records []wtxmgr.TxDetails) (bool, error) {
		for i := range records {
			r := &records[i]
			if matchesMinedREAP(&r.MsgTx, r.Block.Height) {
				detached = append(detached, r.Hash)
			}
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if err := w.TxStore.Rollback(ns, height); err != nil {
		return err
	}

	// A disconnected coinbase or an earlier removal may already have
	// invalidated this transaction and all its descendants.
	for i := range detached {
		rec, err := w.TxStore.UniqueTxDetails(ns, &detached[i], nil)
		if err != nil {
			return err
		}
		if rec != nil {
			if err := w.TxStore.RemoveUnminedTx(ns, &rec.TxRecord); err != nil {
				return err
			}
		}
	}
	return nil
}

// IsMinedREAP reports whether a wallet record matches a confirmed REAP
// in the active OBTC height range. It is not a consensus validation check.
func IsMinedREAP(details *wtxmgr.TxDetails, net *chaincfg.Params) bool {
	if net == nil || details == nil || details.Block.Height < 0 ||
		details.MsgTx.Version != reap.REAPTxVersion {

		return false
	}
	params := chaincfg.GetExpiryParams(net)
	return params != nil && details.Block.Height >= params.EnableAtHeight &&
		matchesMinedREAP(&details.MsgTx, details.Block.Height)
}

// matchesMinedREAP is for confirmed transactions from active OBTC blocks.
// Bind the node's marker classifier to the recorded height and exact inputs.
func matchesMinedREAP(tx *wire.MsgTx, height int32) bool {
	if !reap.IsLikelyREAPTx(tx) || len(tx.TxIn) == 0 || blockchain.IsCoinBaseTx(tx) {
		return false
	}
	payload, ok := reap.ExtractMarkerPayload(tx.TxOut[len(tx.TxOut)-1].PkScript)
	if !ok {
		return false
	}
	fields := strings.Split(payload, ":")
	if len(fields) != 4 {
		return false
	}
	h, err := strconv.ParseInt(fields[1], 10, 32)
	if err != nil || int32(h) != height {
		return false
	}
	n, err := strconv.Atoi(fields[2])
	if err != nil || n != len(tx.TxIn) {
		return false
	}
	inputs := make([]wire.OutPoint, len(tx.TxIn))
	for i, in := range tx.TxIn {
		inputs[i] = in.PreviousOutPoint
	}
	return fields[3] == reap.MarkerDigest(inputs)
}
