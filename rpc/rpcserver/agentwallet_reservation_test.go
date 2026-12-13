package rpcserver

import (
	"context"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	pb "github.com/btcsuite/btcwallet/rpc/agentwalletrpc"
	"github.com/btcsuite/btcwallet/waddrmgr"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A reservation must be visible only to the operation presenting its ID.
// Use real temporary wallet storage and the in-process mock chain client.
func TestReservedRenewalLookup(t *testing.T) {
	ctx := context.Background()
	w := testAgentWallet(t, &chaincfg.ObtcRegTestParams, 200)
	setAgentWalletSyncedTo(t, w, 200)
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	tx := &wire.MsgTx{
		TxIn:  []*wire.TxIn{{}},
		TxOut: []*wire.TxOut{wire.NewTxOut(100_000, script)},
	}
	addAgentWalletUtxo(t, w, tx, 196)
	point := wire.OutPoint{Hash: tx.TxHash()}
	points := []string{point.String()}

	newServer := func() *agentWalletServer {
		return &agentWalletServer{
			wallet:               w,
			persistence:          newAgentWalletPersistentStore(w.Database()),
			signerBackend:        newLocalAgentSignerBackend(w),
			expiryPolicyProvider: compatibilityExpiryPolicyProvider{},
		}
	}
	s := newServer()
	query, err := s.GetExpiryRisk(ctx, &pb.GetExpiryRiskRequest{})
	require.NoError(t, err)
	require.Len(t, query.Items, 1)
	_, err = s.ReserveUtxos(ctx, &pb.ReserveUtxosRequest{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = s.PreviewRenewal(ctx, &pb.PreviewRenewalRequest{TargetAmountSat: 50_000})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	r, err := s.ReserveUtxos(ctx, &pb.ReserveUtxosRequest{Outpoints: points})
	require.NoError(t, err)
	require.NotEmpty(t, r.ReservationId)
	preview := &pb.PreviewRenewalRequest{
		Outpoints: points, TargetAmountSat: 50_000,
		ReservationId: r.ReservationId, DryRun: true,
		TargetAddress: addr.EncodeAddress(),
	}
	// Reload reservation metadata and resolve the persistent wallet lease.
	s = newServer()
	resp, err := s.PreviewRenewal(ctx, preview)
	require.NoError(t, err)
	require.Equal(t, points, resp.Operation.Outpoints)
	require.Equal(t, r.ReservationId, resp.Operation.ReservationId)
	leases, err := w.ListLeasedOutputs()
	require.NoError(t, err)
	require.Len(t, leases, 1)
	for _, id := range []string{"", "other"} {
		preview.ReservationId = id
		_, err := s.PreviewRenewal(ctx, preview)
		require.Equal(t, codes.Aborted, status.Code(err))
	}
	_, err = s.ReleaseReservation(ctx, &pb.ReleaseReservationRequest{ReservationId: r.ReservationId})
	require.NoError(t, err)
	preview.ReservationId = r.ReservationId
	_, err = s.PreviewRenewal(ctx, preview)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	// With the regular local signer and a mock chain backend, the previously
	// valid preview must fail once its lease has been released.
	meta := &pb.RequestMeta{Principal: "test-reserved-renewal"}
	capability, err := s.IssueCapability(ctx, &pb.IssueCapabilityRequest{
		Principal: meta.Principal, Permissions: []string{capabilityPermissionRenewalSubmit},
	})
	require.NoError(t, err)
	meta.CapabilityId = capability.Capability.CapabilityId
	signer, err := s.OpenSignerSession(ctx, &pb.OpenSignerSessionRequest{
		Meta: meta, CapabilityId: meta.CapabilityId, Passphrase: []byte("private"),
	})
	require.NoError(t, err)
	defer s.signerBackend.CloseSession(signer.Session.SignerSessionId, "test finished")
	submit := &pb.SubmitRenewalRequest{
		Meta: meta, OperationId: resp.Operation.OperationId,
		SignerSessionId: signer.Session.SignerSessionId,
	}
	_, err = s.SubmitRenewal(ctx, submit)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	r, err = s.ReserveUtxos(ctx, &pb.ReserveUtxosRequest{Outpoints: points})
	require.NoError(t, err)
	preview.ReservationId = r.ReservationId
	preview.Meta = meta
	resp, err = s.PreviewRenewal(ctx, preview)
	require.NoError(t, err)
	submit.OperationId = resp.Operation.OperationId
	result, err := s.SubmitRenewal(ctx, submit)
	require.NoError(t, err)
	require.NotEmpty(t, result.Txid)
	require.Equal(t, operationStatePublished, result.Operation.State)
	leases, err = w.ListLeasedOutputs()
	require.NoError(t, err)
	require.Empty(t, leases)
}

func TestAgentRenewalEligibilityBeforeLimit(t *testing.T) {
	ctx := context.Background()
	const tip = int32(198)
	w := testAgentWallet(t, &chaincfg.ObtcRegTestParams, tip)
	setAgentWalletSyncedTo(t, w, tip)
	addr, err := w.CurrentAddress(0, waddrmgr.KeyScopeBIP0084)
	require.NoError(t, err)
	script, err := txscript.PayToAddrScript(addr)
	require.NoError(t, err)
	add := func(height int32, inputIndex uint32) wire.OutPoint {
		t.Helper()
		tx := &wire.MsgTx{
			TxIn:  []*wire.TxIn{{PreviousOutPoint: wire.OutPoint{Index: inputIndex}}},
			TxOut: []*wire.TxOut{wire.NewTxOut(100_000, script)},
		}
		addAgentWalletUtxo(t, w, tx, height)
		return wire.OutPoint{Hash: tx.TxHash()}
	}
	locked := add(99, 1)
	reward := add(100, wire.MaxPrevOutIndex) // 99 confirmations
	free := add(101, 2)
	w.LockOutpoint(locked)
	s := &agentWalletServer{
		wallet:               w,
		persistence:          newAgentWalletPersistentStore(w.Database()),
		signerBackend:        newLocalAgentSignerBackend(w),
		expiryPolicyProvider: compatibilityExpiryPolicyProvider{},
	}

	// Ordinary risk queries are useful for monitoring every credit.
	all, err := s.GetExpiryRisk(ctx, &pb.GetExpiryRiskRequest{})
	require.NoError(t, err)
	require.Len(t, all.Items, 3)
	query := &pb.GetExpiryRiskRequest{
		Limit:         1,
		RenewalFilter: &pb.RenewalFilter{UseWindow: true, WindowStart: 144},
	}
	page, err := s.GetExpiryRisk(ctx, query)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, free.String(), page.Items[0].Outpoint)
	require.False(t, page.Truncated)
	require.True(t, w.LockedOutpoint(locked))

	selection := []string{reward.String()}
	preview := &pb.PreviewRenewalRequest{
		Outpoints: selection, TargetAmountSat: 50_000,
		TargetAddress: addr.EncodeAddress(), DryRun: true,
	}
	_, err = s.PreviewRenewal(ctx, preview)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	_, err = s.ReserveUtxos(ctx, &pb.ReserveUtxosRequest{Outpoints: selection})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	setAgentWalletSyncedTo(t, w, tip+1)
	page, err = s.GetExpiryRisk(ctx, query)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, reward.String(), page.Items[0].Outpoint)
	require.True(t, page.Truncated)
	reservation, err := s.ReserveUtxos(ctx, &pb.ReserveUtxosRequest{Outpoints: selection})
	require.NoError(t, err)
	preview.ReservationId = reservation.ReservationId
	draft, err := s.PreviewRenewal(ctx, preview)
	require.NoError(t, err)

	// A live reservation cannot bypass a maturity loss after a reorg.
	// Both signing and publishing go through this lookup.
	setAgentWalletSyncedTo(t, w, tip)
	_, _, _, _, err = s.selectedOutputsForOperation(draft.Operation)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	leases, err := w.ListLeasedOutputs()
	require.NoError(t, err)
	require.Len(t, leases, 1)
	require.Equal(t, reward, leases[0].Outpoint)
	setAgentWalletSyncedTo(t, w, tip+1)
	_, _, _, _, err = s.selectedOutputsForOperation(draft.Operation)
	require.NoError(t, err)
}
