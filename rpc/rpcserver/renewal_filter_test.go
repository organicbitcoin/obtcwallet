package rpcserver

import (
	"github.com/btcsuite/btcd/wire"
	pb "github.com/btcsuite/btcwallet/rpc/agentwalletrpc"
	"github.com/btcsuite/btcwallet/wallet"
	"testing"
)

func TestRenewalQueryFiltersBeforeLimit(t *testing.T) {
	policy := agentExpiryPolicy{WindowBlocks: 200, ExpiringThresholdBlocks: 60, ProjectedReclaimRatioBps: 7000, DustThresholdSat: 720}
	output := func(i uint32, h int32) *wallet.TransactionOutput {
		return &wallet.TransactionOutput{OutPoint: wire.OutPoint{Index: i}, Output: wire.TxOut{Value: 1200}, ContainingBlock: wallet.BlockIdentity{Height: h}}
	}
	rows := make([]*wallet.TransactionOutput, 1000)
	for i := range rows {
		rows[i] = output(uint32(i), 1)
	}
	rows = append(rows, output(1000, 102), output(1002, 135), output(1001, 135))
	// The old first page contains no eligible outputs. The two eligible
	// outputs have the same height and must remain in deterministic order.
	old, err := buildExpiryRiskItems(rows, 300, policy, 1000, nil)
	if err != nil || len(old) != 1000 || old[999].Status != "expired" {
		t.Fatalf("unfiltered response: %d %v", len(old), err)
	}
	f := &pb.RenewalFilter{NearExpiryBlocks: 12}
	got, err := expiryRiskQuery(rows, 300, policy, nil, f)
	if err != nil || len(got) != 2 || got[0].Outpoint != rows[1002].OutPoint.String() {
		t.Fatalf("filtered: %v %v", got, err)
	}
	h := int32(334)
	got, err = expiryRiskQuery(rows, 300, policy, &h, f)
	if err != nil || len(got) != 0 {
		t.Fatalf("before height: %v %v", got, err)
	}
}
