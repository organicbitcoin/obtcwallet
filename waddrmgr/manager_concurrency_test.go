package waddrmgr

import (
	"testing"

	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/stretchr/testify/require"
)

// An address scan can use a scoped manager directly while the wallet locker
// unlocks the root manager in a separate read transaction.
func TestUnlockDuringAddressScan(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	require.True(t, mgr.IsLocked())

	var scanned []ManagedAddress
	scan := func(start, end uint32) error {
		return walletdb.View(db, func(tx walletdb.ReadTx) error {
			ns := tx.ReadBucket(waddrmgrNamespaceKey)
			for i := start; i < end; i++ {
				addr, err := scope.DeriveFromKeyPath(
					ns, DerivationPath{
						Branch: i % 2, Index: i,
					},
				)
				if err != nil {
					return err
				}
				scanned = append(scanned, addr)
			}
			return nil
		})
	}
	// Seed a backlog so the unlock has pending work either way the
	// concurrent scan is scheduled.
	require.NoError(t, scan(0, 16))
	require.NotEmpty(t, scope.deriveOnUnlock)

	done := make(chan error, 1)
	go func() {
		done <- scan(16, 48)
	}()
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		return mgr.Unlock(tx.ReadBucket(waddrmgrNamespaceKey), privPassphrase)
	})
	require.NoError(t, <-done)
	require.NoError(t, err)
	require.False(t, mgr.IsLocked())
	require.Empty(t, scope.deriveOnUnlock)
	require.Len(t, scanned, 48)
	for _, addr := range scanned {
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
	}
	require.NoError(t, mgr.Lock())
}

// The transaction's OnCommit callback may run after an unlock. The caller
// and address cache must both get the address processed during that unlock.
func TestUnlockBeforeAddressCommit(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	var addrs []ManagedAddress
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		var err error
		addrs, err = scope.NextExternalAddresses(ns, 0, 2)
		if err != nil {
			return err
		}
		return mgr.Unlock(ns, privPassphrase)
	})
	require.NoError(t, err)
	require.Empty(t, scope.deriveOnUnlock)
	require.Len(t, addrs, 2)
	for _, addr := range addrs {
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
	}

	require.NoError(t, mgr.Lock())
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		if err := mgr.Unlock(ns, privPassphrase); err != nil {
			return err
		}
		for _, addr := range addrs {
			cached, err := scope.Address(ns, addr.Address())
			if err != nil {
				return err
			}
			require.Same(t, addr, cached)
		}
		return nil
	})
	require.NoError(t, err)
}

// An incomplete in-memory entry must fail the unlock without losing any
// outstanding work or leaving the manager unlocked.
func TestUnlockIncompletePendingAddress(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		addr, err := scope.DeriveFromKeyPath(ns, DerivationPath{})
		if err != nil {
			return err
		}
		pending := scope.deriveOnUnlock
		for _, missing := range []*unlockDeriveInfo{nil, {}} {
			scope.deriveOnUnlock = append([]*unlockDeriveInfo{missing}, pending...)
			err = mgr.Unlock(ns, privPassphrase)
			require.True(t, IsError(err, ErrKeyChain))
			require.True(t, mgr.IsLocked())
			require.Len(t, scope.deriveOnUnlock, len(pending)+1)
		}

		scope.deriveOnUnlock = pending
		if err := mgr.Unlock(ns, privPassphrase); err != nil {
			return err
		}
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
		require.Empty(t, scope.deriveOnUnlock)
		return nil
	})
	require.NoError(t, err)
}

// An address may have been queued before a refresh evicted its account.
// Reloading the account during unlock must not dereference an absent key.
func TestUnlockAfterAccountCacheInvalidation(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		addr, err := scope.DeriveFromKeyPath(ns, DerivationPath{})
		if err != nil {
			return err
		}
		scope.InvalidateAccountCache(0)
		if err := mgr.Unlock(ns, privPassphrase); err != nil {
			return err
		}
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
		require.Empty(t, scope.deriveOnUnlock)
		return nil
	})
	require.NoError(t, err)
}
