// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package rpcserver

import (
	"context"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	pb "github.com/btcsuite/btcwallet/rpc/walletrpc"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFundTransactionEligibility(t *testing.T) {
	ctx := context.Background()
	const tip = int32(198)
	w := testAgentWallet(t, &chaincfg.ObtcRegTestParams, tip)
	setAgentWalletSyncedTo(t, w, tip)
	s := &walletServer{wallet: w}
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	credit := func(h int32, input uint32, value int64) wire.OutPoint {
		t.Helper()
		tx := wire.NewMsgTx(1)
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: input}, nil, nil))
		tx.AddTxOut(wire.NewTxOut(value, script))
		addAgentWalletUtxo(t, w, tx, h)
		return wire.OutPoint{Hash: tx.TxHash()}
	}
	locked := credit(99, 1, 100000)
	reward := credit(100, wire.MaxPrevOutIndex, 200000)
	free := credit(101, 2, 300000)
	w.LockOutpoint(locked)
	check := func(req *pb.FundTransactionRequest, amount int64, want ...wire.OutPoint) {
		t.Helper()
		res, err := s.FundTransaction(ctx, req)
		require.NoError(t, err)
		require.Equal(t, amount, res.TotalAmount)
		var got []wire.OutPoint
		for _, o := range res.SelectedOutputs {
			op := wire.OutPoint{Index: o.OutputIndex}
			copy(op.Hash[:], o.TransactionHash)
			require.Equal(t, op == reward, o.FromCoinbase)
			got = append(got, op)
		}
		require.ElementsMatch(t, want, got)
	}
	check(&pb.FundTransactionRequest{}, 300000, free)
	check(&pb.FundTransactionRequest{IncludeImmatureCoinbases: true}, 500000, reward, free)
	check(&pb.FundTransactionRequest{IncludeImmatureCoinbases: true, RequiredConfirmations: 100}, 0)
	check(&pb.FundTransactionRequest{TargetAmount: 400000}, 300000, free)
	require.True(t, w.LockedOutpoint(locked))
	setAgentWalletSyncedTo(t, w, tip+1)
	check(&pb.FundTransactionRequest{}, 500000, free, reward)
	setAgentWalletSyncedTo(t, w, tip)
	w.UnlockOutpoint(locked)
	check(&pb.FundTransactionRequest{}, 400000, locked, free)
}

func TestFundTransactionNegativeArguments(t *testing.T) {
	s := &walletServer{wallet: testAgentWallet(t, &chaincfg.ObtcRegTestParams, 198)}
	for _, req := range []*pb.FundTransactionRequest{{TargetAmount: -1}, {RequiredConfirmations: -1}} {
		_, err := s.FundTransaction(context.Background(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}
