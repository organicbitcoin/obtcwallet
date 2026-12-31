package waddrmgr

import (
	"testing"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcwallet/walletdb"
	"github.com/stretchr/testify/require"
)

// Scans only expose public addresses. Repeating one must not retain an
// additional managed address per row until the next unlock.
func TestActiveAddressScansDoNotQueueDerivations(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	var all, internal []string
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		external, err := scope.NextExternalAddresses(ns, 0, 3)
		if err != nil {
			return err
		}
		change, err := scope.NextInternalAddresses(ns, 0, 2)
		if err != nil {
			return err
		}
		for _, addr := range append(external, change...) {
			all = append(all, addr.Address().String())
			if addr.Internal() {
				internal = append(internal, addr.Address().String())
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Len(t, internal, 2)
	require.Len(t, all, 5)

	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		for i := 0; i < 3; i++ {
			queued := len(scope.deriveOnUnlock)
			var got []string
			collect := func(a btcutil.Address) error {
				got = append(got, a.String())
				return nil
			}
			if err := mgr.ForEachRelevantActiveAddress(ns, collect); err != nil {
				return err
			}
			require.ElementsMatch(t, all, got)

			got = nil
			if err := scope.ForEachInternalActiveAddress(ns, collect); err != nil {
				return err
			}
			require.ElementsMatch(t, internal, got)
			require.Len(t, scope.deriveOnUnlock, queued)

			// Cover repeated locked scans and an unlocked pass.
			if i == 1 {
				if err := mgr.Unlock(ns, privPassphrase); err != nil {
					return err
				}
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.Empty(t, scope.deriveOnUnlock)
}

// Callbacks that receive a ManagedAddress can keep it for later use.
func TestAccountScanRetainsManagedAddresses(t *testing.T) {
	teardown, db, mgr := setupManager(t)
	defer teardown()

	scope, err := mgr.FetchScopedKeyManager(KeyScopeBIP0044)
	require.NoError(t, err)
	err = walletdb.Update(db, func(tx walletdb.ReadWriteTx) error {
		ns := tx.ReadWriteBucket(waddrmgrNamespaceKey)
		_, err := scope.NextExternalAddresses(ns, 0, 2)
		return err
	})
	require.NoError(t, err)
	var kept []ManagedAddress
	err = walletdb.View(db, func(tx walletdb.ReadTx) error {
		ns := tx.ReadBucket(waddrmgrNamespaceKey)
		err := scope.ForEachAccountAddress(ns, 0, func(a ManagedAddress) error {
			kept = append(kept, a)
			return nil
		})
		if err != nil {
			return err
		}
		return mgr.Unlock(ns, privPassphrase)
	})
	require.NoError(t, err)
	require.Len(t, kept, 2)
	for _, addr := range kept {
		require.NotEmpty(t, addr.(*managedAddress).privKeyEncrypted)
	}
}
