// Copyright (c) 2026 The OBTC developers
// Use of this source code is governed by an ISC license.

package rpcserver

import (
	"fmt"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Every successful OpenSession must own the single local signer.
func TestLocalSignerConcurrentOpen(t *testing.T) {
	w := testAgentWallet(t, &chaincfg.ObtcRegTestParams, 200)
	w.Lock()
	require.True(t, w.Locked())
	signer := newLocalAgentSignerBackend(w)
	type result struct {
		id  string
		err error
	}
	const count = 8
	start := make(chan struct{})
	ready := make(chan struct{}, count)
	results := make(chan result, count)
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("session-%d", i)
		defer signer.CloseSession(id, "test cleanup")
		go func() {
			ready <- struct{}{}
			<-start
			results <- result{id, signer.OpenSession(id, []byte("private"), time.Minute, "", nil)}
		}()
	}
	for range count {
		<-ready
	}
	close(start)
	var opened []string
	for range count {
		r := <-results
		if r.err != nil {
			require.Equal(t, codes.FailedPrecondition, status.Code(r.err))
			continue
		}
		opened = append(opened, r.id)
	}
	require.Len(t, opened, 1)
	require.NoError(t, signer.ValidateSession(opened[0]))
	require.NoError(t, signer.CloseSession(opened[0], "test"))
	require.Eventually(t, w.Locked, time.Second, time.Millisecond)
	require.NoError(t, signer.OpenSession("next", []byte("private"), time.Minute, "", nil))
	require.NoError(t, signer.CloseSession("next", "test"))
}
